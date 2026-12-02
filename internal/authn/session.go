package authn

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// CookieName is the session's cookie in the OIDC mode. __Host- holds it to this
	// origin, https, the root path and no Domain; the Http of the newer prefix holds it
	// to HttpOnly, and a browser that does not know it applies __Host-'s rules.
	CookieName = "__Host-Http-qp-session"

	// LocalCookieName is the session's cookie in the local mode: with no __Host- prefix
	// and no Secure, since it is set on a loopback origin alone, where a browser may
	// refuse either (a Linux WebKit drops a Secure cookie on http loopback), and the
	// server cannot see that it did. The admin page's sign-in line says so.
	LocalCookieName = "qp-session"

	modeOIDC  = "oidc"
	modeLocal = "local"

	// lastSeenEvery is how often a session's last request is written: at most once a
	// minute, so a page's requests cost one write and not one each.
	lastSeenEvery = time.Minute
	// defaultAccessTTL is the access token's life when the provider does not say it,
	// so that a person disabled there is still out within minutes.
	defaultAccessTTL = 5 * time.Minute
	// awayFor is how long a provider that did not answer a refresh is not asked again:
	// the requests meanwhile fail at once, rather than each waiting for it in turn.
	awayFor = 5 * time.Second
	// refreshTimeout bounds a refresh: the wait for another server's lock on the row,
	// then the provider's answer.
	refreshTimeout = 2*callTimeout + 5*time.Second

	// signOutPath is the sign-out's path, whose check asks less than a session's.
	signOutPath = "/auth/logout"

	codeRequired = "auth.required"
	codeEnded    = "auth.session-ended"
)

func required() *problem.Problem {
	return problem.New(http.StatusUnauthorized, codeRequired, "Sign in first.")
}

func sessionEnded() *problem.Problem {
	return problem.New(http.StatusUnauthorized, codeEnded, "Your session ended: sign in again.")
}

func unavailable() *problem.Problem {
	return problem.New(http.StatusServiceUnavailable, "auth.unavailable", "The identity provider did not answer: try again in a few seconds.")
}

// Principal is a person who signed in: their row's id, and who the issuer says they are.
type Principal struct {
	ID                           uuid.UUID
	Issuer, Subject, Name, Email string
}

// Sessions keeps people signed in: a session per sign-in, in the database, keyed by
// the hash of the random id its cookie holds, its tokens sealed under the session
// key, ended when idle, at its absolute end, or when the provider no longer
// refreshes it. The sessions of the local mode, which Local.Sessions makes, keep no
// token and are read from a cookie of their own name.
type Sessions struct {
	Store *store.Store
	// OIDC is the identity provider sessions begin through.
	OIDC *OIDC
	// Secrets hold the session key the tokens are sealed under.
	Secrets *Secrets
	// Idle is how long a session lives without a request, Max how long at most.
	Idle, Max time.Duration
	// Clock is the platform's time. Default: time.Now.
	Clock func() time.Time
	// OnSignIn runs in the transaction that writes the principal and begins the
	// session, which it fails by failing: where the first admin is named.
	OnSignIn func(context.Context, *db.Queries, Principal) error
	// RoleOf is the person's role and what it lets them do, for GET /v1/me.
	RoleOf func(context.Context, Principal) (role string, permissions []string, err error)

	// refreshing holds the refresh under way of each session, so that the requests of
	// one session on this server share it and wait for it holding no connection.
	refreshing singleflight.Group
	mu         sync.Mutex
	// awayUntil is when a provider that did not answer a refresh is asked again.
	awayUntil time.Time
	// noRefreshToken logs, once, that the provider issues no refresh token.
	noRefreshToken sync.Once
	// logins is the allowance of sign-ins begun, made at the first.
	logins     *api.Bucket
	loginsOnce sync.Once
	// local is the single-machine sign-in these sessions begin through: nil in the OIDC
	// mode, and the one thing that says which mode a Sessions is of.
	local *Local
}

func (s *Sessions) now() time.Time {
	// The time as the database keeps it: every time the sign-in writes is taken here,
	// so the time it holds and the one it reads back are the same.
	if s.Clock != nil {
		return store.Timestamp(s.Clock())
	}
	return store.Timestamp(time.Now())
}

// signsInLocally says whether these sessions are the local mode's. A nil Sessions is none.
func (s *Sessions) signsInLocally() bool { return s != nil && s.local != nil }

// mode is the sign-in the platform serves; a session of another is no session here.
func (s *Sessions) mode() string {
	if s.signsInLocally() {
		return modeLocal
	}
	return modeOIDC
}

// cookieName is the name of the session's cookie in this mode: every place that reads or
// sets it asks here, so that no check reads one mode's name in the other's.
func (s *Sessions) cookieName() string {
	if s.signsInLocally() {
		return LocalCookieName
	}
	return CookieName
}

func (s *Sessions) keyID() string {
	if s.Secrets == nil {
		return ""
	}
	return s.Secrets.keyID
}

// issuer is the issuer whose people these sessions are of, the configured one or, in
// the local mode, local: a session of a person of another, begun before the platform's
// issuer changed, is no session here. Sessions the server never builds, of neither
// mode's sign-in, are of none, and check none: the tests that begin sessions themselves.
func (s *Sessions) issuer() string {
	switch {
	case s.signsInLocally():
		return LocalIssuer
	case s.OIDC != nil:
		return s.OIDC.issuer
	}
	return ""
}

// tokens are what a session keeps of the provider's answer, sealed.
type tokens struct {
	Access  string `json:"access_token"`
	Refresh string `json:"refresh_token"`
	ID      string `json:"id_token"`
}

func (s *Sessions) seal(id []byte, t tokens) ([]byte, error) {
	plaintext, err := json.Marshal(t) //nolint:gosec // G117: marshaled to be sealed at once; the plaintext never leaves here
	if err != nil {
		return nil, err
	}
	return Seal(s.Secrets.sessionKey, plaintext, id)
}

// open is what a session kept, when it was sealed under the platform's key for that
// session: tokens sealed under another key, or for another session, do not open.
func (s *Sessions) open(id, sealed []byte, sealedUnder *string) (tokens, error) {
	var t tokens
	if s.Secrets == nil || sealedUnder == nil || *sealedUnder != s.keyID() {
		return t, errSealed
	}
	plaintext, err := Open(s.Secrets.sessionKey, sealed, id)
	if err != nil {
		return t, err
	}
	return t, json.Unmarshal(plaintext, &t)
}

// cookie is the session's cookie: Secure in the OIDC mode, whose origin is https; in the
// local mode, never, on a loopback origin alone (Local.SignIn refuses any other).
func (s *Sessions) cookie(value string, maxAge int) *http.Cookie {
	//nolint:gosec // G124: Secure is false in the local mode alone, on a loopback origin, by Decision 23 (PF7, R8)
	return &http.Cookie{
		Name: s.cookieName(), Value: value, Path: "/", MaxAge: maxAge,
		Secure: !s.signsInLocally(), HttpOnly: true, SameSite: http.SameSiteStrictMode,
	}
}

// clearedCookie tells the browser to forget the session's cookie.
func (s *Sessions) clearedCookie() *http.Cookie { return s.cookie("", -1) }

// sessionID is the session id the request's cookie holds: present says a cookie was
// sent, and raw is nil when it holds no 32 bytes in base64url.
func (s *Sessions) sessionID(r *http.Request) (raw []byte, present bool) {
	c, err := r.Cookie(s.cookieName())
	if err != nil {
		return nil, false
	}
	raw, err = base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(raw) != 32 {
		return nil, true
	}
	return raw, true
}

func hashOf(raw []byte) []byte {
	sum := sha256.Sum256(raw)
	return sum[:]
}

// accessTTL is the access token's life, as the provider said it in expires_in.
func accessTTL(t *oauth2.Token) time.Duration {
	if t.ExpiresIn > 0 {
		return time.Duration(t.ExpiresIn) * time.Second
	}
	return defaultAccessTTL
}

// Begin writes the principal by its issuer and subject, runs OnSignIn, and begins a
// session for them, in one transaction; then it sets the session's cookie, for as
// long as the session's absolute life. The provider's tokens are sealed to the
// session, under the session key.
func (s *Sessions) Begin(ctx context.Context, w http.ResponseWriter, p Principal, mode string, token *oauth2.Token, rawIDToken string, acr string, amr []string) error {
	if mode != s.mode() {
		return fmt.Errorf("authn: a session of the %s mode on a platform of the %s mode", mode, s.mode())
	}
	raw := randomBytes(32)
	id := hashOf(raw)
	now := s.now()
	session := db.CreateSessionParams{IDHash: id, Mode: mode, CreatedAt: now, ExpiresAt: now.Add(s.Max), Amr: amr}
	if acr != "" {
		session.Acr = &acr
	}
	if token != nil {
		sealed, err := s.seal(id, tokens{Access: token.AccessToken, Refresh: token.RefreshToken, ID: rawIDToken})
		if err != nil {
			return err
		}
		keyID, accessExpires := s.keyID(), now.Add(accessTTL(token))
		session.Tokens, session.KeyID, session.AccessExpiresAt = sealed, &keyID, &accessExpires
	}
	err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		p.ID, err = q.UpsertPrincipal(ctx, db.UpsertPrincipalParams{Issuer: p.Issuer, Subject: p.Subject, Name: p.Name, Email: p.Email, LastSeenAt: now})
		if err != nil {
			return err
		}
		if s.OnSignIn != nil {
			if err := s.OnSignIn(ctx, q, p); err != nil {
				return err
			}
		}
		session.PrincipalID = p.ID
		return q.CreateSession(ctx, session)
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(base64.RawURLEncoding.EncodeToString(raw), int(s.Max/time.Second)))
	return nil
}

// Resolve is the principal of the request's session. A request with no cookie is
// auth.required; a session that is unknown, of another mode, key or issuer, idle for
// the idle time, past its absolute end, or refused a refresh by the provider is
// ended, its row deleted, and auth.session-ended. An access token that has expired is
// refreshed first, once for every request that finds it so; a provider that does not
// answer the refresh is auth.unavailable, and the session is kept for when it does.
func (s *Sessions) Resolve(ctx context.Context, r *http.Request) (Principal, error) {
	raw, present := s.sessionID(r)
	if !present {
		return Principal{}, required()
	}
	if raw == nil {
		return Principal{}, sessionEnded()
	}
	id := hashOf(raw)
	now := s.now()
	var row db.GetSessionRow
	err := s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		row, err = q.GetSession(ctx, id)
		return err
	})
	switch {
	case errors.Is(err, store.ErrNoRows):
		return Principal{}, sessionEnded()
	case err != nil:
		return Principal{}, err
	}
	if row.Mode != s.mode() || !now.Before(row.ExpiresAt) || now.Sub(row.LastSeenAt) >= s.Idle ||
		(row.Tokens != nil && (row.KeyID == nil || *row.KeyID != s.keyID())) ||
		(s.issuer() != "" && row.Issuer != s.issuer()) {
		return Principal{}, s.end(ctx, id)
	}
	p := Principal{ID: row.PrincipalID, Issuer: row.Issuer, Subject: row.Subject, Name: row.Name, Email: row.Email}
	if row.AccessExpiresAt != nil && !now.Before(*row.AccessExpiresAt) {
		if err := s.refresh(ctx, id, p); err != nil {
			return Principal{}, err
		}
	}
	if now.Sub(row.LastSeenAt) >= lastSeenEvery {
		err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
			if err := q.TouchSession(ctx, db.TouchSessionParams{IDHash: id, LastSeenAt: now}); err != nil {
				return err
			}
			return q.TouchPrincipal(ctx, db.TouchPrincipalParams{ID: p.ID, LastSeenAt: now})
		})
		if err != nil {
			return Principal{}, err
		}
	}
	return p, nil
}

// end deletes a session that ended, and is the problem its request is answered with.
func (s *Sessions) end(ctx context.Context, id []byte) error {
	err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
		_, err := q.DeleteSession(ctx, id)
		return err
	})
	if err != nil && !errors.Is(err, store.ErrNoRows) {
		return err
	}
	return sessionEnded()
}

// errGone is a session the provider or the platform's key no longer stands behind.
var errGone = errors.New("the session can no longer be refreshed")

// providerAway is a refresh the provider did not answer, which ends no session.
type providerAway struct{ cause error }

func (e providerAway) Error() string {
	return "the identity provider did not refresh a session: " + describe(e.cause)
}

// down says whether the provider's own call failed, by its transport or with a 5xx
// answer, which is what makes it away for every session. Another refusal, or a
// precondition of the platform's such as an issuer not yet discovered, concerns the
// one session.
func (e providerAway) down() bool {
	var refused *oauth2.RetrieveError
	if errors.As(e.cause, &refused) {
		return refused.Response != nil && refused.Response.StatusCode >= http.StatusInternalServerError
	}
	var transport *url.Error
	return errors.As(e.cause, &transport)
}

// refresh asks the provider for new tokens, once for every request of the session
// that finds the access token expired. On this server those requests share one
// refresh, and wait for it holding no database connection; across servers the
// session's row is locked, so that the second server finds the token the first
// refreshed. The provider's refusal (invalid_grant: the person disabled, signed out,
// or the refresh token's family revoked) ends the session, as do tokens that no
// longer open and tokens that hold no refresh token. A provider that is down, its
// transport failing or its answer a 5xx, is not asked again for a few seconds, and
// the requests meanwhile fail at once.
func (s *Sessions) refresh(ctx context.Context, id []byte, p Principal) error {
	if s.providerIsAway() {
		return unavailable()
	}
	_, err, _ := s.refreshing.Do(string(id), func() (any, error) {
		// The refresh is every waiting request's, so the one that began it leaving
		// does not end it for the others.
		shared, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
		defer cancel()
		err := s.refreshLocked(shared, id, p)
		var away providerAway
		switch {
		case errors.Is(err, errGone):
			obs.Log(ctx).Info("a session ended at its refresh")
		case errors.As(err, &away):
			if away.down() {
				s.markProviderAway()
			}
			obs.Log(ctx).Warn("the identity provider did not refresh a session", "cause", describe(away.cause))
		}
		return nil, err
	})
	var away providerAway
	switch {
	case errors.Is(err, errGone):
		return s.end(ctx, id)
	case errors.As(err, &away):
		return unavailable()
	}
	return err
}

func (s *Sessions) providerIsAway() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now().Before(s.awayUntil)
}

func (s *Sessions) markProviderAway() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.awayUntil = s.now().Add(awayFor)
}

// refreshLocked is one refresh, the session's row locked for update until it ends:
// the row is read again under the lock, and a token another server refreshed
// meanwhile is kept as it is.
func (s *Sessions) refreshLocked(ctx context.Context, id []byte, p Principal) error {
	return s.Store.WithOrg(ctx, func(q *db.Queries) error {
		locked, err := q.LockSessionTokens(ctx, id)
		if errors.Is(err, store.ErrNoRows) {
			return errGone
		}
		if err != nil {
			return err
		}
		now := s.now()
		if locked.AccessExpiresAt != nil && now.Before(*locked.AccessExpiresAt) {
			return nil
		}
		kept, err := s.open(id, locked.Tokens, locked.KeyID)
		if err != nil || kept.Refresh == "" {
			// A provider that issued no refresh token cannot be asked whether the person
			// may stay: the session ends with its access token, so that a person disabled
			// there is out within the token's life.
			return errGone
		}
		fresh, err := s.OIDC.refresh(ctx, kept.Refresh)
		var refused *oauth2.RetrieveError
		switch {
		case errors.As(err, &refused) && refused.ErrorCode == "invalid_grant":
			return errGone
		case err != nil:
			return providerAway{cause: err}
		}
		next := tokens{Access: fresh.AccessToken, Refresh: fresh.RefreshToken, ID: kept.ID}
		if raw, _ := fresh.Extra("id_token").(string); raw != "" {
			d := s.OIDC.current()
			idToken, err := s.OIDC.verify(ctx, d, raw)
			if err != nil || idToken.Subject != p.Subject {
				return errGone
			}
			next.ID = raw
		}
		sealed, err := s.seal(id, next)
		if err != nil {
			return err
		}
		keyID, accessExpires := s.keyID(), now.Add(accessTTL(fresh))
		return q.UpdateSessionTokens(ctx, db.UpdateSessionTokensParams{IDHash: id, Tokens: sealed, KeyID: &keyID, AccessExpiresAt: &accessExpires})
	})
}

// End ends the request's session, in whatever state it is: the row is deleted, the
// cookie cleared, and the answer is where the browser goes next, the provider's
// end-session URL with the ID token the session kept as its hint, or the client's id
// in its place when no session of the provider's is left to give one: a session begun
// under a previous issuer hands its ID token to no other. It asks the provider nothing,
// so a person signs out while the provider does not answer too.
func (s *Sessions) End(ctx context.Context, w http.ResponseWriter, r *http.Request) (endSessionURL string, err error) {
	http.SetCookie(w, s.clearedCookie())
	var idToken string
	if raw, _ := s.sessionID(r); raw != nil {
		id := hashOf(raw)
		var deleted db.DeleteSessionRow
		err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			deleted, err = q.DeleteSession(ctx, id)
			return err
		})
		switch {
		case errors.Is(err, store.ErrNoRows):
		case err != nil:
			return "", err
		default:
			// The ID token is a hint for the provider that issued it, and for no other.
			if kept, err := s.open(id, deleted.Tokens, deleted.KeyID); err == nil && deleted.Issuer == s.issuer() {
				idToken = kept.ID
			}
		}
	}
	if s.OIDC == nil {
		return "/", nil
	}
	return s.OIDC.endSessionURL(idToken), nil
}

type requestKey struct{}

// request is a request's session, resolved the first time a route asks for it: a
// public route never costs a look at the database.
type request struct {
	sessions *Sessions
	w        http.ResponseWriter
	r        *http.Request

	once      sync.Once
	principal Principal
	err       error
}

// Middleware gives each request a way to its session, which Require and FromContext
// resolve when asked. With no sessions, every request is anonymous.
func Middleware(s *Sessions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if s == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := &request{sessions: s, w: w}
			r = r.WithContext(context.WithValue(r.Context(), requestKey{}, req))
			req.r = r
			next.ServeHTTP(w, r)
		})
	}
}

// Require is the principal of the request ctx belongs to, or the problem a request
// that needs one is answered with: auth.required with no session, auth.session-ended,
// whose answer clears the cookie, or auth.unavailable while the provider does not
// answer a refresh.
func Require(ctx context.Context) (Principal, error) {
	req, ok := ctx.Value(requestKey{}).(*request)
	if !ok {
		return Principal{}, required()
	}
	req.once.Do(func() {
		req.principal, req.err = req.sessions.Resolve(req.r.Context(), req.r)
		var p *problem.Problem
		if errors.As(req.err, &p) && p.Code == codeEnded {
			http.SetCookie(req.w, req.sessions.clearedCookie())
		}
	})
	return req.principal, req.err
}

// FromContext is the principal of the request ctx belongs to, when it has a session.
func FromContext(ctx context.Context) (Principal, bool) {
	p, err := Require(ctx)
	return p, err == nil
}

// Authenticate is the session's part of a route's permission, which the check of
// every route asks before the role's: nothing for a public route; for the sign-out,
// the session's cookie alone, whatever state its session is in, so that a person can
// always sign out, here and at the provider, while the provider does not answer or
// once the session has ended; for any other route, a session that holds, its access
// token refreshed when it expired.
func Authenticate(r *http.Request, route routes.Route) error {
	switch {
	case route.Permission == routes.Public:
		return nil
	case route.Method == http.MethodPost && route.Pattern == signOutPath:
		// The cookie it asks for is the one of the mode the request's sessions are of.
		req, ok := r.Context().Value(requestKey{}).(*request)
		if !ok {
			return required()
		}
		if _, present := req.sessions.sessionID(r); !present {
			return required()
		}
		return nil
	}
	_, err := Require(r.Context())
	return err
}

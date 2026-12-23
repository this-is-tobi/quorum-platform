package authn

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/oauth2"
	"golang.org/x/sync/singleflight"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// CookieName is the session's cookie in the OIDC mode. __Host- holds it to this
	// origin, https, the root path and no Domain; the Http of the newer prefix holds it
	// to HttpOnly, and a browser that does not know it applies __Host-'s rules.
	CookieName = api.SessionCookie

	// LocalCookieName is the session's cookie in the local mode: with no __Host- prefix
	// and no Secure, since it is set on a loopback origin alone, where a browser may
	// refuse either (a Linux WebKit drops a Secure cookie on http loopback), and the
	// server cannot see that it did. The platform page's sign-in line says so.
	LocalCookieName = "qp-session"

	modeOIDC  = "oidc"
	modeLocal = "local"

	// lastSeenEvery is how often a session's last request is written: at most once a
	// minute, so a page's requests cost one write and not one each.
	lastSeenEvery = time.Minute
	// defaultAccessTTL is the access token's life when the provider does not say it,
	// so that a person disabled there is still out within minutes.
	defaultAccessTTL = 5 * time.Minute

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

// Principal is who a request is made by. A person who signed in has their row's id and who the issuer says they are. A
// CI job that submits with a submit token has no row and the id uuid.Nil, the issuer of its forge, its repository as its
// subject, and a Scope that holds it to one permission over one project.
type Principal struct {
	ID                           uuid.UUID
	Issuer, Subject, Name, Email string
	// AuthAt is when the person last signed in, by the platform's clock, zero when nothing says it, and ACR how, as their
	// provider names it, empty when it does not: what RequireRecent holds a change of who can do what to.
	AuthAt time.Time
	ACR    string
	// Scope is nil for a session, which holds what its person's role does.
	Scope *Scope
}

// Actor is who the audit trail says the principal is: the person, whether they act from a page or from a terminal they allowed,
// or the trust binding that let a CI job submit.
func (p Principal) Actor() audit.Actor {
	if p.ID == uuid.Nil && p.Scope != nil {
		return audit.Actor{Type: audit.CI, ID: p.Scope.Binding}
	}
	return audit.Actor{Type: audit.Person, ID: p.ID}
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
	// RoleOf is the person's role in the organization, what it lets them do, and on how many projects they hold a role
	// beside it, for GET /v1/me.
	RoleOf func(context.Context, Principal) (role string, permissions []string, projects int, err error)
	// NoAdmin says whether the organization has no admin who can sign in, which GET /v1/me
	// tells a person with no role anywhere: the first admin is still to be named. Without it, never.
	NoAdmin func(context.Context) (bool, error)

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
// issuer changed, is no session here. Sessions of neither mode's sign-in are of none, and
// begin and resolve nothing (errNoSignInMode).
func (s *Sessions) issuer() string {
	switch {
	case s.signsInLocally():
		return LocalIssuer
	case s.OIDC != nil:
		return s.OIDC.issuer
	}
	return ""
}

// errNoSignInMode is what sessions of neither sign-in answer: with no issuer to hold a
// session's person to, a session of any issuer would be good here, so they fail closed.
// Only a test could build such sessions, since the server builds them of one sign-in.
var errNoSignInMode = errors.New("authn: these sessions have no sign-in mode, so no issuer whose people they are of: " +
	"give them the OIDC provider, or make them with NewLocal")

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

// Arrival is how a person came to sign in, beside who they are.
type Arrival struct {
	// Mode is oidc or local.
	Mode string
	// Token and IDToken are the provider's answer, none in the local mode.
	Token   *oauth2.Token
	IDToken string
	// AMR is the methods the provider says the person signed in with.
	AMR []string
	// Replaces is the hash of the session a step-up confirmed the person of, which ends as the new one begins; nil for a sign-in.
	Replaces []byte
}

// Begin writes the principal by its issuer and subject, begins a session for them, runs
// OnSignIn and records the sign-in in the audit trail, with how the provider says the person
// signed in, in one transaction; then it sets the session's cookie, for as
// long as the session's absolute life. The provider's tokens are sealed to the
// session, under the session key. A step-up's session takes the place of the one it
// confirmed, which ends in the same transaction. Sessions of no sign-in mode begin none.
func (s *Sessions) Begin(ctx context.Context, w http.ResponseWriter, p Principal, a Arrival) error {
	if s.issuer() == "" {
		return errNoSignInMode
	}
	if a.Mode != s.mode() {
		return fmt.Errorf("authn: a session of the %s mode on a platform of the %s mode", a.Mode, s.mode())
	}
	raw := randomBytes(32)
	id := hashOf(raw)
	now := s.now()
	session := db.CreateSessionParams{IDHash: id, Mode: a.Mode, CreatedAt: now, ExpiresAt: now.Add(s.Max), Amr: a.AMR}
	if p.ACR != "" {
		session.Acr = &p.ACR
	}
	if !p.AuthAt.IsZero() {
		session.AuthAt = &p.AuthAt
	}
	if a.Token != nil {
		sealed, err := s.seal(id, tokens{Access: a.Token.AccessToken, Refresh: a.Token.RefreshToken, ID: a.IDToken})
		if err != nil {
			return err
		}
		keyID, accessExpires := s.keyID(), now.Add(accessTTL(a.Token))
		session.Tokens, session.KeyID, session.AccessExpiresAt = sealed, &keyID, &accessExpires
	}
	err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		p.ID, err = q.UpsertPrincipal(ctx, db.UpsertPrincipalParams{Issuer: p.Issuer, Subject: p.Subject, Name: p.Name, Email: p.Email, LastSeenAt: now})
		if err != nil {
			return err
		}
		session.PrincipalID = p.ID
		if a.Replaces != nil {
			// It may have ended by itself meanwhile, which leaves nothing to end.
			if _, err := q.DeleteSession(ctx, a.Replaces); err != nil && !errors.Is(err, store.ErrNoRows) {
				return err
			}
		}
		if err := q.CreateSession(ctx, session); err != nil {
			return err
		}
		if s.OnSignIn != nil {
			if err := s.OnSignIn(ctx, q, p); err != nil {
				return err
			}
		}
		return audit.Append(ctx, q, now, audit.Entry{
			Actor: p.Actor(), Action: audit.SessionBegan, ObjectType: audit.ObjectPerson, ObjectID: p.ID.String(), Detail: signInDetail(p, a),
		})
	})
	if err != nil {
		return err
	}
	http.SetCookie(w, s.cookie(base64.RawURLEncoding.EncodeToString(raw), int(s.Max/time.Second)))
	return nil
}

// signInDetail is what the audit trail keeps of a sign-in: its mode, and how the provider says the person signed in when it says.
func signInDetail(p Principal, a Arrival) map[string]any {
	detail := map[string]any{"mode": a.Mode, "stepUp": a.Replaces != nil}
	if p.ACR != "" {
		detail["acr"] = audit.Cut(p.ACR)
	}
	if len(a.AMR) > 0 {
		detail["amr"] = audit.Cut(strings.Join(a.AMR, " "))
	}
	return detail
}

// held is the session the request's cookie names, by the hash that keys it and as the
// database holds it, or the problem of Resolve that says why there is none: one that is
// there and no longer holds is ended. Its access token may have expired.
func (s *Sessions) held(ctx context.Context, r *http.Request) (id []byte, row db.GetSessionRow, err error) {
	if s.issuer() == "" {
		return nil, row, errNoSignInMode
	}
	raw, present := s.sessionID(r)
	if !present {
		return nil, row, required()
	}
	if raw == nil {
		return nil, row, sessionEnded()
	}
	id = hashOf(raw)
	now := s.now()
	err = s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		row, err = q.GetSession(ctx, id)
		return err
	})
	switch {
	case errors.Is(err, store.ErrNoRows):
		return nil, row, sessionEnded()
	case err != nil:
		return nil, row, err
	}
	if row.Mode != s.mode() || !now.Before(row.ExpiresAt) || now.Sub(row.LastSeenAt) >= s.Idle ||
		(row.Tokens != nil && (row.KeyID == nil || *row.KeyID != s.keyID())) ||
		row.Issuer != s.issuer() {
		return nil, row, s.end(ctx, id)
	}
	return id, row, nil
}

// Resolve is the principal of the request's session. A request with no cookie is
// auth.required; a session that is unknown, of another mode, key or issuer, idle for
// the idle time, past its absolute end, or refused a refresh by the provider is
// ended, its row deleted, and auth.session-ended. An access token that has expired is
// refreshed first, once for every request that finds it so; a provider that does not
// answer the refresh is auth.unavailable, and the session is kept for when it does.
// Sessions of no sign-in mode resolve none, and say so as a failure of the platform's own.
func (s *Sessions) Resolve(ctx context.Context, r *http.Request) (Principal, error) {
	id, row, err := s.held(ctx, r)
	if err != nil {
		return Principal{}, err
	}
	now := s.now()
	p := Principal{ID: row.PrincipalID, Issuer: row.Issuer, Subject: row.Subject, Name: row.Name, Email: row.Email}
	if row.AuthAt != nil {
		p.AuthAt = *row.AuthAt
	}
	if row.Acr != nil {
		p.ACR = *row.Acr
	}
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

// End ends the request's session, in whatever state it is: the row is deleted, the
// cookie cleared, and the answer is where the browser goes next, the provider's
// end-session URL with the ID token the session kept as its hint, or the client's id
// in its place when no session of the provider's is left to give one: a session begun
// under a previous issuer hands its ID token to no other. It asks the provider nothing,
// so a person signs out while the provider does not answer too. The audit trail records the sign-out of a session that was
// still kept, and none for one that had ended by itself.
func (s *Sessions) End(ctx context.Context, w http.ResponseWriter, r *http.Request) (endSessionURL string, err error) {
	http.SetCookie(w, s.clearedCookie())
	var idToken string
	if raw, _ := s.sessionID(r); raw != nil {
		id := hashOf(raw)
		var deleted db.DeleteSessionRow
		err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			if deleted, err = q.DeleteSession(ctx, id); err != nil {
				return err
			}
			return audit.Append(ctx, q, s.now(), audit.Entry{
				Actor: audit.Actor{Type: audit.Person, ID: deleted.PrincipalID}, Action: audit.SessionEnded,
				ObjectType: audit.ObjectPerson, ObjectID: deleted.PrincipalID.String(),
			})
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

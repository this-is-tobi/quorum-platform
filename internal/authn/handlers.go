package authn

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"github.com/danielgtaylor/huma/v2"
	"golang.org/x/oauth2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// loginCookie binds a sign-in to the browser that began it: the state the provider
	// sends back is the hash of the value it holds, so a callback opened in another
	// browser, a login CSRF, finds no login. It is Lax, the one cookie that is: the
	// callback is a navigation from the provider's site.
	loginCookie = "__Host-Http-qp-login"
	// loginLifetime is how long a sign-in may take at the provider.
	loginLifetime = 10 * time.Minute
	// maxReturnPath bounds the path a sign-in returns to.
	maxReturnPath = 2048

	// A sign-in begun writes a row before anyone has signed in, so a server begins at
	// most loginsPerSecond a second, after a burst of loginsBurst, and the platform
	// keeps at most maxLogins waiting for their callback, whichever server began them.
	loginsPerSecond = 10
	loginsBurst     = 10
	maxLogins       = 10_000
)

// errTooManyLogins is a sign-in refused because the sign-ins waiting reached the cap.
var errTooManyLogins = errors.New("the sign-ins waiting for their callback reached the cap")

// loginAllowance is the server's allowance of sign-ins begun, made at the first.
func (s *Sessions) loginAllowance() *api.Bucket {
	s.loginsOnce.Do(func() { s.logins = api.NewBucket(loginsPerSecond, loginsBurst, s.now) })
	return s.logins
}

// oauthErrors are RFC 6749's error codes of an authorization response: a provider's
// refusal is shown by its code when it is one of them, and as "an error" otherwise,
// so nothing the provider wrote reaches a page.
var oauthErrors = map[string]bool{
	"invalid_request": true, "unauthorized_client": true, "access_denied": true, "unsupported_response_type": true,
	"invalid_scope": true, "server_error": true, "temporarily_unavailable": true,
}

// unmetRequirements is the error of a provider that cannot sign the person in as the request
// says is essential (OpenID Connect Core Error Code unmet_authentication_requirements).
const unmetRequirements = "unmet_authentication_requirements"

// Register adds the sign-in's routes: GET /auth/login and GET /auth/callback, public,
// which answer 404 in the local mode; POST /auth/local and POST /auth/local/code, public,
// which answer 404 in the OIDC mode; and the operations POST /auth/logout and GET /v1/me,
// which need a session. With no sessions, as when the API's document is written, the
// operations are registered all the same.
func Register(a huma.API, reg *routes.Registry, s *Sessions) {
	reg.Add(routes.Route{Method: http.MethodGet, Pattern: "/auth/login", Permission: routes.Public, Handler: http.HandlerFunc(s.login)})
	reg.Add(routes.Route{Method: http.MethodGet, Pattern: "/auth/callback", Permission: routes.Public, Handler: http.HandlerFunc(s.callback)})
	registerLocal(a, reg, s)
	registerSignOut(a, reg)
	registerMe(a, reg, s)
}

func (s *Sessions) signsInThroughOIDC() bool { return s != nil && s.OIDC != nil }

// redirect answers 302 with no body: http.Redirect writes the target into an HTML
// body as well, and the target of a sign-in carries its state.
func redirect(w http.ResponseWriter, target string) {
	w.Header().Set("Location", target)
	w.WriteHeader(http.StatusFound)
}

func encode(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

// login begins a sign-in: a login row holds the state's hash, the nonce, the PKCE
// verifier and the return path for ten minutes, the browser is given the value the
// state is the hash of, and it is sent to the provider's authorization endpoint.
// Anyone may begin one, so the rate a server begins them at and the number waiting
// at once are bounded: past either, the sign-in is refused and writes nothing.
//
// With step-up=true it asks the provider to sign the person in again, whatever session it
// holds of them, and the login keeps the session the request came with, whose person the
// callback then holds the answer to. The parameter gives nothing by itself: what a session
// counts for is what its ID token says, so that a request with it and no session is a sign-in.
//
// A provider that holds a session of the person may answer without asking them anything. So a sign-in that another site's page
// begins is sent to the sign-in page, whose button asks for it. And a person who is signed in goes where they were going,
// unless it is a step-up: a second session would leave the first alive with no browser that holds it.
func (s *Sessions) login(w http.ResponseWriter, r *http.Request) {
	if !s.signsInThroughOIDC() {
		http.NotFound(w, r)
		return
	}
	stepUp, back := r.URL.Query().Get("step-up") == "true", returnPath(r.URL.Query().Get("return"))
	if fromAnotherSite(r) {
		redirect(w, "/sign-in?return="+url.QueryEscape(back))
		return
	}
	if !s.loginAllowance().Allow() {
		w.Header().Set("Retry-After", "1")
		problem.Write(w, problem.New(http.StatusTooManyRequests, "request.throttled", "Too many sign-ins begin at once: try again in a second."))
		return
	}
	d := s.OIDC.current()
	if d == nil {
		if navigates(r) {
			// A person who followed the sign-in button is shown the page that says it, in the
			// app's words, and not the raw problem the API answers.
			redirect(w, refusal("unavailable", "", stepUp, back))
			return
		}
		problem.Write(w, unavailable())
		return
	}
	ctx := r.Context()
	id, session, err := s.held(ctx, r)
	var none *problem.Problem
	signedIn := err == nil
	switch {
	case err != nil && !errors.As(err, &none):
		problem.Write(w, obs.Failure(ctx, err))
		return
	case signedIn && !stepUp:
		redirect(w, back)
		return
	}
	binding := randomBytes(32)
	state := encode(hashOf(binding))
	nonce := encode(randomBytes(32))
	verifier := oauth2.GenerateVerifier()
	now := s.now()
	login := db.CreateLoginParams{
		StateHash: hashOf([]byte(state)), Nonce: nonce, Verifier: verifier,
		ReturnTo: back, CreatedAt: now, ExpiresAt: now.Add(loginLifetime),
	}
	options := []oauth2.AuthCodeOption{oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("nonce", nonce)}
	if stepUp {
		options = append(options, s.OIDC.stepUpOptions()...)
		if signedIn {
			login.StepUpPerson, login.StepUpSession = &session.PrincipalID, id
		}
	}
	err = s.Store.WithOrg(ctx, func(q *db.Queries) error {
		waiting, err := q.CountWaitingLogins(ctx, now)
		if err != nil {
			return err
		}
		if waiting >= maxLogins {
			return errTooManyLogins
		}
		return q.CreateLogin(ctx, login)
	})
	switch {
	case errors.Is(err, errTooManyLogins):
		obs.Log(ctx).Warn("a sign-in was refused: the sign-ins waiting for their callback reached the cap", "cap", maxLogins)
		problem.Write(w, problem.New(http.StatusServiceUnavailable, "auth.unavailable", "Too many sign-ins are under way: try again in a few minutes."))
		return
	case err != nil:
		problem.Write(w, obs.Failure(ctx, err))
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: loginCookie, Value: encode(binding), Path: "/", MaxAge: int(loginLifetime / time.Second),
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
	redirect(w, d.oauth.AuthCodeURL(state, options...))
}

// refusal is the address of the sign-in page that says why a sign-in was refused, with the provider's code when it gave one.
// Of a step-up it says that it was one, and where the person was, since they may be signed in still.
func refusal(cause, code string, stepUp bool, back string) string {
	target := "/sign-in?failed=" + cause
	if code != "" {
		target += "&code=" + url.QueryEscape(code)
	}
	if stepUp {
		target += "&step-up=true&return=" + url.QueryEscape(back)
	}
	return target
}

// fromAnotherSite says whether a browser says that a page of another origin sent it here. A browser that does not say is taken
// at its request, as is an address the person typed or kept.
func fromAnotherSite(r *http.Request) bool {
	switch r.Header.Get("Sec-Fetch-Site") {
	case "", "same-origin", "none":
		return false
	}
	return true
}

// navigates says whether the request is a browser's navigation, which asks for an HTML
// page: any other caller of the sign-in's address is answered with problems.
func navigates(r *http.Request) bool {
	for _, accept := range r.Header.Values("Accept") {
		for _, kind := range strings.Split(accept, ",") {
			if strings.EqualFold(strings.TrimSpace(strings.SplitN(kind, ";", 2)[0]), "text/html") {
				return true
			}
		}
	}
	return false
}

// returnPath is where a sign-in sends the person back to: a path of the platform's
// own origin, or the root. Anything a browser could read as another origin, a
// scheme, a host, a second slash or a backslash, is the root, and so is a path of
// the sign-in itself, which would begin another.
func returnPath(raw string) string {
	if raw == "" || len(raw) > maxReturnPath || raw[0] != '/' || strings.HasPrefix(raw, "//") ||
		strings.ContainsRune(raw, '\\') || strings.ContainsFunc(raw, unicode.IsControl) {
		return "/"
	}
	target, err := url.Parse(raw)
	if err != nil || target.Scheme != "" || target.Host != "" || target.User != nil || target.Opaque != "" ||
		strings.HasPrefix(target.Path, "//") || target.Path == "/auth" || strings.HasPrefix(target.Path, "/auth/") {
		return "/"
	}
	return target.RequestURI()
}

// callback finishes a sign-in, or refuses it with the word the sign-in page shows:
// expired (no login of this browser's for this state, used or older than ten
// minutes), issuer (the answer names another), refused (the provider's error),
// exchange (the code was not exchanged), token (the ID token did not verify).
//
// A step-up is refused with the same words, and with three of its own (stepUpRefusal);
// the page is then told that it was one, and where the person was. Whatever the refusal,
// the session they had is as it was. Once taken, it begins a new session and ends that one.
func (s *Sessions) callback(w http.ResponseWriter, r *http.Request) {
	if !s.signsInThroughOIDC() {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	query := r.URL.Query()
	// Whatever happens next, the login this browser began has served.
	http.SetCookie(w, &http.Cookie{Name: loginCookie, Path: "/", MaxAge: -1, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	var login db.TakeLoginRow
	refuse := func(cause, code string, err error) {
		record := []any{"cause", cause}
		if code != "" {
			record = append(record, "code", code)
		}
		if err != nil {
			record = append(record, "error", describe(err))
		}
		obs.Log(ctx).Warn("a sign-in was refused", record...)
		redirect(w, refusal(cause, code, login.StepUpSession != nil, login.ReturnTo))
	}

	login, found, err := s.takeLogin(ctx, r, query.Get("state"))
	switch {
	case err != nil:
		problem.Write(w, obs.Failure(ctx, err))
		return
	case !found:
		refuse("expired", "", nil)
		return
	}
	d := s.OIDC.current()
	if d == nil {
		refuse("exchange", "", errors.New("the issuer was never discovered"))
		return
	}
	// RFC 9207: an iss names the issuer this platform asked, and a provider that says it
	// sends one always does, so an answer without one is not that provider's.
	if iss, sent := query["iss"]; (sent && (len(iss) != 1 || iss[0] != s.OIDC.issuer)) || (!sent && d.issParam) {
		refuse("issuer", "", nil)
		return
	}
	if reason, sent := query["error"]; sent {
		if login.StepUpSession != nil && len(reason) == 1 && reason[0] == unmetRequirements {
			refuse(stepUpStrength, "", errors.New("the provider could not sign the person in as the step-up asks"))
			return
		}
		code := "an error"
		if len(reason) == 1 && oauthErrors[reason[0]] {
			code = reason[0]
		}
		refuse("refused", code, nil)
		return
	}
	token, err := s.OIDC.exchange(ctx, d, query.Get("code"), login.Verifier)
	if err != nil {
		refuse("exchange", "", err)
		return
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	if rawIDToken == "" {
		refuse("token", "", errors.New("the provider's answer holds no ID token"))
		return
	}
	idToken, err := s.OIDC.verify(ctx, d, rawIDToken)
	if err != nil {
		refuse("token", "", err)
		return
	}
	if subtle.ConstantTimeCompare([]byte(idToken.Nonce), []byte(login.Nonce)) != 1 || idToken.Subject == "" {
		refuse("token", "", errors.New("the ID token's nonce is not the sign-in's, or it names no subject"))
		return
	}
	var claims struct {
		Name              string `json:"name"`
		PreferredUsername string `json:"preferred_username"`
		Email             string `json:"email"`
		Acr               string `json:"acr"`
		Amr               words  `json:"amr"`
		// AuthTime is when the provider last asked the person who they are, which a session of theirs there can be older than.
		AuthTime instant `json:"auth_time"`
	}
	if err := idToken.Claims(&claims); err != nil {
		refuse("token", "", err)
		return
	}
	name := claims.Name
	if name == "" {
		name = claims.PreferredUsername
	}
	p := Principal{
		Issuer: s.OIDC.issuer, Subject: idToken.Subject, Name: name, Email: claims.Email,
		AuthAt: claims.AuthTime.by(s.now()), ACR: claims.Acr,
	}
	if login.StepUpSession != nil {
		asked := Principal{Issuer: login.StepUpIssuer, Subject: login.StepUpSubject}
		if cause, err := s.OIDC.stepUpRefusal(asked, p, login.CreatedAt); cause != "" {
			refuse(cause, "", err)
			return
		}
	}
	if err := s.Begin(ctx, w, p, Arrival{Mode: modeOIDC, Token: token, IDToken: rawIDToken, AMR: claims.Amr, Replaces: login.StepUpSession}); err != nil {
		problem.Write(w, obs.Failure(ctx, err))
		return
	}
	if token.RefreshToken == "" {
		// Without one the session cannot be refreshed: it ends with its access token.
		s.noRefreshToken.Do(func() {
			obs.Log(ctx).Warn("the identity provider issued no refresh token, so each session ends when its access token expires",
				"fix", "let the client have refresh tokens: Keycloak issues them unless its client's Advanced, "+
					"OpenID Connect Compatibility Modes, Use refresh tokens is off; most other providers issue one "+
					"only for the scope offline_access, which this version does not ask for")
		})
	}
	redirect(w, login.ReturnTo)
}

// takeLogin is the login the callback answers, when the browser holds the value its
// state is the hash of: it is read and deleted at once, so a state is used once, and
// one older than ten minutes is no login.
func (s *Sessions) takeLogin(ctx context.Context, r *http.Request, state string) (db.TakeLoginRow, bool, error) {
	var login db.TakeLoginRow
	binding, held := loginBinding(r)
	if !held || state == "" || subtle.ConstantTimeCompare([]byte(encode(hashOf(binding))), []byte(state)) != 1 {
		return login, false, nil
	}
	err := s.Store.WithOrg(ctx, func(q *db.Queries) error {
		var err error
		login, err = q.TakeLogin(ctx, hashOf([]byte(state)))
		return err
	})
	switch {
	case errors.Is(err, store.ErrNoRows):
		return login, false, nil
	case err != nil:
		return login, false, err
	}
	return login, s.now().Before(login.ExpiresAt), nil
}

// loginBinding is the value the browser's login cookie holds, when it holds one.
func loginBinding(r *http.Request) ([]byte, bool) {
	c, err := r.Cookie(loginCookie)
	if err != nil {
		return nil, false
	}
	binding, err := base64.RawURLEncoding.DecodeString(c.Value)
	return binding, err == nil
}

// words is a claim OpenID Connect writes as an array of strings, read as one when a
// provider writes a single string.
type words []string

func (w *words) UnmarshalJSON(raw []byte) error {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		*w = words{one}
		return nil
	}
	return json.Unmarshal(raw, (*[]string)(w))
}

// SignOut is the answer to a sign-out.
type SignOut struct {
	EndSessionURL string `json:"endSessionUrl" doc:"Where the app sends the browser next: the identity provider's end-session endpoint, which signs the person out there too and sends them back to the platform's root."`
}

type signOutOutput struct{ Body SignOut }

// registerSignOut adds POST /auth/logout: the session ends, its cookie is cleared, and
// the answer names the provider's end-session URL. Its permission is a session's, of
// which Authenticate asks the cookie alone, so the session may be in any state. Like
// every request that changes something, it needs the platform's own page, so no other
// site can sign a person out.
func registerSignOut(a huma.API, reg *routes.Registry) {
	api.Register(a, reg, huma.Operation{
		OperationID: "sign-out",
		Method:      http.MethodPost,
		Path:        signOutPath,
		Summary:     "Sign out, here and at the identity provider",
		Tags:        []string{"sign-in"},
	}, routes.Session, func(ctx context.Context, _ *struct{}) (*signOutOutput, error) {
		req, ok := ctx.Value(requestKey{}).(*request)
		if !ok {
			return nil, required()
		}
		target, err := req.sessions.End(req.r.Context(), req.w, req.r)
		if err != nil {
			return nil, err
		}
		return &signOutOutput{Body: SignOut{EndSessionURL: target}}, nil
	})
}

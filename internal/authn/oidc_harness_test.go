package authn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ---------------------------------------------------------------------------
// The platform signed in to through the test provider, on the loopback
// ---------------------------------------------------------------------------

const (
	clientID     = platformtest.ClientID
	clientSecret = platformtest.ClientSecret
)

var (
	ada = oidctest.User{Subject: "ada", Name: "Ada Lovelace", Email: "ada@example.com"}
	// Grace can sign in at the level gold, which the provider names for a stronger way than Ada's.
	grace = oidctest.User{Subject: "grace", Name: "Grace Hopper", Email: "grace@example.com", ACR: "gold"}
)

// setup is what a test changes of the provider and the platform.
type setup struct {
	hostile oidctest.Hostile
	// providerSecret is the client secret the provider expects, when it is not the one
	// the platform was given.
	providerSecret string
	accessTTL      time.Duration
	idle, max      time.Duration
	// tokenDelay holds each answer of the provider's token endpoint back.
	tokenDelay time.Duration
	// skew is how far the provider's clock is ahead of the platform's when it says that a person signed in.
	skew time.Duration
	// now is the time the provider says a person signed in at: newPlatform gives the platform's, moved by skew.
	now func() time.Time
	// stepUpACR is the strength the platform asks of a step-up, none when it is empty.
	stepUpACR string
}

// tokenEndpoint is the test's hold on the provider's token endpoint: it counts the
// refresh grants asked for, and can slow each answer, hold every answer until it is
// let go, answer as a provider that is away, or refuse the next refresh.
type tokenEndpoint struct {
	refreshes atomic.Int32
	delay     time.Duration
	down      atomic.Bool
	// refuseNext answers the next refresh grant 400 invalid_request: a refusal of the
	// provider's that is neither invalid_grant nor a sign that it is away.
	refuseNext atomic.Bool
	gate       atomic.Pointer[chan struct{}]
}

// hold keeps every answer of the token endpoint back until the returned function
// lets them go.
func (e *tokenEndpoint) hold() (release func()) {
	gate := make(chan struct{})
	e.gate.Store(&gate)
	return func() {
		e.gate.Store(nil)
		close(gate)
	}
}

func (e *tokenEndpoint) wrap(inner http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/token") {
			body, _ := io.ReadAll(r.Body)
			r.Body = io.NopCloser(bytes.NewReader(body))
			if form, _ := url.ParseQuery(string(body)); form.Get("grant_type") == "refresh_token" {
				e.refreshes.Add(1)
				if e.refuseNext.CompareAndSwap(true, false) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(http.StatusBadRequest)
					_, _ = io.WriteString(w, `{"error":"invalid_request"}`)
					return
				}
			}
			time.Sleep(e.delay)
			if gate := e.gate.Load(); gate != nil {
				select {
				case <-*gate:
				case <-r.Context().Done():
					return
				}
			}
			if e.down.Load() {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = io.WriteString(w, `{"error":"temporarily_unavailable"}`)
				return
			}
		}
		inner.ServeHTTP(w, r)
	})
}

type platform struct {
	t        *testing.T
	url      *url.URL
	issuer   string
	provider *oidctest.Provider
	sessions *authn.Sessions
	store    *store.Store
	db       *dbtest.DB
	clock    *platformtest.Clock
	key      []byte
	cfg      config.Config
	token    *tokenEndpoint
	logs     *platformtest.LockedBuffer
	handler  atomic.Pointer[http.Handler]
}

// startProvider serves the test provider on the loopback, its token endpoint held
// by token.
func startProvider(t *testing.T, s setup, redirectURI string, token *tokenEndpoint) *oidctest.Provider {
	t.Helper()
	ln := platformtest.ListenOnLoopback(t)
	secret := s.providerSecret
	if secret == "" {
		secret = clientSecret
	}
	provider, err := oidctest.NewProvider("http://"+ln.Addr().String(), oidctest.Options{
		ClientID: clientID, ClientSecret: secret, RedirectURI: redirectURI,
		Users: []oidctest.User{ada, grace}, AccessTTL: s.accessTTL, Hostile: s.hostile, Now: s.now,
	})
	if err != nil {
		t.Fatal(err)
	}
	if token == nil {
		token = &tokenEndpoint{}
	}
	token.delay = s.tokenDelay
	platformtest.Serve(t, ln, token.wrap(provider.Handler()))
	return provider
}

// newPlatform is the platform signing people in through the test provider, with a
// database of its own, served on the loopback at its public URL.
func newPlatform(t *testing.T, s setup) *platform {
	t.Helper()
	if s.idle == 0 {
		s.idle = time.Hour
	}
	if s.max == 0 {
		s.max = 12 * time.Hour
	}
	ln := platformtest.ListenOnLoopback(t)
	p := &platform{
		t: t, url: &url.URL{Scheme: "http", Host: ln.Addr().String()}, clock: platformtest.NewClockWithNanoseconds(),
		token: &tokenEndpoint{}, logs: &platformtest.LockedBuffer{},
	}
	s.now = func() time.Time { return p.clock.Now().Add(s.skew) }
	p.provider = startProvider(t, s, p.url.String()+"/auth/callback", p.token)
	p.issuer = p.provider.URL()
	p.db = dbtest.New(t)
	p.store = p.db.Store(t)
	p.cfg = config.Config{
		Listen: ln.Addr().String(), InternalListen: "127.0.0.1:0", PublicURL: p.url, Role: "api",
		OIDC:        &config.OIDC{Issuer: p.issuer, ClientID: clientID, StepUpACR: s.stepUpACR},
		SessionIdle: s.idle, SessionMax: s.max,
	}
	p.useKey(platformtest.NewKey(t))
	platformtest.Serve(t, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*p.handler.Load()).ServeHTTP(w, r) }))
	return p
}

// useKey serves the platform with a session key, as a restart with a new one does.
func (p *platform) useKey(key []byte) {
	p.t.Helper()
	p.key = key
	secrets := platformtest.LoadSecrets(p.t, clientSecret, key)
	o, err := authn.NewOIDC(context.Background(), *p.cfg.OIDC, p.url, secrets)
	if err != nil {
		p.t.Fatalf("NewOIDC: %v", err)
	}
	if ready, cause := o.Ready(); !ready {
		p.t.Fatalf("the provider was not discovered: %v", cause)
	}
	p.sessions = &authn.Sessions{
		Store: p.store, OIDC: o, Secrets: secrets,
		Idle: p.cfg.SessionIdle, Max: p.cfg.SessionMax, Clock: p.clock.Now,
	}
	handler := p.pod(p.sessions)
	p.handler.Store(&handler)
}

// useIssuer points the platform at another provider and keeps its session key, as a
// restart with another QUORUM_PLATFORM_OIDC_ISSUER does.
func (p *platform) useIssuer(provider *oidctest.Provider) {
	p.t.Helper()
	p.provider, p.issuer = provider, provider.URL()
	p.cfg.OIDC = &config.OIDC{Issuer: p.issuer, ClientID: clientID}
	p.useKey(p.key)
}

// pod is the app's port of one server of the platform, with its own sessions.
func (p *platform) pod(sessions *authn.Sessions) http.Handler {
	logger := slog.New(slog.NewJSONHandler(p.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return server.Handler(p.cfg, server.Deps{Store: p.store, Sessions: sessions, Logger: logger})
}

// anotherPod is a second server of the platform on the same database, with the same
// key: what one server holds in memory, the other does not see.
func (p *platform) anotherPod() http.Handler {
	return p.pod(&authn.Sessions{
		Store: p.store, OIDC: p.sessions.OIDC, Secrets: p.sessions.Secrets,
		Idle: p.cfg.SessionIdle, Max: p.cfg.SessionMax, Clock: p.clock.Now,
	})
}

// through sends the browser's request to a given server, as a load balancer would.
func (b *browser) through(handler http.Handler, method, target string) answer {
	req := httptest.NewRequest(method, b.p.url.String()+target, nil)
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return answer{status: rec.Code, header: rec.Header(), body: rec.Body.String()}
}

// answer is a response as a test reads it.
type answer struct {
	status int
	header http.Header
	body   string
}

func (a answer) location() string { return a.header.Get("Location") }

// cookie is the Set-Cookie of the answer that names the cookie, nil when none does.
func (a answer) cookie(name string) *http.Cookie {
	for _, c := range (&http.Response{Header: a.header}).Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// problemCode is the code of the problem the answer holds, "" when it holds none.
func (a answer) problemCode() string {
	var p struct{ Code string }
	_ = json.Unmarshal([]byte(a.body), &p)
	return p.Code
}

// browser is a person's browser: it keeps the cookies the platform sets, sends
// them back, and follows no redirect.
type browser struct {
	p       *platform
	cookies map[string]string
}

func (p *platform) browser() *browser { return &browser{p: p, cookies: map[string]string{}} }

func (b *browser) do(method, target string, header map[string]string) answer {
	b.p.t.Helper()
	if strings.HasPrefix(target, "/") {
		target = b.p.url.String() + target
	}
	req, err := http.NewRequestWithContext(context.Background(), method, target, nil)
	if err != nil {
		b.p.t.Fatal(err)
	}
	for name, value := range header {
		req.Header.Set(name, value)
	}
	for name, value := range b.cookies {
		req.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		b.p.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		b.p.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.MaxAge < 0 {
			delete(b.cookies, c.Name)
		} else {
			b.cookies[c.Name] = c.Value
		}
	}
	return answer{status: resp.StatusCode, header: resp.Header, body: string(body)}
}

func (b *browser) get(target string) answer { return b.do(http.MethodGet, target, nil) }

// post is a request of the platform's own page, which carries the custom header.
func (b *browser) post(target string) answer {
	return b.do(http.MethodPost, target, map[string]string{"X-Quorum-Platform": "1"})
}

// login starts a sign-in and returns the address of the provider's authorization
// endpoint the platform sends the browser to.
func (b *browser) login(returnTo string) string {
	b.p.t.Helper()
	target := "/auth/login"
	if returnTo != "" {
		target += "?return=" + url.QueryEscape(returnTo)
	}
	a := b.get(target)
	if a.status != http.StatusFound || !strings.HasPrefix(a.location(), b.p.issuer+"/authorize?") {
		b.p.t.Fatalf("GET %s answered %d to %q (%s), want 302 to the provider's authorization endpoint", target, a.status, a.location(), a.body)
	}
	return a.location()
}

// authorize signs the person in at the provider and returns the callback it sends
// them back to.
func (b *browser) authorize(authorizeURL, subject string) string {
	b.p.t.Helper()
	callback, err := b.p.provider.Authorize(nil, authorizeURL, subject)
	if err != nil {
		b.p.t.Fatal(err)
	}
	return callback.String()
}

// signIn is the whole sign-in, and the callback's answer.
func (b *browser) signIn(subject, returnTo string) answer {
	b.p.t.Helper()
	return b.get(b.authorize(b.login(returnTo), subject))
}

// signedIn signs the person in and fails the test unless the platform says so.
func (b *browser) signedIn(subject string) {
	b.p.t.Helper()
	if a := b.signIn(subject, ""); a.status != http.StatusFound || a.location() != "/" || b.cookies[authn.CookieName] == "" {
		b.p.t.Fatalf("the sign-in answered %d to %q with cookies %v (%s), want 302 to / and a session", a.status, a.location(), b.cookies, a.body)
	}
}

// me asks who the browser is signed in as.
func (b *browser) me() answer { return b.get("/v1/me") }

// idHash is the key of the session a cookie's value names.
func idHash(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatalf("the session cookie %q is no base64url: %v", value, err)
	}
	sum := sha256.Sum256(raw)
	return sum[:]
}

// session is the row of the browser's session, and whether there is one.
func (p *platform) session(b *browser) (db.GetSessionRow, bool) {
	p.t.Helper()
	var row db.GetSessionRow
	err := p.store.WithOrgRead(context.Background(), func(q *db.Queries) error {
		var err error
		row, err = q.GetSession(context.Background(), idHash(p.t, b.cookies[authn.CookieName]))
		return err
	})
	if errors.Is(err, store.ErrNoRows) {
		return row, false
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return row, true
}

// asOwner runs statements as the database's owner, the organization bound, for
// what a test does behind the platform's back.
func (p *platform) asOwner(statements func(exec func(sql string, args ...any))) {
	p.t.Helper()
	platformtest.AsOwner(p.t, p.db, p.store, func(o platformtest.Owner) { statements(o.Exec) })
}

// count is one number read as the database's owner.
func (p *platform) count(query string, args ...any) (n int) {
	p.t.Helper()
	platformtest.AsOwner(p.t, p.db, p.store, func(o platformtest.Owner) { o.Scan([]any{&n}, query, args...) })
	return n
}

// signInFailure is the cause the sign-in page is sent, from a redirect to it.
func signInFailure(t *testing.T, a answer) url.Values {
	t.Helper()
	target, err := url.Parse(a.location())
	if a.status != http.StatusFound || err != nil || target.Path != "/sign-in" || target.Host != "" {
		t.Fatalf("answered %d to %q (%s), want 302 to /sign-in", a.status, a.location(), a.body)
	}
	return target.Query()
}

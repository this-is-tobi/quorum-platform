package authn_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ---------------------------------------------------------------------------
// The platform signed in to through the test provider, on the loopback
// ---------------------------------------------------------------------------

const (
	clientID     = "quorum-platform"
	clientSecret = "the-client-secret-of-the-tests"
)

var (
	ada   = oidctest.User{Subject: "ada", Name: "Ada Lovelace", Email: "ada@example.com"}
	grace = oidctest.User{Subject: "grace", Name: "Grace Hopper", Email: "grace@example.com"}
)

// clock is the platform's time, which a test moves. It starts at the real time,
// since the provider signs its ID tokens by the real one.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newClock is the real time with a part under a microsecond, on purpose. PostgreSQL
// keeps a time to the microsecond, so a time the platform writes without taking it
// at that precision reads back as another: Linux's clock counts nanoseconds and
// macOS's does not, and this clock makes every machine see what Linux's would.
func newClock() *clock {
	return &clock{now: time.Now().Truncate(time.Microsecond).Add(789 * time.Nanosecond)}
}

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

// lockedBuffer is a log destination the server's goroutines and a test share.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type platform struct {
	t        *testing.T
	url      *url.URL
	issuer   string
	provider *oidctest.Provider
	sessions *authn.Sessions
	store    *store.Store
	db       *dbtest.DB
	clock    *clock
	key      []byte
	cfg      config.Config
	token    *tokenEndpoint
	logs     *lockedBuffer
	handler  atomic.Pointer[http.Handler]
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return ln
}

// serve answers on ln until the test ends. The server's own log is dropped: a test that
// refuses a handshake on purpose, as the CA's test does, would print it to the output.
func serve(t *testing.T, ln net.Listener, handler http.Handler) {
	t.Helper()
	s := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(func() { _ = s.Close() })
}

// newKey is 32 random bytes, a session key.
func newKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

// loadSecrets reads the client secret and the session key as serve does, from
// files that end in a line break, as echo and kubectl create secret write them.
func loadSecrets(t *testing.T, secret string, key []byte) *authn.Secrets {
	t.Helper()
	files := map[string][]byte{
		"/run/secrets/client-secret": []byte(fmt.Sprintln(secret)),
		"/run/secrets/session-key":   []byte(fmt.Sprintln(base64.StdEncoding.EncodeToString(key))),
	}
	cfg := config.Config{OIDC: &config.OIDC{
		Issuer: "https://keycloak.example.com/realms/example", ClientID: clientID,
		ClientSecretFile: "/run/secrets/client-secret", SessionKeyFile: "/run/secrets/session-key",
	}}
	secrets, problems := authn.Load(cfg, func(path string) ([]byte, error) {
		if content, found := files[path]; found {
			return content, nil
		}
		return nil, os.ErrNotExist
	})
	if len(problems) != 0 {
		t.Fatalf("loading the secrets: %v", problems)
	}
	return secrets
}

// startProvider serves the test provider on the loopback, its token endpoint held
// by token.
func startProvider(t *testing.T, s setup, redirectURI string, token *tokenEndpoint) *oidctest.Provider {
	t.Helper()
	ln := listen(t)
	secret := s.providerSecret
	if secret == "" {
		secret = clientSecret
	}
	provider, err := oidctest.NewProvider("http://"+ln.Addr().String(), oidctest.Options{
		ClientID: clientID, ClientSecret: secret, RedirectURI: redirectURI,
		Users: []oidctest.User{ada, grace}, AccessTTL: s.accessTTL, Hostile: s.hostile,
	})
	if err != nil {
		t.Fatal(err)
	}
	if token == nil {
		token = &tokenEndpoint{}
	}
	token.delay = s.tokenDelay
	serve(t, ln, token.wrap(provider.Handler()))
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
	ln := listen(t)
	p := &platform{
		t: t, url: &url.URL{Scheme: "http", Host: ln.Addr().String()}, clock: newClock(),
		token: &tokenEndpoint{}, logs: &lockedBuffer{},
	}
	p.provider = startProvider(t, s, p.url.String()+"/auth/callback", p.token)
	p.issuer = p.provider.URL()
	p.db = dbtest.New(t)
	p.store = p.db.Store(t)
	p.cfg = config.Config{
		Listen: ln.Addr().String(), InternalListen: "127.0.0.1:0", PublicURL: p.url, Role: "api",
		OIDC:        &config.OIDC{Issuer: p.issuer, ClientID: clientID},
		SessionIdle: s.idle, SessionMax: s.max, CSPReportOnly: true,
	}
	p.useKey(newKey(t))
	serve(t, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*p.handler.Load()).ServeHTTP(w, r) }))
	return p
}

// useKey serves the platform with a session key, as a restart with a new one does.
func (p *platform) useKey(key []byte) {
	p.t.Helper()
	p.key = key
	secrets := loadSecrets(p.t, clientSecret, key)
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
	ctx := context.Background()
	conn := p.db.Connect(p.t, p.db.OwnerConfig)
	tx, err := conn.Begin(ctx)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			p.t.Fatalf("%s: %v", sql, err)
		}
	}
	exec("select set_config('app.org', $1, true)", p.store.Org().String())
	statements(exec)
	if err := tx.Commit(ctx); err != nil {
		p.t.Fatal(err)
	}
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

// ---------------------------------------------------------------------------
// The secrets
// ---------------------------------------------------------------------------

func TestLoadReadsTheSecretFilesTrimmedAndRefusesWhatHoldsNone(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(newKey(t))
	shortKey := base64.StdEncoding.EncodeToString(make([]byte, 31))
	oidc := &config.OIDC{ClientSecretFile: "/secrets/client", SessionKeyFile: "/secrets/key"}

	cases := []struct {
		name          string
		cfg           config.Config
		files         map[string]string
		wantVariables []string
	}{
		{"a secret and a key that end in a line break, as echo writes them", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": fmt.Sprintln("  " + clientSecret), "/secrets/key": fmt.Sprintln(key)}, nil},
		{"a key in base64url with no padding", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": base64.RawURLEncoding.EncodeToString(newKey(t))}, nil},
		{"the local mode reads nothing", config.Config{}, nil, nil},
		{"an empty secret", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": fmt.Sprintln(), "/secrets/key": key}, []string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE"}},
		{"a key of 31 bytes", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": shortKey}, []string{"QUORUM_PLATFORM_SESSION_KEY_FILE"}},
		{"a key that is no base64", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": "not base64, not a key at all!"}, []string{"QUORUM_PLATFORM_SESSION_KEY_FILE"}},
		{"neither file can be read", config.Config{OIDC: oidc}, nil,
			[]string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE", "QUORUM_PLATFORM_SESSION_KEY_FILE"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			secrets, problems := authn.Load(tc.cfg, func(path string) ([]byte, error) {
				if content, found := tc.files[path]; found {
					return []byte(content), nil
				}
				return nil, os.ErrNotExist
			})

			var got []string
			for _, p := range problems {
				got = append(got, p.Variable)
				for _, content := range tc.files {
					if strings.TrimSpace(content) != "" && strings.Contains(p.String(), strings.TrimSpace(content)) {
						t.Errorf("the refusal %q repeats what the file holds", p)
					}
				}
				if p.What == "" || p.Fix == "" {
					t.Errorf("the refusal %q does not say what is wrong and what to do", p)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.wantVariables) {
				t.Fatalf("problems %v, want one for each of %v", problems, tc.wantVariables)
			}
			if len(tc.wantVariables) == 0 && (secrets == nil) != (tc.cfg.OIDC == nil) {
				t.Errorf("secrets %v, want them read in the OIDC mode alone", secrets)
			}
		})
	}
}

// What holds the client's secret or the session key prints neither, however it is
// printed: %v, %+v, %#v, or a log record in either of slog's formats.
func TestTheOIDCClientAndTheSecretsPrintNoSecret(t *testing.T) {
	provider := startProvider(t, setup{}, "http://127.0.0.1:1/auth/callback", nil)
	key := newKey(t)
	secrets := loadSecrets(t, clientSecret, key)
	o, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if ready, cause := o.Ready(); !ready {
		t.Fatalf("the provider was not discovered: %v", cause)
	}
	held := map[string]string{
		"the client's secret":             clientSecret,
		"the session key, in base64":      base64.StdEncoding.EncodeToString(key),
		"the session key's bytes, as %v":  fmt.Sprintf("%d", key),
		"the session key's bytes, as %#v": fmt.Sprintf("%#v", key),
	}

	for name, value := range map[string]any{"an *authn.OIDC": o, "an *authn.Secrets": secrets} {
		var asJSON, asText bytes.Buffer
		slog.New(slog.NewJSONHandler(&asJSON, nil)).Info("printed", slog.Any("value", value))
		slog.New(slog.NewTextHandler(&asText, nil)).Info("printed", slog.Any("value", value))
		for how, printed := range map[string]string{
			"%v": fmt.Sprintf("%v", value), "%+v": fmt.Sprintf("%+v", value), "%#v": fmt.Sprintf("%#v", value),
			"slog.Any, as JSON": asJSON.String(), "slog.Any, as text": asText.String(),
		} {
			for secret, word := range held {
				if strings.Contains(printed, word) {
					t.Errorf("%s of %s holds %s: %s", how, name, secret, printed)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// The sign-in
// ---------------------------------------------------------------------------

func TestSignInThroughTheProviderBeginsASessionWithTheHostHttpCookie(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()

	a := b.signIn(ada.Subject, "/runs/3?profile=security")

	if a.status != http.StatusFound || a.location() != "/runs/3?profile=security" {
		t.Fatalf("the callback answered %d to %q (%s), want 302 to the return path", a.status, a.location(), a.body)
	}
	cookie := a.cookie(authn.CookieName)
	if cookie == nil {
		t.Fatalf("the callback set no %s cookie: %v", authn.CookieName, a.header.Values("Set-Cookie"))
	}
	if cookie.Name != "__Host-Http-qp-session" || cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Domain != "" || cookie.MaxAge != 43200 {
		t.Errorf("the session cookie is %q, want __Host-Http-qp-session; Path=/; Max-Age=43200; HttpOnly; Secure; SameSite=Strict, and no Domain", cookie.Raw)
	}
	if raw, err := base64.RawURLEncoding.DecodeString(cookie.Value); err != nil || len(raw) != 32 {
		t.Errorf("the cookie's value is %d bytes (%v), want 32 random bytes in base64url", len(raw), err)
	}

	row, found := p.session(b)
	if !found {
		t.Fatal("no session row is keyed by the hash of the cookie's value")
	}
	if row.Mode != "oidc" || row.Issuer != p.issuer || row.Subject != ada.Subject || row.Name != ada.Name || row.Email != ada.Email {
		t.Errorf("the session is %+v, want Ada's, signed in through the provider", row)
	}
	if !row.ExpiresAt.Equal(store.Timestamp(p.clock.Now()).Add(12*time.Hour)) || len(row.Tokens) == 0 || row.KeyID == nil {
		t.Errorf("the session ends at %v with %d bytes of tokens under key %v, want 12h on and sealed tokens", row.ExpiresAt, len(row.Tokens), row.KeyID)
	}
	for _, token := range p.provider.Issued() {
		if bytes.Contains(row.Tokens, []byte(token)) {
			t.Errorf("the session row holds a token of the provider's in clear")
		}
	}

	me := b.me()
	var got struct {
		Name, IssuerHost, Subject, Mode, Role string
		Permissions                           []string
	}
	if err := json.Unmarshal([]byte(me.body), &got); err != nil || me.status != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q (%v)", me.status, me.body, err)
	}
	if got.Name != ada.Name || got.IssuerHost != strings.TrimPrefix(p.issuer, "http://") || got.Subject != ada.Subject ||
		got.Mode != "oidc" || got.Role != "" || got.Permissions == nil || len(got.Permissions) != 0 {
		t.Errorf("GET /v1/me named %+v, want Ada at the provider's host, in the OIDC mode, with no role yet", got)
	}
	for _, token := range p.provider.Issued() {
		if strings.Contains(me.body, token) || strings.Contains(fmt.Sprint(me.header), token) {
			t.Error("GET /v1/me answers with a token of the provider's")
		}
	}

	if anonymous := p.browser().me(); anonymous.status != http.StatusUnauthorized || anonymous.problemCode() != "auth.required" {
		t.Errorf("GET /v1/me with no session answered %d %q, want 401 auth.required", anonymous.status, anonymous.body)
	}
}

func TestTheRedirectURIIsExactlyThePublicURLs(t *testing.T) {
	p := newPlatform(t, setup{})

	authorize, err := url.Parse(p.browser().login(""))
	if err != nil {
		t.Fatal(err)
	}
	query := authorize.Query()
	want := map[string]string{
		"redirect_uri":          p.url.String() + "/auth/callback",
		"client_id":             clientID,
		"response_type":         "code",
		"scope":                 "openid profile email",
		"code_challenge_method": "S256",
	}
	for name, value := range want {
		if got := query.Get(name); got != value {
			t.Errorf("the authorization request's %s is %q, want %q", name, got, value)
		}
	}
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		if len(query.Get(name)) < 43 {
			t.Errorf("the authorization request's %s is %q, want 32 random bytes or more", name, query.Get(name))
		}
	}
	// The provider holds the client to the exact redirect URI, at the authorization and the exchange.
	p.browser().signedIn(ada.Subject)

	// On a deployment's https address, the same rule.
	public := &url.URL{Scheme: "https", Host: "platform.example.com"}
	secrets := loadSecrets(t, clientSecret, newKey(t))
	o, err := authn.NewOIDC(context.Background(), *p.cfg.OIDC, public, secrets)
	if err != nil {
		t.Fatal(err)
	}
	cfg := p.cfg
	cfg.PublicURL = public
	handler := server.Handler(cfg, server.Deps{Store: p.store, Sessions: &authn.Sessions{
		Store: p.store, OIDC: o, Secrets: secrets, Idle: time.Hour, Max: 12 * time.Hour,
	}})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://platform.example.com/auth/login", nil))
	location, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil {
		t.Fatalf("GET /auth/login answered %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if got := location.Query().Get("redirect_uri"); got != "https://platform.example.com/auth/callback" {
		t.Errorf("the redirect URI is %q, want https://platform.example.com/auth/callback", got)
	}
}

func TestACallbackNamingAnotherIssuerIsRefused(t *testing.T) {
	p := newPlatform(t, setup{hostile: oidctest.Hostile{IssParam: "https://other.example.com"}})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "issuer" {
		t.Errorf("failed=%q, want issuer: the answer names another identity provider", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began from an answer of another issuer")
	}
}

func TestAMissingIssParameterIsRefusedWhenTheProviderStatesIt(t *testing.T) {
	p := newPlatform(t, setup{hostile: oidctest.Hostile{OmitIssParam: true}})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "issuer" {
		t.Errorf("failed=%q, want issuer: the provider states it sends iss, and this answer has none", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began from an answer with no iss")
	}
}

func TestAProviderThatNamesAnotherIssuerIsRefusedAtStart(t *testing.T) {
	provider := startProvider(t, setup{hostile: oidctest.Hostile{WrongIssuerInDiscovery: true}}, "http://127.0.0.1:1/auth/callback", nil)

	_, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, loadSecrets(t, clientSecret, newKey(t)))

	var problem config.Problem
	if !errors.As(err, &problem) || problem.Variable != "QUORUM_PLATFORM_OIDC_ISSUER" {
		t.Fatalf("NewOIDC returned %v, want a setting's problem with QUORUM_PLATFORM_OIDC_ISSUER", err)
	}
	if !strings.Contains(problem.What, "https://other.example.com") || !strings.Contains(problem.What, provider.URL()) || problem.Fix == "" {
		t.Errorf("the refusal %q does not name both issuers and the fix", problem)
	}
}

func TestAProviderWithoutS256IsRefusedAtStart(t *testing.T) {
	provider := startProvider(t, setup{hostile: oidctest.Hostile{NoS256: true}}, "http://127.0.0.1:1/auth/callback", nil)

	_, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, loadSecrets(t, clientSecret, newKey(t)))

	const want = "QUORUM_PLATFORM_OIDC_ISSUER: the provider does not state PKCE S256: require it on the client (Keycloak: Advanced, Proof Key for Code Exchange, S256)"
	var problem config.Problem
	if !errors.As(err, &problem) || problem.String() != want {
		t.Errorf("NewOIDC returned %v, want %q", err, want)
	}
}

// The ID token is verified for its issuer, its audience, its expiry and its
// signature, and its nonce compared: a token wrong in any one of them begins no
// session.
func TestAnIDTokenThatDoesNotVerifyIsRefused(t *testing.T) {
	for name, hostile := range map[string]oidctest.Hostile{
		"another issuer in the ID token":                 {WrongIssuerInToken: true},
		"another nonce in the ID token":                  {WrongNonce: true},
		"another client as the ID token's audience":      {WrongAudience: true},
		"an ID token that has expired":                   {ExpiredIDToken: true},
		"an ID token signed by a key not in the key set": {ForeignSigningKey: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlatform(t, setup{hostile: hostile})
			b := p.browser()

			a := b.signIn(ada.Subject, "")

			if failed := signInFailure(t, a).Get("failed"); failed != "token" {
				t.Errorf("failed=%q, want token: the provider's token did not verify", failed)
			}
			if b.cookies[authn.CookieName] != "" {
				t.Error("a session began from a token that did not verify")
			}
		})
	}
}

func TestAFailedExchangeReadsExchange(t *testing.T) {
	p := newPlatform(t, setup{providerSecret: "another-secret-than-the-platforms"})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "exchange" {
		t.Errorf("failed=%q, want exchange: the provider did not exchange the code", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began with no exchange")
	}
}

func TestAStateIsUsedOnceAndExpiresAfterTenMinutes(t *testing.T) {
	p := newPlatform(t, setup{})

	t.Run("used once", func(t *testing.T) {
		b := p.browser()
		callback := b.authorize(b.login(""), ada.Subject)
		binding := b.cookies
		replayed := map[string]string{}
		for name, value := range binding {
			replayed[name] = value
		}

		if a := b.get(callback); a.status != http.StatusFound || a.location() != "/" {
			t.Fatalf("the first callback answered %d to %q, want the sign-in", a.status, a.location())
		}
		again := &browser{p: p, cookies: replayed}
		a := again.get(callback)
		if failed := signInFailure(t, a).Get("failed"); failed != "expired" {
			t.Errorf("the same callback again: failed=%q, want expired", failed)
		}
		if again.cookies[authn.CookieName] != "" {
			t.Error("the same callback began a second session")
		}
	})

	for _, tc := range []struct {
		name  string
		after time.Duration
		want  string
	}{
		{"answered within ten minutes", 10*time.Minute - time.Second, ""},
		{"answered after ten minutes", 10 * time.Minute, "expired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := p.browser()
			callback := b.authorize(b.login(""), ada.Subject)
			p.clock.Advance(tc.after)

			a := b.get(callback)

			if tc.want == "" {
				if a.status != http.StatusFound || a.location() != "/" {
					t.Errorf("answered %d to %q, want the sign-in", a.status, a.location())
				}
				return
			}
			if failed := signInFailure(t, a).Get("failed"); failed != tc.want {
				t.Errorf("failed=%q, want %s", failed, tc.want)
			}
		})
	}
}

// A callback is bound to the browser that began the sign-in: a person sent another
// person's callback, a login CSRF, is not signed in as them.
func TestACallbackFromAnotherBrowserIsRefused(t *testing.T) {
	p := newPlatform(t, setup{})
	attacker, victim := p.browser(), p.browser()
	callback := attacker.authorize(attacker.login(""), grace.Subject)

	a := victim.get(callback)

	if failed := signInFailure(t, a).Get("failed"); failed != "expired" {
		t.Errorf("failed=%q, want expired: the callback is not this browser's", failed)
	}
	if victim.cookies[authn.CookieName] != "" {
		t.Error("the victim's browser was signed in as the attacker")
	}
	if a := attacker.get(callback); a.status != http.StatusFound || a.location() != "/" {
		t.Errorf("the browser that began the sign-in answered %d to %q, want the sign-in", a.status, a.location())
	}
}

func TestAProviderErrorIsReadAsItsCodeWordAlone(t *testing.T) {
	p := newPlatform(t, setup{})

	t.Run("a word of RFC 6749's is kept", func(t *testing.T) {
		b := p.browser()
		// The provider knows no such user, and answers access_denied.
		a := b.get(b.authorize(b.login(""), "nobody"))

		got := signInFailure(t, a)
		if got.Get("failed") != "refused" || got.Get("code") != "access_denied" {
			t.Errorf("sent the sign-in page %v, want failed=refused and code=access_denied", got)
		}
		if !strings.HasPrefix(a.location(), "/sign-in?failed=refused&code=") {
			t.Errorf("the redirect is %q, want failed first, then the code", a.location())
		}
	})

	t.Run("anything else is an error", func(t *testing.T) {
		b := p.browser()
		authorize, err := url.Parse(b.login(""))
		if err != nil {
			t.Fatal(err)
		}
		callback := url.URL{Scheme: p.url.Scheme, Host: p.url.Host, Path: "/auth/callback", RawQuery: url.Values{
			"state":             {authorize.Query().Get("state")},
			"iss":               {p.issuer},
			"error":             {"<script>alert(1)</script>"},
			"error_description": {"<img src=x onerror=alert(1)>"},
		}.Encode()}

		a := b.get(callback.String())

		got := signInFailure(t, a)
		if got.Get("failed") != "refused" || got.Get("code") != "an error" {
			t.Errorf("sent the sign-in page %v, want failed=refused and code=an error", got)
		}
		if strings.Contains(a.location(), "script") || strings.Contains(a.location(), "img") {
			t.Errorf("the redirect %q repeats what the provider's answer held", a.location())
		}
	})
}

func TestAReturnPathOffTheOriginBecomesTheRoot(t *testing.T) {
	p := newPlatform(t, setup{})
	for _, returnTo := range []string{
		"//evil.example.com",
		"https://example.com",
		`/\evil`,
		"javascript:alert(1)",
		"/auth/login",
		"evil",
	} {
		t.Run(returnTo, func(t *testing.T) {
			b := p.browser()

			a := b.signIn(ada.Subject, returnTo)

			if a.status != http.StatusFound || a.location() != "/" {
				t.Errorf("the sign-in answered %d to %q, want 302 to /", a.status, a.location())
			}
		})
	}
}

// writeCA makes a throwaway certificate authority and a certificate it signs for
// 127.0.0.1, and returns the authority's PEM file and the server's pair.
func writeCA(t *testing.T) (caFile string, pair tls.Certificate) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "a throwaway CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:   time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caFile = filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return caFile, tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: key}
}

func TestAnIssuerOfAPrivateCAIsReachedThroughTheCAFile(t *testing.T) {
	caFile, pair := writeCA(t)
	providerLn := listen(t)
	appLn := listen(t)
	public := &url.URL{Scheme: "http", Host: appLn.Addr().String()}
	// The issuer has a path, as a Keycloak realm's has: discovery and every endpoint are under it.
	provider, err := oidctest.NewProvider("https://"+providerLn.Addr().String()+"/realms/example", oidctest.Options{
		ClientID: clientID, ClientSecret: clientSecret, RedirectURI: public.String() + "/auth/callback", Users: []oidctest.User{ada},
	})
	if err != nil {
		t.Fatal(err)
	}
	serve(t, tls.NewListener(providerLn, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}), provider.Handler())
	d := dbtest.New(t)
	st := d.Store(t)
	secrets := loadSecrets(t, clientSecret, newKey(t))
	cfg := config.Config{
		Listen: appLn.Addr().String(), InternalListen: "127.0.0.1:0", PublicURL: public, Role: "api",
		OIDC: &config.OIDC{Issuer: provider.URL(), ClientID: clientID}, SessionIdle: time.Hour, SessionMax: 12 * time.Hour,
	}
	var handler atomic.Pointer[http.Handler]
	serve(t, appLn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*handler.Load()).ServeHTTP(w, r) }))
	platformWith := func(o *authn.OIDC) *platform {
		h := server.Handler(cfg, server.Deps{Store: st, Sessions: &authn.Sessions{Store: st, OIDC: o, Secrets: secrets, Idle: time.Hour, Max: 12 * time.Hour}})
		handler.Store(&h)
		return &platform{t: t, url: public, issuer: provider.URL(), provider: provider, store: st, db: d}
	}

	t.Run("without the CA file the issuer is not reached", func(t *testing.T) {
		o, err := authn.NewOIDC(context.Background(), *cfg.OIDC, public, secrets)
		if err != nil {
			t.Fatalf("NewOIDC returned %v, want the issuer left not ready, to be tried again", err)
		}
		ready, cause := o.Ready()
		if ready || cause == nil || !strings.Contains(cause.Error(), "certificate") {
			t.Errorf("ready %v (%v), want not ready, for the issuer's certificate", ready, cause)
		}
		a := platformWith(o).browser().get("/auth/login")
		if a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
			t.Errorf("GET /auth/login answered %d %q, want 503 auth.unavailable", a.status, a.body)
		}
	})

	t.Run("with it, a person signs in", func(t *testing.T) {
		withCA := *cfg.OIDC
		withCA.CAFile = caFile
		o, err := authn.NewOIDC(context.Background(), withCA, public, secrets)
		if err != nil {
			t.Fatal(err)
		}
		if ready, cause := o.Ready(); !ready {
			t.Fatalf("not ready with the CA file: %v", cause)
		}
		p := platformWith(o)
		b := p.browser()
		pool := x509.NewCertPool()
		caPEM, _ := os.ReadFile(caFile)
		pool.AppendCertsFromPEM(caPEM)
		trusting := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
		callback, err := provider.Authorize(trusting, b.login(""), ada.Subject)
		if err != nil {
			t.Fatal(err)
		}
		if a := b.get(callback.String()); a.status != http.StatusFound || b.cookies[authn.CookieName] == "" {
			t.Errorf("the callback answered %d to %q (%s), want a session", a.status, a.location(), a.body)
		}
	})
}

// An issuer that does not answer at start is no refusal: the platform starts not
// ready, and looks again until it answers.
func TestAnUnreachableIssuerIsNotReadyAndTriedAgain(t *testing.T) {
	ln := listen(t)
	provider, err := oidctest.NewProvider("http://"+ln.Addr().String(), oidctest.Options{
		ClientID: clientID, ClientSecret: clientSecret, RedirectURI: "http://127.0.0.1:1/auth/callback", Users: []oidctest.User{ada},
	})
	if err != nil {
		t.Fatal(err)
	}
	var up atomic.Bool
	serve(t, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		provider.Handler().ServeHTTP(w, r)
	}))

	o, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, loadSecrets(t, clientSecret, newKey(t)))
	if err != nil {
		t.Fatalf("NewOIDC returned %v, want no refusal for an issuer that does not answer", err)
	}
	if ready, cause := o.Ready(); ready || cause == nil {
		t.Fatalf("ready %v (%v), want not ready and why", ready, cause)
	}

	reports := make(chan bool, 100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		o.Watch(ctx, 10*time.Millisecond, func(ready bool, _ error) { reports <- ready })
	}()
	if <-reports {
		t.Fatal("the first look again found it ready while it still does not answer")
	}
	up.Store(true)
	deadline := time.After(5 * time.Second)
	for ready := false; !ready; {
		select {
		case ready = <-reports:
		case <-deadline:
			t.Fatal("the issuer answered and was not found ready within 5 seconds")
		}
	}
	<-done
	if ready, cause := o.Ready(); !ready {
		t.Errorf("not ready once the issuer answered: %v", cause)
	}
}

// A sign-in writes a row before anyone has signed in, so a server begins at most ten
// a second, after a burst of ten: the eleventh within the second is refused, 429
// request.throttled, and the next second begins more.
func TestSignInsBeginAtMostTenASecond(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	for range 10 {
		b.login("")
	}

	a := b.get("/auth/login")

	if a.status != http.StatusTooManyRequests || a.problemCode() != "request.throttled" || a.header.Get("Retry-After") != "1" {
		t.Errorf("the eleventh sign-in within a second answered %d %q with Retry-After %q, want 429 request.throttled and 1",
			a.status, a.body, a.header.Get("Retry-After"))
	}
	p.clock.Advance(time.Second)
	b.login("")
}

// At most 10 000 sign-ins wait for their callback at once, whichever server began
// them: past that a sign-in is refused, 503 auth.unavailable, and the log names the
// cap, until the oldest have ended.
func TestAtMostTenThousandSignInsWaitAtOnce(t *testing.T) {
	p := newPlatform(t, setup{})
	p.asOwner(func(exec func(string, ...any)) {
		exec(`insert into logins (state_hash, org_id, nonce, verifier, return_to, created_at, expires_at)
			select sha256(i::text::bytea), app_org(), 'a nonce', 'a verifier', '/', $1, $2 from generate_series(1, 10000) i`,
			p.clock.Now(), p.clock.Now().Add(10*time.Minute))
	})

	a := p.browser().get("/auth/login")

	if a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
		t.Errorf("a sign-in past the cap answered %d %q, want 503 auth.unavailable", a.status, a.body)
	}
	if !strings.Contains(p.logs.String(), `"cap":10000`) {
		t.Errorf("the log does not name the cap:\n%s", p.logs.String())
	}
	p.clock.Advance(10 * time.Minute)
	p.browser().login("")
}

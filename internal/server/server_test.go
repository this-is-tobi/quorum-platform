package server_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/web"
)

const publicHost = "localhost:8080"

// lockedBuffer is a log destination a server's goroutines and a test can both
// use.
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

func newLogger(out io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(out, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// localConfig is the local mode on its default address: the Host check admits
// the loopback names with port 8080.
func localConfig() config.Config {
	return config.Config{
		Listen:         "127.0.0.1:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "http", Host: publicHost},
		Role:           "api",
		CSPReportOnly:  true,
	}
}

func oidcConfig() config.Config {
	cfg := localConfig()
	cfg.Listen = "0.0.0.0:8080"
	cfg.PublicURL = &url.URL{Scheme: "https", Host: "platform.example.com"}
	cfg.OIDC = &config.OIDC{Issuer: "https://keycloak.example.com/realms/example"}
	return cfg
}

func text(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) })
}

func do(handler http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for name, value := range header {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func problemOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("content type %q, want application/problem+json (body %q)", got, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is no JSON: %v", rec.Body, err)
	}
	return body
}

// ---------------------------------------------------------------------------
// A server on real sockets
// ---------------------------------------------------------------------------

type running struct {
	app, internal string
	done          chan struct{} // closed once Run has returned
	err           error         // what Run returned, to read after done
}

func listenOnLoopback(t *testing.T) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

// start runs the server on two loopback sockets the test bound first, so it
// knows the ports, and stops it when the test ends.
func start(t *testing.T, cfg config.Config, deps server.Deps) *running {
	t.Helper()
	appLn, internalLn := listenOnLoopback(t), listenOnLoopback(t)
	cfg.Listen, cfg.InternalListen = appLn.Addr().String(), internalLn.Addr().String()
	scheme := "http"
	if cfg.TLSCertFile != "" {
		scheme = "https"
	}
	_, port, _ := net.SplitHostPort(cfg.Listen)
	cfg.PublicURL = &url.URL{Scheme: scheme, Host: "localhost:" + port}
	deps.AppListener, deps.InternalListener = appLn, internalLn
	return serveOn(t, cfg, deps)
}

// serveOn runs the server on the sockets deps holds, which cfg's addresses name,
// and stops it when the test ends.
func serveOn(t *testing.T, cfg config.Config, deps server.Deps) *running {
	t.Helper()
	if deps.Logger == nil {
		deps.Logger = newLogger(io.Discard)
	}
	if deps.DrainDelay == 0 {
		deps.DrainDelay = time.Millisecond
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &running{app: cfg.Listen, internal: cfg.InternalListen, done: make(chan struct{})}
	go func() {
		s.err = server.Run(ctx, cfg, deps)
		close(s.done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-s.done:
		case <-time.After(10 * time.Second):
			t.Error("the server did not stop within 10 seconds of its context ending")
		}
	})
	waitFor(t, func() bool {
		resp, err := http.Get("http://" + s.internal + "/livez")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})
	return s
}

func waitFor(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("what the test waits for did not happen within 5 seconds")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func tryGet(target string) (int, string, error) {
	resp, err := http.Get(target)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), err
}

func get(t *testing.T, target string) (int, string) {
	t.Helper()
	code, body, err := tryGet(target)
	if err != nil {
		t.Fatal(err)
	}
	return code, body
}

func TestLivezAndReadyzAnswerOnTheInternalPortAlone(t *testing.T) {
	s := start(t, localConfig(), server.Deps{})

	// The app's port answers any path outside /v1/, /auth/ and /assets/ with the web
	// app's shell, so a probe's path is answered there too, and never as a probe.
	for path, want := range map[string]string{"/livez": "ok", "/readyz": "ready"} {
		if code, body := get(t, "http://"+s.internal+path); code != http.StatusOK || body != want {
			t.Errorf("the internal port's %s answered %d %q, want 200 %q", path, code, body, want)
		}
		if _, body := get(t, "http://"+s.app+path); body == want {
			t.Errorf("the app's port answered %q to %s: probes are never routed", body, path)
		}
	}
	if _, body := get(t, "http://"+s.app+"/metrics"); strings.Contains(body, "quorum_platform_http_requests_total") || strings.Contains(body, "go_goroutines") {
		t.Errorf("the app's port answered %.100q to /metrics: the metrics are never routed", body)
	}
	code, body := get(t, "http://"+s.internal+"/metrics")
	if code != http.StatusOK || !strings.Contains(body, "quorum_platform_http_requests_total") || !strings.Contains(body, "go_goroutines") {
		t.Errorf("the internal port's /metrics answered %d with %.200q, want the request counter and the runtime's", code, body)
	}
}

func TestReadyzFollowsWhatTheServerIsToldAndRefusesWhatItIsNotOffered(t *testing.T) {
	readiness := &server.Readiness{}
	s := start(t, localConfig(), server.Deps{Readiness: readiness})

	readiness.Set("test", false, "the database did not answer")
	if code, body := get(t, "http://"+s.internal+"/readyz"); code != http.StatusServiceUnavailable || body != "not ready: the database did not answer" {
		t.Errorf("/readyz answered %d %q, want 503 and the reason", code, body)
	}
	readiness.Set("test", true, "")
	if code, body := get(t, "http://"+s.internal+"/readyz"); code != http.StatusOK || body != "ready" {
		t.Errorf("/readyz answered %d %q, want 200 ready", code, body)
	}

	resp, err := http.Post("http://"+s.internal+"/readyz", "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST /readyz answered %d, want 405", resp.StatusCode)
	}
}

func TestOneSourceRecoveringNeverClearsAnothersReason(t *testing.T) {
	readiness := &server.Readiness{}
	s := start(t, localConfig(), server.Deps{Readiness: readiness})
	readyz := func() string {
		code, body := get(t, "http://"+s.internal+"/readyz")
		if code == http.StatusOK {
			return "ready"
		}
		return body
	}

	// Told in the other order, the answer names each source in its own place.
	readiness.Set(server.SourceOIDC, false, "the OIDC issuer did not answer")
	readiness.Set(server.SourceDatabase, false, "the database did not answer")
	if got := readyz(); got != "not ready: the database did not answer; the OIDC issuer did not answer" {
		t.Errorf("with both not ready /readyz says %q, want each reason, the database's first, at every look", got)
	}
	readiness.Set("another", false, "something else is away")
	if got := readyz(); got != "not ready: the database did not answer; the OIDC issuer did not answer; something else is away" {
		t.Errorf("with a third source not ready /readyz says %q, want it after the two the platform names", got)
	}
	readiness.Set("another", true, "")

	// The database comes back while the issuer is still away.
	readiness.Set(server.SourceDatabase, true, "")
	if got := readyz(); got != "not ready: the OIDC issuer did not answer" {
		t.Errorf("with the database back and the issuer away /readyz says %q, want the issuer's reason", got)
	}

	readiness.Set(server.SourceOIDC, true, "")
	if got := readyz(); got != "ready" {
		t.Errorf("with every source ready /readyz says %q, want ready", got)
	}
}

func TestReadyzTurnsNotReadyAtShutdownBeforeTheServerStops(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/slow", Permission: routes.Public, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		<-release
		fmt.Fprint(w, "done")
	})})
	readiness := &server.Readiness{}
	s := start(t, localConfig(), server.Deps{Registry: &reg, Readiness: readiness, DrainDelay: 400 * time.Millisecond})

	type result struct {
		code int
		body string
		err  error
	}
	slow := make(chan result, 1)
	go func() {
		resp, err := http.Get("http://" + s.app + "/slow")
		if err != nil {
			slow <- result{err: err}
			return
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		slow <- result{code: resp.StatusCode, body: string(body), err: err}
	}()
	<-started

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	waitFor(t, func() bool {
		code, body, err := tryGet("http://" + s.internal + "/readyz")
		return err == nil && code == http.StatusServiceUnavailable && body == "not ready: shutting down"
	})
	select {
	case <-s.done:
		t.Fatalf("the server stopped (%v) as soon as readiness turned: endpoints need the drain delay to drop it", s.err)
	default:
	}

	// A late Set must not bring readiness back: the shutdown has begun.
	readiness.Set("test", true, "")
	if code, _, err := tryGet("http://" + s.internal + "/readyz"); err == nil && code != http.StatusServiceUnavailable {
		t.Errorf("/readyz answered %d after a late Set(true), want 503 to hold", code)
	}

	// Past the delay the listeners close, and the request already in flight still finishes.
	waitFor(t, func() bool {
		_, _, err := tryGet("http://" + s.app + "/livez")
		return err != nil
	})
	close(release)

	got := <-slow
	if got.err != nil || got.code != http.StatusOK || got.body != "done" {
		t.Errorf("the slow request ended with %d %q (%v), want 200 done: shutdown waits for requests in flight", got.code, got.body, got.err)
	}
	select {
	case <-s.done:
		if s.err != nil {
			t.Errorf("Run returned %v, want nil after a clean shutdown", s.err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Run did not return after the slow request finished")
	}
}

// ---------------------------------------------------------------------------
// The middleware, driven straight through the handler
// ---------------------------------------------------------------------------

type okOutput struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

// registerFailingOperation adds GET /v1/fails, an operation whose handler fails
// with a plain error, which is Huma's path to a 500.
func registerFailingOperation(reg *routes.Registry, cause error) {
	api.Register(api.New(reg, "test"), reg, huma.Operation{OperationID: "fails", Method: http.MethodGet, Path: "/v1/fails"},
		routes.Public, func(context.Context, *struct{}) (*okOutput, error) { return nil, cause })
}

// registerSlowBodyOperation adds POST /v1/slow, which reads a body within the
// given time or is answered 408.
func registerSlowBodyOperation(reg *routes.Registry, timeout time.Duration) {
	type input struct{ RawBody []byte }
	api.Register(api.New(reg, "test"), reg, huma.Operation{
		OperationID: "slow", Method: http.MethodPost, Path: "/v1/slow", BodyReadTimeout: timeout,
	}, routes.Public, func(context.Context, *input) (*okOutput, error) { return &okOutput{}, nil })
}

func TestStateChangesNeedTheCustomHeaderAndASameOriginFetch(t *testing.T) {
	var reg routes.Registry
	for _, method := range []string{"GET", "HEAD", "POST", "PUT", "DELETE", "PATCH"} {
		reg.Add(routes.Route{Method: method, Pattern: "/state", Permission: routes.Public, Handler: text("passed")})
	}
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

	cases := []struct {
		name   string
		method string
		path   string
		header map[string]string
		want   int
	}{
		{"no header", "POST", "/state", nil, 403},
		{"the header and a cross-site fetch", "POST", "/state", map[string]string{"X-Quorum-Platform": "1", "Sec-Fetch-Site": "cross-site"}, 403},
		{"the header and a same-site fetch", "POST", "/state", map[string]string{"X-Quorum-Platform": "1", "Sec-Fetch-Site": "same-site"}, 403},
		{"the header and a navigation", "POST", "/state", map[string]string{"X-Quorum-Platform": "1", "Sec-Fetch-Site": "none"}, 403},
		{"the header with another value", "POST", "/state", map[string]string{"X-Quorum-Platform": "yes", "Sec-Fetch-Site": "same-origin"}, 403},
		{"the header and a same-origin fetch", "POST", "/state", map[string]string{"X-Quorum-Platform": "1", "Sec-Fetch-Site": "same-origin"}, 200},
		{"the header from a browser that sends no fetch metadata", "POST", "/state", map[string]string{"X-Quorum-Platform": "1"}, 200},
		{"a PUT with no header", "PUT", "/state", nil, 403},
		{"a DELETE with no header", "DELETE", "/state", nil, 403},
		{"a PATCH with the header", "PATCH", "/state", map[string]string{"X-Quorum-Platform": "1"}, 200},
		{"a GET asks for nothing", "GET", "/state", map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
		{"a HEAD asks for nothing", "HEAD", "/state", map[string]string{"Sec-Fetch-Site": "cross-site"}, 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(handler, tc.method, "http://"+publicHost+tc.path, tc.header)

			if rec.Code != tc.want {
				t.Fatalf("answered %d, want %d (body %q)", rec.Code, tc.want, rec.Body)
			}
			if tc.want == 403 {
				body := problemOf(t, rec)
				if body["code"] != "request.cross-site" || body["title"] != "This request did not come from the platform's own page." {
					t.Errorf("problem %v, want request.cross-site with Decision 34's title", body)
				}
			}
		})
	}
}

// The rule holds over every route the platform has that changes something, the
// registry's whole list and not a sample: each refuses a request without the custom
// header, 403 request.cross-site, but those exempt by name, here with why. A later
// route that slips into the exempt list, or past the rule, fails here.
func TestEveryRouteThatChangesSomethingNeedsTheCustomHeader(t *testing.T) {
	// The browser sends the policy's reports itself, from whatever broke the policy.
	exempt := map[string]bool{"POST /v1/csp-reports": true}
	reg, _ := server.Build(localConfig(), server.Deps{})
	handler := server.Handler(localConfig(), server.Deps{})
	wildcard := regexp.MustCompile(`\{[^}]*\}`)

	checked, exempted := 0, 0
	for _, route := range reg.Routes() {
		if route.Method == http.MethodGet || route.Method == http.MethodHead {
			continue
		}
		name := route.Method + " " + route.Pattern
		path := wildcard.ReplaceAllString(route.Pattern, "example")

		rec := do(handler, route.Method, "http://"+publicHost+path, map[string]string{"Sec-Fetch-Site": "same-origin"})

		refused := rec.Code == http.StatusForbidden && rec.Header().Get("Content-Type") == "application/problem+json" &&
			problemOf(t, rec)["code"] == "request.cross-site"
		switch {
		case exempt[name]:
			exempted++
			if refused {
				t.Errorf("%s, exempt, was refused as cross-site", name)
			}
		case !refused:
			t.Errorf("%s without the custom header answered %d %q, want 403 request.cross-site", name, rec.Code, rec.Body)
		default:
			checked++
		}
	}
	if exempted != len(exempt) {
		t.Errorf("%d of the %d exempt routes are in the registry: an exemption names a route that is gone", exempted, len(exempt))
	}
	if checked < 4 {
		t.Errorf("%d routes that change something were checked, want the sign-in's, the sign-out's and the members' at least", checked)
	}
}

func TestTheWebAppAnswersWhereTheRegistryHoldsNoRoute(t *testing.T) {
	app, err := web.New(fstest.MapFS{
		"index.html":       {Data: []byte(`<!doctype html><meta property="csp-nonce" nonce="QP_CSP_NONCE"><div id="app"></div>`)},
		"assets/index.css": {Data: []byte("body{margin:0}")},
	}, web.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler(localConfig(), server.Deps{Web: app})
	isShell := func(rec *httptest.ResponseRecorder) bool { return strings.Contains(rec.Body.String(), `id="app"`) }

	for _, path := range []string{"/", "/runs/3", "/livez", "/sign-in"} {
		rec := do(handler, "GET", "http://"+publicHost+path, nil)
		if rec.Code != http.StatusOK || !isShell(rec) {
			t.Errorf("GET %s answered %d %q, want the shell", path, rec.Code, rec.Body)
		}
		if policies := rec.Header().Values("Content-Security-Policy"); len(policies) != 1 || !strings.Contains(policies[0], "'nonce-") {
			t.Errorf("GET %s carries the policies %q, want the shell's alone: the middleware's blocks everything", path, policies)
		}
		if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Request-Id") == "" {
			t.Errorf("GET %s lost what every response carries: %v", path, rec.Header())
		}
	}
	if rec := do(handler, "HEAD", "http://"+publicHost+"/", nil); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Errorf("HEAD / answered %d with %d bytes, want 200 and none", rec.Code, rec.Body.Len())
	}
	if rec := do(handler, "GET", "http://"+publicHost+"/assets/index.css", nil); rec.Code != http.StatusOK || rec.Body.String() != "body{margin:0}" {
		t.Errorf("an asset answered %d %q", rec.Code, rec.Body)
	}

	// What the API holds is the API's, and what it does not hold is a 404 with the API's policy.
	if rec := do(handler, "GET", "http://"+publicHost+"/v1/config", nil); rec.Code != http.StatusOK || isShell(rec) {
		t.Errorf("GET /v1/config answered %d %q, want the API's answer", rec.Code, rec.Body)
	}
	for _, path := range []string{"/v1/nothing", "/auth/nothing", "/assets/nothing.js"} {
		rec := do(handler, "GET", "http://"+publicHost+path, nil)
		if rec.Code != http.StatusNotFound || isShell(rec) {
			t.Errorf("GET %s answered %d %q, want a 404 and not the shell", path, rec.Code, rec.Body)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != securityHeaders["Content-Security-Policy"] {
			t.Errorf("GET %s carries the policy %q, want the API's", path, got)
		}
	}
	// The shell is for reading: a request that changes something at a page is refused.
	if rec := do(handler, "POST", "http://"+publicHost+"/", map[string]string{"X-Quorum-Platform": "1"}); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST / answered %d, want 405", rec.Code)
	}
}

func TestTheRoutersOwnRefusalsAreProblemsWithTheHeadersEveryResponseCarries(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/fine", Permission: routes.Public, Handler: text("fine")})
	sameOrigin := map[string]string{"X-Quorum-Platform": "1"}

	app, err := web.New(fstest.MapFS{
		"index.html": {Data: []byte(`<!doctype html><meta property="csp-nonce" nonce="QP_CSP_NONCE"><div id="app"></div>`)},
	}, web.Policy{})
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		deps    server.Deps
		method  string
		path    string
		header  map[string]string
		status  int
		code    string
		allow   string
		problem bool
	}{
		{"a path nothing holds", server.Deps{Registry: &reg}, "GET", "/nowhere", nil, 404, "route.not-found", "", true},
		{"a method a path does not take", server.Deps{Registry: &reg}, "PUT", "/fine", sameOrigin, 405, "route.method-not-allowed", "GET, HEAD", true},
		{"a method the web app's paths do not take", server.Deps{Web: app}, "PUT", "/v1/nothing", sameOrigin, 405, "route.method-not-allowed", "GET, HEAD", true},
		{"a GET of the web app's own that finds nothing under /v1/", server.Deps{Web: app}, "GET", "/v1/nothing", nil, 404, "", "", false},
		{"a GET of the web app's own that finds nothing under /auth/", server.Deps{Web: app}, "GET", "/auth/nothing", nil, 404, "", "", false},
		{"a GET of the web app's own that finds nothing under /assets/", server.Deps{Web: app}, "GET", "/assets/nothing.js", nil, 404, "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(server.Handler(localConfig(), tc.deps), tc.method, "http://"+publicHost+tc.path, tc.header)

			if rec.Code != tc.status {
				t.Fatalf("answered %d %q, want %d", rec.Code, rec.Body, tc.status)
			}
			if tc.problem {
				if body := problemOf(t, rec); body["code"] != tc.code {
					t.Errorf("problem %v, want %s", body, tc.code)
				}
			} else if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain") {
				t.Errorf("content type %q, want the web app's plain text, which stays", rec.Header().Get("Content-Type"))
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Errorf("Allow %q, want %q", got, tc.allow)
			}
			for name, want := range securityHeaders {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("%s: %q, want %q", name, got, want)
				}
			}
		})
	}
}

func TestRunServesTheAppEmbeddedInTheBinary(t *testing.T) {
	s := start(t, localConfig(), server.Deps{})

	resp, err := http.Get("http://" + s.app + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	// Whether the app was built before the test ran decides which, and either is the
	// shell's own answer: never a 404, which would be the API's.
	switch resp.StatusCode {
	case http.StatusOK:
		if !strings.Contains(resp.Header.Get("Content-Security-Policy-Report-Only"), "'nonce-") {
			t.Errorf("the shell carries no nonce policy: %v", resp.Header)
		}
	case http.StatusServiceUnavailable:
		if string(body) != "the web app is not in this build: run make web, then make build" {
			t.Errorf("a build without the app answered %q, want its fix", body)
		}
	default:
		t.Errorf("GET / answered %d %q, want the shell or the 503 of a build without the app", resp.StatusCode, body)
	}
}

func TestAPolicyReportNeedsNeitherTheHeaderNorASameOriginFetch(t *testing.T) {
	handler := server.Handler(localConfig(), server.Deps{})
	report := `{"csp-report":{"effective-directive":"img-src","blocked-uri":"https://evil.example/x.png"}}`

	for _, header := range []map[string]string{nil, {"Sec-Fetch-Site": "cross-site"}, {"Sec-Fetch-Site": "same-origin"}} {
		req := httptest.NewRequest("POST", "http://"+publicHost+"/v1/csp-reports", strings.NewReader(report))
		req.Header.Set("Content-Type", "application/csp-report")
		for name, value := range header {
			req.Header.Set(name, value)
		}
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Errorf("a report sent with %v answered %d %q, want 204: the browser sends it from whichever page broke the policy", header, rec.Code, rec.Body)
		}
	}
}

func TestAWrongHostIsRefusedWith421(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: routes.Public, Handler: text("served")})

	cases := []struct {
		name string
		cfg  config.Config
		host string
		want int
	}{
		{"the public host", oidcConfig(), "platform.example.com", 200},
		{"the public host in capitals", oidcConfig(), "Platform.Example.com", 200},
		{"another host", oidcConfig(), "evil.example.com", 421},
		{"the public host with a port", oidcConfig(), "platform.example.com:8080", 421},
		{"a loopback name in the OIDC mode", oidcConfig(), "localhost:8080", 421},
		{"a lookalike", oidcConfig(), "platform.example.com.evil.example", 421},
		{"no host", oidcConfig(), "", 421},
		{"localhost in the local mode", localConfig(), "localhost:8080", 200},
		{"127.0.0.1 in the local mode", localConfig(), "127.0.0.1:8080", 200},
		{"::1 in the local mode", localConfig(), "[::1]:8080", 200},
		{"a loopback name on another port", localConfig(), "localhost:9999", 421},
		{"a rebound name in the local mode", localConfig(), "rebind.example.com:8080", 421},
		{"a lookalike in the local mode", localConfig(), "localhost.evil.example:8080", 421},
		{"another loopback address in the local mode", localConfig(), "127.0.0.2:8080", 421},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := server.Handler(tc.cfg, server.Deps{Registry: &reg})
			req := httptest.NewRequest("GET", "http://placeholder/x", nil)
			req.Host = tc.host
			rec := httptest.NewRecorder()

			handler.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("answered %d, want %d (body %q)", rec.Code, tc.want, rec.Body)
			}
			if tc.want == 421 {
				body := problemOf(t, rec)
				if body["code"] != "request.wrong-host" || body["title"] != "This address is not the platform's." {
					t.Errorf("problem %v, want request.wrong-host with Decision 34's title", body)
				}
			}
		})
	}
}

// The names the local mode admits are the configuration's list, the one its public
// URL is checked against: a name in one and not in the other would load and then be refused.
func TestTheLocalModeAdmitsEveryNameTheConfigurationNames(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: routes.Public, Handler: text("served")})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

	names := config.LocalNames()
	if len(names) == 0 {
		t.Fatal("the configuration names no local host")
	}
	for _, name := range names {
		req := httptest.NewRequest("GET", "http://placeholder/x", nil)
		req.Host = name + ":8080"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Errorf("Host %s:8080 answered %d, want 200: the configuration accepts it as a public URL", name, rec.Code)
		}
	}
}

var securityHeaders = map[string]string{
	"X-Content-Type-Options":     "nosniff",
	"Referrer-Policy":            "no-referrer",
	"Cross-Origin-Opener-Policy": "same-origin",
	"Permissions-Policy":         "camera=(), microphone=(), geolocation=()",
	"Content-Security-Policy":    "default-src 'none'; frame-ancestors 'none'; base-uri 'none'",
	"Cache-Control":              "no-store",
}

func TestEveryResponseCarriesTheSecurityHeaders(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/fine", Permission: routes.Public, Handler: text("fine")})
	reg.Add(routes.Route{Method: "GET", Pattern: "/boom", Permission: routes.Public, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("the handler broke")
	})})
	reg.Add(routes.Route{Method: "POST", Pattern: "/post", Permission: routes.Public, Handler: text("fine")})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

	sameOrigin := map[string]string{"X-Quorum-Platform": "1"}
	cases := []struct {
		name, method, path string
		header             map[string]string
		want               int
	}{
		{"a 200", "GET", "/fine", nil, 200},
		{"the API's own 200", "GET", "/v1/config", nil, 200},
		{"a 404", "GET", "/nowhere", nil, 404},
		{"a 405", "PUT", "/fine", sameOrigin, 405},
		{"a 500", "GET", "/boom", nil, 500},
		{"a refusal of the middleware", "POST", "/post", nil, 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(handler, tc.method, "http://"+publicHost+tc.path, tc.header)

			if rec.Code != tc.want {
				t.Fatalf("answered %d, want %d", rec.Code, tc.want)
			}
			for name, want := range securityHeaders {
				if got := rec.Header().Get(name); got != want {
					t.Errorf("%s: %q, want %q", name, got, want)
				}
			}
			if rec.Header().Get("X-Request-Id") == "" {
				t.Error("no X-Request-Id: every response names its request")
			}
		})
	}
}

// A browser that once opened the platform at its https address never reaches it over
// http again, for a year. On this machine's own names there is no such promise to
// make, over https either: a browser keeps HSTS by host and not by port, so a year of
// it for localhost would force https on every port of the machine, the local mode's
// http://localhost:8080 included.
func TestAnHTTPSPublicURLAsksForHSTSAndALoopbackOneDoesNot(t *testing.T) {
	type row struct {
		name string
		cfg  config.Config
		host string
		want string
	}
	cases := []row{
		{"an https public URL", oidcConfig(), "platform.example.com", "max-age=31536000"},
		{"http on the loopback", localConfig(), publicHost, ""},
	}
	// Every name the configuration knows the loopback by, and an address beyond them.
	for _, name := range append(config.LocalNames(), "127.0.0.2") {
		cfg := oidcConfig()
		cfg.PublicURL = &url.URL{Scheme: "https", Host: name + ":8443"}
		cases = append(cases, row{"https on " + name, cfg, name + ":8443", ""})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := server.Handler(tc.cfg, server.Deps{})
			for _, path := range []string{"/v1/config", "/v1/nothing", "/auth/logout"} {
				req := httptest.NewRequest(http.MethodGet, "http://placeholder"+path, nil)
				req.Host = tc.host
				rec := httptest.NewRecorder()

				handler.ServeHTTP(rec, req)

				if got := rec.Header().Values("Strict-Transport-Security"); strings.Join(got, ",") != tc.want {
					t.Errorf("GET %s (%d) carries Strict-Transport-Security %q, want %q", path, rec.Code, got, tc.want)
				}
			}
		})
	}
}

func TestAHandlerMayReplaceThePolicyAndTheCacheRuleForItsOwnResponses(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/shell", Permission: routes.Public, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'nonce-abc'")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		fmt.Fprint(w, "shell")
	})})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

	rec := do(handler, "GET", "http://"+publicHost+"/shell", nil)

	if got := rec.Header().Get("Content-Security-Policy"); got != "default-src 'none'; script-src 'nonce-abc'" {
		t.Errorf("policy %q, want the handler's own", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("cache rule %q, want the handler's own", got)
	}
	if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("nosniff %q, want it kept", got)
	}
}

func TestAnInternalErrorNamesTheRequestAndNothingElse(t *testing.T) {
	var logs lockedBuffer
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/panics", Permission: routes.Public, Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("connecting with password=hunter2")
	})})
	// An operation that fails with a plain error goes through Huma's own path.
	registerFailingOperation(&reg, errors.New("dialing the database with password=hunter2"))
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg, Logger: newLogger(&logs)})

	for _, path := range []string{"/panics", "/v1/fails"} {
		t.Run(path, func(t *testing.T) {
			rec := do(handler, "GET", "http://"+publicHost+path, nil)

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("answered %d, want 500", rec.Code)
			}
			id := rec.Header().Get("X-Request-Id")
			body := problemOf(t, rec)
			wantTitle := "Something went wrong on the platform's side; its log holds request " + id + "."
			if id == "" || body["code"] != "internal" || body["title"] != wantTitle || body["status"] != float64(500) {
				t.Errorf("problem %v, want internal with the title %q", body, wantTitle)
			}
			if _, found := body["detail"]; found {
				t.Errorf("problem %v has a detail: a 500 names no cause", body)
			}
			if strings.Contains(rec.Body.String(), "hunter2") {
				t.Errorf("the response %q repeats the cause", rec.Body)
			}
			var found bool
			for _, line := range strings.Split(logs.String(), "\n") {
				if strings.Contains(line, id) && strings.Contains(line, "hunter2") && strings.Contains(line, `"level":"ERROR"`) {
					found = true
				}
			}
			if !found {
				t.Errorf("no error line of the log holds both the request %s and its cause:\n%s", id, logs.String())
			}
		})
	}
}

func TestARouteWithAPermissionNothingChecksIsRefusedNotServed(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/session", Permission: routes.Session, Handler: text("secret")})
	reg.Add(routes.Route{Method: "GET", Pattern: "/public", Permission: routes.Public, Handler: text("open")})

	t.Run("by default", func(t *testing.T) {
		handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

		if rec := do(handler, "GET", "http://"+publicHost+"/public", nil); rec.Code != 200 {
			t.Errorf("a public route answered %d, want 200", rec.Code)
		}
		rec := do(handler, "GET", "http://"+publicHost+"/session", nil)
		if rec.Code != http.StatusUnauthorized || problemOf(t, rec)["code"] != "auth.required" || strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("a session route answered %d %q, want 401 auth.required: nothing fails open", rec.Code, rec.Body)
		}
	})

	t.Run("with the check the caller gave", func(t *testing.T) {
		var seen []string
		check := func(_ *http.Request, route routes.Route) error {
			seen = append(seen, route.Method+" "+route.Pattern)
			return nil
		}
		handler := server.Handler(localConfig(), server.Deps{Registry: &reg, Check: check})

		if rec := do(handler, "GET", "http://"+publicHost+"/session", nil); rec.Code != 200 {
			t.Errorf("answered %d, want the caller's check to decide", rec.Code)
		}
		if len(seen) != 1 || seen[0] != "GET /session" {
			t.Errorf("the check saw %v, want GET /session", seen)
		}
	})
}

func TestTheRequestLineHoldsTheRoutePatternAndNoQuery(t *testing.T) {
	var logs lockedBuffer
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/v1/projects/{project}/runs/{run}", Permission: routes.Public, Handler: text("run")})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg, Logger: newLogger(&logs)})

	rec := do(handler, "GET", "http://"+publicHost+"/v1/projects/acme/runs/3?token=query-secret", map[string]string{
		"Cookie":        "qp-session=cookie-secret",
		"Authorization": "Bearer bearer-secret",
	})

	var line map[string]any
	for _, l := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(l), &entry); err == nil && entry["msg"] == "request" {
			line = entry
		}
	}
	if line == nil {
		t.Fatalf("no request line in the log:\n%s", logs.String())
	}
	if line["method"] != "GET" || line["route"] != "GET /v1/projects/{project}/runs/{run}" || line["status"] != float64(200) {
		t.Errorf("request line %v, want the method, the route's pattern and the status", line)
	}
	if line["id"] != rec.Header().Get("X-Request-Id") {
		t.Errorf("request line id %v, want the response's %q", line["id"], rec.Header().Get("X-Request-Id"))
	}
	if _, found := line["duration_ms"]; !found {
		t.Errorf("request line %v has no duration_ms", line)
	}
	for _, secret := range []string{"query-secret", "cookie-secret", "bearer-secret", "acme", "token="} {
		if strings.Contains(logs.String(), secret) {
			t.Errorf("the log holds %q: a request line never holds a path, a query, a cookie or a header", secret)
		}
	}
}

func TestATraceCarriesNeitherTheClientNorThePath(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/v1/projects/{project}/runs/{run}", Permission: routes.Public, Handler: text("run")})
	handler := server.Handler(localConfig(), server.Deps{Registry: &reg})

	req := httptest.NewRequest("GET", "http://"+publicHost+"/v1/projects/acme/runs/3?token=query-secret", nil)
	req.RemoteAddr = "203.0.113.7:51234"
	req.Header.Set("User-Agent", "a-browser/1.0")
	req.Header.Set("X-Forwarded-For", "198.51.100.9")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	spans := exporter.GetSpans()
	if len(spans) != 1 {
		t.Fatalf("%d spans exported, want 1", len(spans))
	}
	if got := spans[0].Name; got != "GET /v1/projects/{project}/runs/{run}" {
		t.Errorf("span named %q, want the route's pattern", got)
	}
	var route string
	for _, attribute := range spans[0].Attributes {
		key, value := string(attribute.Key), attribute.Value.String()
		switch key {
		case "client.address", "network.peer.address", "network.peer.port", "user_agent.original", "url.path", "url.query", "url.full":
			t.Errorf("the span carries %s = %q: no person's data, no path, no query", key, value)
		case "http.route":
			route = value
		}
		for _, secret := range []string{"query-secret", "acme", "203.0.113.7", "198.51.100.9", "a-browser"} {
			if strings.Contains(value, secret) {
				t.Errorf("attribute %s = %q holds %q", key, value, secret)
			}
		}
	}
	if route != "/v1/projects/{project}/runs/{run}" {
		t.Errorf("http.route %q, want the route's pattern", route)
	}
	if rec.Code != 200 || rec.Body.String() != "run" {
		t.Errorf("answered %d %q: the handler must still see the request it was sent", rec.Code, rec.Body)
	}
}

func TestASlowBodyIsStillCutByItsReadDeadlineBehindTheMiddleware(t *testing.T) {
	var reg routes.Registry
	registerSlowBodyOperation(&reg, 200*time.Millisecond)
	s := httptest.NewServer(server.Handler(localConfig(), server.Deps{Registry: &reg}))
	t.Cleanup(s.Close)

	conn, err := net.Dial("tcp", strings.TrimPrefix(s.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	request := "POST /v1/slow HTTP/1.1\r\nHost: " + publicHost + "\r\nX-Quorum-Platform: 1\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n0123456789"
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusRequestTimeout || !strings.Contains(string(body), "request.timeout") {
		t.Errorf("answered %d %q, want 408 request.timeout: the middleware must keep the response writer's deadlines reachable", resp.StatusCode, body)
	}
}

// ---------------------------------------------------------------------------
// TLS to the pod
// ---------------------------------------------------------------------------

type pair struct {
	certFile, keyFile string
	serial            int64
	certPEM           []byte
}

// writePair writes a throwaway certificate for localhost, valid on the
// loopback, and its key, into dir under the names the server reads. The files
// are written aside and renamed in, as a secret volume swaps them.
func writePair(t *testing.T, dir string, serial int64) pair {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: "localhost"},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	p := pair{
		certFile: filepath.Join(dir, "tls.crt"),
		keyFile:  filepath.Join(dir, "tls.key"),
		serial:   serial,
		certPEM:  pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
	}
	replace(t, p.certFile, p.certPEM)
	replace(t, p.keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	return p
}

func replace(t *testing.T, file string, content []byte) {
	t.Helper()
	aside := file + ".new"
	if err := os.WriteFile(aside, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(aside, file); err != nil {
		t.Fatal(err)
	}
}

func tlsConfigFor(certs ...pair) *tls.Config {
	roots := x509.NewCertPool()
	for _, c := range certs {
		roots.AppendCertsFromPEM(c.certPEM)
	}
	return &tls.Config{RootCAs: roots, ServerName: "localhost", MinVersion: tls.VersionTLS12}
}

// served is the serial of the certificate a fresh connection to addr is shown,
// or an error when the handshake fails.
func served(addr string, cfg *tls.Config) (int64, uint16, error) {
	conn, err := tls.Dial("tcp", addr, cfg)
	if err != nil {
		return 0, 0, err
	}
	defer conn.Close()
	state := conn.ConnectionState()
	return state.PeerCertificates[0].SerialNumber.Int64(), state.Version, nil
}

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

func TestTheAppPortServesTLSAtTLS12AtLeast(t *testing.T) {
	p := writePair(t, t.TempDir(), 1)
	cfg := localConfig()
	cfg.TLSCertFile, cfg.TLSKeyFile = p.certFile, p.keyFile
	s := start(t, cfg, server.Deps{})

	t.Run("a TLS 1.2 client is served", func(t *testing.T) {
		client := tlsConfigFor(p)
		client.MaxVersion = tls.VersionTLS12

		serial, version, err := served(s.app, client)

		if err != nil || serial != 1 || version != tls.VersionTLS12 {
			t.Errorf("served serial %d at version %#x (%v), want the pair's certificate at TLS 1.2", serial, version, err)
		}
	})

	t.Run("a default client is served at TLS 1.2 or later", func(t *testing.T) {
		_, version, err := served(s.app, tlsConfigFor(p))

		if err != nil || version < tls.VersionTLS12 {
			t.Errorf("served at %#x (%v), want TLS 1.2 or later", version, err)
		}
	})

	t.Run("a TLS 1.1 client is refused", func(t *testing.T) {
		client := tlsConfigFor(p)
		client.MinVersion, client.MaxVersion = tls.VersionTLS10, tls.VersionTLS11

		_, version, err := served(s.app, client)
		if err == nil {
			t.Errorf("a TLS 1.1 client was served at %#x", version)
		}
		if err != nil && !strings.Contains(err.Error(), "remote error") {
			t.Errorf("refused with %v, want the server's refusal and not the client's own", err)
		}
	})

	t.Run("the app answers over HTTPS", func(t *testing.T) {
		client := &http.Client{Transport: &http.Transport{TLSClientConfig: tlsConfigFor(p)}}
		resp, err := client.Get("https://" + s.app + "/v1/config")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("answered %d, want 200", resp.StatusCode)
		}
	})

	t.Run("the internal port stays plaintext", func(t *testing.T) {
		if code, body := get(t, "http://"+s.internal+"/livez"); code != http.StatusOK || body != "ok" {
			t.Errorf("/livez answered %d %q over plaintext, want 200 ok", code, body)
		}
		if _, _, err := served(s.internal, tlsConfigFor(p)); err == nil {
			t.Error("the internal port speaks TLS, want plaintext")
		}
	})
}

func TestARotatedPairIsServedWithinAMinute(t *testing.T) {
	dir := t.TempDir()
	first := writePair(t, dir, 1)
	clk := &clock{now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	cfg := localConfig()
	cfg.TLSCertFile, cfg.TLSKeyFile = first.certFile, first.keyFile
	s := start(t, cfg, server.Deps{Clock: clk.Now})

	serial := func(t *testing.T, trust ...pair) int64 {
		t.Helper()
		got, _, err := served(s.app, tlsConfigFor(trust...))
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := serial(t, first); got != 1 {
		t.Fatalf("served serial %d, want the first pair's 1", got)
	}

	second := writePair(t, dir, 2)
	clk.Advance(30 * time.Second)
	if got := serial(t, first, second); got != 1 {
		t.Errorf("served serial %d half a minute after the rotation, want 1: the files are checked at most once a minute", got)
	}

	clk.Advance(31 * time.Second)
	if got := serial(t, first, second); got != 2 {
		t.Errorf("served serial %d a minute after the rotation, want the rotated pair's 2", got)
	}
}

func TestAPairHalfWrittenKeepsTheCertificateThatWorked(t *testing.T) {
	dir := t.TempDir()
	first := writePair(t, dir, 1)
	clk := &clock{now: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)}
	var logs lockedBuffer
	cfg := localConfig()
	cfg.TLSCertFile, cfg.TLSKeyFile = first.certFile, first.keyFile
	s := start(t, cfg, server.Deps{Clock: clk.Now, Logger: newLogger(&logs)})

	// A new certificate lands before its key does: the two files do not match.
	other := t.TempDir()
	second := writePair(t, other, 2)
	replace(t, first.certFile, second.certPEM)
	clk.Advance(time.Minute)

	serial, _, err := served(s.app, tlsConfigFor(first, second))
	if err != nil || serial != 1 {
		t.Fatalf("served serial %d (%v), want the certificate that worked, 1, while the pair does not match", serial, err)
	}
	if !strings.Contains(logs.String(), "certificate") || !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Errorf("no warning about the pair in the log:\n%s", logs.String())
	}

	keyPEM, err := os.ReadFile(second.keyFile)
	if err != nil {
		t.Fatal(err)
	}
	replace(t, first.keyFile, keyPEM)
	clk.Advance(time.Minute)
	if serial, _, err := served(s.app, tlsConfigFor(first, second)); err != nil || serial != 2 {
		t.Errorf("served serial %d (%v) once the key arrived, want 2", serial, err)
	}
}

func TestARunWithAPairThatDoesNotLoadIsRefusedAsASetting(t *testing.T) {
	dir := t.TempDir()
	p := writePair(t, dir, 1)
	other := writePair(t, t.TempDir(), 2)
	replace(t, p.keyFile, mustRead(t, other.keyFile))
	cfg := localConfig()
	cfg.TLSCertFile, cfg.TLSKeyFile = p.certFile, p.keyFile

	err := server.Run(context.Background(), cfg, server.Deps{Logger: newLogger(io.Discard)})

	var problem config.Problem
	if !errors.As(err, &problem) || problem.Variable != "QUORUM_PLATFORM_TLS_CERT_FILE" {
		t.Fatalf("Run returned %v, want a setting's problem naming the certificate file", err)
	}
}

func mustRead(t *testing.T, file string) []byte {
	t.Helper()
	content, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func TestTheTransportLineSaysHowTheHopToThePodIsServed(t *testing.T) {
	p := writePair(t, t.TempDir(), 1)
	leaf := parseLeaf(t, p.certPEM)
	loopback, pod := localConfig(), oidcConfig()
	published := oidcConfig()
	published.OIDC = nil
	published.LocalPublishedOnLoopback = true

	cases := []struct {
		name string
		cfg  config.Config
		leaf *x509.Certificate
		want string
	}{
		{"a pair", pod, leaf, "TLS to the pod, certificate for localhost, expires " + leaf.NotAfter.UTC().Format("2006-01-02")},
		{"no pair on a pod's address", pod, nil, "TLS ends in front of the platform: the hop to the pod is plaintext"},
		{"a loopback listener", loopback, nil, "plaintext on this machine's loopback"},
		{"a published loopback port", published, nil, "plaintext on this machine's loopback"},
	}
	for _, tc := range cases {
		if got := server.TransportLine(tc.cfg, tc.leaf); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func parseLeaf(t *testing.T, certPEM []byte) *x509.Certificate {
	t.Helper()
	block, _ := pem.Decode(certPEM)
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return leaf
}

func TestTheStartLogListsTheChoicesWithTheTransportAmongThem(t *testing.T) {
	var logs lockedBuffer
	start(t, localConfig(), server.Deps{Logger: newLogger(&logs)})

	var names []string
	for _, l := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var entry map[string]any
		if json.Unmarshal([]byte(l), &entry) == nil && entry["msg"] == "choice" {
			names = append(names, fmt.Sprint(entry["name"]))
			if entry["name"] == "transport" && entry["line"] != "plaintext on this machine's loopback" {
				t.Errorf("transport line %v, want the loopback one", entry["line"])
			}
		}
	}
	for _, want := range []string{"role", "address", "transport", "storage"} {
		found := false
		for _, name := range names {
			found = found || name == want
		}
		if !found {
			t.Errorf("no choice named %s in the start log (choices %v)", want, names)
		}
	}
}

// ---------------------------------------------------------------------------
// The database
// ---------------------------------------------------------------------------

func TestReadyzFollowsTheDatabaseTheServerServesFrom(t *testing.T) {
	d := dbtest.New(t)
	owner := d.Connect(t, d.OwnerConfig)
	ctx := context.Background()
	s := start(t, localConfig(), server.Deps{Store: d.Store(t), ReadyEvery: 10 * time.Millisecond, Console: io.Discard})
	readyz := func() (int, string) { return get(t, "http://"+s.internal+"/readyz") }

	if code, body := readyz(); code != http.StatusOK || body != "ready" {
		t.Fatalf("/readyz of a migrated database answered %d %q, want 200 ready", code, body)
	}

	// A rollback of the platform leaves a schema newer than the binary's.
	if _, err := owner.Exec(ctx, "insert into goose_db_version (version_id, is_applied) values (6, true)"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool {
		code, body := readyz()
		return code == http.StatusServiceUnavailable &&
			body == "not ready: the database's schema 0006 is newer than this binary's 0005: roll the platform forward"
	})

	if _, err := owner.Exec(ctx, "delete from goose_db_version where version_id = 6"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { code, body := readyz(); return code == http.StatusOK && body == "ready" })
}

func TestTheLogSaysWhyTheDatabaseIsNotReadyWhereReadyzSaysOnlyThat(t *testing.T) {
	d := dbtest.New(t)
	owner := d.Connect(t, d.OwnerConfig)
	ctx := context.Background()
	var logs lockedBuffer
	s := start(t, localConfig(), server.Deps{Store: d.Store(t), Logger: newLogger(&logs), ReadyEvery: 10 * time.Millisecond, Console: io.Discard})
	readyz := func() (int, string) { return get(t, "http://"+s.internal+"/readyz") }

	// The grant that lets the app read the schema's version is taken away.
	if _, err := owner.Exec(ctx, "revoke select on goose_db_version from quorum_platform_app"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { code, _ := readyz(); return code == http.StatusServiceUnavailable })
	if code, body := readyz(); code != http.StatusServiceUnavailable || body != "not ready: the database did not answer" {
		t.Errorf("/readyz answered %d %q, want the words every failure to answer has", code, body)
	}
	if log := logs.String(); !strings.Contains(log, `"msg":"the database is not ready"`) ||
		!strings.Contains(log, `"reason":"the database did not answer"`) ||
		!strings.Contains(log, "permission denied for table goose_db_version") {
		t.Errorf("the log does not say what failed:\n%s", log)
	}

	if _, err := owner.Exec(ctx, "grant select on goose_db_version to quorum_platform_app"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { code, body := readyz(); return code == http.StatusOK && body == "ready" })
}

func TestRunRefusesAConnectionThatOwnsTheTablesBeforeItBindsAPort(t *testing.T) {
	d := dbtest.New(t)
	owner, err := store.Open(context.Background(), d.OwnerConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)
	cfg := localConfig()
	// Ports the server would take, if it got as far: it must not.
	cfg.Listen, cfg.InternalListen = "127.0.0.1:0", "127.0.0.1:0"

	err = server.Run(context.Background(), cfg, server.Deps{Store: owner})

	var problem config.Problem
	if !errors.As(err, &problem) || problem.Variable != "QUORUM_PLATFORM_DATABASE_URL" || !strings.Contains(problem.What, "owns its tables") {
		t.Errorf("Run returned %v, want the problem that the role owns its tables", err)
	}
}

func TestTheStartLogSaysWhatTheDatabaseIs(t *testing.T) {
	d := dbtest.New(t)
	database := d.Store(t)
	var logs lockedBuffer
	start(t, localConfig(), server.Deps{Store: database, Logger: newLogger(&logs), Console: io.Discard})

	choices := map[string]string{}
	var organization map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("log line %q is no JSON: %v", line, err)
		}
		switch record["msg"] {
		case "choice":
			choices[record["name"].(string)] = record["line"].(string)
		case "organization":
			organization = record
		}
	}
	if line := choices["database"]; !strings.Contains(line, ", row-level security forced on 15 tables; the platform connects as quorum_platform_app, which owns none of them and has no BYPASSRLS; TLS not used") {
		t.Errorf("the database choice is %q, want the line of Decision 31", line)
	}
	if organization["name"] != "default" || organization["id"] != database.Org().String() {
		t.Errorf("the organization record is %v, want the default organization and its id", organization)
	}
}

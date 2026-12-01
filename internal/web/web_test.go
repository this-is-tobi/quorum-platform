package web_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/this-is-tobi/quorum-platform/internal/web"
)

// builtIndex is what Vite writes with html.cspNonce set to QP_CSP_NONCE: the
// placeholder is the nonce of the meta tag Vite's runtime reads, of the script
// and of the stylesheet.
const builtIndex = `<!doctype html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta property="csp-nonce" nonce="QP_CSP_NONCE">
<script type="module" crossorigin src="/assets/index-a1b2c3.js" nonce="QP_CSP_NONCE"></script>
<link rel="stylesheet" crossorigin href="/assets/index-a1b2c3.css" nonce="QP_CSP_NONCE">
</head>
<body><div id="app"></div></body>
</html>
`

const (
	script = `console.log("app")`
	sheet  = `body{margin:0}`
)

func builtApp() fstest.MapFS {
	return fstest.MapFS{
		"index.html":                {Data: []byte(builtIndex)},
		"assets/index-a1b2c3.js":    {Data: []byte(script)},
		"assets/index-a1b2c3.css":   {Data: []byte(sheet)},
		"assets/sub/more-d4e5f6.js": {Data: []byte(script)},
	}
}

func handlerFor(t *testing.T, dist fstest.MapFS, policy web.Policy) http.Handler {
	t.Helper()
	h, err := web.New(dist, policy)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://localhost:8080"+path, nil))
	return rec
}

var (
	policyNonce = regexp.MustCompile(`script-src 'nonce-([^']*)'`)
	tagNonce    = regexp.MustCompile(`nonce="([^"]*)"`)
	oneNonce    = regexp.MustCompile(`^[A-Za-z0-9+/]{22}$`)
)

// decision27 is the policy as Decision 27 writes it, with the nonce in its two
// places.
func decision27(nonce string) string {
	return "default-src 'none'; script-src 'nonce-" + nonce + "' 'strict-dynamic'; style-src 'self' 'nonce-" + nonce + "'; " +
		"img-src 'self'; connect-src 'self'; font-src 'self'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; " +
		"form-action 'self'; require-trusted-types-for 'script'; trusted-types vue; report-uri /v1/csp-reports; report-to csp"
}

func TestTheShellCarriesAFreshNonceInEveryTagAndInThePolicy(t *testing.T) {
	h := handlerFor(t, builtApp(), web.Policy{})

	var nonces []string
	for range 2 {
		rec := get(h, "/")

		if rec.Code != http.StatusOK {
			t.Fatalf("answered %d, want 200", rec.Code)
		}
		found := policyNonce.FindStringSubmatch(rec.Header().Get("Content-Security-Policy"))
		if found == nil {
			t.Fatalf("policy %q holds no script nonce", rec.Header().Get("Content-Security-Policy"))
		}
		nonce := found[1]
		if !oneNonce.MatchString(nonce) {
			t.Errorf("nonce %q, want 22 base64 characters: 16 random bytes, unpadded", nonce)
		}
		tags := tagNonce.FindAllStringSubmatch(rec.Body.String(), -1)
		if len(tags) != 3 {
			t.Fatalf("%d nonce attributes in the shell, want 3: %s", len(tags), rec.Body)
		}
		for _, tag := range tags {
			if tag[1] != nonce {
				t.Errorf("a tag carries the nonce %q, the policy %q", tag[1], nonce)
			}
		}
		if strings.Contains(rec.Body.String(), "QP_CSP_NONCE") {
			t.Errorf("the placeholder is still in the shell: %s", rec.Body)
		}
		if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
			t.Errorf("Content-Length %q, the body is %d bytes", got, rec.Body.Len())
		}
		if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("Content-Type %q, want text/html; charset=utf-8", got)
		}
		nonces = append(nonces, nonce)
	}
	if nonces[0] == nonces[1] {
		t.Errorf("two responses carry the nonce %q: it must be fresh for each", nonces[0])
	}
}

func TestThePolicyIsExactlyDecision27s(t *testing.T) {
	const nonce = "AAAAAAAAAAAAAAAAAAAAAA"

	name, value := web.Policy{}.Header(nonce)

	if name != "Content-Security-Policy" || value != decision27(nonce) {
		t.Errorf("Header = %q: %q\nwant %q: %q", name, value, "Content-Security-Policy", decision27(nonce))
	}

	rec := get(handlerFor(t, builtApp(), web.Policy{}), "/")
	if got := rec.Header().Values("Content-Security-Policy"); len(got) != 1 || strings.ReplaceAll(got[0], policyNonce.FindStringSubmatch(got[0])[1], nonce) != decision27(nonce) {
		t.Errorf("the shell sends %q, want one policy that is Decision 27's", got)
	}
	if got := rec.Header().Get("Reporting-Endpoints"); got != `csp="/v1/csp-reports"` {
		t.Errorf("Reporting-Endpoints %q, want csp=\"/v1/csp-reports\"", got)
	}
	if got := rec.Header().Get("Content-Security-Policy-Report-Only"); got != "" {
		t.Errorf("an enforced shell also sends a report-only policy %q", got)
	}
}

func TestReportOnlySendsTheSamePolicyUnderTheReportOnlyHeader(t *testing.T) {
	const nonce = "AAAAAAAAAAAAAAAAAAAAAA"

	name, value := web.Policy{ReportOnly: true}.Header(nonce)

	if name != "Content-Security-Policy-Report-Only" || value != decision27(nonce) {
		t.Errorf("Header = %q: %q\nwant %q: %q", name, value, "Content-Security-Policy-Report-Only", decision27(nonce))
	}

	h := handlerFor(t, builtApp(), web.Policy{ReportOnly: true})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "http://localhost:8080/", nil)
	// What the server's middleware sets before any handler runs: a policy that
	// blocks everything, which the shell must not leave in place.
	rec.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
	h.ServeHTTP(rec, req)

	reported := rec.Header().Get("Content-Security-Policy-Report-Only")
	if reported == "" || strings.ReplaceAll(reported, policyNonce.FindStringSubmatch(reported)[1], nonce) != decision27(nonce) {
		t.Errorf("report-only policy %q, want Decision 27's", reported)
	}
	if got := rec.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
		t.Errorf("enforced policy %q, want frame-ancestors 'none' alone: a report-only policy cannot hold it, and nothing else may block the shell", got)
	}
	if got := rec.Header().Get("Reporting-Endpoints"); got != `csp="/v1/csp-reports"` {
		t.Errorf("Reporting-Endpoints %q, want csp=\"/v1/csp-reports\"", got)
	}
}

func TestAssetsAreImmutableAndTheShellIsNotCached(t *testing.T) {
	h := handlerFor(t, builtApp(), web.Policy{})

	shell := get(h, "/")
	if got := shell.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("the shell's Cache-Control %q, want no-store: its nonce is fresh for each response", got)
	}

	for path, want := range map[string]struct{ body, kind string }{
		"/assets/index-a1b2c3.js":    {script, "text/javascript; charset=utf-8"},
		"/assets/index-a1b2c3.css":   {sheet, "text/css; charset=utf-8"},
		"/assets/sub/more-d4e5f6.js": {script, "text/javascript; charset=utf-8"},
	} {
		rec := get(h, path)

		if rec.Code != http.StatusOK || rec.Body.String() != want.body {
			t.Errorf("GET %s answered %d %q, want 200 %q", path, rec.Code, rec.Body, want.body)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("GET %s Cache-Control %q, want public, max-age=31536000, immutable", path, got)
		}
		if got := rec.Header().Get("Content-Type"); got != want.kind {
			t.Errorf("GET %s Content-Type %q, want %q", path, got, want.kind)
		}
	}
}

func TestABuildWithoutTheAppAnswers503WithItsFix(t *testing.T) {
	h := handlerFor(t, fstest.MapFS{"README.md": {Data: []byte("the placeholder the embed needs")}}, web.Policy{})

	for _, path := range []string{"/", "/runs/3"} {
		rec := get(h, path)

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("GET %s answered %d, want 503", path, rec.Code)
		}
		const want = "the web app is not in this build: run make web, then make build"
		if rec.Body.String() != want {
			t.Errorf("GET %s body %q, want %q", path, rec.Body, want)
		}
		if got := rec.Header().Get("Content-Type"); got != "text/plain; charset=utf-8" {
			t.Errorf("GET %s Content-Type %q, want text/plain; charset=utf-8", path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("GET %s Cache-Control %q, want no-store", path, got)
		}
	}
}

func TestABuildWhoseShellHasNoPlaceholderIsRefused(t *testing.T) {
	broken := fstest.MapFS{"index.html": {Data: []byte("<!doctype html><script type=\"module\" src=\"/assets/a.js\"></script>")}}

	_, err := web.New(broken, web.Policy{})

	if err == nil || !strings.Contains(err.Error(), "QP_CSP_NONCE") || !strings.Contains(err.Error(), "html.cspNonce") {
		t.Errorf("error %v, want one that names the placeholder and the Vite setting that writes it: a shell with no nonce is blank under the policy", err)
	}
}

func TestPathsUnderV1AuthAndAssetsNeverFallBackToTheShell(t *testing.T) {
	h := handlerFor(t, builtApp(), web.Policy{})

	for _, path := range []string{
		"/v1/nothing", "/v1/", "/v1", "/auth/nothing", "/auth", "/assets/missing.js", "/assets/", "/assets", "/assets/sub",
		"/assets/../index.html",
	} {
		t.Run("under "+path, func(t *testing.T) {
			rec := get(h, path)

			if rec.Code != http.StatusNotFound {
				t.Errorf("answered %d, want 404", rec.Code)
			}
			if strings.Contains(rec.Body.String(), `id="app"`) {
				t.Errorf("answered with the shell: %s", rec.Body)
			}
			if got := rec.Header().Get("Cache-Control"); got == "public, max-age=31536000, immutable" {
				t.Errorf("a 404 is cached as an immutable asset")
			}
		})
	}

	for _, path := range []string{"/", "/runs", "/projects/example/findings/3", "/sign-in", "/v10", "/authors"} {
		t.Run("outside "+path, func(t *testing.T) {
			rec := get(h, path)

			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="app"`) {
				t.Errorf("answered %d %q, want the shell: the router draws every other path", rec.Code, rec.Body)
			}
		})
	}
}

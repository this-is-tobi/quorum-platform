// Package web serves the web app the binary carries: its shell, which is the same
// for everyone except for the nonce each response holds, in its tags and in the
// policy, and its assets, whose names hold their hash. It reads no database and
// knows nothing of who is asking: the shell is public.
package web

import (
	"bytes"
	"crypto/rand"
	"embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// placeholder is what vite.config.ts sets html.cspNonce to: Vite writes it as the
// nonce of every script, style and preload tag of index.html and of the meta tag
// its runtime reads, and each response of the shell swaps it for its own nonce.
const placeholder = "QP_CSP_NONCE"

// reportsPath is where a browser sends the policy's reports.
const reportsPath = "/v1/csp-reports"

// notBuilt is the whole of a 503 for a binary built without the app.
const notBuilt = "the web app is not in this build: run make web, then make build"

// The folder is committed with a README alone, so the embed always finds a file;
// `make web` fills app/ beside it.
//
//go:embed all:dist
var embedded embed.FS

// Dist is the web app built into this binary, with its index.html at the root. It
// holds none when the binary was built before `make web`: New answers that with 503.
func Dist() fs.FS {
	app, err := fs.Sub(embedded, "dist/app")
	if err != nil {
		// Unreachable, the name being a valid constant. The whole embed holds no
		// index.html at its root, which is the answer for a build with no app.
		return embedded
	}
	return app
}

// Policy is how the shell's content security policy is sent.
type Policy struct {
	// ReportOnly sends the policy as Content-Security-Policy-Report-Only: a browser
	// reports what it would block and blocks nothing (Decision 30).
	ReportOnly bool
}

// Header is the shell's policy for a response whose nonce is given, and the name
// of the header that carries it. It is Decision 27's text.
func (p Policy) Header(nonce string) (name, value string) {
	name = "Content-Security-Policy"
	if p.ReportOnly {
		name += "-Report-Only"
	}
	value = strings.Join([]string{
		"default-src 'none'",
		"script-src 'nonce-" + nonce + "' 'strict-dynamic'",
		"style-src 'self' 'nonce-" + nonce + "'",
		"img-src 'self'",
		"connect-src 'self'",
		"font-src 'self'",
		"base-uri 'none'",
		"object-src 'none'",
		"frame-ancestors 'none'",
		"form-action 'self'",
		"require-trusted-types-for 'script'",
		"trusted-types vue",
		"report-uri " + reportsPath,
		"report-to csp",
	}, "; ")
	return name, value
}

// Nonce is a fresh nonce: 16 bytes from the system's source of randomness, in
// base64 without padding, which is 22 characters.
func Nonce() string {
	raw := make([]byte, 16)
	// Since Go 1.24 Read never returns an error: a failing source ends the process.
	_, _ = rand.Read(raw)
	return base64.RawStdEncoding.EncodeToString(raw)
}

// New serves the app built in dist: an index.html with at least one placeholder
// for the nonce, and its hashed files under assets/. A dist with no index.html is
// a build without the app, and its shell answers 503 with the fix; one whose
// index.html holds no placeholder is refused, since under the policy it would be a
// blank page.
func New(dist fs.FS, policy Policy) (http.Handler, error) {
	index, err := fs.ReadFile(dist, "index.html")
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &handler{shell: http.HandlerFunc(unavailable)}, nil
	case err != nil:
		return nil, fmt.Errorf("read the web app's index.html: %w", err)
	}
	parts := bytes.Split(index, []byte(placeholder))
	if len(parts) < 2 {
		return nil, fmt.Errorf("the web app's index.html holds no %s: set html.cspNonce to it in web/vite.config.ts, then run make web", placeholder)
	}
	assets, err := fs.Sub(dist, "assets")
	if err != nil {
		return nil, fmt.Errorf("read the web app's assets: %w", err)
	}
	return &handler{assets: assets, shell: &shell{parts: parts, policy: policy}}, nil
}

type handler struct {
	assets fs.FS
	shell  http.Handler
}

// ServeHTTP answers every path with the shell but those of the API, the sign-in
// and the assets, which have their own answers and never fall back to it: a
// mistyped /v1/ path is a 404, not a page.
func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch path := r.URL.Path; {
	case under(path, "/assets"):
		h.asset(w, r)
	case under(path, "/v1"), under(path, "/auth"):
		http.NotFound(w, r)
	default:
		h.shell.ServeHTTP(w, r)
	}
}

func under(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

// asset serves one file of assets/. Its name holds its hash, so a response never
// changes and may be kept for good.
func (h *handler) asset(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/assets/")
	if h.assets == nil || !fs.ValidPath(name) {
		http.NotFound(w, r)
		return
	}
	content, err := fs.ReadFile(h.assets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(content))
}

// shell is index.html split around its placeholders.
type shell struct {
	parts  [][]byte
	policy Policy
}

func (s *shell) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	nonce := Nonce()
	body := bytes.Join(s.parts, []byte(nonce))
	name, value := s.policy.Header(nonce)

	header := w.Header()
	if s.policy.ReportOnly {
		// The server's middleware sets a policy that blocks everything before a handler
		// runs, and a report-only policy is no reason for the shell to run under it. What
		// the shell keeps enforced is the one directive a report-only policy cannot
		// hold, which no page of the app can break.
		header.Set("Content-Security-Policy", "frame-ancestors 'none'")
	}
	header.Set(name, value)
	header.Set("Reporting-Endpoints", `csp="`+reportsPath+`"`)
	header.Set("Content-Type", "text/html; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(body)))
	header.Set("Cache-Control", "no-store")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func unavailable(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = io.WriteString(w, notBuilt)
}

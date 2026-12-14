package runner_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

const (
	project      = "example-project"
	requestToken = "request-token-of-the-job"
	// theCIToken and theSubmitToken are what the scripted CI and platform give, each with the number of the attempt
	// appended where a test asks for it: words no output of the runner holds by chance.
	theCIToken     = "ci.token.of.the.job"
	theSubmitToken = "qps_the-submit-token-of-the-exchange-0123456789"
	// theDeviceCode is the secret a scripted platform gives a terminal that begins a device sign-in.
	theDeviceCode = "device-code-of-the-terminal-0123456789abcdefghijk"

	formType = "application/x-www-form-urlencoded"
	grant    = "urn:ietf:params:oauth:grant-type:token-exchange"
	idToken  = "urn:ietf:params:oauth:token-type:id_token"
)

// The words of the exits, as Decision 12 writes them.
const (
	noCITokenLine = "refused: no CI token here: run it in a GitHub Actions job whose permissions hold id-token: write, " +
		"or on a terminal to sign in as yourself\n"
)

// outcome is what a command printed and returned.
type outcome struct {
	code           int
	stdout, stderr string
}

// lookup is an environment of the pairs given.
func lookup(pairs map[string]string) runner.Env {
	return func(key string) (string, bool) {
		value, found := pairs[key]
		return value, found
	}
}

// waits is the Sleep seam of a test: it records each wait and returns at once, or with the context's error when the
// command's time is over.
type waits struct {
	mu   sync.Mutex
	list []time.Duration
}

func (w *waits) sleep(ctx context.Context, d time.Duration) error {
	w.mu.Lock()
	w.list = append(w.list, d)
	w.mu.Unlock()
	return ctx.Err()
}

func (w *waits) got() []time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]time.Duration(nil), w.list...)
}

// submit runs `quorum-runner submit` with the arguments given, as a CI job would, and returns what it said.
func submit(t *testing.T, env map[string]string, deps runner.Deps, args ...string) outcome {
	t.Helper()
	return mainOf(t, env, deps, append([]string{"submit"}, args...)...)
}

func mainOf(t *testing.T, env map[string]string, deps runner.Deps, args ...string) outcome {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := runner.Main(t.Context(), args, lookup(env), &stdout, &stderr, deps)
	got := outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
	// Whatever a test asked of the command, it printed no token: the request token of the job, the CI's token and the
	// submit token of the scripted CI and platform. The real platform's tokens are searched for by their own test.
	for _, secret := range []string{requestToken, theCIToken, theSubmitToken, theDeviceCode} {
		if strings.Contains(got.stdout, secret) || strings.Contains(got.stderr, secret) {
			t.Errorf("the command printed a token (%q): stdout %q, stderr %q", secret, got.stdout, got.stderr)
		}
	}
	return got
}

// resultFile writes a file in a directory of the test and returns its path.
func resultFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeJSON answers a request with a JSON object.
func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeProblem answers as the platform answers a refusal: an RFC 9457 problem with a dotted code.
func writeProblem(w http.ResponseWriter, status int, code, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "about:blank", "title": title, "status": status, "code": code})
}

// request is what a scripted server saw of one request.
type request struct {
	method, path string
	header       http.Header
	form         url.Values
	body         []byte
	contentLen   int64
	chunked      bool
}

// script is a CI and a platform that answer as a test says, and record what they were asked. The platform's handler
// is given the number of the request it is, from 1, among those that reached the same path.
type script struct {
	t        *testing.T
	ci, plat *httptest.Server
	mu       sync.Mutex
	seen     []request
	count    map[string]int

	ciAnswer       func(w http.ResponseWriter, r *http.Request, n int)
	startAnswer    func(w http.ResponseWriter, r *http.Request, n int)
	exchangeAnswer func(w http.ResponseWriter, r *http.Request, n int)
	uploadAnswer   func(w http.ResponseWriter, r *http.Request, n int)
}

// newScript starts the two servers, which answer the way the job and the platform do when nothing is scripted
// otherwise: the CI gives a token, the platform a submit token, and the upload is a run read.
func newScript(t *testing.T) *script {
	t.Helper()
	s := &script{t: t, count: map[string]int{}}
	s.ciAnswer = func(w http.ResponseWriter, _ *http.Request, n int) {
		writeJSON(w, http.StatusOK, map[string]string{"value": theCIToken + "." + strconv.Itoa(n)})
	}
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token": theSubmitToken, "issued_token_type": "urn:ietf:params:oauth:token-type:access_token",
			"token_type": "Bearer", "expires_in": 600,
		})
	}
	s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, http.StatusOK, s.started()) }
	s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, http.StatusCreated, readOutcome()) }
	s.ci = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.serve(w, r, "ci", s.ciAnswer)
	}))
	s.plat = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/device":
			s.serve(w, r, "start", s.startAnswer)
		case "/v1/token":
			s.serve(w, r, "exchange", s.exchangeAnswer)
		case "/v1/projects/" + project + "/runs":
			s.serve(w, r, "upload", s.uploadAnswer)
		default:
			t.Errorf("the platform was asked for %s %s, which the runner has no reason to ask", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.ci.Close)
	t.Cleanup(s.plat.Close)
	return s
}

func (s *script) serve(w http.ResponseWriter, r *http.Request, which string, answer func(http.ResponseWriter, *http.Request, int)) {
	body, _ := io.ReadAll(r.Body)
	seen := request{
		method: r.Method, path: r.URL.RequestURI(), header: r.Header.Clone(), body: body, contentLen: r.ContentLength,
		chunked: len(r.TransferEncoding) > 0,
	}
	if r.Header.Get("Content-Type") == formType {
		seen.form, _ = url.ParseQuery(string(body))
	}
	s.mu.Lock()
	s.seen = append(s.seen, seen)
	s.count[which]++
	n := s.count[which]
	s.mu.Unlock()
	answer(w, r, n)
}

// started is what a scripted platform answers a terminal that begins a device sign-in: RFC 8628's five members, with the
// address of the project's page on this platform.
func (s *script) started() map[string]any {
	return map[string]any{
		"device_code": theDeviceCode, "user_code": "WDJB-MJHT", "verification_uri": s.plat.URL + "/projects/" + project + "/device",
		"expires_in": 600, "interval": 5,
	}
}

// requests are what the scripted servers saw of a kind: ci, start (of a device sign-in), exchange (which the polls of the
// device grant are as well, at the one token endpoint) or upload.
func (s *script) requests(which string) []request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var found []request
	for _, r := range s.seen {
		kind := "upload"
		switch {
		case r.path == "/auth/device":
			kind = "start"
		case r.path == "/v1/token":
			kind = "exchange"
		case strings.HasPrefix(r.path, "/ci"):
			kind = "ci"
		}
		if kind == which {
			found = append(found, r)
		}
	}
	return found
}

// env is the environment of a GitHub Actions job that may ask for an ID token, from this script's CI.
func (s *script) env(extra ...string) map[string]string {
	env := map[string]string{
		"ACTIONS_ID_TOKEN_REQUEST_URL":   s.ci.URL + "/ci/token?api-version=2.0",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken,
	}
	for i := 0; i+1 < len(extra); i += 2 {
		env[extra[i]] = extra[i+1]
	}
	return env
}

// args are the arguments of a submit to this script's platform.
func (s *script) args(file string, more ...string) []string {
	return append([]string{"--url", s.plat.URL, "--project", project}, append(more, file)...)
}

// readOutcome is the answer to a result read: a run of one profile, which kept one finding, new.
func readOutcome() map[string]any {
	return map[string]any{
		"run": map[string]any{
			"number": 1, "quorumVersion": "0.19.0", "view": "full", "status": "read",
			"source": map[string]any{"kind": "range", "base": strings.Repeat("1", 40), "mergeBase": strings.Repeat("2", 40), "head": strings.Repeat("3", 40), "objectFormat": "sha1"},
		},
		"project": map[string]any{"slug": project, "name": project},
		"status":  "read", "duplicate": false, "gaps": 0,
		"profiles": []any{map[string]any{"profile": "code-review", "kept": 1, "new": 1, "seen": 0, "unreviewed": 0, "discarded": 0}},
	}
}

const readLines = "submitted run #1 of example-project: range 1111111...3333333, quorum 0.19.0, a full result\n" +
	"  code-review: 1 kept (new) · no gap\n"

// roundTrip is an http.RoundTripper of a function.
type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// bodyKind is the type of a request's body, as the transport is handed it.
func bodyKind(r *http.Request) string { return fmt.Sprintf("%T", r.Body) }

// readAll is a request's body read to its end.
func readAll(t *testing.T, r *http.Request) string {
	t.Helper()
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func stringBody(s string) io.ReadCloser { return io.NopCloser(strings.NewReader(s)) }

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

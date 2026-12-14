package runner_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

const (
	workflowPath = ".github/workflows/quorum.yml"
	publicURL    = "https://" + platformtest.PublicHost
)

// pushToMain is a push to main of example/project, every claim the forge writes set.
var pushToMain = oidctest.CIClaims{
	Repository: "example/project", Owner: "example", Workflow: workflowPath, Ref: "refs/heads/main",
	SHA: strings.Repeat("a", 40), Event: "push", Actor: "octocat", RunnerEnvironment: "github-hosted",
	RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
}

// capture is a response writer that keeps what it was told to write, which Unwrap hands back to the response
// controller so that the deadlines the platform sets still reach the connection.
type capture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *capture) Unwrap() http.ResponseWriter { return c.ResponseWriter }

func (c *capture) WriteHeader(status int) {
	c.status = status
	c.ResponseWriter.WriteHeader(status)
}

func (c *capture) Write(p []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	c.body.Write(p)
	return c.ResponseWriter.Write(p)
}

// tap is the platform's handler as the runner meets it, with what it was given and gave kept, and a way for a test to
// answer an exchange itself.
type tap struct {
	next http.Handler

	mu          sync.Mutex
	submitted   []string
	deviceCodes []string
	asked       []string
	exchanges   int
	beforeToken func(w http.ResponseWriter, n int) bool
}

func (t *tap) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	t.mu.Lock()
	t.asked = append(t.asked, r.Method+" "+r.URL.Path)
	t.mu.Unlock()
	if r.Method == http.MethodPost && r.URL.Path == "/auth/device" {
		kept := &capture{ResponseWriter: w}
		t.next.ServeHTTP(kept, r)
		var answer struct {
			DeviceCode string `json:"device_code"`
		}
		if kept.status == http.StatusOK && json.Unmarshal(kept.body.Bytes(), &answer) == nil && answer.DeviceCode != "" {
			t.mu.Lock()
			t.deviceCodes = append(t.deviceCodes, answer.DeviceCode)
			t.mu.Unlock()
		}
		return
	}
	if r.Method == http.MethodPost && r.URL.Path == "/v1/token" {
		t.mu.Lock()
		t.exchanges++
		n, before := t.exchanges, t.beforeToken
		t.mu.Unlock()
		if before != nil && before(w, n) {
			return
		}
		kept := &capture{ResponseWriter: w}
		t.next.ServeHTTP(kept, r)
		var answer struct {
			AccessToken string `json:"access_token"`
		}
		if kept.status == http.StatusOK && json.Unmarshal(kept.body.Bytes(), &answer) == nil && answer.AccessToken != "" {
			t.mu.Lock()
			t.submitted = append(t.submitted, answer.AccessToken)
			t.mu.Unlock()
		}
		return
	}
	t.next.ServeHTTP(w, r)
}

// requested is how many requests the platform met for a method and a path.
func (t *tap) requested(method, path string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := 0
	for _, asked := range t.asked {
		if asked == method+" "+path {
			n++
		}
	}
	return n
}

// secrets are the tokens and device codes the platform gave, none of which a command prints.
func (t *tap) secrets() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append(append([]string(nil), t.submitted...), t.deviceCodes...)
}

// submitTokens are the tokens the platform gave.
func (t *tap) submitTokens() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.submitted...)
}

// route sends the requests for a host to a server on the loopback, whatever the host resolves to and with the host
// kept as the Host the platform checks, and every other request where it points.
type route struct {
	host, addr string
	next       http.RoundTripper
}

func (rt route) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Host != rt.host {
		return rt.next.RoundTrip(r)
	}
	routed := r.Clone(r.Context())
	routed.URL.Scheme, routed.URL.Host, routed.Host = "http", rt.addr, rt.host
	return rt.next.RoundTrip(routed)
}

// world is the platform in process behind a real listener, a forge that signs the CI's tokens as GitHub does, and a
// project example-project that trusts the workflow of example/project: the job's side of a submission is what a test
// runs, and what it meets is the platform's own.
type world struct {
	*platformtest.Platform
	forge  *oidctest.Provider
	server *httptest.Server
	tap    *tap
	admin  *http.Cookie
	sleeps *waits
}

// newWorld is a world whose forge issues tokens of the claims pushToMain says, as edit changes them.
func newWorld(t *testing.T, edit ...func(*oidctest.CIClaims)) *world {
	t.Helper()
	return newWorldAt(t, "", edit...)
}

// newWorldAt is newWorld for a platform whose public URL is written with the host it names, which is platformtest.PublicHost
// where it names none.
func newWorldAt(t *testing.T, host string, edit ...func(*oidctest.CIClaims)) *world {
	t.Helper()
	forgeServer := httptest.NewUnstartedServer(nil)
	claims := pushToMain
	for _, e := range edit {
		e(&claims)
	}
	forge, err := oidctest.NewProvider("http://"+forgeServer.Listener.Addr().String(), oidctest.Options{
		ClientID: "ci-forge", ClientSecret: "ci-forge-secret", RedirectURI: publicURL + "/auth/callback",
		Users:          []oidctest.User{{Subject: "unused", Name: "Unused", Email: "unused@example.com"}},
		CIRequestToken: requestToken, CIDefaults: claims,
	})
	if err != nil {
		forgeServer.Close()
		t.Fatal(err)
	}
	forgeServer.Config.Handler = forge.Handler()
	forgeServer.Start()
	t.Cleanup(forgeServer.Close)

	p := platformtest.New(t, platformtest.Options{CI: config.CI{Issuers: []string{forge.URL()}}, PublicHost: host})
	w := &world{Platform: p, forge: forge, sleeps: &waits{}}
	w.admin, _ = p.SignIn("ada", authz.Admin)
	p.AddProject(project)
	binding, err := json.Marshal(map[string]any{
		"issuer": forge.URL(), "repository": "example/project", "repositoryId": 74, "ownerId": 65,
		"workflow": workflowPath, "events": []string{"push", "pull_request"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := p.Do(http.MethodPut, "/v1/projects/"+project+"/trust-bindings/ci", w.admin, string(binding)); rec.Code != http.StatusCreated {
		t.Fatalf("adding the binding answered %d %q, want 201", rec.Code, rec.Body)
	}
	w.tap = &tap{next: p.Handler}
	w.server = httptest.NewServer(w.tap)
	t.Cleanup(w.server.Close)
	return w
}

// env is the environment of a GitHub Actions job that holds id-token: write at this forge.
func (w *world) env(extra ...string) map[string]string {
	env := map[string]string{
		"ACTIONS_ID_TOKEN_REQUEST_URL":   w.forge.URL() + "/actions/token?api-version=2.0",
		"ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken,
	}
	for i := 0; i+1 < len(extra); i += 2 {
		env[extra[i]] = extra[i+1]
	}
	return env
}

// submit runs the runner at the platform's public address, which the route sends to the listener.
func (w *world) submit(t *testing.T, env map[string]string, file string, more ...string) outcome {
	t.Helper()
	deps := runner.Deps{
		Client: &http.Client{Transport: route{host: platformtest.PublicHost, addr: w.server.Listener.Addr().String(), next: http.DefaultTransport}},
		Sleep:  w.sleeps.sleep, Version: "1.2.3",
	}
	args := append([]string{"--url", publicURL, "--project", project}, append(more, file)...)
	return submit(t, env, deps, args...)
}

// runs is how many runs the platform holds.
func (w *world) runs() int {
	var n int
	w.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, "select count(*) from runs") })
	return n
}

// theResult is a quorum result of the ingest's fixtures.
func theResult(name string) string {
	return filepath.Join("..", "ingest", "testdata", "results", name+".json")
}

const runAddress = "  " + publicURL + "/projects/" + project + "/runs/1\n"

func TestSubmitThroughTheExchangePrintsTheRunLines(t *testing.T) {
	w := newWorld(t)

	got := w.submit(t, w.env(), theResult("minimal"))

	want := "submitted run #1 of example-project: range 1111111...3333333, quorum 0.18.0, a full result\n" +
		"  code-review: 1 kept (new) · no gap\n" + runAddress
	if got.code != runner.ExitDone || got.stdout != want || got.stderr != "" {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", got.code, got.stdout, got.stderr, want)
	}
	rec := w.Do(http.MethodGet, "/v1/projects/"+project+"/runs/1", w.admin, "")
	var run struct {
		Provenance string         `json:"provenance"`
		Claims     map[string]any `json:"claims"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("reading run 1 answered %d %q: %v", rec.Code, rec.Body, err)
	}
	if run.Provenance != "ci" || run.Claims["repository"] != "example/project" {
		t.Errorf("the run is %v, want one of provenance ci with the job's claims", run)
	}
	if n := len(w.forge.Issued()); n != 1 {
		t.Errorf("the forge issued %d tokens, want 1", n)
	}
}

// An operator may write the public URL in any spelling the Host check reads as one address, and the platform answers, and
// compares the audience with, the one origin form the runner turns --url into: the host in lower case and no :443 on https.
func TestAPublicURLInAnotherSpellingIsTheAddressTheRunnerSubmitsThrough(t *testing.T) {
	w := newWorldAt(t, "Platform.Example.com:443")
	rec := w.Do(http.MethodGet, "/v1/projects/"+project+"/trust-bindings", w.admin, "")
	var listed struct {
		SubmitURL string `json:"submitURL"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listed); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("reading the bindings answered %d %q: %v", rec.Code, rec.Body, err)
	}
	if listed.SubmitURL != publicURL {
		t.Fatalf("the platform says to submit to %q, want %q: the origin form of Platform.Example.com:443", listed.SubmitURL, publicURL)
	}

	got := w.submit(t, w.env(), theResult("minimal"), "--url", listed.SubmitURL)

	if got.code != runner.ExitDone || got.stderr != "" || !strings.HasPrefix(got.stdout, "submitted run #1 of example-project") {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0 and a submitted run", got.code, got.stdout, got.stderr)
	}
	if n := w.runs(); n != 1 {
		t.Errorf("the platform holds %d runs, want the one submitted", n)
	}
}

func TestTheLinesOfEachKindOfResultAreTheDesigns(t *testing.T) {
	for _, tc := range []struct {
		name, file, want string
	}{
		{"a public view", "public-view", "submitted run #1 of example-project: range 1111111...3333333, quorum 0.18.0, a public view\n" +
			"  code-review: 1 kept (new) · no gap\n" + runAddress},
		// The platform sends the profiles in the order of its own: by id.
		{"a result that lists a gap, over six profiles", "all-profiles", "submitted run #1 of example-project: range 1111111...3333333, quorum 0.18.0, a full result\n" +
			"  best-practices: 1 kept (new) · code-review: 1 kept (new) · performance: 1 kept (new) · security: 1 kept (new) · " +
			"security-strict: 1 kept (new) · team-style: 1 kept (new) · 1 gap\n" + runAddress},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)

			got := w.submit(t, w.env(), theResult(tc.file))

			if got.code != runner.ExitDone || got.stdout != tc.want || got.stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", got.code, got.stdout, got.stderr, tc.want)
			}
		})
	}
}

func TestARefusalExitsTwoWithTheProblemsTitle(t *testing.T) {
	// The binding is of repository 74, and the forge's token is of 75: no binding accepts it.
	w := newWorld(t, func(c *oidctest.CIClaims) { c.RepositoryID = 75 })

	got := w.submit(t, w.env(), theResult("minimal"))

	want := "refused: No trust binding of the project named accepts the CI token's claims.\n"
	if got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	if n := w.runs(); n != 0 {
		t.Errorf("the platform holds %d runs after a refusal, want none", n)
	}
	if len(w.sleeps.got()) != 0 {
		t.Errorf("the runner waited %v before giving up on a refusal, want no wait", w.sleeps.got())
	}
}

func TestAnArchivedProjectRefusesTheSubmissionAfterTheExchange(t *testing.T) {
	w := newWorld(t)
	if rec := w.Do(http.MethodPost, "/v1/projects/"+project+"/archive", w.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q, want 200", rec.Code, rec.Body)
	}

	got := w.submit(t, w.env(), theResult("minimal"))

	want := "refused: example-project is archived: it takes no new result.\n"
	if got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	if n := len(w.tap.submitTokens()); n != 1 {
		t.Errorf("%d submit tokens were given, want the exchange to have succeeded (the upload is what refuses)", n)
	}
}

func TestAResultThePlatformRefusesIsExitTwoWithItsTitle(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(file, []byte("this is not json"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.submit(t, w.env(), file)

	if want := "refused: The file is not JSON.\n"; got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
}

func TestAStoredUnreadResultExitsZero(t *testing.T) {
	w := newWorld(t)
	first, last := w.Contracts.Range()

	got := w.submit(t, w.env(), theResult("newer"))

	want := "stored run #1 of example-project, not read: quorum 9.0.0 is newer than this platform, which reads " +
		contracts.Span(first, last) + ". It is read once the platform is updated.\n" + runAddress
	if got.code != runner.ExitDone || got.stdout != want || got.stderr != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", got.code, got.stdout, got.stderr, want)
	}
	if n := w.runs(); n != 1 {
		t.Errorf("the platform holds %d runs, want the one stored", n)
	}
}

func TestAnEmptyFileIsRefusedByThePlatformAsAProblem(t *testing.T) {
	w := newWorld(t)
	file := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.submit(t, w.env(), file)

	// The platform reads the file's length off the request, and a file with no bytes is a body of length zero: it
	// answers a problem, and the runner prints its title as a refusal, as it would of any file the platform does not take.
	if got.code != runner.ExitRefused || !strings.HasPrefix(got.stderr, "refused: ") || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and a refusal", got.code, got.stdout, got.stderr)
	}
	if n := w.runs(); n != 0 {
		t.Errorf("the platform holds %d runs after an empty file, want none", n)
	}
}

func TestTheSlugTheRunnerTakesIsTheOneProjectsAreGiven(t *testing.T) {
	// The runner links the standard library alone, so it holds a copy of the pattern the platform's own routes hold a
	// slug to, which a struct tag cannot share. The two are held to the same slugs: each is added as a project, which
	// asks the platform's pattern, and named to the command, which asks the copy.
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	file := filepath.Join(t.TempDir(), "result.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		slug string
		ok   bool
	}{
		{"a", true}, {"ab", true}, {"a-b", true}, {"a--b", true}, {"a.b_c", true}, {"9", true}, {"0a", true},
		{strings.Repeat("a", 64), true}, {strings.Repeat("a", 65), false}, {"", false}, {"-a", false}, {"a-", false},
		{".a", false}, {"a.", false}, {"_a", false}, {"a_", false}, {"A", false}, {"aB", false}, {"a b", false},
		{"a/b", false}, {"a\n", false}, {"é", false}, {"a%", false}, {"..", false}, {"a/../b", false},
	} {
		body, err := json.Marshal(map[string]string{"repository": "https://github.com/example/project", "name": "A project", "slug": tc.slug})
		if err != nil {
			t.Fatal(err)
		}
		given := p.Do(http.MethodPost, "/v1/projects", admin, string(body)).Code == http.StatusCreated

		// With no CI token the command ends in the refusal that says so, once the line has passed: a slug the command
		// does not take is refused before it.
		got := submit(t, map[string]string{}, runner.Deps{}, "--url", publicURL, "--project", tc.slug, file)
		taken := !strings.Contains(got.stderr, "--project is no project's slug") && !strings.Contains(got.stderr, "--project is needed")

		if given != tc.ok || taken != tc.ok {
			t.Errorf("the slug %q: given to a project %v, taken by the command %v (%q), want both %v", tc.slug, given, taken, got.stderr, tc.ok)
		}
	}
}

func TestTheSameResultTwiceExitsZeroAsTheSameRun(t *testing.T) {
	w := newWorld(t)
	first := w.submit(t, w.env(), theResult("minimal"))

	again := w.submit(t, w.env(), theResult("minimal"))

	want := "already submitted: run #1 of example-project holds these exact bytes\n" + runAddress
	if first.code != runner.ExitDone || again.code != runner.ExitDone || again.stdout != want || again.stderr != "" {
		t.Errorf("exits %d and %d, stdout %q, stderr %q, want 0 twice and %q the second time", first.code, again.code, again.stdout, again.stderr, want)
	}
	if n := w.runs(); n != 1 {
		t.Errorf("the platform holds %d runs, want 1", n)
	}
	if n := len(w.forge.Issued()); n != 2 {
		t.Errorf("the forge issued %d tokens, want one for each submission", n)
	}
}

func TestAServerTextIsPrintedInert(t *testing.T) {
	w := newWorld(t)
	rlo, esc := string(rune(0x202E)), string(rune(0x1b))
	// A project's name refuses a control character at the API, so the platform that holds a hostile one holds it by
	// what was written behind the API's back: a database restored, a name written before the rule.
	w.AsOwner(func(o platformtest.Owner) {
		o.Exec("update projects set name = $1 where slug = $2", "pay"+rlo+"ments"+esc+"[2J", project)
	})

	got := w.submit(t, w.env(), theResult("minimal"))

	want := "submitted run #1 of pay<U+202E>ments<U+001B>[2J: range 1111111...3333333, quorum 0.18.0, a full result\n" +
		"  code-review: 1 kept (new) · no gap\n" + runAddress
	if got.code != runner.ExitDone || got.stdout != want {
		t.Errorf("exit %d, stdout %q, want 0 and %q", got.code, got.stdout, want)
	}
	if strings.ContainsAny(got.stdout+got.stderr, rlo+esc) {
		t.Errorf("an override or an escape reached the output raw: %q %q", got.stdout, got.stderr)
	}
}

func TestNoTokenIsPrinted(t *testing.T) {
	for _, tc := range []struct {
		name   string
		edit   []func(*oidctest.CIClaims)
		setup  func(t *testing.T, w *world)
		file   string
		code   int
		tokens int // the submit tokens the platform gives in the run
	}{
		{"a result submitted", nil, nil, theResult("minimal"), runner.ExitDone, 1},
		{"a duplicate", nil, func(t *testing.T, w *world) {
			if got := w.submit(t, w.env(), theResult("minimal")); got.code != runner.ExitDone {
				t.Fatalf("the first submission exited %d: %q", got.code, got.stderr)
			}
		}, theResult("minimal"), runner.ExitDone, 2},
		{"a refusal of the token service", []func(*oidctest.CIClaims){func(c *oidctest.CIClaims) { c.RepositoryID = 75 }}, nil,
			theResult("minimal"), runner.ExitRefused, 0},
		{"a refusal of the upload", nil, func(t *testing.T, w *world) {
			if rec := w.Do(http.MethodPost, "/v1/projects/"+project+"/archive", w.admin, ""); rec.Code != http.StatusOK {
				t.Fatalf("archiving answered %d", rec.Code)
			}
		}, theResult("minimal"), runner.ExitRefused, 1},
		{"a token service that is down", nil, func(_ *testing.T, w *world) {
			w.tap.beforeToken = func(rw http.ResponseWriter, _ int) bool {
				writeProblem(rw, http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.")
				return true
			}
		}, theResult("minimal"), runner.ExitCouldNot, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t, tc.edit...)
			if tc.setup != nil {
				tc.setup(t, w)
			}
			summary := filepath.Join(t.TempDir(), "summary.md")
			if err := os.WriteFile(summary, nil, 0o600); err != nil {
				t.Fatal(err)
			}

			got := w.submit(t, w.env("GITHUB_STEP_SUMMARY", summary), tc.file)

			if got.code != tc.code {
				t.Fatalf("exit %d, stdout %q, stderr %q, want %d", got.code, got.stdout, got.stderr, tc.code)
			}
			// The three secrets a job holds: the request token it asks the forge with, every CI token the forge signed,
			// and every submit token the platform gave.
			secrets := append([]string{requestToken}, w.forge.Issued()...)
			secrets = append(secrets, w.tap.submitTokens()...)
			if len(w.tap.submitTokens()) != tc.tokens {
				t.Fatalf("the platform gave %d submit tokens, want %d: the test would search for fewer secrets than it means to", len(w.tap.submitTokens()), tc.tokens)
			}
			if len(w.forge.Issued()) == 0 {
				t.Fatal("the forge issued no token, so the test would search for the request token alone")
			}
			printed := got.stdout + "\x00" + got.stderr + "\x00" + readFile(t, summary)
			for _, secret := range secrets {
				if secret == "" || len(secret) < 20 {
					t.Fatalf("a secret of the test is %q, too short to be searched for", secret)
				}
				if strings.Contains(printed, secret) {
					t.Errorf("a token reached the output: %q", secret)
				}
			}
			for _, fragment := range []string{"qps_", "eyJ", "Bearer "} {
				if strings.Contains(printed, fragment) {
					t.Errorf("the output holds %q, which only a token or a header carries: %q", fragment, printed)
				}
			}
		})
	}
}

func TestTheStepSummaryGetsOneLine(t *testing.T) {
	w := newWorld(t)
	summary := filepath.Join(t.TempDir(), "summary.md")
	if err := os.WriteFile(summary, []byte("## Quorum\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.submit(t, w.env("GITHUB_STEP_SUMMARY", summary), theResult("minimal"))

	if got.code != runner.ExitDone || got.stderr != "" {
		t.Fatalf("exit %d, stderr %q, want 0 and nothing", got.code, got.stderr)
	}
	want := "## Quorum\nsubmitted to the platform as run #1: " + publicURL + "/projects/" + project + "/runs/1\n"
	if content := readFile(t, summary); content != want {
		t.Errorf("the step summary is %q, want %q", content, want)
	}
}

func TestRetriesAskANewCIToken(t *testing.T) {
	w := newWorld(t)
	w.tap.beforeToken = func(rw http.ResponseWriter, n int) bool {
		if n > 1 {
			return false
		}
		writeProblem(rw, http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.")
		return true
	}

	got := w.submit(t, w.env(), theResult("minimal"))

	if got.code != runner.ExitDone || !strings.HasPrefix(got.stdout, "submitted run #1 of example-project: ") {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0 and the run's lines", got.code, got.stdout, got.stderr)
	}
	if n := len(w.forge.Issued()); n != 2 {
		t.Errorf("the forge issued %d tokens, want 2: a CI token is exchanged once, so the retry asks for a new one", n)
	}
	if waited := w.sleeps.got(); len(waited) != 1 || waited[0] != 5*time.Second {
		t.Errorf("the runner waited %v, want 5s once", waited)
	}
	var tokens int
	w.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&tokens}, "select count(*) from submit_tokens") })
	if tokens != 1 {
		t.Errorf("the platform holds %d submit tokens, want the second exchange's alone", tokens)
	}
}

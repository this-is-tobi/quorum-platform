package runner_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

const (
	devicePath = "/projects/" + project + "/device"
	// waitingLine is the line the terminal shows second, as Decision 16 writes it.
	waitingLine = "waiting for you to allow it there (the code expires in 10 minutes)\n"
)

var shownCode = regexp.MustCompile(`enter ([BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4})\n`)

// terminalWorld is the platform in process behind a real listener, a person who may allow a code (a triager) and a clock the
// test moves: the terminal's side of a device sign-in is what a test runs, and what it meets is the platform's own.
type terminalWorld struct {
	*platformtest.Platform
	clock  *platformtest.Clock
	server *httptest.Server
	tap    *tap
	person *http.Cookie
	sleeps *waits
}

func newTerminalWorld(t *testing.T) *terminalWorld {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	p.AddProject(project)
	w := &terminalWorld{Platform: p, clock: clock, sleeps: &waits{}, tap: &tap{next: p.Handler}}
	w.person, _ = p.SignIn("tia", authz.Triager)
	w.server = httptest.NewServer(w.tap)
	t.Cleanup(w.server.Close)
	return w
}

// decide is what the person does on the project's page: choose Allow or Deny for the code the terminal shows.
func (w *terminalWorld) decide(t *testing.T, code, decision string) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"userCode": code, "decision": decision})
	if err != nil {
		t.Fatal(err)
	}
	if rec := w.Do(http.MethodPost, "/v1/projects/"+project+"/device-sign-ins", w.person, string(body)); rec.Code != http.StatusOK {
		t.Fatalf("%s of %s answered %d %q, want 200", decision, code, rec.Code, rec.Body)
	}
}

// atTheTerminal is what a person's terminal does: a wait is the person's time to read the screen, and the test moves the
// platform's clock by it, as time would have. beforeWait is told, at each wait, which wait it is (from 1) and what the terminal
// has shown so far.
func (w *terminalWorld) atTheTerminal(t *testing.T, stderr *bytes.Buffer, beforeWait func(n int, shown string)) runner.Deps {
	t.Helper()
	n := 0
	return runner.Deps{
		Client:   &http.Client{Transport: route{host: platformtest.PublicHost, addr: w.server.Listener.Addr().String(), next: http.DefaultTransport}},
		Terminal: func() bool { return true },
		Clock:    w.clock.Now,
		Version:  "1.2.3",
		Sleep: func(ctx context.Context, d time.Duration) error {
			n++
			if beforeWait != nil {
				beforeWait(n, stderr.String())
			}
			w.clock.Advance(d)
			return w.sleeps.sleep(ctx, d)
		},
	}
}

// run is `quorum-runner submit` at a terminal, with no CI token, as the person of the world.
func (w *terminalWorld) run(t *testing.T, env map[string]string, beforeWait func(n int, shown string), more ...string) outcome {
	t.Helper()
	var stdout, stderr bytes.Buffer
	deps := w.atTheTerminal(t, &stderr, beforeWait)
	args := append([]string{"submit", "--url", publicURL, "--project", project}, append(more, theResult("minimal"))...)
	code := runner.Main(t.Context(), args, lookup(env), &stdout, &stderr, deps)
	got := outcome{code: code, stdout: stdout.String(), stderr: stderr.String()}
	for _, secret := range w.tap.secrets() {
		if strings.Contains(got.stdout, secret) || strings.Contains(got.stderr, secret) {
			t.Errorf("the command printed a token or a device code the platform gave: stdout %q, stderr %q", got.stdout, got.stderr)
		}
	}
	return got
}

// allowTheFirstTime is the person who reads the code from the terminal's screen and allows it, at the terminal's first wait.
func (w *terminalWorld) allowTheFirstTime(t *testing.T, decision string) func(int, string) {
	return func(n int, shown string) {
		if n != 1 {
			return
		}
		found := shownCode.FindStringSubmatch(shown)
		if found == nil {
			t.Errorf("the terminal showed no code before its first wait: %q", shown)
			return
		}
		w.decide(t, found[1], decision)
	}
}

func (w *terminalWorld) shownLines(t *testing.T, stderr string) string {
	t.Helper()
	found := shownCode.FindStringSubmatch(stderr)
	if found == nil {
		t.Fatalf("the terminal showed no code: %q", stderr)
	}
	return "to submit as yourself, open " + publicURL + devicePath + " and enter " + found[1] + "\n" + waitingLine
}

func TestATerminalSubmitsAfterAPersonAllowsIt(t *testing.T) {
	w := newTerminalWorld(t)

	got := w.run(t, nil, w.allowTheFirstTime(t, "allow"))

	// Decision 16's lines: the address of the page and the code on the first, and the wait on the second, in the platform's own words.
	wantErr := w.shownLines(t, got.stderr)
	want := "submitted run #1 of example-project: range 1111111...3333333, quorum 0.18.0, a full result\n" +
		"  code-review: 1 kept (new) · no gap\n" + runAddress
	if got.code != runner.ExitDone || got.stderr != wantErr || got.stdout != want {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0, %q and %q", got.code, got.stdout, got.stderr, want, wantErr)
	}
	// The run is the person's: an upload, by the one who allowed the code.
	rec := w.Do(http.MethodGet, "/v1/projects/"+project+"/runs/1", w.person, "")
	var run struct {
		Provenance string `json:"provenance"`
		UploadedBy string `json:"uploadedBy"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &run); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("reading run 1 answered %d %q: %v", rec.Code, rec.Body, err)
	}
	if run.Provenance != "upload" || run.UploadedBy != "Tia" {
		t.Errorf("the run is %+v, want an upload by Tia, who allowed the code", run)
	}
	if waited := w.sleeps.got(); len(waited) != 1 || waited[0] != 5*time.Second {
		t.Errorf("the terminal waited %v, want once, the 5 seconds the platform asked", waited)
	}
	if n := w.tap.requested(http.MethodPost, "/auth/device"); n != 1 {
		t.Errorf("the terminal began %d sign-ins, want 1", n)
	}
}

func TestADeniedSignInExitsTwo(t *testing.T) {
	w := newTerminalWorld(t)

	got := w.run(t, nil, w.allowTheFirstTime(t, "deny"))

	want := w.shownLines(t, got.stderr) + "refused: the sign-in was denied at the platform\n"
	if got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	var runs int
	w.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&runs}, "select count(*) from runs") })
	if runs != 0 {
		t.Errorf("the platform holds %d runs after a denial, want none", runs)
	}
	if n := w.tap.requested(http.MethodPost, "/v1/projects/"+project+"/runs"); n != 0 {
		t.Errorf("%d uploads were made after a denial, want none", n)
	}
}

func TestAnExpiredCodeExitsOne(t *testing.T) {
	w := newTerminalWorld(t)
	// No one allows it, and the person comes back after the code's ten minutes.
	late := func(n int, _ string) {
		if n == 1 {
			w.clock.Advance(10 * time.Minute)
		}
	}

	got := w.run(t, nil, late)

	want := w.shownLines(t, got.stderr) + "could not submit: the code expired before it was allowed\n"
	if got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
}

func TestACIJobNeverWaitsForAPerson(t *testing.T) {
	file := resultFile(t, "{}")
	for _, tc := range []struct {
		name     string
		env      map[string]string
		terminal bool
	}{
		{"CI is set at a terminal", map[string]string{"CI": "true"}, true},
		{"CI is set and no terminal is there", map[string]string{"CI": "true"}, false},
		{"no CI variable and no terminal", map[string]string{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			deps := runner.Deps{Terminal: func() bool { return tc.terminal }, Sleep: (&waits{}).sleep}

			got := submit(t, tc.env, deps, s.args(file)...)

			if got.code != runner.ExitRefused || got.stdout != "" || got.stderr != noCITokenLine {
				t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, noCITokenLine)
			}
			if n := len(s.requests("start")) + len(s.requests("exchange")) + len(s.requests("upload")); n != 0 {
				t.Errorf("%d requests were made, want none: a CI job never asks a person", n)
			}
		})
	}
}

// A job's CI token is used whatever the terminal says: the device sign-in is for what has no token.
func TestACITokenIsExchangedAtATerminalToo(t *testing.T) {
	s := newScript(t)
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

	got := submit(t, s.env(), deps, s.args(theResult("minimal"))...)

	if got.code != runner.ExitDone || got.stderr != "" {
		t.Errorf("exit %d, stderr %q, want 0 and nothing", got.code, got.stderr)
	}
	if n := len(s.requests("start")); n != 0 {
		t.Errorf("%d device sign-ins were begun, want none beside a CI token", n)
	}
	if n := len(s.requests("exchange")); n != 1 {
		t.Errorf("%d exchanges were made, want the one of the CI token", n)
	}
}

// What the person reads is checked before they are asked for anything: a file that cannot be read is found before a code is shown.
func TestAFileThatCannotBeReadBeginsNoSignIn(t *testing.T) {
	s := newScript(t)
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}
	missing := resultFile(t, "") + ".missing"

	got := submit(t, nil, deps, s.args(missing)...)

	want := "could not submit: " + missing + " cannot be read\n"
	if got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	if n := len(s.requests("start")); n != 0 {
		t.Errorf("%d device sign-ins were begun, want none", n)
	}
}

// The platform does not say to a terminal that no one signed in from that a project does not exist: the page it sends the person
// to does, and the terminal waits as it would for any project, until the code ends.
func TestAProjectThePlatformDoesNotKnowIsSaidOnItsPageAndNotAtTheTerminal(t *testing.T) {
	w := newTerminalWorld(t)
	late := func(n int, _ string) {
		if n == 1 {
			w.clock.Advance(10 * time.Minute)
		}
	}

	// A later --project is the one the flags keep.
	got := w.run(t, nil, late, "--project", "no-such-project")

	shown := strings.Replace(w.shownLines(t, got.stderr), "/projects/"+project+"/", "/projects/no-such-project/", 1)
	if want := shown + "could not submit: the code expired before it was allowed\n"; got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
}

// The wait for a person is the code's own ten minutes, and --timeout bounds the rest: a person who takes longer than the default
// 5 minutes, or than the timeout they gave, still allows the code in time. The test reads the deadline of the context the
// terminal waits under, at each wait, through the Sleep seam: it is about the code's life away, which the start said was 10
// minutes, and not --timeout away. No real time passes, and no timeout is short enough to flake.
func TestTheWaitForAPersonIsNotCutByTheTimeout(t *testing.T) {
	w := newTerminalWorld(t)
	var stderr bytes.Buffer
	deps := w.atTheTerminal(t, &stderr, w.allowTheFirstTime(t, "allow"))
	allow := deps.Sleep
	var waits int
	deps.Sleep = func(ctx context.Context, d time.Duration) error {
		waits++
		deadline, bounded := ctx.Deadline()
		if left := time.Until(deadline); !bounded || left < 9*time.Minute || left > 10*time.Minute {
			t.Errorf("wait %d is under a deadline %v away (set: %t), want about 10 minutes, the code's life, and not the 5 of the default --timeout",
				waits, left, bounded)
		}
		return allow(ctx, d)
	}
	var stdout bytes.Buffer

	code := runner.Main(t.Context(), []string{"submit", "--url", publicURL, "--project", project, theResult("minimal")},
		lookup(nil), &stdout, &stderr, deps)

	if code != runner.ExitDone || !strings.HasPrefix(stdout.String(), "submitted run #1 of example-project") {
		t.Errorf("exit %d, stdout %q, stderr %q, want 0 and a submitted run", code, stdout.String(), stderr.String())
	}
	if waits == 0 {
		t.Error("the terminal never waited, so that no deadline was read")
	}
}

// bidiOverride is U+202E, the character that reverses the text after it, which a line the platform wrote must not carry to a screen.
var bidiOverride = string(rune(0x202E))

// What the platform wrote is drawn inert, the address and the code among it.
func TestWhatThePlatformWroteIsPrintedInert(t *testing.T) {
	s := newScript(t)
	s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeJSON(w, http.StatusOK, map[string]any{
			"device_code": theDeviceCode, "user_code": "WD\x1b[2JJB-MJ" + bidiOverride + "HT", "expires_in": 600, "interval": 5,
			"verification_uri": s.plat.URL + devicePath + "\n::error::pwned",
		})
	}
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { denied(w) }
	var stderr bytes.Buffer
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

	code := runner.Main(t.Context(), append([]string{"submit"}, s.args(theResult("minimal"))...), lookup(nil), new(bytes.Buffer), &stderr, deps)

	lines := strings.Split(strings.TrimSuffix(stderr.String(), "\n"), "\n")
	if code != runner.ExitRefused || len(lines) != 3 {
		t.Fatalf("exit %d with %d lines %q, want 2 and the two lines of the sign-in and the refusal", code, len(lines), stderr.String())
	}
	if strings.ContainsAny(stderr.String(), "\x1b"+bidiOverride) || strings.Contains(lines[0], "\n") || strings.HasPrefix(lines[1], "::error") {
		t.Errorf("the lines %q hold an escape, a bidi override or a line the platform made: a workflow command or a screen's control", lines)
	}
}

// RFC 8628 section 3.5: authorization_pending is asked again after the interval, slow_down adds 5 seconds to it for every poll after.
func TestThePollFollowsRFC8628(t *testing.T) {
	s := newScript(t)
	answers := []func(w http.ResponseWriter){pending, slowDown, pending, granted}
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, n int) { answers[n-1](w) }
	waited := &waits{}
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: waited.sleep}

	got := submit(t, nil, deps, s.args(theResult("minimal"))...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0", got.code, got.stdout, got.stderr)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 10 * time.Second, 10 * time.Second}
	if !equal(waited.got(), want) {
		t.Errorf("the terminal waited %v, want %v: the interval, then 5 seconds more after slow_down", waited.got(), want)
	}
	polls := s.requests("exchange")
	if len(polls) != 4 {
		t.Fatalf("%d polls were made, want 4", len(polls))
	}
	for _, poll := range polls {
		if poll.form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:device_code" || poll.form.Get("device_code") != theDeviceCode ||
			poll.form.Get("client_id") != "quorum-runner" || poll.header.Get("X-Quorum-Platform") != "1" {
			t.Errorf("a poll is %v with %v, want RFC 8628 section 3.4's form and the platform's header", poll.form, poll.header)
		}
	}
	if up := s.requests("upload"); len(up) != 1 || up[0].header.Get("Authorization") != "Bearer "+theSubmitToken {
		t.Errorf("the upload is %v, want one with the token the poll gave", up)
	}
	if start := s.requests("start"); len(start) != 1 ||
		start[0].form.Get("client_id") != "quorum-runner" || start[0].form.Get("resource") != s.plat.URL+"/v1/projects/"+project {
		t.Errorf("the start is %v, want the client and the project's resource", start)
	}
}

func TestThePollsOtherAnswersAreTheCommandsExits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		answer func(w http.ResponseWriter)
		code   int
		line   string
	}{
		{"a refusal that is none of the device grant's", func(w http.ResponseWriter) {
			writeProblem(w, http.StatusBadRequest, "token.invalid-grant", "The device code is unknown or was used already.")
		}, runner.ExitRefused, "refused: The device code is unknown or was used already.\n"},
		{"a platform that fails", func(w http.ResponseWriter) { w.WriteHeader(http.StatusServiceUnavailable) },
			runner.ExitCouldNot, "could not submit: the platform answered 503\n"},
		{"a platform that is throttled", func(w http.ResponseWriter) { w.WriteHeader(http.StatusTooManyRequests) },
			runner.ExitCouldNot, "could not submit: the platform answered 429\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { tc.answer(w) }
			waited := &waits{}
			deps := runner.Deps{Terminal: func() bool { return true }, Sleep: waited.sleep}

			got := submit(t, nil, deps, s.args(theResult("minimal"))...)

			want := "to submit as yourself, open " + s.plat.URL + devicePath + " and enter WDJB-MJHT\n" + waitingLine + tc.line
			if got.code != tc.code || got.stderr != want || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want %d, nothing and %q", got.code, got.stdout, got.stderr, tc.code, want)
			}
		})
	}
}

// A poll that failed in a way another may mend is made again, Decision 12's way: three tries, the waits of the server or 5 and 10 seconds.
func TestAPollThatFailsIsRetriedAsEveryRequestIs(t *testing.T) {
	s := newScript(t)
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, n int) {
		switch n {
		case 1:
			w.WriteHeader(http.StatusBadGateway)
		case 2:
			w.Header().Set("Retry-After", "7")
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			granted(w)
		}
	}
	waited := &waits{}
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: waited.sleep}

	got := submit(t, nil, deps, s.args(theResult("minimal"))...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0", got.code, got.stdout, got.stderr)
	}
	want := []time.Duration{5 * time.Second, 5 * time.Second, 7 * time.Second}
	if !equal(waited.got(), want) {
		t.Errorf("the terminal waited %v, want %v: the interval, then the retries' waits", waited.got(), want)
	}
}

// A start the platform cannot answer is the platform not answering, with the platform's address and nothing of the sign-in.
func TestAStartThatFailsIsCouldNot(t *testing.T) {
	s := newScript(t)
	s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { w.WriteHeader(http.StatusBadGateway) }
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

	got := submit(t, nil, deps, s.args(theResult("minimal"))...)

	want := "could not submit: the platform answered 502\n"
	if got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	if n := len(s.requests("start")); n != 3 {
		t.Errorf("%d starts were made, want the three tries of every request", n)
	}
}

// A start whose answer cannot be read, or that gives a code a person could not type or a terminal could not poll with, begins nothing.
func TestAStartThatCannotBeReadIsCouldNot(t *testing.T) {
	for name, body := range map[string]any{
		"no device code":             map[string]any{"user_code": "WDJB-MJHT", "verification_uri": "https://platform.example.com/x", "expires_in": 600, "interval": 5},
		"a device code with a space": map[string]any{"device_code": "two words", "user_code": "WDJB-MJHT", "verification_uri": "https://platform.example.com/x", "expires_in": 600},
		"no user code":               map[string]any{"device_code": theDeviceCode, "verification_uri": "https://platform.example.com/x", "expires_in": 600},
		"no address":                 map[string]any{"device_code": theDeviceCode, "user_code": "WDJB-MJHT", "expires_in": 600},
		"no life":                    map[string]any{"device_code": theDeviceCode, "user_code": "WDJB-MJHT", "verification_uri": "https://platform.example.com/x"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScript(t)
			s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { writeJSON(w, http.StatusOK, body) }
			deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

			got := submit(t, nil, deps, s.args(theResult("minimal"))...)

			want := "could not submit: the platform's answer could not be read\n"
			if got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
			}
		})
	}
}

// A platform that gives no interval is waited for at RFC 8628's 5 seconds, and one that gives a very long one is not waited
// for for longer than the command waits for anything.
func TestTheIntervalIsFiveSecondsByDefaultAndAtMostAMinute(t *testing.T) {
	for _, tc := range []struct {
		name     string
		interval any
		want     time.Duration
	}{
		{"none", nil, 5 * time.Second},
		{"zero", 0, 5 * time.Second},
		{"a day", 86400, time.Minute},
		{"12 seconds", 12, 12 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				body := s.started()
				if tc.interval == nil {
					delete(body, "interval")
				} else {
					body["interval"] = tc.interval
				}
				writeJSON(w, http.StatusOK, body)
			}
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, n int) {
				if n == 1 {
					pending(w)
					return
				}
				granted(w)
			}
			waited := &waits{}
			deps := runner.Deps{Terminal: func() bool { return true }, Sleep: waited.sleep}

			got := submit(t, nil, deps, s.args(theResult("minimal"))...)

			if got.code != runner.ExitDone || !equal(waited.got(), []time.Duration{tc.want, tc.want}) {
				t.Errorf("exit %d, waits %v, want 0 and two waits of %v", got.code, waited.got(), tc.want)
			}
		})
	}
}

// The code's life is what the sign-in waits for, as the platform tells it, in the words a person reads.
func TestTheCodesLifeIsWrittenAsTheStartSaysIt(t *testing.T) {
	for _, tc := range []struct {
		expiresIn int
		want      string
	}{
		{600, "10 minutes"}, {60, "1 minute"}, {90, "90 seconds"}, {45, "45 seconds"}, {3600, "60 minutes"},
	} {
		t.Run(strconv.Itoa(tc.expiresIn), func(t *testing.T) {
			s := newScript(t)
			s.startAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				body := s.started()
				body["expires_in"] = tc.expiresIn
				writeJSON(w, http.StatusOK, body)
			}
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { granted(w) }
			deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

			got := submit(t, nil, deps, s.args(theResult("minimal"))...)

			if want := "waiting for you to allow it there (the code expires in " + tc.want + ")\n"; !strings.Contains(got.stderr, want) {
				t.Errorf("stderr %q does not hold %q", got.stderr, want)
			}
		})
	}
}

// Ctrl-C while the terminal waits ends the command, and says so.
func TestAnInterruptWhileWaitingForAPersonSaysSo(t *testing.T) {
	s := newScript(t)
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { pending(w) }
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: func(ctx context.Context, _ time.Duration) error {
		cancel()
		return ctx.Err()
	}}
	var stdout, stderr bytes.Buffer

	code := runner.Main(ctx, append([]string{"submit"}, s.args(theResult("minimal"))...), lookup(nil), &stdout, &stderr, deps)

	if want := "could not submit: interrupted\n"; code != runner.ExitCouldNot || !strings.HasSuffix(stderr.String(), want) || stdout.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and a last line %q", code, stdout.String(), stderr.String(), want)
	}
}

// After the token arrives the command's own time is what is left to bound: --timeout counts from there, for the upload.
func TestTheTimeoutBoundsTheSubmissionAfterTheToken(t *testing.T) {
	s := newScript(t)
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { granted(w) }
	s.uploadAnswer = func(w http.ResponseWriter, r *http.Request, _ int) { <-r.Context().Done() }
	deps := runner.Deps{Terminal: func() bool { return true }, Sleep: (&waits{}).sleep}

	got := submit(t, nil, deps, s.args(theResult("minimal"), "--timeout", "300ms")...)

	want := "could not submit: the command took longer than 0.3s\n"
	if got.code != runner.ExitCouldNot || !strings.HasSuffix(got.stderr, want) || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and a last line %q", got.code, got.stdout, got.stderr, want)
	}
}

func pending(w http.ResponseWriter) {
	writeOAuthError(w, "token.authorization-pending", "authorization_pending", "The sign-in waits for a person to allow it.")
}

func slowDown(w http.ResponseWriter) {
	writeOAuthError(w, "token.slow-down", "slow_down", "The terminal asked too often: wait 5 seconds more between asks.")
}

func denied(w http.ResponseWriter) {
	writeOAuthError(w, "token.access-denied", "access_denied", "The sign-in was denied at the platform.")
}

func granted(w http.ResponseWriter) {
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": theSubmitToken, "issued_token_type": "urn:ietf:params:oauth:token-type:access_token",
		"token_type": "Bearer", "expires_in": 600,
	})
}

// writeOAuthError answers as the platform's token service answers RFC 8628's errors: a 400 problem with RFC 6749's error member.
func writeOAuthError(w http.ResponseWriter, code, oauthError, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"type": "about:blank", "title": title, "status": http.StatusBadRequest, "code": code, "error": oauthError, "error_description": title,
	})
}

func equal(got, want []time.Duration) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

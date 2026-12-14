package runner_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/runner"
)

const usage = "usage: quorum-runner submit --url <platform> --project <slug> [--timeout <duration>] <result.json>\n" +
	"       quorum-runner version\n"

func TestTheExitCodesAreDecision12s(t *testing.T) {
	if runner.ExitDone != 0 || runner.ExitCouldNot != 1 || runner.ExitRefused != 2 {
		t.Errorf("the exits are %d, %d and %d, want 0, 1 and 2", runner.ExitDone, runner.ExitCouldNot, runner.ExitRefused)
	}
}

func TestTheCommandLineIsChecked(t *testing.T) {
	file := resultFile(t, "{}")
	loopbackHTTP := "refused: --url must be https, or http on this machine's loopback\n"
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no --url", []string{"--project", project, file}, "refused: --url is needed\n" + usage},
		{"an http address that is no loopback", []string{"--url", "http://platform.example.com", "--project", project, file}, loopbackHTTP},
		{"an address of another scheme", []string{"--url", "ftp://platform.example.com", "--project", project, file}, loopbackHTTP},
		{"a host and no scheme", []string{"--url", "platform.example.com", "--project", project, file}, loopbackHTTP},
		{"an address with a path", []string{"--url", "https://platform.example.com/platform", "--project", project, file}, "refused: --url must be the platform's address alone"},
		{"an address with a query", []string{"--url", "https://platform.example.com/?a=b", "--project", project, file}, "refused: --url must be the platform's address alone"},
		{"an address with a fragment", []string{"--url", "https://platform.example.com/#a", "--project", project, file}, "refused: --url must be the platform's address alone"},
		{"an address with credentials", []string{"--url", "https://user:secret@platform.example.com", "--project", project, file}, "refused: --url must be the platform's address alone"},
		{"an address with no host", []string{"--url", "https://", "--project", project, file}, "refused: --url must be the platform's address alone"},
		{"no --project", []string{"--url", "https://platform.example.com", file}, "refused: --project is needed\n" + usage},
		{"a project that is no slug", []string{"--url", "https://platform.example.com", "--project", "Example Project", file}, "refused: --project is no project's slug"},
		{"a project that climbs out of its path", []string{"--url", "https://platform.example.com", "--project", "../token", file}, "refused: --project is no project's slug"},
		{"no file", []string{"--url", "https://platform.example.com", "--project", project}, "refused: name the one result file to submit\n" + usage},
		{"two files", []string{"--url", "https://platform.example.com", "--project", project, file, file}, "refused: name the one result file to submit\n" + usage},
		{"a timeout of zero", []string{"--url", "https://platform.example.com", "--project", project, "--timeout", "0s", file}, "refused: --timeout must be longer than zero\n" + usage},
		{"a timeout below zero", []string{"--url", "https://platform.example.com", "--project", project, "--timeout", "-5m", file}, "refused: --timeout must be longer than zero\n" + usage},
		{"a timeout that is no duration", []string{"--url", "https://platform.example.com", "--project", project, "--timeout", "soon", file}, "refused: "},
		{"a flag that does not exist", []string{"--url", "https://platform.example.com", "--project", project, "--insecure", file}, "refused: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := submit(t, map[string]string{}, runner.Deps{}, tc.args...)

			if got.code != runner.ExitRefused {
				t.Errorf("exit %d, want 2", got.code)
			}
			if got.stdout != "" {
				t.Errorf("stdout holds %q, want nothing", got.stdout)
			}
			if !strings.HasPrefix(got.stderr, tc.want) {
				t.Errorf("stderr is %q, want it to start with %q", got.stderr, tc.want)
			}
			if !strings.Contains(got.stderr, "usage: quorum-runner submit") {
				t.Errorf("stderr is %q, want the usage after the refusal", got.stderr)
			}
			if strings.Contains(got.stderr, "secret") {
				t.Errorf("stderr is %q, which repeats the address's password", got.stderr)
			}
		})
	}
}

func TestTheAddressIsTheOriginTheAudienceIs(t *testing.T) {
	// The platform compares the audience as text with its own public address, which has no trailing slash and no port
	// https implies, and a host is no matter of case: the command writes the address the same way whatever it was
	// given, and the CI is asked for the audience, the form and the resource of that one origin.
	for _, tc := range []struct{ url, origin string }{
		{"https://platform.example.com", "https://platform.example.com"},
		{"https://platform.example.com/", "https://platform.example.com"},
		{"https://platform.example.com:443", "https://platform.example.com"},
		{"https://platform.example.com:443/", "https://platform.example.com"},
		{"https://platform.example.com:8443/", "https://platform.example.com:8443"},
		{"http://localhost:8080/", "http://localhost:8080"},
		{"http://127.0.0.1:8080", "http://127.0.0.1:8080"},
		{"http://[::1]:8080/", "http://[::1]:8080"},
		{"HTTPS://platform.example.com/", "https://platform.example.com"},
		{"https://Platform.Example.COM/", "https://platform.example.com"},
		{"https://PLATFORM.example.com:8443", "https://platform.example.com:8443"},
		{"http://LOCALHOST:8080/", "http://localhost:8080"},
	} {
		t.Run(tc.url, func(t *testing.T) {
			var audiences []string
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet {
					audiences = append(audiences, r.URL.Query().Get("audience"))
					return answer(http.StatusOK, "application/json", `{"value":"the-ci-token"}`), nil
				}
				if r.URL.Host != strings.TrimPrefix(strings.TrimPrefix(tc.origin, "https://"), "http://") {
					t.Errorf("the exchange went to %s, want the host of %s", r.URL.Host, tc.origin)
				}
				body := readAll(t, r)
				form, _ := url.ParseQuery(body)
				if form.Get("audience") != tc.origin || form.Get("resource") != tc.origin+"/v1/projects/"+project {
					t.Errorf("the form says audience %q and resource %q, want %q and %q", form.Get("audience"), form.Get("resource"),
						tc.origin, tc.origin+"/v1/projects/"+project)
				}
				return answer(http.StatusBadRequest, "application/problem+json", `{"title":"Stop here.","code":"token.no-binding"}`), nil
			})}
			env := map[string]string{
				"ACTIONS_ID_TOKEN_REQUEST_URL": "https://pipelines.example.com/idtoken?api-version=2.0", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken,
			}

			got := submit(t, env, runner.Deps{Client: client}, "--url", tc.url, "--project", project, resultFile(t, "{}"))

			if got.code != runner.ExitRefused || got.stderr != "refused: Stop here.\n" {
				t.Fatalf("exit %d, stderr %q, want the refusal of the scripted platform", got.code, got.stderr)
			}
			if len(audiences) != 1 || audiences[0] != tc.origin {
				t.Errorf("the CI was asked for the audiences %q, want %q", audiences, tc.origin)
			}
		})
	}
}

func TestVersionPrintsTheBuildsVersion(t *testing.T) {
	for _, tc := range []struct {
		name string
		deps runner.Deps
		want string
	}{
		{"a release", runner.Deps{Version: "1.2.3", Commit: "abc1234"}, "quorum-runner 1.2.3 (abc1234)\n"},
		{"a build with no commit", runner.Deps{Version: "1.2.3"}, "quorum-runner 1.2.3\n"},
		{"a build that was told nothing", runner.Deps{}, "quorum-runner dev\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := mainOf(t, nil, tc.deps, "version")
			if got.code != runner.ExitDone || got.stdout != tc.want || got.stderr != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", got.code, got.stdout, got.stderr, tc.want)
			}
		})
	}
}

func TestACommandThatIsNoneIsRefusedWithTheUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"upload"}, {"version", "now"}, {"submit", "--help-me"}} {
		got := mainOf(t, nil, runner.Deps{}, args...)
		if got.code != runner.ExitRefused || got.stdout != "" || !strings.Contains(got.stderr, usage) {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want 2, nothing and the usage", args, got.code, got.stdout, got.stderr)
		}
	}
	for _, args := range [][]string{{"help"}, {"--help"}, {"-h"}, {"submit", "-h"}} {
		got := mainOf(t, nil, runner.Deps{}, args...)
		if got.code != runner.ExitDone || got.stdout != usage || got.stderr != "" {
			t.Errorf("%q: exit %d, stdout %q, stderr %q, want 0, the usage and nothing", args, got.code, got.stdout, got.stderr)
		}
	}
}

func TestNoCITokenIsRefused(t *testing.T) {
	file := resultFile(t, "{}")
	s := newScript(t)
	for _, tc := range []struct {
		name string
		env  map[string]string
	}{
		{"neither variable", map[string]string{}},
		{"the address alone", map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": s.ci.URL + "/ci/token"}},
		{"the request token alone", map[string]string{"ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken}},
		{"both set to nothing", map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": "", "ACTIONS_ID_TOKEN_REQUEST_TOKEN": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := submit(t, tc.env, runner.Deps{Terminal: func() bool { return false }}, s.args(file)...)

			if got.code != runner.ExitRefused || got.stdout != "" || got.stderr != noCITokenLine {
				t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, noCITokenLine)
			}
		})
	}
	if n := len(s.requests("ci")) + len(s.requests("exchange")) + len(s.requests("upload")); n != 0 {
		t.Errorf("%d requests were made without a CI token", n)
	}
}

func TestEveryRequestAsksAsTheRunnerShould(t *testing.T) {
	s := newScript(t)
	file := resultFile(t, `{"meta":{"version":"0.19.0"}}`)

	got := submit(t, s.env(), runner.Deps{Version: "1.2.3"}, s.args(file)...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stderr %q, want 0", got.code, got.stderr)
	}
	ci, exchange, upload := s.requests("ci"), s.requests("exchange"), s.requests("upload")
	if len(ci) != 1 || len(exchange) != 1 || len(upload) != 1 {
		t.Fatalf("%d, %d and %d requests to the CI, the token service and the upload, want one each", len(ci), len(exchange), len(upload))
	}

	query := strings.SplitN(ci[0].path, "?", 2)
	values, _ := url.ParseQuery(query[1])
	if ci[0].method != http.MethodGet || query[0] != "/ci/token" || values.Get("audience") != s.plat.URL || values.Get("api-version") != "2.0" {
		t.Errorf("the CI was asked %s %s, want the address it gave, with its own query kept and the platform as the audience", ci[0].method, ci[0].path)
	}
	if ci[0].header.Get("Authorization") != "bearer "+requestToken || ci[0].header.Get("Accept") != "application/json" {
		t.Errorf("the CI request holds %v, want the request token as a bearer and JSON accepted", ci[0].header)
	}

	form := exchange[0].form
	if exchange[0].method != http.MethodPost || form.Get("grant_type") != grant || form.Get("subject_token") != theCIToken+".1" ||
		form.Get("subject_token_type") != idToken || form.Get("audience") != s.plat.URL || form.Get("resource") != s.plat.URL+"/v1/projects/"+project {
		t.Errorf("the exchange is %s %v, want RFC 8693's form for the project", exchange[0].method, form)
	}
	for name, want := range map[string]string{"Content-Type": formType, "X-Quorum-Platform": "1", "Accept": "application/json"} {
		if got := exchange[0].header.Get(name); got != want {
			t.Errorf("the exchange's %s is %q, want %q", name, got, want)
		}
	}
	if auth := exchange[0].header.Get("Authorization"); auth != "" {
		t.Errorf("the exchange carries Authorization %q: the CI token travels in the form alone", auth)
	}

	if upload[0].method != http.MethodPost || string(upload[0].body) != `{"meta":{"version":"0.19.0"}}` {
		t.Errorf("the upload is %s of %q, want a POST of the file's bytes", upload[0].method, upload[0].body)
	}
	for name, want := range map[string]string{
		"Authorization": "Bearer " + theSubmitToken, "Content-Type": "application/json", "X-Quorum-Platform": "1", "Accept": "application/json",
	} {
		if got := upload[0].header.Get(name); got != want {
			t.Errorf("the upload's %s is %q, want %q", name, got, want)
		}
	}
	for i, r := range []request{ci[0], exchange[0], upload[0]} {
		if agent := r.header.Get("User-Agent"); agent != "quorum-runner/1.2.3" {
			t.Errorf("request %d's User-Agent is %q, want quorum-runner/1.2.3", i, agent)
		}
	}
}

func TestTheResultIsStreamedFromTheFileWithItsLength(t *testing.T) {
	s := newScript(t)
	content := `{"meta":{"version":"0.19.0"},"padding":"` + strings.Repeat("x", 1<<20) + `"}`
	file := resultFile(t, content)
	var streamed int
	client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/runs") {
			streamed++
			if got := bodyKind(r); got != "*os.File" {
				t.Errorf("the upload's body is a %s, want the open file itself: nothing is read into memory first", got)
			}
			if r.ContentLength != int64(len(content)) {
				t.Errorf("the upload's length is %d, want the file's %d: a chunked body would hide it from the platform's cap", r.ContentLength, len(content))
			}
		}
		return http.DefaultTransport.RoundTrip(r)
	})}

	got := submit(t, s.env(), runner.Deps{Client: client}, s.args(file)...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stderr %q, want 0", got.code, got.stderr)
	}
	upload := s.requests("upload")
	if streamed != 1 || len(upload) != 1 || string(upload[0].body) != content || upload[0].contentLen != int64(len(content)) {
		t.Errorf("%d uploads streamed, the platform saw %d of them, want one whole file with its length", streamed, len(upload))
	}
}

func TestNoRedirectIsFollowedAndNoRequestGoesWhereItPoints(t *testing.T) {
	elsewhere := newScript(t)
	for _, tc := range []struct {
		name string
		edit func(s *script, to string)
		line string
	}{
		{"the CI's", func(s *script, to string) {
			s.ciAnswer = func(w http.ResponseWriter, r *http.Request, _ int) {
				http.Redirect(w, r, to, http.StatusTemporaryRedirect)
			}
		}, "could not submit: the CI did not give a token: it answered 307\n"},
		{"the token service's", func(s *script, to string) {
			s.exchangeAnswer = func(w http.ResponseWriter, r *http.Request, _ int) {
				http.Redirect(w, r, to, http.StatusPermanentRedirect)
			}
		}, "could not submit: the platform answered 308\n"},
		{"the upload's", func(s *script, to string) {
			s.uploadAnswer = func(w http.ResponseWriter, r *http.Request, _ int) { http.Redirect(w, r, to, http.StatusFound) }
		}, "could not submit: the platform answered 302\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			tc.edit(s, elsewhere.plat.URL+"/v1/token")
			// A client that follows redirects and waits an hour is the caller's: the runner holds its own to its rules.
			client := &http.Client{Timeout: time.Hour}

			got := submit(t, s.env(), runner.Deps{Client: client, Sleep: (&waits{}).sleep}, s.args(resultFile(t, "{}"))...)

			if got.code != runner.ExitCouldNot || got.stderr != tc.line || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, tc.line)
			}
			if n := len(elsewhere.requests("exchange")) + len(elsewhere.requests("upload")) + len(elsewhere.requests("ci")); n != 0 {
				t.Errorf("%d requests reached the address a redirect named, and none may", n)
			}
		})
	}
}

func TestEachRequestHasThirtySecondsAndTheUploadTwoMinutes(t *testing.T) {
	s := newScript(t)
	left := map[string]time.Duration{}
	// The caller's client waits an hour: the runner's own limits replace it.
	client := &http.Client{Timeout: time.Hour, Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		left[r.URL.Path] = -1
		if deadline, ok := r.Context().Deadline(); ok {
			left[r.URL.Path] = time.Until(deadline)
		}
		return http.DefaultTransport.RoundTrip(r)
	})}

	got := submit(t, s.env(), runner.Deps{Client: client}, s.args(resultFile(t, "{}"))...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stderr %q, want 0", got.code, got.stderr)
	}
	// The upload's is the time the platform itself allows a body to arrive in: a request it would take is not cut short.
	for path, want := range map[string]time.Duration{
		"/ci/token":                         30 * time.Second,
		"/v1/token":                         30 * time.Second,
		"/v1/projects/" + project + "/runs": 2 * time.Minute,
	} {
		if got, found := left[path]; !found || got < want-5*time.Second || got > want {
			t.Errorf("%s has %v left (%v if it was asked at all), want a limit of %v from its start", path, got, found, want)
		}
	}
}

func TestTheWholeCommandIsBoundedByTheTimeout(t *testing.T) {
	s := newScript(t)
	s.uploadAnswer = func(_ http.ResponseWriter, r *http.Request, _ int) { <-r.Context().Done() }

	got := submit(t, s.env(), runner.Deps{}, s.args(resultFile(t, "{}"), "--timeout", "300ms")...)

	if want := "could not submit: the command took longer than 0.3s\n"; got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
}

func TestACommandThatIsInterruptedSaysSo(t *testing.T) {
	s := newScript(t)
	ctx, cancel := context.WithCancel(t.Context())
	s.uploadAnswer = func(_ http.ResponseWriter, r *http.Request, _ int) {
		cancel()
		<-r.Context().Done()
	}
	var stdout, stderr strings.Builder

	code := runner.Main(ctx, append([]string{"submit"}, s.args(resultFile(t, "{}"))...), lookup(s.env()), &stdout, &stderr, runner.Deps{})

	if want := "could not submit: interrupted\n"; code != runner.ExitCouldNot || stderr.String() != want || stdout.String() != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", code, stdout.String(), stderr.String(), want)
	}
}

func TestTheFileThatCannotBeReadSpendsNoCIToken(t *testing.T) {
	s := newScript(t)
	dir := t.TempDir()
	for _, path := range []string{dir + "/none.json", dir} {
		got := submit(t, s.env(), runner.Deps{}, s.args(path)...)

		if want := "could not submit: " + path + " cannot be read\n"; got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q, want 1, nothing and %q", path, got.code, got.stdout, got.stderr, want)
		}
	}
	if n := len(s.requests("ci")) + len(s.requests("exchange")) + len(s.requests("upload")); n != 0 {
		t.Errorf("%d requests were made for a file that cannot be read: a CI token is single use", n)
	}
}

func TestAPathIsPrintedInert(t *testing.T) {
	s := newScript(t)
	path := t.TempDir() + "/" + string(rune(0x202E)) + "none\x1b[2J.json"

	got := submit(t, s.env(), runner.Deps{}, s.args(path)...)

	if strings.ContainsAny(got.stderr, string(rune(0x202E))+"\x1b") || !strings.Contains(got.stderr, "<U+202E>none<U+001B>[2J.json cannot be read") {
		t.Errorf("stderr is %q, want the path with its hidden characters shown", got.stderr)
	}
}

func TestTheExitOfACouldNotIsOneWithItsLine(t *testing.T) {
	file := resultFile(t, "{}")
	for _, tc := range []struct {
		name  string
		edit  func(s *script)
		line  string
		waits []time.Duration
		asked [3]int // requests to the CI, the token service and the upload
	}{
		{"a platform that answers 503 every time", func(s *script) {
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.")
			}
		}, "could not submit: the platform answered 503\n",
			[]time.Duration{5 * time.Second, 10 * time.Second}, [3]int{3, 3, 0}},
		{"a platform that answers 500 to the upload every time", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusInternalServerError, "internal", "Oops.")
			}
		}, "could not submit: the platform answered 500\n",
			[]time.Duration{5 * time.Second, 10 * time.Second}, [3]int{1, 1, 3}},
		{"a platform that is too busy for the upload", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusTooManyRequests, "upload.busy", "Busy.")
			}
		}, "could not submit: the platform answered 429\n",
			[]time.Duration{5 * time.Second, 10 * time.Second}, [3]int{1, 1, 3}},
		{"a platform that is too slow to take the upload every time", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusRequestTimeout, "request.timeout", "The request did not arrive within 2m0s: try again.")
			}
		}, "could not submit: the platform answered 408\n",
			[]time.Duration{5 * time.Second, 10 * time.Second}, [3]int{1, 1, 3}},
		{"a problem whose body is no JSON", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusConflict)
				_, _ = w.Write([]byte(`{"title": "cut off in the mid`))
			}
		}, "could not submit: the platform answered 409\n", nil, [3]int{1, 1, 1}},
		{"a problem with an empty title", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusConflict, "project.archived", "")
			}
		}, "could not submit: the platform answered 409\n", nil, [3]int{1, 1, 1}},
		{"a problem with a title of blanks", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusConflict, "project.archived", " \t ")
			}
		}, "could not submit: the platform answered 409\n", nil, [3]int{1, 1, 1}},
		{"an answer of more than the runner reads", func(s *script) {
			// The member before the outcome's own is as long as the answer may not be: read whole the answer would be a
			// run, and cut at the bound it is the half of a JSON text.
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				o := readOutcome()
				o["padding"] = strings.Repeat("x", 2<<20)
				writeJSON(w, http.StatusCreated, o)
			}
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 1}},
		{"an answer that is no problem, to the token service", func(s *script) {
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				http.Error(w, "404 page not found", http.StatusNotFound)
			}
		}, "could not submit: the platform answered 404\n", nil, [3]int{1, 1, 0}},
		{"a refusal that is no problem, to the upload", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusForbidden)
				_, _ = w.Write([]byte("<h1>blocked by the gateway</h1>"))
			}
		}, "could not submit: the platform answered 403\n", nil, [3]int{1, 1, 1}},
		{"a CI that answers 500", func(s *script) {
			s.ciAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "no"})
			}
		}, "could not submit: the CI did not give a token: it answered 500\n",
			[]time.Duration{5 * time.Second, 10 * time.Second}, [3]int{3, 0, 0}},
		{"a CI that answers 403", func(s *script) {
			s.ciAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, http.StatusForbidden, map[string]string{"message": "no"})
			}
		}, "could not submit: the CI did not give a token: it answered 403\n", nil, [3]int{1, 0, 0}},
		{"a CI whose answer holds no token", func(s *script) {
			s.ciAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, http.StatusOK, map[string]string{"count": "0"})
			}
		}, "could not submit: the CI did not give a token: its answer could not be read\n", nil, [3]int{1, 0, 0}},
		{"a CI whose answer is no JSON", func(s *script) {
			s.ciAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("<html>")) }
		}, "could not submit: the CI did not give a token: its answer could not be read\n", nil, [3]int{1, 0, 0}},
		{"a platform that gives a token that is no bearer", func(s *script) {
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, http.StatusOK, map[string]any{"access_token": theSubmitToken, "token_type": "mac", "expires_in": 600})
			}
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 0}},
		{"a platform that gives no token", func(s *script) {
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeJSON(w, http.StatusOK, map[string]any{"token_type": "Bearer"})
			}
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 0}},
		{"a platform whose upload answer is no outcome", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) { _, _ = w.Write([]byte("ok")) }
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 1}},
		{"an outcome of a status the runner does not know", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				o := readOutcome()
				o["status"] = "queued"
				writeJSON(w, http.StatusCreated, o)
			}
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 1}},
		{"an outcome that names no run", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				o := readOutcome()
				o["run"] = map[string]any{"number": 0}
				writeJSON(w, http.StatusCreated, o)
			}
		}, "could not submit: the platform's answer could not be read\n", nil, [3]int{1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			tc.edit(s)
			sleeps := &waits{}

			got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep}, s.args(file)...)

			if want := tc.line; got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
			}
			if asked := [3]int{len(s.requests("ci")), len(s.requests("exchange")), len(s.requests("upload"))}; asked != tc.asked {
				t.Errorf("the CI, the token service and the upload were asked %v times, want %v", asked, tc.asked)
			}
			if w := sleeps.got(); !equalDurations(w, tc.waits) {
				t.Errorf("waited %v between the attempts, want %v", w, tc.waits)
			}
		})
	}
}

func TestAPlatformThatDoesNotAnswerIsRetriedThenCouldNot(t *testing.T) {
	s := newScript(t)
	closed := s.plat.URL
	s.plat.Close()
	sleeps := &waits{}

	got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep}, "--url", closed, "--project", project, resultFile(t, "{}"))

	if want := "could not submit: the platform did not answer at " + closed + "\n"; got.code != runner.ExitCouldNot || got.stderr != want || got.stdout != "" {
		t.Errorf("exit %d, stdout %q, stderr %q, want 1, nothing and %q", got.code, got.stdout, got.stderr, want)
	}
	if n := len(s.requests("ci")); n != 3 {
		t.Errorf("the CI was asked %d times, want 3: each attempt asks for a new token", n)
	}
	if w := sleeps.got(); !equalDurations(w, []time.Duration{5 * time.Second, 10 * time.Second}) {
		t.Errorf("waited %v between the attempts, want 5s then 10s", w)
	}
}

func TestACIThatDoesNotAnswerIsRetriedThenCouldNot(t *testing.T) {
	s := newScript(t)
	address := s.ci.URL
	s.ci.Close()
	sleeps := &waits{}
	env := s.env("ACTIONS_ID_TOKEN_REQUEST_URL", address+"/ci/token")

	got := submit(t, env, runner.Deps{Sleep: sleeps.sleep}, s.args(resultFile(t, "{}"))...)

	if want := "could not submit: the CI did not give a token: it did not answer\n"; got.code != runner.ExitCouldNot || got.stderr != want {
		t.Errorf("exit %d, stderr %q, want 1 and %q", got.code, got.stderr, want)
	}
	if len(sleeps.got()) != 2 {
		t.Errorf("waited %v, want two waits between three attempts", sleeps.got())
	}
	if strings.Contains(got.stderr, address) {
		t.Errorf("stderr %q names the CI's address", got.stderr)
	}
}

// The request token is sent to the address the job names, so it is one the token may be sent to: the rule of the
// platform's own address, https or this machine's loopback, and the command sends nothing anywhere else.
func TestACITokenAddressThatMayNotCarryTheTokenIsRefusedAndNothingIsSent(t *testing.T) {
	for _, address := range []string{
		"not an address", "ftp://pipelines.example.com/idtoken", "/idtoken", "%", "http:///idtoken",
		"http://pipelines.example.com/idtoken", "http://pipelines.example.com:8080/idtoken?api-version=2.0",
		"http://203.0.113.5/idtoken", "http://[2001:db8::1]/idtoken", "http://localhost.example.com/idtoken",
		"HTTP://Pipelines.example.com/idtoken",
	} {
		t.Run(address, func(t *testing.T) {
			env := map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": address, "ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken}
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				t.Errorf("a request went to %s: the request token is sent to no address like %q", r.URL.Host, address)
				return nil, http.ErrNotSupported
			})}

			got := submit(t, env, runner.Deps{Client: client}, "--url", "https://platform.example.com", "--project", project, resultFile(t, "{}"))

			want := "refused: ACTIONS_ID_TOKEN_REQUEST_URL must be https, or http on this machine's loopback\n"
			if got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
			}
			if strings.Contains(got.stderr, "example.com") || strings.Contains(got.stderr, "203.0.113") {
				t.Errorf("stderr %q names the address", got.stderr)
			}
		})
	}
}

func TestACITokenAddressOfHttpsOrTheLoopbackIsAsked(t *testing.T) {
	for _, address := range []string{
		"https://pipelines.example.com/idtoken?api-version=2.0", "http://127.0.0.1:9/idtoken?api-version=2.0",
		"http://[::1]:9/idtoken?api-version=2.0", "http://localhost:9/idtoken?api-version=2.0", "HTTPS://Pipelines.example.com/idtoken?api-version=2.0",
	} {
		t.Run(address, func(t *testing.T) {
			var asked []*http.Request
			client := &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Method == http.MethodGet {
					asked = append(asked, r)
					return answer(http.StatusOK, "application/json", `{"value":"the-ci-token"}`), nil
				}
				return answer(http.StatusBadRequest, "application/problem+json", `{"title":"Stop here.","code":"token.no-binding"}`), nil
			})}
			env := map[string]string{"ACTIONS_ID_TOKEN_REQUEST_URL": address, "ACTIONS_ID_TOKEN_REQUEST_TOKEN": requestToken}

			got := submit(t, env, runner.Deps{Client: client}, "--url", "https://platform.example.com", "--project", project, resultFile(t, "{}"))

			if got.code != runner.ExitRefused || got.stderr != "refused: Stop here.\n" {
				t.Fatalf("exit %d, stderr %q, want the refusal of the scripted platform", got.code, got.stderr)
			}
			if len(asked) != 1 || asked[0].Header.Get("Authorization") != "bearer "+requestToken ||
				asked[0].URL.Query().Get("audience") != "https://platform.example.com" || asked[0].URL.Query().Get("api-version") != "2.0" {
				t.Errorf("the CI was asked %v, want one request with the request token, the audience and the query it had", asked)
			}
		})
	}
}

func TestAnEmptyFileIsSentWithALengthOfZeroAndNotChunked(t *testing.T) {
	s := newScript(t)
	s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeProblem(w, http.StatusUnprocessableEntity, "upload.not-json", "The file is not JSON.")
	}

	got := submit(t, s.env(), runner.Deps{}, s.args(resultFile(t, ""))...)

	if got.code != runner.ExitRefused || got.stderr != "refused: The file is not JSON.\n" {
		t.Fatalf("exit %d, stderr %q, want 2 and the platform's title", got.code, got.stderr)
	}
	upload := s.requests("upload")
	if len(upload) != 1 || upload[0].contentLen != 0 || upload[0].chunked || len(upload[0].body) != 0 {
		t.Errorf("the platform saw %+v, want one upload of length 0, not chunked, with no body", upload)
	}
}

func TestARefusalsTitleIsCutAtThreeHundredCharacters(t *testing.T) {
	rlo := string(rune(0x202E))
	for _, tc := range []struct{ name, title, want string }{
		{"300 characters", strings.Repeat("a", 300), strings.Repeat("a", 300)},
		{"301 characters", strings.Repeat("a", 301), strings.Repeat("a", 299) + "…"},
		{"a title of the size an answer may be", strings.Repeat("a", 900<<10), strings.Repeat("a", 299) + "…"},
		{"characters of more than a byte", strings.Repeat("é", 400), strings.Repeat("é", 299) + "…"},
		{"characters shown eightfold", strings.Repeat(rlo, 1000), strings.Repeat("<U+202E>", 299) + "…"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusBadRequest, "token.no-binding", tc.title)
			}

			got := submit(t, s.env(), runner.Deps{}, s.args(resultFile(t, "{}"))...)

			if want := "refused: " + tc.want + "\n"; got.code != runner.ExitRefused || got.stderr != want {
				t.Errorf("exit %d, stderr of %d bytes %.80q, want 2 and the title as %.80q", got.code, len(got.stderr), got.stderr, want)
			}
		})
	}
}

func TestTheWaitBetweenAttemptsIsTheServersOrTheDefault(t *testing.T) {
	now := time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		retryAfter string
		want       []time.Duration
	}{
		{"none, so 5 seconds then 10", "", []time.Duration{5 * time.Second, 10 * time.Second}},
		{"seconds", "7", []time.Duration{7 * time.Second, 7 * time.Second}},
		{"zero seconds", "0", []time.Duration{0, 0}},
		{"more than a minute, held to a minute", "120", []time.Duration{60 * time.Second, 60 * time.Second}},
		{"a date 20 seconds on", now.Add(20 * time.Second).Format(http.TimeFormat), []time.Duration{20 * time.Second, 20 * time.Second}},
		{"a date that is past", now.Add(-time.Hour).Format(http.TimeFormat), []time.Duration{0, 0}},
		{"a date a day on, held to a minute", now.Add(24 * time.Hour).Format(http.TimeFormat), []time.Duration{60 * time.Second, 60 * time.Second}},
		{"a word that is no wait", "soon", []time.Duration{5 * time.Second, 10 * time.Second}},
		{"a negative number", "-3", []time.Duration{5 * time.Second, 10 * time.Second}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				writeProblem(w, http.StatusTooManyRequests, "upload.busy", "Busy.")
			}
			sleeps := &waits{}

			got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep, Clock: func() time.Time { return now }}, s.args(resultFile(t, "{}"))...)

			if got.code != runner.ExitCouldNot || got.stderr != "could not submit: the platform answered 429\n" {
				t.Errorf("exit %d, stderr %q, want 1 and the 429", got.code, got.stderr)
			}
			if w := sleeps.got(); !equalDurations(w, tc.want) {
				t.Errorf("waited %v, want %v", w, tc.want)
			}
		})
	}
}

func TestAnUploadThatSucceedsOnTheThirdAttemptKeepsItsSubmitToken(t *testing.T) {
	s := newScript(t)
	s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, n int) {
		if n < 3 {
			writeProblem(w, http.StatusBadGateway, "internal", "Bad gateway.")
			return
		}
		writeJSON(w, http.StatusCreated, readOutcome())
	}
	sleeps := &waits{}

	got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep}, s.args(resultFile(t, "{}"))...)

	if got.code != runner.ExitDone || got.stdout != readLines+"  "+s.plat.URL+"/projects/"+project+"/runs/1\n" {
		t.Fatalf("exit %d, stdout %q, stderr %q, want 0 and the run's lines", got.code, got.stdout, got.stderr)
	}
	if len(s.requests("upload")) != 3 || len(s.requests("exchange")) != 1 || len(s.requests("ci")) != 1 {
		t.Errorf("%d uploads after %d exchanges and %d CI tokens, want 3, 1 and 1: the submit token lasts ten minutes",
			len(s.requests("upload")), len(s.requests("exchange")), len(s.requests("ci")))
	}
	for _, r := range s.requests("upload") {
		if r.header.Get("Authorization") != "Bearer "+theSubmitToken || string(r.body) != "{}" {
			t.Errorf("an upload carried %v and %q, want the same token and the whole file each time", r.header.Get("Authorization"), r.body)
		}
	}
}

func TestAnExchangeThatSucceedsOnTheSecondAttemptAsksTheCIAgain(t *testing.T) {
	s := newScript(t)
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, n int) {
		if n == 1 {
			w.Header().Set("Retry-After", "30")
			writeProblem(w, http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"access_token": theSubmitToken, "token_type": "Bearer", "expires_in": 600})
	}
	sleeps := &waits{}

	got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep}, s.args(resultFile(t, "{}"))...)

	if got.code != runner.ExitDone {
		t.Fatalf("exit %d, stderr %q, want 0", got.code, got.stderr)
	}
	exchange := s.requests("exchange")
	if len(exchange) != 2 || exchange[0].form.Get("subject_token") != theCIToken+".1" || exchange[1].form.Get("subject_token") != theCIToken+".2" {
		t.Errorf("the exchanges carried %v, want two different CI tokens, the second asked for after the first was refused", exchange)
	}
	if w := sleeps.got(); !equalDurations(w, []time.Duration{30 * time.Second}) {
		t.Errorf("waited %v, want the 30 seconds the platform asked", w)
	}
}

func TestARefusalIsExitTwoWithTheProblemsTitleAndIsNeverRetried(t *testing.T) {
	file := resultFile(t, "{}")
	for _, tc := range []struct {
		name  string
		edit  func(s *script)
		title string
		asked [3]int
	}{
		{"the token service's", func(s *script) {
			s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusBadRequest, "token.no-binding", "No trust binding of the project named accepts the CI token's claims.")
			}
		}, "No trust binding of the project named accepts the CI token's claims.", [3]int{1, 1, 0}},
		{"a token that the upload does not know", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				writeProblem(w, http.StatusUnauthorized, "auth.token-invalid", "The submit token is unknown or has expired: exchange a new one.")
			}
		}, "The submit token is unknown or has expired: exchange a new one.", [3]int{1, 1, 1}},
		{"a token of another project", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusForbidden, "auth.token-scope", "The submit token is for another project, or for submitting alone.")
			}
		}, "The submit token is for another project, or for submitting alone.", [3]int{1, 1, 1}},
		{"an archived project", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusConflict, "project.archived", "This project is archived: it takes no new result.")
			}
		}, "This project is archived: it takes no new result.", [3]int{1, 1, 1}},
		{"a result that is too large", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusRequestEntityTooLarge, "upload.too-large", "The result is over the platform's cap of 16.0 MiB.")
			}
		}, "The result is over the platform's cap of 16.0 MiB.", [3]int{1, 1, 1}},
		{"a result that is not valid", func(s *script) {
			s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
				writeProblem(w, http.StatusUnprocessableEntity, "upload.not-json", "The file is not JSON.")
			}
		}, "The file is not JSON.", [3]int{1, 1, 1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newScript(t)
			tc.edit(s)
			sleeps := &waits{}

			got := submit(t, s.env(), runner.Deps{Sleep: sleeps.sleep}, s.args(file)...)

			if want := "refused: " + tc.title + "\n"; got.code != runner.ExitRefused || got.stderr != want || got.stdout != "" {
				t.Errorf("exit %d, stdout %q, stderr %q, want 2, nothing and %q", got.code, got.stdout, got.stderr, want)
			}
			if asked := [3]int{len(s.requests("ci")), len(s.requests("exchange")), len(s.requests("upload"))}; asked != tc.asked {
				t.Errorf("the CI, the token service and the upload were asked %v times, want %v", asked, tc.asked)
			}
			if len(sleeps.got()) != 0 {
				t.Errorf("waited %v before giving up on a refusal, want no wait", sleeps.got())
			}
		})
	}
}

func TestAPlatformsWordsArePrintedInertWholeLineByWholeLine(t *testing.T) {
	rlo, esc := string(rune(0x202E)), string(rune(0x1b))
	file := resultFile(t, "{}")

	t.Run("a refusal's title", func(t *testing.T) {
		s := newScript(t)
		s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
			writeProblem(w, http.StatusBadRequest, "token.no-binding", rlo+"::error::boom ##[add-mask]e"+esc+"[2J\nnext line")
		}

		got := submit(t, s.env(), runner.Deps{}, s.args(file)...)

		want := "refused: <U+202E>::error::boom ##<U+005B>add-mask]e<U+001B>[2J<U+000A>next line\n"
		if got.code != runner.ExitRefused || got.stderr != want {
			t.Errorf("exit %d, stderr %q, want 2 and %q", got.code, got.stderr, want)
		}
	})

	t.Run("a project's name and a result's note", func(t *testing.T) {
		s := newScript(t)
		s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
			o := readOutcome()
			o["project"] = map[string]any{"slug": project, "name": "pay" + rlo + "ments" + esc + "[31m"}
			o["status"] = "stored-unread"
			o["note"] = "Stored, not read: ::set-output name=x::y"
			writeJSON(w, http.StatusAccepted, o)
		}

		got := submit(t, s.env(), runner.Deps{}, s.args(file)...)

		want := "stored run #1 of pay<U+202E>ments<U+001B>[31m, not read: ::set-output name=x::y\n  " + s.plat.URL + "/projects/" + project + "/runs/1\n"
		if got.code != runner.ExitDone || got.stdout != want {
			t.Errorf("exit %d, stdout %q, want 0 and %q", got.code, got.stdout, want)
		}
		if strings.ContainsAny(got.stdout+got.stderr, rlo+esc) {
			t.Errorf("an override or an escape reached the output: %q %q", got.stdout, got.stderr)
		}
	})

	t.Run("a name that holds a line break", func(t *testing.T) {
		// A line break in a text would start a line of the text's own, and a line that starts with a command is one the
		// runner of a job obeys: each line is made whole and passed through once.
		s := newScript(t)
		s.uploadAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
			o := readOutcome()
			o["project"] = map[string]any{"slug": project, "name": "a\n::error::x ##[group]"}
			writeJSON(w, http.StatusCreated, o)
		}

		got := submit(t, s.env(), runner.Deps{}, s.args(file)...)

		for _, line := range strings.Split(strings.TrimSuffix(got.stdout, "\n"), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "::") || strings.Contains(line, "##[") {
				t.Errorf("a line of the output starts a workflow command: %q", line)
			}
		}
		if strings.Count(got.stdout, "\n") != 3 {
			t.Errorf("stdout holds %d lines, want the three of a run: %q", strings.Count(got.stdout, "\n"), got.stdout)
		}
	})
}

func TestTheStepSummaryIsNotWrittenWhenTheRunnerDidNotSubmit(t *testing.T) {
	s := newScript(t)
	s.exchangeAnswer = func(w http.ResponseWriter, _ *http.Request, _ int) {
		writeProblem(w, http.StatusBadRequest, "token.no-binding", "No.")
	}
	summary := resultFile(t, "before\n")

	got := submit(t, s.env("GITHUB_STEP_SUMMARY", summary), runner.Deps{}, s.args(resultFile(t, "{}"))...)

	if got.code != runner.ExitRefused || readFile(t, summary) != "before\n" {
		t.Errorf("exit %d and a summary of %q, want 2 and the summary as it was", got.code, readFile(t, summary))
	}
}

func TestAStepSummaryThatCannotBeWrittenIsAWarningAndNotAFailure(t *testing.T) {
	s := newScript(t)
	summary := t.TempDir() + "/missing/summary.md"

	got := submit(t, s.env("GITHUB_STEP_SUMMARY", summary), runner.Deps{}, s.args(resultFile(t, "{}"))...)

	if got.code != runner.ExitDone || got.stderr != "warning: the step summary could not be written\n" || !strings.HasPrefix(got.stdout, readLines) {
		t.Errorf("exit %d, stdout %q, stderr %q, want 0, the run's lines and the warning", got.code, got.stdout, got.stderr)
	}
}

// answer is a response of a status, a type and a body.
func answer(status int, contentType, body string) *http.Response {
	header := http.Header{}
	header.Set("Content-Type", contentType)
	return &http.Response{StatusCode: status, Header: header, Body: stringBody(body), Request: nil}
}

func equalDurations(a, b []time.Duration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// The runner links the standard library alone, so it keeps its own copy of the shape the upload answers with. Each
// member it reads is one the API writes, of the same kind, and a member the API renames or retypes fails here, and
// not in a job's log.
func TestTheRunnersOutcomeIsMadeOfMembersTheUploadAnswers(t *testing.T) {
	holdsEach(t, "Outcome", reflect.TypeFor[runner.Outcome](), reflect.TypeFor[ingest.Outcome]())
}

func holdsEach(t *testing.T, path string, mine, theirs reflect.Type) {
	t.Helper()
	for field := range mine.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		other, found := jsonMember(theirs, name)
		if !found {
			t.Errorf("%s.%s reads %q, which the API's %s does not hold", path, field.Name, name, theirs.Name())
			continue
		}
		mineType, theirType := field.Type, other.Type
		if mineType.Kind() == reflect.Slice && theirType.Kind() == reflect.Slice {
			mineType, theirType = mineType.Elem(), theirType.Elem()
		}
		if mineType.Kind() != theirType.Kind() {
			t.Errorf("%s.%s is a %s, and the API's %s.%s a %s", path, field.Name, mineType.Kind(), theirs.Name(), other.Name, theirType.Kind())
			continue
		}
		if mineType.Kind() == reflect.Struct {
			holdsEach(t, path+"."+field.Name, mineType, theirType)
		}
	}
}

// jsonMember is the field of a struct whose JSON name is the one given.
func jsonMember(t reflect.Type, name string) (reflect.StructField, bool) {
	for field := range t.Fields() {
		if member, _, _ := strings.Cut(field.Tag.Get("json"), ","); member == name {
			return field, true
		}
	}
	return reflect.StructField{}, false
}

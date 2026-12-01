package main

import (
	"bytes"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/server"
)

// version and commit are the linker's to set, so the test sets them as the
// linker would and puts them back, rather than reading whatever the test binary
// was built with.
func withBuild(t *testing.T, v, c string) {
	t.Helper()
	oldVersion, oldCommit := version, commit
	version, commit = v, c
	t.Cleanup(func() { version, commit = oldVersion, oldCommit })
}

func noEnv(string) (string, bool) { return "", false }

func envOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
}

// lockedBuffer is stderr for a server whose goroutines write to it while the
// test reads it.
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

func TestVersionPrintsTheBuildsVersionAndCommit(t *testing.T) {
	cases := []struct {
		name, version, commit, want string
	}{
		{"with a commit", "0.1.0", "abc1234", "quorum-platform 0.1.0 (abc1234)\n"},
		{"with no commit", "0.1.0", "", "quorum-platform 0.1.0\n"},
		{"an unstamped build", "dev", "", "quorum-platform dev\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withBuild(t, tc.version, tc.commit)
			var stdout, stderr bytes.Buffer

			code := run([]string{"version"}, noEnv, &stdout, &stderr)

			if code != 0 {
				t.Fatalf("exit code %d, want 0", code)
			}
			if stdout.String() != tc.want {
				t.Errorf("stdout %q, want %q", stdout.String(), tc.want)
			}
			if stderr.Len() != 0 {
				t.Errorf("stderr %q, want nothing", stderr.String())
			}
		})
	}
}

func TestAnUnknownCommandPrintsTheUsageAndExits2(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"an unknown command", []string{"frobnicate"}},
		{"no command", nil},
		{"version with an argument", []string{"version", "extra"}},
		{"openapi with an argument", []string{"openapi", "extra"}},
		{"serve with an argument", []string{"serve", "extra"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run(tc.args, noEnv, &stdout, &stderr)

			if code != 2 {
				t.Fatalf("exit code %d, want 2", code)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout %q, want nothing: the usage goes to stderr", stdout.String())
			}
			if !strings.HasPrefix(stderr.String(), "usage: quorum-platform ") {
				t.Errorf("stderr %q, want the usage", stderr.String())
			}
		})
	}
}

func TestServeRefusesTheRolesOfLaterVersions(t *testing.T) {
	for _, role := range []string{"gateway", "guard", "scheduler"} {
		t.Run(role, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run([]string{"serve", "--role", role}, noEnv, &stdout, &stderr)

			want := "--role " + role + ": arrives with the runners (9b), in a later release; this release serves the role api alone\n"
			if code != 2 {
				t.Fatalf("exit code %d, want 2", code)
			}
			if stderr.String() != want {
				t.Errorf("stderr %q, want %q", stderr.String(), want)
			}
			if stdout.Len() != 0 {
				t.Errorf("stdout %q, want nothing", stdout.String())
			}
		})
	}

	t.Run("a role no version serves", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run([]string{"serve", "--role", "frobnicate"}, noEnv, &stdout, &stderr)

		if code != 2 || !strings.HasPrefix(stderr.String(), "--role frobnicate: ") || !strings.Contains(stderr.String(), "api") {
			t.Errorf("exit %d with %q, want 2 and a line that names the role api", code, stderr.String())
		}
	})
}

func TestOpenAPIPrintsTheDocument(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := run([]string{"openapi"}, noEnv, &stdout, &stderr)

	if code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit code %d with stderr %q, want 0 and nothing", code, stderr.String())
	}
	var document struct {
		OpenAPI string                    `json:"openapi"`
		Paths   map[string]map[string]any `json:"paths"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("stdout is no JSON: %v", err)
	}
	if document.OpenAPI != "3.1.0" {
		t.Errorf("openapi %q, want 3.1.0", document.OpenAPI)
	}
	if _, found := document.Paths["/v1/config"]["get"]; !found {
		t.Errorf("paths %v, want GET /v1/config", document.Paths)
	}
	want, err := server.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stdout.Bytes(), want) {
		t.Error("the command prints something other than the document the code describes")
	}
}

func TestServeRefusesEverySettingItDislikesWithItsLineAndFix(t *testing.T) {
	var stdout, stderr bytes.Buffer
	env := envOf(map[string]string{
		"QUORUM_PLATFORM_SESSION_IDLE": "1m",
		"PGPASSWORD":                   "hunter2",
		"QUORUM_PLATFORM_LOG_LEVEL":    "loud",
	})

	code := run([]string{"serve"}, env, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	wantStarts := []string{"PGPASSWORD: ", "QUORUM_PLATFORM_SESSION_IDLE: ", "QUORUM_PLATFORM_LOG_LEVEL: "}
	if len(lines) != len(wantStarts) {
		t.Fatalf("stderr %q, want one line for each of the three settings", stderr.String())
	}
	for i, start := range wantStarts {
		if !strings.HasPrefix(lines[i], start) || strings.Count(lines[i], ": ") < 2 {
			t.Errorf("line %d is %q, want <VARIABLE>: <what>: <fix> for %s", i, lines[i], start)
		}
	}
	if strings.Contains(stderr.String(), "hunter2") {
		t.Errorf("stderr repeats the secret: %q", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout %q, want nothing", stdout.String())
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func TestServeStartsTheAPIPrintsItsChoicesAndStopsOnSIGTERM(t *testing.T) {
	withBuild(t, "9.9.9", "")
	oldDrain := drainDelay
	drainDelay = 10 * time.Millisecond
	t.Cleanup(func() { drainDelay = oldDrain })
	app, internal := freeAddress(t), freeAddress(t)
	var stdout lockedBuffer
	var stderr lockedBuffer
	exit := make(chan int, 1)
	go func() {
		exit <- run([]string{"serve", "--role", "api"}, envOf(map[string]string{
			"QUORUM_PLATFORM_LISTEN":          app,
			"QUORUM_PLATFORM_INTERNAL_LISTEN": internal,
		}), &stdout, &stderr)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get("http://" + internal + "/readyz")
		if err == nil {
			resp.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the server did not start within 5 seconds; stderr:\n%s", stderr.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	resp, err := http.Get("http://" + app + "/v1/config")
	if err != nil {
		t.Fatal(err)
	}
	var config struct{ Version, Mode string }
	if err := json.NewDecoder(resp.Body).Decode(&config); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if config.Version != "9.9.9" || config.Mode != "local" {
		t.Errorf("GET /v1/config named %+v, want the build's version and the local mode", config)
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-exit:
		if code != 0 {
			t.Errorf("exit code %d after SIGTERM, want 0; stderr:\n%s", code, stderr.String())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop within 10 seconds of SIGTERM")
	}
	if !strings.Contains(stderr.String(), "plaintext on this machine's loopback") {
		t.Errorf("stderr lacks the transport line:\n%s", stderr.String())
	}
	if stdout.String() != "" {
		t.Errorf("stdout %q, want nothing: the log goes to stderr", stdout.String())
	}
}

func TestServeExitsWith1WhenAPortCannotBeBound(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	var stdout, stderr bytes.Buffer

	code := run([]string{"serve"}, envOf(map[string]string{
		"QUORUM_PLATFORM_LISTEN":          taken.Addr().String(),
		"QUORUM_PLATFORM_INTERNAL_LISTEN": freeAddress(t),
	}), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit code %d, want 1: a failure while running, not a refused setting", code)
	}
	if !strings.Contains(stderr.String(), taken.Addr().String()) {
		t.Errorf("stderr %q does not name the address", stderr.String())
	}
}

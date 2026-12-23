package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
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

// databaseEnv is the settings that point the platform at a test database as cfg
// connects.
func databaseEnv(cfg config.Database, more map[string]string) map[string]string {
	vars := map[string]string{
		"QUORUM_PLATFORM_DATABASE_URL":           cfg.URL,
		"QUORUM_PLATFORM_DATABASE_PASSWORD_FILE": cfg.PasswordFile,
	}
	for name, value := range more {
		vars[name] = value
	}
	return vars
}

func envOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := vars[name]
		return value, ok
	}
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

			want := "--role " + role + ": is not in this version; this release serves the role api alone\n"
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

// The secrets are read by the sign-in's own package, and what is wrong with them is
// listed with what is wrong with the settings: one pass corrects both.
func TestServeListsTheSecretsProblemsWithTheSettings(t *testing.T) {
	dir := t.TempDir()
	secretFile, keyFile := filepath.Join(dir, "client-secret"), filepath.Join(dir, "session-key")
	if err := os.WriteFile(secretFile, []byte(fmt.Sprintln()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, []byte("not-a-key-of-32-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	env := envOf(map[string]string{
		"QUORUM_PLATFORM_LISTEN":                  "0.0.0.0:8080",
		"QUORUM_PLATFORM_PUBLIC_URL":              "https://platform.example.com",
		"QUORUM_PLATFORM_OIDC_ISSUER":             "https://keycloak.example.com/realms/example",
		"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE": secretFile,
		"QUORUM_PLATFORM_SESSION_KEY_FILE":        keyFile,
		"QUORUM_PLATFORM_LOG_LEVEL":               "loud",
	})

	code := run([]string{"serve"}, env, &stdout, &stderr)

	if code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	wantStarts := []string{"QUORUM_PLATFORM_LOG_LEVEL: ", "QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE: ", "QUORUM_PLATFORM_SESSION_KEY_FILE: "}
	if len(lines) != len(wantStarts) {
		t.Fatalf("stderr %q, want one line for each of the three, the settings' first", stderr.String())
	}
	for i, start := range wantStarts {
		if !strings.HasPrefix(lines[i], start) || strings.Count(lines[i], ": ") < 2 {
			t.Errorf("line %d is %q, want <VARIABLE>: <what>: <fix> for %s", i, lines[i], start)
		}
	}
	if strings.Contains(stderr.String(), "not-a-key-of-32-bytes") {
		t.Errorf("stderr repeats what the key file holds: %q", stderr.String())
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
	var stdout platformtest.LockedBuffer
	var stderr platformtest.LockedBuffer
	env := envOf(databaseEnv(dbtest.New(t).AppConfig, map[string]string{
		"QUORUM_PLATFORM_LISTEN":          app,
		"QUORUM_PLATFORM_INTERNAL_LISTEN": internal,
	}))
	exit := make(chan int, 1)
	go func() { exit <- run([]string{"serve", "--role", "api"}, env, &stdout, &stderr) }()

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
	// A record made outside any request goes where the server's go, in their format.
	slog.Info("a record outside any request")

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
	for _, want := range []string{
		"plaintext on this machine's loopback",
		"row-level security forced on 26 tables; the platform connects as quorum_platform_app, which owns none of them",
		`"msg":"organization","name":"default"`,
		`"msg":"a record outside any request"`,
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr.String())
		}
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

	code := run([]string{"serve"}, envOf(databaseEnv(dbtest.New(t).AppConfig, map[string]string{
		"QUORUM_PLATFORM_LISTEN":          taken.Addr().String(),
		"QUORUM_PLATFORM_INTERNAL_LISTEN": freeAddress(t),
	})), &stdout, &stderr)

	if code != 1 {
		t.Errorf("exit code %d, want 1: a failure while running, not a refused setting", code)
	}
	if !strings.Contains(stderr.String(), taken.Addr().String()) {
		t.Errorf("stderr %q does not name the address", stderr.String())
	}
}

func TestServeRefusesAConnectionThatOwnsTheTablesAndExits2(t *testing.T) {
	var stdout, stderr bytes.Buffer
	env := databaseEnv(dbtest.New(t).OwnerConfig, map[string]string{
		"QUORUM_PLATFORM_LISTEN":          freeAddress(t),
		"QUORUM_PLATFORM_INTERNAL_LISTEN": freeAddress(t),
	})

	code := run([]string{"serve"}, envOf(env), &stdout, &stderr)

	const want = "QUORUM_PLATFORM_DATABASE_URL: the platform connects as quorum_platform, which owns its tables, " +
		"so row-level security does not bind it: serve with a role that owns none (the chart's database.app)\n"
	if code != 2 || stderr.String() != want {
		t.Errorf("exit %d with %q, want 2 and %q", code, stderr.String(), want)
	}
}

func TestServeExitsWith1AndSaysWhatToDoWhenTheDatabaseIsNotThere(t *testing.T) {
	cases := []struct {
		name string
		cfg  func() config.Database
		want string
	}{
		{"nothing answers", func() config.Database {
			d := dbtest.New(t)
			return config.Database{URL: "postgres://quorum_platform_app@" + freeAddress(t) + "/nowhere?sslmode=disable", PasswordFile: d.AppConfig.PasswordFile}
		}, "serve: the database did not answer"},
		{"nobody migrated it", func() config.Database { return dbtest.Unmigrated(t).AppConfig },
			"serve: the database holds no schema yet: run quorum-platform migrate as the database's owner, then serve"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer

			code := run([]string{"serve"}, envOf(databaseEnv(tc.cfg(), map[string]string{
				"QUORUM_PLATFORM_LISTEN":          freeAddress(t),
				"QUORUM_PLATFORM_INTERNAL_LISTEN": freeAddress(t),
				"QUORUM_PLATFORM_DATABASE_WAIT":   "0",
			})), &stdout, &stderr)

			if code != 1 || !strings.HasPrefix(stderr.String(), tc.want) {
				t.Errorf("exit %d with %q, want 1 and a line that starts %q", code, stderr.String(), tc.want)
			}
		})
	}
}

func TestMigrateMigratesTheDatabaseAndSaysWhatItDid(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := dbtest.Unmigrated(t)
	env := envOf(databaseEnv(d.OwnerConfig, map[string]string{"QUORUM_PLATFORM_ORGANIZATION": "Example Inc"}))

	code := run([]string{"migrate"}, env, &stdout, &stderr)

	if want := "migrated the database from 0 to 20; organization Example Inc\n"; code != 0 || stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing", code, stdout.String(), stderr.String(), want)
	}

	stdout.Reset()
	if code := run([]string{"migrate", "down-to", "3"}, env, &stdout, &stderr); code != 0 || stdout.String() != "migrated the database down from 20 to 3\n" {
		t.Errorf("down-to 3: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

// The init container of a pod holds the database's settings and the migrator's password, and the
// pod's address next to them at most: the public URL, the issuer, the TLS pair and the rest are the
// app container's, and migrate never reads them.
func TestMigrateReadsTheDatabaseAndTheOrganizationAlone(t *testing.T) {
	var stdout, stderr bytes.Buffer
	d := dbtest.Unmigrated(t)
	env := envOf(databaseEnv(d.OwnerConfig, map[string]string{
		"QUORUM_PLATFORM_LISTEN":        "0.0.0.0:8080",
		"QUORUM_PLATFORM_TLS_CERT_FILE": "/run/secrets/tls/tls.crt",
		"QUORUM_PLATFORM_LOG_LEVEL":     "loud",
	}))

	code := run([]string{"migrate"}, env, &stdout, &stderr)

	if want := "migrated the database from 0 to 20; organization default\n"; code != 0 || stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q, want 0, %q and nothing: migrate reads no public URL, issuer or TLS pair", code, stdout.String(), stderr.String(), want)
	}
}

func TestMigrateRefusesEverySettingItDislikesAndAVersionThatIsNone(t *testing.T) {
	t.Run("a setting", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run([]string{"migrate"}, envOf(map[string]string{"PGPASSWORD": "hunter2", "QUORUM_PLATFORM_ORGANIZATION": strings.Repeat("x", 101)}), &stdout, &stderr)

		if code != 2 || !strings.HasPrefix(stderr.String(), "PGPASSWORD: ") || !strings.Contains(stderr.String(), "QUORUM_PLATFORM_ORGANIZATION: ") {
			t.Errorf("exit %d with %q, want 2 and a line for each setting", code, stderr.String())
		}
		if strings.Contains(stderr.String(), "hunter2") {
			t.Errorf("stderr repeats the secret: %q", stderr.String())
		}
	})
	t.Run("a version", func(t *testing.T) {
		var stdout, stderr bytes.Buffer

		code := run([]string{"migrate", "down-to", "three"}, noEnv, &stdout, &stderr)

		if code != 2 || !strings.HasPrefix(stderr.String(), `migrate down-to: "three" is no version`) {
			t.Errorf("exit %d with %q, want 2 and the refusal of the version", code, stderr.String())
		}
	})
}

package main

import (
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// waiting is a serve whose database is at an address that nothing listens on until the test has it come.
type waiting struct {
	app, internal string
	// database is the address, and target the test database that comes there.
	database, target string
	stderr           platformtest.LockedBuffer
	exit             chan int
	began            time.Time
}

// serveWithoutDatabase starts serve before its database, which it waits for as long as wait says.
func serveWithoutDatabase(t *testing.T, wait string) *waiting {
	t.Helper()
	oldDrain := drainDelay
	drainDelay = 10 * time.Millisecond
	d := dbtest.New(t)
	address, err := url.Parse(d.AppConfig.URL)
	if err != nil {
		t.Fatal(err)
	}
	w := &waiting{app: freeAddress(t), internal: freeAddress(t), database: freeAddress(t), target: address.Host, exit: make(chan int, 1), began: time.Now()}
	address.Host = w.database
	env := envOf(databaseEnv(config.Database{URL: address.String(), PasswordFile: d.AppConfig.PasswordFile}, map[string]string{
		"QUORUM_PLATFORM_LISTEN":          w.app,
		"QUORUM_PLATFORM_INTERNAL_LISTEN": w.internal,
		"QUORUM_PLATFORM_DATABASE_WAIT":   wait,
	}))
	go func() { w.exit <- run([]string{"serve"}, env, io.Discard, &w.stderr) }()
	t.Cleanup(func() { drainDelay = oldDrain })
	return w
}

// comes puts the test database at the address serve was given.
func (w *waiting) comes(t *testing.T) {
	t.Helper()
	listener, err := net.Listen("tcp", w.database)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			from, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer from.Close()
				to, err := net.Dial("tcp", w.target)
				if err != nil {
					return
				}
				defer to.Close()
				go func() { _, _ = io.Copy(to, from); _ = to.Close() }()
				_, _ = io.Copy(from, to)
			}()
		}
	}()
}

// asks is what an address answers, 0 when nothing does.
func asks(address, path string) (status int, body string) {
	response, err := http.Get("http://" + address + path)
	if err != nil {
		return 0, ""
	}
	defer response.Body.Close()
	content, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(content)
}

// ends waits for serve to end by itself, or on the signal the test sent, and returns its exit code and how long it ran.
func (w *waiting) ends(t *testing.T) (code int, after time.Duration) {
	t.Helper()
	select {
	case code := <-w.exit:
		return code, time.Since(w.began)
	case <-time.After(20 * time.Second):
		t.Fatalf("serve did not end within 20 seconds; stderr:\n%s", w.stderr.String())
	}
	return 0, 0
}

func stopWithASignal(t *testing.T) {
	t.Helper()
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

func TestServeWaitsForADatabaseThatComes(t *testing.T) {
	w := serveWithoutDatabase(t, "1m")

	platformtest.WaitFor(t, func() bool { status, _ := asks(w.internal, "/livez"); return status == http.StatusOK })
	if status, body := asks(w.internal, "/readyz"); status != http.StatusServiceUnavailable || !strings.HasPrefix(body, "not ready: the database did not answer") {
		t.Errorf("/readyz answers %d %q while the database is awaited, want 503 and that it did not answer", status, body)
	}
	if status, _ := asks(w.app, "/v1/config"); status != 0 {
		t.Errorf("the app's port answers %d while the database is awaited, want nothing there", status)
	}
	platformtest.WaitFor(t, func() bool { return strings.Contains(w.stderr.String(), "waiting for the database") })

	w.comes(t)
	platformtest.WaitFor(t, func() bool { status, _ := asks(w.internal, "/readyz"); return status == http.StatusOK })
	if status, _ := asks(w.app, "/v1/config"); status != http.StatusOK {
		t.Errorf("the app's port answers %d once the platform is ready, want 200", status)
	}
	if !strings.Contains(w.stderr.String(), `"msg":"the database answered"`) {
		t.Errorf("the log does not say that the database answered:\n%s", w.stderr.String())
	}
	stopWithASignal(t)
	if code, _ := w.ends(t); code != 0 {
		t.Errorf("exit code %d after SIGTERM, want 0", code)
	}
}

func TestServeStopsWaitingAtItsBound(t *testing.T) {
	w := serveWithoutDatabase(t, "1500ms")

	code, after := w.ends(t)

	if code != 1 || !strings.Contains(w.stderr.String(), "serve: waited 1.5s: the database did not answer (") {
		t.Errorf("exit %d with %q, want 1 and that it waited 1.5s", code, w.stderr.String())
	}
	if after < 1500*time.Millisecond || after > 10*time.Second {
		t.Errorf("serve gave up after %s, want about the 1.5s it was told to wait", after)
	}
}

func TestServeDoesNotWaitWhenToldNotTo(t *testing.T) {
	w := serveWithoutDatabase(t, "0")

	code, _ := w.ends(t)

	if code != 1 || !strings.HasPrefix(w.stderr.String(), "serve: the database did not answer (") {
		t.Errorf("exit %d with %q, want 1 and nothing before that the database did not answer", code, w.stderr.String())
	}
}

func TestServeDoesNotWaitForAWrongPassword(t *testing.T) {
	d := dbtest.New(t)
	wrong := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(wrong, []byte("not-the-password"), 0o600); err != nil {
		t.Fatal(err)
	}
	absent, err := url.Parse(d.AppConfig.URL)
	if err != nil {
		t.Fatal(err)
	}
	absent.Path = "/no_such_database"
	for name, tc := range map[string]struct {
		database config.Database
		says     string
	}{
		"a wrong password":           {config.Database{URL: d.AppConfig.URL, PasswordFile: wrong}, "serve: the database refused the platform ("},
		"a database that is not one": {config.Database{URL: absent.String(), PasswordFile: d.AppConfig.PasswordFile}, "serve: the database refused the platform ("},
		"a database nobody migrated": {dbtest.Unmigrated(t).AppConfig, "serve: the database holds no schema yet"},
	} {
		t.Run(name, func(t *testing.T) {
			var stderr platformtest.LockedBuffer
			began := time.Now()

			code := run([]string{"serve"}, envOf(databaseEnv(tc.database, map[string]string{
				"QUORUM_PLATFORM_LISTEN":          freeAddress(t),
				"QUORUM_PLATFORM_INTERNAL_LISTEN": freeAddress(t),
			})), io.Discard, &stderr)

			if code != 1 || !strings.HasPrefix(stderr.String(), tc.says) {
				t.Errorf("exit %d with %q, want 1 and %q", code, stderr.String(), tc.says)
			}
			if after := time.Since(began); after > 10*time.Second {
				t.Errorf("serve ended after %s, want at once: the database had answered", after)
			}
		})
	}
}

func TestASignalEndsTheWait(t *testing.T) {
	w := serveWithoutDatabase(t, "10m")
	platformtest.WaitFor(t, func() bool { status, _ := asks(w.internal, "/livez"); return status == http.StatusOK })

	stopWithASignal(t)

	if code, after := w.ends(t); code != 0 || after > 10*time.Second {
		t.Errorf("exit %d after %s, want 0 at once: a platform told to stop has not failed; stderr:\n%s", code, after, w.stderr.String())
	}
}

package platformtest

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

// ListenOnLoopback binds a port on 127.0.0.1, closed when the test ends.
func ListenOnLoopback(t testing.TB) net.Listener {
	t.Helper()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	return ln
}

// Serve answers on ln until the test ends. The server's own log is dropped: a test that
// refuses a handshake on purpose, as the CA's test does, would print it to the output.
func Serve(t testing.TB, ln net.Listener, handler http.Handler) {
	t.Helper()
	s := &http.Server{Handler: handler, ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { _ = s.Serve(ln) }()
	t.Cleanup(func() { _ = s.Close() })
}

// WaitFor polls condition until it holds, and fails the test when it has not within 10
// seconds.
func WaitFor(t testing.TB, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("what the test waits for did not happen within 10 seconds")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// Running is a server that Run started on sockets: where its two ports are, and, once
// Done is closed, what server.Run returned.
type Running struct {
	// App and Internal are the addresses of the app's port and the internal port.
	App, Internal string
	// Done is closed once server.Run has returned, and Err is what it returned.
	Done chan struct{}
	Err  error
}

// Start runs the server on two loopback sockets it binds first, so that it knows the ports
// and opens at localhost on the app's: cfg's addresses and public URL are replaced by them,
// over https when it holds a TLS pair. The server is stopped when the test ends.
func Start(t testing.TB, cfg config.Config, deps server.Deps) *Running {
	t.Helper()
	appLn, internalLn := ListenOnLoopback(t), ListenOnLoopback(t)
	cfg.Listen, cfg.InternalListen = appLn.Addr().String(), internalLn.Addr().String()
	scheme := "http"
	if cfg.TLSCertFile != "" {
		scheme = "https"
	}
	_, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		t.Fatal(err)
	}
	cfg.PublicURL = &url.URL{Scheme: scheme, Host: "localhost:" + port}
	deps.AppListener, deps.InternalListener = appLn, internalLn
	return Run(t, cfg, deps)
}

// Run runs the server on the sockets deps holds, which cfg's addresses name, until the
// test ends: it waits for the server to answer its probe, and then, at the end, for it to
// stop, which it must do cleanly. Its drain delay is a millisecond unless deps says other.
func Run(t testing.TB, cfg config.Config, deps server.Deps) *Running {
	t.Helper()
	if deps.DrainDelay == 0 {
		deps.DrainDelay = time.Millisecond
	}
	ctx, cancel := context.WithCancel(context.Background())
	r := &Running{App: cfg.Listen, Internal: cfg.InternalListen, Done: make(chan struct{})}
	go func() {
		r.Err = server.Run(ctx, cfg, deps)
		close(r.Done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-r.Done:
			if r.Err != nil {
				t.Errorf("the server stopped with %v", r.Err)
			}
		case <-time.After(10 * time.Second):
			t.Error("the server did not stop within 10 seconds of its context ending")
		}
	})
	WaitFor(t, func() bool { return alive("http://" + r.Internal + "/livez") })
	return r
}

// alive says whether a probe answers 200.
func alive(probe string) bool {
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, probe, nil)
	if err != nil {
		return false
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

package api_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// gated serves GET /file on ln, which answers one request at a time with a file of that size, sent within a time.
func gated(t *testing.T, ln net.Listener, size int, within time.Duration) net.Addr {
	t.Helper()
	a, reg := newAPI()
	type output struct {
		ContentType string `header:"Content-Type"`
		Body        []byte
	}
	file := []byte(strings.Repeat("x", size))
	api.Register(a, reg, huma.Operation{
		OperationID: "get-file",
		Method:      http.MethodGet,
		Path:        "/file",
		Middlewares: huma.Middlewares{
			api.AtMost(1, func() *problem.Problem {
				return problem.New(http.StatusServiceUnavailable, "file.busy", "A file is being sent.").WithHeader("Retry-After", "5")
			}),
			api.SentWithin(within),
		},
	}, routes.Public, func(context.Context, *struct{}) (*output, error) {
		return &output{ContentType: "text/plain", Body: file}, nil
	})
	platformtest.Serve(t, ln, a.Adapter())
	return ln.Addr()
}

func getFile(t *testing.T, client *http.Client, at net.Addr) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+at.String()+"/file", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, string(body)
}

// A client that asks for a file and reads none of it holds a place for as long as the file may take to send, and no longer.
func TestAPlaceIsFreeAgainWhenTheClientReadsNothing(t *testing.T) {
	const size = 32 << 20
	at := gated(t, platformtest.ListenOnLoopback(t), size, time.Second)
	idle, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", at.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = idle.Close() }()
	if _, err := fmt.Fprintf(idle, "GET /file HTTP/1.1\r\nHost: %s\r\n\r\n", at); err != nil {
		t.Fatal(err)
	}
	// Its first line is read, so that the file is being sent.
	if _, err := bufio.NewReaderSize(idle, 16).ReadString('\n'); err != nil {
		t.Fatal(err)
	}

	res, body := getFile(t, http.DefaultClient, at)

	if res.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, `"code":"file.busy"`) {
		t.Fatalf("beside a file that is being sent a request answered %d %.200q, want 503 file.busy", res.StatusCode, body)
	}
	if got := res.Header.Get("Content-Type") + " " + res.Header.Get("Retry-After"); got != "application/problem+json 5" {
		t.Errorf("the refusal's headers are %q, want a problem's and Retry-After 5", got)
	}
	platformtest.WaitFor(t, func() bool {
		res, body := getFile(t, http.DefaultClient, at)
		return res.StatusCode == http.StatusOK && len(body) == size
	})
}

// timed is a listener whose connections count what the server writes to them with no deadline set.
type timed struct {
	net.Listener
	unbounded atomic.Int32
}

func (l *timed) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	return &timedConn{Conn: conn, unbounded: &l.unbounded}, err
}

type timedConn struct {
	net.Conn
	bounded   atomic.Bool
	unbounded *atomic.Int32
}

func (c *timedConn) SetWriteDeadline(at time.Time) error {
	c.bounded.Store(!at.IsZero())
	return c.Conn.SetWriteDeadline(at)
}

func (c *timedConn) Write(p []byte) (int, error) {
	if !c.bounded.Load() {
		c.unbounded.Add(1)
	}
	return c.Conn.Write(p)
}

// The server sends the end of an answer once its handler has returned, which is the whole of a small one: a client that reads
// nothing would keep the connection of it for good.
func TestTheEndOfAFileIsSentWithinItsTimeToo(t *testing.T) {
	ln := &timed{Listener: platformtest.ListenOnLoopback(t)}
	at := gated(t, ln, 1, time.Minute)

	if res, body := getFile(t, http.DefaultClient, at); res.StatusCode != http.StatusOK || body != "x" {
		t.Fatalf("the file answered %d %q", res.StatusCode, body)
	}

	if n := ln.unbounded.Load(); n != 0 {
		t.Errorf("%d writes of the answer had no time to end in, want none", n)
	}
}

// The time a file may take to send is of that request alone: the connection serves others after it.
func TestTheTimeToSendIsOfOneRequest(t *testing.T) {
	const within = 200 * time.Millisecond
	at := gated(t, platformtest.ListenOnLoopback(t), 1<<20, within)
	dials := 0
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		dials++
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}}
	defer client.CloseIdleConnections()

	for range 2 {
		if res, body := getFile(t, client, at); res.StatusCode != http.StatusOK || len(body) != 1<<20 {
			t.Fatalf("the file answered %d with %d bytes", res.StatusCode, len(body))
		}
		// What the connection serves next is another route, which sets no time of its own.
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+at.String()+"/nothing", http.NoBody)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(within + 100*time.Millisecond)
		res, err := client.Do(req)
		if err != nil {
			t.Fatalf("the connection was of no use after the file's time had passed: %v", err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
	}
	if dials != 1 {
		t.Errorf("%d connections were made, want the one: the second request went over another, which proves nothing", dials)
	}
}

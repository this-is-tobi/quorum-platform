package tokens_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

// A form that does not arrive within its time is answered as every route answers a body that is late, 408 request.timeout,
// and not as a form that is malformed. The service is on a real server, since the deadline is the connection's: a body
// that promises 100 bytes and sends 11 is cut when the time runs out. The service is registered alone, on the mux of its
// registry, since the platform's own is given the one deadline of 10 seconds.
func TestAFormThatDoesNotArriveInTimeIsRequestTimeout(t *testing.T) {
	var reg routes.Registry
	tokens.Register(api.New(&reg, "test"), &reg, tokens.Deps{
		Verifier: citrust.New(nil, http.DefaultClient, time.Now), PublicURL: "http://" + platformtest.LocalHost,
		Limiter: api.NewSourceLimiter(60, 20, 600, 100, time.Now), FormTimeout: 200 * time.Millisecond,
	})
	s := httptest.NewServer(reg.Mux(nil))
	t.Cleanup(s.Close)
	conn, err := net.Dial("tcp", strings.TrimPrefix(s.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	request := "POST /v1/token HTTP/1.1\r\nHost: " + platformtest.LocalHost + "\r\nX-Quorum-Platform: 1\r\n" +
		"Content-Type: " + formType + "\r\nContent-Length: 100\r\n\r\ngrant_type="
	if _, err := conn.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if resp.StatusCode != http.StatusRequestTimeout || !strings.Contains(string(body), `"code":"request.timeout"`) ||
		!strings.Contains(string(body), "The request did not arrive within 200ms: try again.") {
		t.Errorf("answered %d %q, want 408 request.timeout", resp.StatusCode, body)
	}
	if resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Pragma") != "no-cache" {
		t.Errorf("the answer may be cached: Cache-Control %q, Pragma %q", resp.Header.Get("Cache-Control"), resp.Header.Get("Pragma"))
	}
}

// A client that went away while its form was read is no failure of the platform's: 499 request.abandoned, which the log
// says at INFO and the count of requests carries, as on every route. A body that cannot be read for another reason is
// the service's own 400.
func TestAFormWhoseClientWentAwayIsAbandonedAndAnotherReadErrorIsMalformed(t *testing.T) {
	e := newEnv(t)
	brokenBody := func(r *http.Request) { r.Body = io.NopCloser(iotest.ErrReader(io.ErrUnexpectedEOF)) }

	t.Run("the request's context is done", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		rec := e.post(formType, "", brokenBody, func(r *http.Request) { *r = *r.WithContext(ctx) })

		body := platformtest.ProblemOf(t, rec)
		if rec.Code != 499 || body["code"] != "request.abandoned" || body["title"] != "The request was abandoned by its client." {
			t.Errorf("answered %d %v, want 499 request.abandoned", rec.Code, body)
		}
		if !strings.Contains(e.Logs.String(), `"msg":"a request was abandoned by its client"`) {
			t.Errorf("the log does not say that the request was abandoned:\n%s", e.Logs)
		}
	})
	t.Run("the request's context is alive", func(t *testing.T) {
		rec := e.post(formType, "", brokenBody)

		refused(t, rec, http.StatusBadRequest, "token.invalid-request", "invalid_request", titleInvalidRequest)
	})
}

// The form is read under a deadline of ten seconds, which the connection holds. Where the connection cannot hold one,
// the limit cannot be kept, so the form is not read: 500 internal, with the cause in the log.
func TestAFormIsReadUnderADeadlineOfTenSecondsOrNotAtAll(t *testing.T) {
	e := newEnv(t)

	t.Run("a connection that holds a deadline", func(t *testing.T) {
		rec := &deadlines{ResponseRecorder: httptest.NewRecorder()}
		before := time.Now()

		e.Handler.ServeHTTP(rec, e.request(formType, e.form(e.token()).Encode()))

		issued(t, rec.ResponseRecorder)
		if len(rec.set) == 0 {
			t.Fatal("no read deadline was set")
		}
		if first := rec.set[0].Sub(before); first < 9*time.Second || first > 11*time.Second {
			t.Errorf("the form's read deadline is %v ahead, want 10 seconds", first)
		}
	})
	t.Run("a connection that holds none", func(t *testing.T) {
		rec := httptest.NewRecorder()

		e.Handler.ServeHTTP(rec, e.request(formType, e.form(e.token()).Encode()))

		body := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusInternalServerError || body["code"] != "internal" {
			t.Errorf("answered %d %v, want 500 internal", rec.Code, body)
		}
		if !strings.Contains(e.Logs.String(), "the form's read deadline cannot be set") {
			t.Errorf("the log does not hold the cause:\n%s", e.Logs)
		}
		if n := e.submitTokens(); n != 1 {
			t.Errorf("the submit tokens are %d, want the first subtest's alone: a form that was not read is no exchange", n)
		}
	})
}

package problem_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

func TestAProblemWritesTheHeadersItWasGiven(t *testing.T) {
	rec := httptest.NewRecorder()

	problem.Write(rec, problem.New(http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.").WithHeader("Retry-After", "30"))

	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After is %q, want 30", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("Content-Type is %q: a header of the problem must not replace it", got)
	}
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status %d, want 503", rec.Code)
	}
}

func TestAProblemWithAHeaderNeverPutsItInItsBody(t *testing.T) {
	body, err := json.Marshal(problem.New(http.StatusUnauthorized, "auth.token-invalid", "t").WithHeader("WWW-Authenticate", `Bearer error="invalid_token"`))
	if err != nil {
		t.Fatal(err)
	}

	var members map[string]any
	if err := json.Unmarshal(body, &members); err != nil {
		t.Fatal(err)
	}
	for name := range members {
		switch name {
		case "type", "title", "status", "code":
		default:
			t.Errorf("the body holds a member %q: %s", name, body)
		}
	}
}

func TestAProblemCarriesTheMembersOfAnOAuthError(t *testing.T) {
	p := problem.New(http.StatusBadRequest, "token.audience", "The audience is not this platform's address.")
	p.OAuthError, p.ErrorDescription = "invalid_target", p.Title

	body, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	var members map[string]any
	if err := json.Unmarshal(body, &members); err != nil {
		t.Fatal(err)
	}
	if members["error"] != "invalid_target" || members["error_description"] != p.Title {
		t.Errorf("the body is %s, want error and error_description as RFC 6749 section 5.2 writes them", body)
	}
	plain, err := json.Marshal(problem.New(http.StatusNotFound, "project.not-found", "No such project."))
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"type":"about:blank","title":"No such project.","status":404,"code":"project.not-found"}` {
		t.Errorf("a problem with no OAuth error is %s: the two members are left out", plain)
	}
}

func TestAProblemIsTheHeadersErrorHumaReads(t *testing.T) {
	p := problem.New(http.StatusTooManyRequests, "request.throttled", "t").WithHeader("Retry-After", "3")

	if got := p.GetHeaders().Get("Retry-After"); got != "3" {
		t.Errorf("GetHeaders holds Retry-After %q, want 3", got)
	}
	if got := problem.New(http.StatusNotFound, "project.not-found", "t").GetHeaders(); got == nil || len(got) != 0 {
		t.Errorf("a problem given no header has %v, want an empty map that huma.ErrorWithHeaders may add to", got)
	}
}

func TestHumaMayAddHeadersToAProblem(t *testing.T) {
	rec := httptest.NewRecorder()
	err := huma.ErrorWithHeaders(problem.New(http.StatusTooManyRequests, "request.throttled", "t"), http.Header{"Retry-After": {"60"}})

	var p *problem.Problem
	if !errors.As(err, &p) {
		t.Fatalf("the error is %T, want the problem", err)
	}
	problem.Write(rec, p)

	if rec.Header().Get("Retry-After") != "60" || rec.Code != http.StatusTooManyRequests {
		t.Errorf("answered %d with Retry-After %q, want 429 and 60", rec.Code, rec.Header().Get("Retry-After"))
	}
}

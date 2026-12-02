package platformtest

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

// ProblemOf is the problem a response is, which it must be as the API answers it: of
// the content type RFC 9457 names, and a JSON object.
func ProblemOf(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("content type %q, want application/problem+json (status %d, body %q)", got, rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is no JSON: %v", rec.Body, err)
	}
	return body
}

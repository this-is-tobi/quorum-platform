package authn_test

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// aJWT is a made-up JWT, three base64url parts without padding joined by dots: the header {"alg":"RS256","typ":"JWT"},
// the payload {"sub":"x"} and a signature that signs nothing. It is built here rather than written out, so that no literal
// in the file reads as a key to a secret scanner.
func aJWT() string {
	part := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	return strings.Join([]string{part(`{"alg":"RS256","typ":"JWT"}`), part(`{"sub":"x"}`), part("signature")}, ".")
}

// A request that carries an Authorization header is authenticated by it alone. Whatever the header holds that is no submit
// token the platform issued, the answer is the token's, 401 auth.token-invalid with the challenge of RFC 6750, and the
// session's cookie beside it is never read: it would have been an admin's.
func TestAnyAuthorizationIsReadAlone(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	admin, _ := p.SignIn("ada", authz.Admin)
	const upload = "/v1/projects/alpha/runs"
	token := aJWT()
	unprefixed := strings.Repeat("A", 43)
	unknown := "qps_" + strings.Repeat("A", 43)

	t.Run("the cookie alone is the admin's rights", func(t *testing.T) {
		// An admin's upload of a body that is no result is read by the handler, which refuses it as one.
		rec := p.Do(http.MethodPost, upload, admin, "{}")

		if got := platformtest.ProblemOf(t, rec); rec.Code != http.StatusUnprocessableEntity || got["code"] != "upload.not-a-result" {
			t.Fatalf("answered %d %v, want the handler's 422 upload.not-a-result: the cookie holds nothing", rec.Code, got)
		}
	})

	for _, tc := range []struct {
		name   string
		values []string
	}{
		{"Basic", []string{"Basic dXNlcjpwYXNzd29yZA=="}},
		{"a raw JWT", []string{token}},
		{"a JWT as a bearer", []string{"Bearer " + token}},
		{"a bearer with no prefix", []string{"Bearer " + unprefixed}},
		{"a bearer with no token", []string{"Bearer"}},
		{"a bearer with an empty token", []string{"Bearer "}},
		{"a token too short", []string{"Bearer qps_short"}},
		{"a token too long", []string{"Bearer " + unknown + "A"}},
		{"a token no row holds", []string{"Bearer " + unknown}},
		{"a header that is empty", []string{""}},
		{"two headers", []string{"Bearer " + unknown, "Bearer " + unknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := p.DoWith(http.MethodPost, upload, admin, "{}", http.Header{"Authorization": tc.values})

			got := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnauthorized || got["code"] != "auth.token-invalid" {
				t.Errorf("answered %d %v, want 401 auth.token-invalid and never the admin's rights", rec.Code, got)
			}
			if challenge := rec.Header().Get("WWW-Authenticate"); challenge != `Bearer error="invalid_token"` {
				t.Errorf("WWW-Authenticate is %q, want the invalid_token challenge", challenge)
			}
		})
	}

	t.Run("a route that takes no token refuses any header", func(t *testing.T) {
		for _, value := range []string{"Basic dXNlcjpwYXNzd29yZA==", "Bearer " + unknown, ""} {
			rec := p.DoWith(http.MethodGet, "/v1/projects", admin, "", http.Header{"Authorization": {value}})

			got := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnauthorized || got["code"] != "auth.token-not-accepted" {
				t.Errorf("%q answered %d %v, want 401 auth.token-not-accepted", value, rec.Code, got)
			}
		}
	})
}

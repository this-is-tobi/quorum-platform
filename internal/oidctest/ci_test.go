package oidctest_test

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
)

const (
	ciRequestToken = "ci-request-token-for-tests"
	ciAudience     = "https://platform.example.com"
)

// ciDefaults is a run of a workflow of example/project, every field set.
var ciDefaults = oidctest.CIClaims{
	Repository: "example/project", Owner: "example", Workflow: ".github/workflows/quorum.yml",
	Ref: "refs/heads/main", SHA: strings.Repeat("a", 40), Event: "push", Actor: "octocat",
	RunnerEnvironment: "github-hosted", RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
}

// startForge is a provider that answers CI tokens of ciDefaults to ciRequestToken.
func startForge(t *testing.T, change func(*oidctest.Options)) *oidctest.Provider {
	t.Helper()
	return start(t, func(o *oidctest.Options) {
		o.CIRequestToken, o.CIDefaults = ciRequestToken, ciDefaults
		if change != nil {
			change(o)
		}
	})
}

// requestCIToken asks the forge's token endpoint as a CI job does, with the Authorization header as given
// ("" sends none), and returns the status and the answer's value.
func requestCIToken(t *testing.T, p *oidctest.Provider, query url.Values, authorization string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, p.URL()+"/actions/token?"+query.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	response, err := browser.Do(request)
	if err != nil {
		t.Fatalf("the CI token endpoint: %v", err)
	}
	defer response.Body.Close()
	var answer struct {
		Value string `json:"value"`
	}
	_ = json.NewDecoder(response.Body).Decode(&answer)
	return response.StatusCode, answer.Value
}

// parts reads a compact token's header and claims without checking its signature, and returns its
// third part as written.
func parts(t *testing.T, raw string) (header, claims map[string]any, signature string) {
	t.Helper()
	words := strings.Split(raw, ".")
	if len(words) != 3 {
		t.Fatalf("the token has %d parts, want 3", len(words))
	}
	for i, into := range []*map[string]any{&header, &claims} {
		decoded, err := base64.RawURLEncoding.DecodeString(words[i])
		if err != nil {
			t.Fatalf("part %d: %v", i, err)
		}
		if err := json.Unmarshal(decoded, into); err != nil {
			t.Fatalf("part %d: %v", i, err)
		}
	}
	return header, claims, words[2]
}

// signedByTheProvider says whether the provider's own key set verifies the token's signature.
func signedByTheProvider(t *testing.T, p *oidctest.Provider, raw string) bool {
	t.Helper()
	document, err := json.Marshal(getJSON(t, discovery(t, p)["jwks_uri"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(document, &keys); err != nil || len(keys.Keys) != 1 {
		t.Fatalf("the key set: %v, %d keys", err, len(keys.Keys))
	}
	parsed, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatalf("the token: %v", err)
	}
	var claims map[string]any
	return parsed.Claims(keys.Keys[0], &claims) == nil
}

func TestTheForgeAnswersACITokenToItsRequestToken(t *testing.T) {
	p := startForge(t, nil)

	status, value := requestCIToken(t, p, url.Values{"audience": {ciAudience}}, "bearer "+ciRequestToken)

	if status != http.StatusOK || value == "" {
		t.Fatalf("the endpoint answered %d with value %q, want 200 and a token", status, value)
	}
	claims := claimsOf(t, p, value)
	for name, want := range map[string]any{
		"iss": p.URL(), "aud": ciAudience, "sub": "repo:example/project:ref:refs/heads/main",
		"repository": "example/project", "repository_owner": "example",
		"repository_id": "74", "repository_owner_id": "65", "run_id": "9001", "run_attempt": "1",
		"ref": "refs/heads/main", "ref_type": "branch", "sha": strings.Repeat("a", 40), "event_name": "push",
		"workflow_ref":     "example/project/.github/workflows/quorum.yml@refs/heads/main",
		"job_workflow_ref": "example/project/.github/workflows/quorum.yml@refs/heads/main",
		"actor":            "octocat", "runner_environment": "github-hosted",
	} {
		if claims[name] != want {
			t.Errorf("%s is %v, want %v", name, claims[name], want)
		}
	}
	issuedAt, expires := claims["iat"].(float64), claims["exp"].(float64)
	if expires-issuedAt != 300 || claims["nbf"] != claims["iat"] {
		t.Errorf("iat %v, nbf %v and exp %v: want a token of five minutes that is valid from its issue", issuedAt, claims["nbf"], expires)
	}
	if jti, _ := claims["jti"].(string); jti == "" {
		t.Error("the token has no jti")
	}
	if !slices.Contains(p.Issued(), value) {
		t.Error("Issued() lacks the CI token")
	}
	_, other := requestCIToken(t, p, url.Values{"audience": {ciAudience}}, "bearer "+ciRequestToken)
	if claimsOf(t, p, other)["jti"] == claims["jti"] {
		t.Error("two tokens share a jti")
	}
}

func TestTheForgeNamesGitHubsDefaultAudienceWhenNoneIsAsked(t *testing.T) {
	p := startForge(t, nil)

	_, value := requestCIToken(t, p, nil, "Bearer "+ciRequestToken)

	if aud := claimsOf(t, p, value)["aud"]; aud != "https://github.com/example" {
		t.Errorf("aud is %v, want the repository owner's URL, as GitHub's endpoint answers with no audience", aud)
	}
}

func TestTheForgeRefusesAnotherRequestToken(t *testing.T) {
	p := startForge(t, nil)
	cases := map[string]string{
		"no header":           "",
		"another token":       "bearer another-request-token",
		"a prefix of it":      "bearer " + ciRequestToken[:10],
		"it with more":        "bearer " + ciRequestToken + "x",
		"another scheme":      "Basic " + ciRequestToken,
		"the token alone":     ciRequestToken,
		"an empty bearer":     "bearer ",
		"the scheme alone":    "bearer",
		"the token, no space": "bearer" + ciRequestToken,
	}
	for name, authorization := range cases {
		t.Run(name, func(t *testing.T) {
			status, value := requestCIToken(t, p, url.Values{"audience": {ciAudience}}, authorization)

			if status != http.StatusUnauthorized || value != "" {
				t.Errorf("answered %d with value %q, want 401 and no token", status, value)
			}
		})
	}
	if len(p.Issued()) != 0 {
		t.Errorf("the refused requests made %d tokens, want none", len(p.Issued()))
	}
}

func TestTheForgeServesNoCITokenEndpointWithoutARequestToken(t *testing.T) {
	p := start(t, nil)

	status, _ := requestCIToken(t, p, url.Values{"audience": {ciAudience}}, "bearer "+ciRequestToken)

	if status != http.StatusNotFound {
		t.Errorf("the endpoint answered %d, want 404: there is none", status)
	}
}

func TestACITokenIsWhatItsClaimsSay(t *testing.T) {
	p := start(t, nil)
	issuedAt := time.Unix(1_800_000_000, 0)
	cases := []struct {
		name   string
		change func(*oidctest.CIClaims)
		check  func(t *testing.T, header, claims map[string]any)
	}{
		{"the zero values", func(c *oidctest.CIClaims) {}, func(t *testing.T, header, claims map[string]any) {
			if header["alg"] != "RS256" || header["kid"] == "" || header["kid"] == nil || claims["iss"] != p.URL() {
				t.Errorf("header %v and iss %v, want RS256 under the provider's kid and its issuer", header, claims["iss"])
			}
			if claims["job_workflow_ref"] != "example/project/.github/workflows/quorum.yml@refs/heads/main" {
				t.Errorf("job_workflow_ref is %v, want <repository>/<workflow>@<ref>", claims["job_workflow_ref"])
			}
		}},
		{"the ids as integers", func(c *oidctest.CIClaims) { c.NumericIDs = true }, func(t *testing.T, _, claims map[string]any) {
			for name, want := range map[string]float64{"repository_id": 74, "repository_owner_id": 65, "run_id": 9001, "run_attempt": 1} {
				if claims[name] != want {
					t.Errorf("%s is %#v, want the number %v", name, claims[name], want)
				}
			}
		}},
		{"two audiences", func(c *oidctest.CIClaims) { c.Audience = "https://a.example.com https://b.example.com" }, func(t *testing.T, _, claims map[string]any) {
			if got, _ := claims["aud"].([]any); len(got) != 2 || got[0] != "https://a.example.com" || got[1] != "https://b.example.com" {
				t.Errorf("aud is %v, want the two audiences as a list", claims["aud"])
			}
		}},
		{"the time as given", func(c *oidctest.CIClaims) { c.IssuedAt, c.Lifetime = issuedAt, 15*time.Minute }, func(t *testing.T, _, claims map[string]any) {
			if claims["iat"] != float64(issuedAt.Unix()) || claims["nbf"] != claims["iat"] || claims["exp"] != float64(issuedAt.Add(15*time.Minute).Unix()) {
				t.Errorf("iat %v, nbf %v, exp %v, want the issue time and fifteen minutes after it", claims["iat"], claims["nbf"], claims["exp"])
			}
		}},
		{"the values as given", func(c *oidctest.CIClaims) {
			c.JTI, c.Issuer, c.JobWorkflowRef, c.Ref = "jti-1", "https://other.example.com", "example/shared/.github/workflows/x.yml@refs/heads/main", "refs/tags/v1"
		}, func(t *testing.T, _, claims map[string]any) {
			for name, want := range map[string]any{
				"jti": "jti-1", "iss": "https://other.example.com", "ref_type": "tag",
				"job_workflow_ref": "example/shared/.github/workflows/x.yml@refs/heads/main",
				"workflow_ref":     "example/project/.github/workflows/quorum.yml@refs/tags/v1",
			} {
				if claims[name] != want {
					t.Errorf("%s is %v, want %v", name, claims[name], want)
				}
			}
		}},
		{"a claim omitted", func(c *oidctest.CIClaims) { c.Omit = []string{"jti", "exp", "repository_id"} }, func(t *testing.T, _, claims map[string]any) {
			for _, name := range []string{"jti", "exp", "repository_id"} {
				if _, there := claims[name]; there {
					t.Errorf("the claim %s is written, want it omitted", name)
				}
			}
			if _, there := claims["iat"]; !there {
				t.Error("iat is gone with the claims omitted")
			}
		}},
		{"HS256", func(c *oidctest.CIClaims) { c.Algorithm = "HS256" }, func(t *testing.T, header, _ map[string]any) {
			if header["alg"] != "HS256" {
				t.Errorf("alg is %v, want HS256", header["alg"])
			}
		}},
		{"none", func(c *oidctest.CIClaims) { c.Algorithm = "none" }, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := ciDefaults
			tc.change(&c)

			raw, err := p.CIToken(c)

			if err != nil {
				t.Fatal(err)
			}
			header, claims, signature := parts(t, raw)
			if tc.check != nil {
				tc.check(t, header, claims)
			}
			if c.Algorithm == "none" && (header["alg"] != "none" || signature != "") {
				t.Errorf("alg %v with signature %q, want none and no signature", header["alg"], signature)
			}
			if c.Algorithm == "" && !signedByTheProvider(t, p, raw) {
				t.Error("the provider's key set does not verify the signature")
			}
		})
	}
}

func TestAForeignKeySignsUnderTheProvidersKeyID(t *testing.T) {
	p := start(t, nil)
	c := ciDefaults
	c.ForeignKey = true

	raw, err := p.CIToken(c)

	if err != nil {
		t.Fatal(err)
	}
	genuine, err := p.CIToken(ciDefaults)
	if err != nil {
		t.Fatal(err)
	}
	foreignHeader, _, _ := parts(t, raw)
	genuineHeader, _, _ := parts(t, genuine)
	if foreignHeader["kid"] != genuineHeader["kid"] {
		t.Errorf("the foreign key's token names the kid %v, want the provider's, %v", foreignHeader["kid"], genuineHeader["kid"])
	}
	if signedByTheProvider(t, p, raw) {
		t.Error("the provider's key set verifies a token the foreign key signed")
	}
}

func TestACITokenTheForgeCannotWriteIsAnError(t *testing.T) {
	p := start(t, nil)
	cases := map[string]func(*oidctest.CIClaims){
		"an algorithm it does not sign with": func(c *oidctest.CIClaims) { c.Algorithm = "ES256" },
		"a claim to omit it does not write":  func(c *oidctest.CIClaims) { c.Omit = []string{"no_such_claim"} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			c := ciDefaults
			change(&c)

			if raw, err := p.CIToken(c); err == nil {
				t.Errorf("CIToken made %q, want an error", raw)
			}
		})
	}
}

func TestAForgeWhoseClaimsItCannotWriteIsRefusedAtStart(t *testing.T) {
	cases := map[string]func(*oidctest.CIClaims){
		"an algorithm it does not sign with": func(c *oidctest.CIClaims) { c.Algorithm = "ES256" },
		"a claim to omit it does not write":  func(c *oidctest.CIClaims) { c.Omit = []string{"no_such_claim"} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			defaults := ciDefaults
			change(&defaults)

			_, err := oidctest.NewProvider("http://127.0.0.1:1", oidctest.Options{
				ClientID: clientID, ClientSecret: clientSecret, RedirectURI: redirectURI, Users: users,
				CIRequestToken: ciRequestToken, CIDefaults: defaults,
			})

			if err == nil || !strings.Contains(err.Error(), "the CI claims") {
				t.Errorf("NewProvider answered %v, want the refusal of the CI claims", err)
			}
		})
	}
}

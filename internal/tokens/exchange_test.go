package tokens_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

const (
	slug         = "example-project"
	bindingName  = "ci"
	tokenPath    = "/v1/token"
	formType     = "application/x-www-form-urlencoded"
	grantType    = "urn:ietf:params:oauth:grant-type:token-exchange"
	idTokenType  = "urn:ietf:params:oauth:token-type:id_token"
	accessType   = "urn:ietf:params:oauth:token-type:access_token"
	workflowPath = ".github/workflows/quorum.yml"
	wrongTarget  = "https://other.example.com"
)

// The problems of Decision 3, as the API's page writes them: each test holds the code to its title in words of its
// own, so that a title edited in the code is seen here.
const (
	titleInvalidRequest   = "The token request is malformed: it needs grant_type, subject_token, subject_token_type, audience and resource, each once, as RFC 8693 writes them."
	titleUnsupportedGrant = "The token service takes a token exchange or a device code, and no other grant."
	titleAudience         = "The audience is not this platform's address."
	titleUntrustedIssuer  = "The CI token's issuer is not one this platform trusts."
	titleInvalid          = "The CI token did not verify: its signature, its audience or its times are wrong."
	titleStale            = "The CI token was issued more than 10 minutes ago: ask the CI for a new one."
	titleReplayed         = "The CI token was exchanged already: ask the CI for a new one."
	titleEventRefused     = "The CI token is of a pull_request_target run, which never submits."
	titleNoBinding        = "No trust binding of the project named accepts the CI token's claims."
	titleUnavailable      = "The CI token's issuer did not answer, so the token cannot be verified: try again."
)

// a push to main of example/project, every claim the forge writes set.
var pushToMain = oidctest.CIClaims{
	Repository: "example/project", Owner: "example", Workflow: workflowPath, Ref: "refs/heads/main",
	SHA: strings.Repeat("a", 40), Event: "push", Actor: "octocat", RunnerEnvironment: "github-hosted",
	RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
}

// serveForge is a CI forge on the loopback, whose issuer is its address: it is closed at the test's end, or earlier by
// the caller.
func serveForge(t testing.TB) (*oidctest.Provider, *httptest.Server) {
	t.Helper()
	server := httptest.NewUnstartedServer(nil)
	forge, err := oidctest.NewProvider("http://"+server.Listener.Addr().String(), oidctest.Options{
		ClientID: "ci-forge", ClientSecret: "ci-forge-secret", RedirectURI: "https://platform.example.com/auth/callback",
		Users: []oidctest.User{{Subject: "unused", Name: "Unused", Email: "unused@example.com"}},
	})
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	server.Config.Handler = forge.Handler()
	server.Start()
	t.Cleanup(server.Close)
	return forge, server
}

// env is a platform whose project example-project trusts the workflow of example/project (push and pull_request) as
// the forge issues it, with a clock a test moves.
type env struct {
	*platformtest.Platform
	forge    *oidctest.Provider
	clock    *platformtest.Clock
	admin    *http.Cookie
	project  uuid.UUID
	audience string
}

// newEnv trusts the forge and the issuers given besides it.
func newEnv(t *testing.T, besides ...string) *env {
	t.Helper()
	forge, _ := serveForge(t)
	return newEnvOf(t, forge, besides...)
}

func newEnvOf(t *testing.T, forge *oidctest.Provider, besides ...string) *env {
	t.Helper()
	return newEnvLimited(t, forge, nil, besides...)
}

// newEnvLimited is newEnvOf with the limit per source given, or the platform's own when it is nil.
func newEnvLimited(t *testing.T, forge *oidctest.Provider, limiter *api.SourceLimiter, besides ...string) *env {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{
		Clock: clock.Now, CI: config.CI{Issuers: append([]string{forge.URL()}, besides...)}, Limiter: limiter,
	})
	e := &env{Platform: p, forge: forge, clock: clock, project: p.AddProject(slug), audience: p.Config.PublicURL.String()}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	body, err := json.Marshal(map[string]any{
		"issuer": forge.URL(), "repository": "example/project", "repositoryId": 74, "ownerId": 65,
		"workflow": workflowPath, "events": []string{"push", "pull_request"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rec := e.Do(http.MethodPut, "/v1/projects/"+slug+"/trust-bindings/"+bindingName, e.admin, string(body)); rec.Code != http.StatusCreated {
		t.Fatalf("adding the binding answered %d %q, want 201", rec.Code, rec.Body)
	}
	return e
}

// token is the forge's token of a push to main of the platform's own audience and the clock's now, changed by what
// edits say.
func (e *env) token(edits ...func(*oidctest.CIClaims)) string {
	e.T.Helper()
	return e.tokenOf(e.forge, edits...)
}

func (e *env) tokenOf(forge *oidctest.Provider, edits ...func(*oidctest.CIClaims)) string {
	e.T.Helper()
	claims := pushToMain
	claims.Audience, claims.IssuedAt = e.audience, e.clock.Now()
	for _, edit := range edits {
		edit(&claims)
	}
	raw, err := forge.CIToken(claims)
	if err != nil {
		e.T.Fatal(err)
	}
	return raw
}

// form is a token exchange of the subject token, for the project, as the platform asks for it.
func (e *env) form(subject string) url.Values {
	return url.Values{
		"grant_type": {grantType}, "subject_token": {subject}, "subject_token_type": {idTokenType},
		"audience": {e.audience}, "resource": {e.audience + "/v1/projects/" + slug},
	}
}

// deadlines is a response recorder that takes the read deadlines a handler sets, as the connection of a server does, and
// keeps them.
type deadlines struct {
	*httptest.ResponseRecorder
	set []time.Time
}

func (d *deadlines) SetReadDeadline(deadline time.Time) error {
	d.set = append(d.set, deadline)
	return nil
}

// request is a request to the token service as the CI's runner would send it, from one source, which edits may change.
func (e *env) request(contentType, body string, edits ...func(*http.Request)) *http.Request {
	e.T.Helper()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, e.audience+tokenPath, strings.NewReader(body))
	req.Header.Set("X-Quorum-Platform", "1")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for _, edit := range edits {
		edit(req)
	}
	return req
}

// post sends a request to the token service, over a connection whose deadlines can be set.
func (e *env) post(contentType, body string, edits ...func(*http.Request)) *httptest.ResponseRecorder {
	e.T.Helper()
	rec := &deadlines{ResponseRecorder: httptest.NewRecorder()}
	e.Handler.ServeHTTP(rec, e.request(contentType, body, edits...))
	return rec.ResponseRecorder
}

func (e *env) exchange(form url.Values) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.post(formType, form.Encode())
}

func decode[T any](t testing.TB, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return out
}

// refused holds a response to the problem the token service answers with: its status, its code, the OAuth error and
// the title, which is also the error's description.
func refused(t testing.TB, rec *httptest.ResponseRecorder, status int, code, oauth, title string) {
	t.Helper()
	body := platformtest.ProblemOf(t, rec)
	if rec.Code != status || body["code"] != code || body["title"] != title || body["error"] != oauth || body["error_description"] != title {
		t.Errorf("answered %d %v, want %d %s (%s) %q", rec.Code, body, status, code, oauth, title)
	}
}

// issued holds a response to a token the service issued, and returns the answer.
func issued(t testing.TB, rec *httptest.ResponseRecorder) tokens.Answer {
	t.Helper()
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("answered %d as %q with %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	return decode[tokens.Answer](t, rec)
}

func (e *env) count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql, args...) })
	return n
}

func (e *env) submitTokens() int { return e.count("select count(*) from submit_tokens") }

func TestAWrongAudienceIssuerRepositoryIdOrEventIsRefused(t *testing.T) {
	other, _ := serveForge(t)
	e := newEnv(t)
	cases := []struct {
		name   string
		form   func() url.Values
		status int
		code   string
		oauth  string
		title  string
	}{
		{"a token whose aud is another URL", func() url.Values {
			return e.form(e.token(func(c *oidctest.CIClaims) { c.Audience = wrongTarget }))
		}, http.StatusBadRequest, "token.invalid", "invalid_request", titleInvalid},
		{"a form whose audience is another URL", func() url.Values {
			form := e.form(e.token())
			form.Set("audience", wrongTarget)
			return form
		}, http.StatusBadRequest, "token.audience", "invalid_target", titleAudience},
		{"a token of a second forge", func() url.Values {
			return e.form(e.tokenOf(other))
		}, http.StatusBadRequest, "token.untrusted-issuer", "invalid_request", titleUntrustedIssuer},
		{"a repository id that is not the binding's", func() url.Values {
			return e.form(e.token(func(c *oidctest.CIClaims) { c.RepositoryID = 75 }))
		}, http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding},
		{"an event the binding does not list", func() url.Values {
			return e.form(e.token(func(c *oidctest.CIClaims) { c.Event = "schedule" }))
		}, http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.exchange(tc.form())

			refused(t, rec, tc.status, tc.code, tc.oauth, tc.title)
			if n := e.submitTokens(); n != 0 {
				t.Errorf("a refused exchange left %d submit tokens", n)
			}
		})
	}
}

func TestATokenOfAnotherOwnersWorkflowOrAnotherRefIsNotTheBindings(t *testing.T) {
	e := newEnv(t)
	for name, edit := range map[string]func(*oidctest.CIClaims){
		"an owner id that is not the binding's": func(c *oidctest.CIClaims) { c.OwnerID = 66 },
		"a workflow of another file":            func(c *oidctest.CIClaims) { c.Workflow = ".github/workflows/other.yml" },
		"a reusable workflow of another repository": func(c *oidctest.CIClaims) {
			c.JobWorkflowRef = "example/shared/" + workflowPath + "@refs/heads/main"
		},
	} {
		t.Run(name, func(t *testing.T) {
			refused(t, e.exchange(e.form(e.token(edit))), http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding)
		})
	}
}

// A token is exchanged within ten minutes of its issue, to the second: one older is token.stale, which tells the person
// who fixes the workflow to ask for a new one, and not the signature or the times that token.invalid names.
func TestATokenIssuedMoreThanTenMinutesAgoIsStale(t *testing.T) {
	e := newEnv(t)
	issuedAt := func(age time.Duration) string {
		return e.token(func(c *oidctest.CIClaims) { c.IssuedAt, c.Lifetime = e.clock.Now().Add(-age), 15*time.Minute })
	}

	refused(t, e.exchange(e.form(issuedAt(11*time.Minute))), http.StatusBadRequest, "token.stale", "invalid_request", titleStale)

	if n := e.submitTokens(); n != 0 {
		t.Errorf("a stale token left %d submit tokens", n)
	}
	t.Run("a token of nine minutes is not stale", func(t *testing.T) {
		issued(t, e.exchange(e.form(issuedAt(9*time.Minute))))
	})
}

func TestPullRequestTargetNeverExchanges(t *testing.T) {
	e := newEnv(t)

	rec := e.exchange(e.form(e.token(func(c *oidctest.CIClaims) { c.Event = "pull_request_target" })))

	refused(t, rec, http.StatusBadRequest, "token.event-refused", "invalid_request", titleEventRefused)
	if n := e.submitTokens(); n != 0 {
		t.Errorf("a pull_request_target token left %d submit tokens", n)
	}
}

func TestACITokenExchangesOnce(t *testing.T) {
	e := newEnv(t)
	subject := e.token()

	first := e.exchange(e.form(subject))
	second := e.exchange(e.form(subject))

	answer := issued(t, first)
	refused(t, second, http.StatusBadRequest, "token.replayed", "invalid_request", titleReplayed)
	if n := e.submitTokens(); n != 1 {
		t.Fatalf("two exchanges of one token left %d submit tokens, want the first's alone", n)
	}
	ctx := context.Background()
	err := e.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		row, err := q.SubmitTokenByHash(ctx, authn.HashSubmitToken(answer.AccessToken))
		if err != nil {
			return fmt.Errorf("the first answer's token is not found by its hash: %w", err)
		}
		if row.ProjectID != e.project || row.BindingID == nil || row.PersonID != nil {
			t.Errorf("the token is %+v, want the project's, a binding's and no person's", row)
		}
		return nil
	})
	if err != nil {
		t.Error(err)
	}
}

func TestTheSubmitTokenIsStoredAsItsHashAndLivesTenMinutes(t *testing.T) {
	e := newEnv(t)

	rec := e.exchange(e.form(e.token()))

	answer := issued(t, rec)
	if !regexp.MustCompile(`^qps_[A-Za-z0-9_-]{43}$`).MatchString(answer.AccessToken) {
		t.Errorf("the access token has the wrong shape: %d characters", len(answer.AccessToken))
	}
	if answer.ExpiresIn != 600 || answer.TokenType != "Bearer" || answer.IssuedTokenType != accessType {
		t.Errorf("the answer is %+v, want 600, Bearer and the access token type", answer)
	}
	var members map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	if len(members) != 4 {
		t.Errorf("the answer holds %d members, want the four of RFC 8693 and no refresh token: %v", len(members), members)
	}

	var hash []byte
	var expires time.Time
	var row string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&hash, &expires, &row}, "select token_hash, expires_at, row_to_json(t)::text from submit_tokens t")
	})
	if !bytes.Equal(hash, authn.HashSubmitToken(answer.AccessToken)) {
		t.Error("the stored hash is not the SHA-256 of the access token")
	}
	if want := store.Timestamp(e.clock.Now().Add(10 * time.Minute)); !expires.Equal(want) {
		t.Errorf("expires_at is %v, want %v, 600 seconds after the clock", expires, want)
	}
	if strings.Contains(row, answer.AccessToken) {
		t.Error("a column of the row holds the raw token")
	}
}

func TestMintMakesAnOpaqueTokenAndTheHashTheDatabaseKeeps(t *testing.T) {
	raw, hash, err := tokens.Mint()
	if err != nil {
		t.Fatal(err)
	}
	again, againHash, err := tokens.Mint()
	if err != nil {
		t.Fatal(err)
	}

	if !regexp.MustCompile(`^qps_[A-Za-z0-9_-]{43}$`).MatchString(raw) || !strings.HasPrefix(raw, authn.SubmitTokenPrefix) {
		t.Errorf("the token has the wrong shape: %d characters", len(raw))
	}
	sum := sha256.Sum256([]byte(raw))
	if !bytes.Equal(hash, sum[:]) || !bytes.Equal(hash, authn.HashSubmitToken(raw)) {
		t.Error("the hash is not the token's SHA-256")
	}
	if raw == again || bytes.Equal(hash, againHash) {
		t.Error("two tokens are the same")
	}
	if tokens.Lifetime != 10*time.Minute {
		t.Errorf("the lifetime is %v, want 10 minutes", tokens.Lifetime)
	}
}

// claimsOf is what the one submit token of the platform stores of the claims it was issued for.
func (e *env) claimsOf() map[string]any {
	e.T.Helper()
	var text string
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&text}, "select claims::text from submit_tokens") })
	var claims map[string]any
	if err := json.Unmarshal([]byte(text), &claims); err != nil {
		e.T.Fatal(err)
	}
	return claims
}

// StoredClaims are what the run of the token will say, as the API's shape: no subject, no jti and no time.
func TestTheStoredClaimsAreTheAPIsShape(t *testing.T) {
	t.Run("a push", func(t *testing.T) {
		e := newEnv(t)

		issued(t, e.exchange(e.form(e.token())))

		want := map[string]any{
			"forge": "github", "host": strings.TrimPrefix(e.forge.URL(), "http://"), "repository": "example/project",
			"repositoryId": float64(74), "workflow": workflowPath, "ref": "refs/heads/main", "event": "push",
			"commit": strings.Repeat("a", 40), "runId": float64(9001), "runAttempt": float64(1), "actor": "octocat",
			"runnerEnvironment": "github-hosted",
		}
		if got := e.claimsOf(); !reflect.DeepEqual(got, want) {
			t.Errorf("the stored claims are %v, want %v", got, want)
		}
	})
	t.Run("a pull request", func(t *testing.T) {
		e := newEnv(t)
		subject := e.token(func(c *oidctest.CIClaims) { c.Event, c.Ref = "pull_request", "refs/pull/12/merge" })

		issued(t, e.exchange(e.form(subject)))

		claims := e.claimsOf()
		if claims["pullRequest"] != float64(12) || claims["event"] != "pull_request" || claims["ref"] != "refs/pull/12/merge" {
			t.Errorf("the stored claims are %v, want pull request 12 on its ref", claims)
		}
	})
	t.Run("a ref that only looks like a pull request's", func(t *testing.T) {
		e := newEnv(t)
		subject := e.token(func(c *oidctest.CIClaims) { c.Event, c.Ref = "pull_request", "refs/pull/twelve/merge" })

		issued(t, e.exchange(e.form(subject)))

		if _, held := e.claimsOf()["pullRequest"]; held {
			t.Error("a ref that names no pull request number was stored as one")
		}
	})
}

func TestAWorkflowRefThatIsNoPathOfTheRepositoryIsMalformed(t *testing.T) {
	e := newEnv(t)
	// The forge writes workflow_ref from the workflow's path and the job's from its own claim, so an empty path is
	// a workflow_ref with none, whose job_workflow_ref is still the binding's.
	subject := e.token(func(c *oidctest.CIClaims) {
		c.Workflow, c.JobWorkflowRef = "", "example/project/"+workflowPath+"@refs/heads/main"
	})

	refused(t, e.exchange(e.form(subject)), http.StatusBadRequest, "token.invalid", "invalid_request", titleInvalid)
	if n := e.submitTokens(); n != 0 {
		t.Errorf("the exchange left %d submit tokens", n)
	}
}

func TestAnUnknownProjectAndARefusedBindingAnswerAlike(t *testing.T) {
	e := newEnv(t)
	unknown := e.form(e.token())
	unknown.Set("resource", e.audience+"/v1/projects/no-such-project")
	mismatch := e.form(e.token(func(c *oidctest.CIClaims) { c.RepositoryID = 75 }))

	one := e.exchange(unknown)
	two := e.exchange(mismatch)

	refused(t, one, http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding)
	if one.Body.String() != two.Body.String() || one.Code != two.Code {
		t.Errorf("an unknown project answered %d %q and a binding that refuses %d %q: they must be alike", one.Code, one.Body, two.Code, two.Body)
	}
}

func TestTheTokenServiceTakesOnlyItsForm(t *testing.T) {
	e := newEnv(t)
	subject := e.token()
	valid := e.form(subject)
	without := func(name string) url.Values {
		form := e.form(subject)
		form.Del(name)
		return form
	}
	with := func(name, value string) url.Values {
		form := e.form(subject)
		form.Set(name, value)
		return form
	}
	cases := []struct {
		name        string
		contentType string
		body        string
		code        string
		oauth       string
		title       string
	}{
		{"a JSON content type over a valid form", "application/json", valid.Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a JSON body", "application/json", `{"grant_type":"` + grantType + `"}`, "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"no content type", "", valid.Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a parameter twice", formType, valid.Encode() + "&audience=" + url.QueryEscape(e.audience), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"an unrecognised parameter twice", formType, valid.Encode() + "&extra=1&extra=2", "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a body of 17 KiB", formType, valid.Encode() + "&padding=" + strings.Repeat("a", 17<<10), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a body that is no form", formType, "grant_type=%zz", "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a subject_token_type that is a jwt", formType, with("subject_token_type", "urn:ietf:params:oauth:token-type:jwt").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"no subject_token", formType, without("subject_token").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"no grant_type", formType, without("grant_type").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"no audience", formType, without("audience").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"no resource", formType, without("resource").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a resource on another origin", formType, with("resource", wrongTarget+"/v1/projects/"+slug).Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a resource that is none of a project", formType, with("resource", e.audience+"/v1/projects/"+slug+"/runs").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"a resource with a NUL in its slug", formType, with("resource", e.audience+"/v1/projects/a\x00b").Encode(), "token.invalid-request", "invalid_request", titleInvalidRequest},
		{"the password grant", formType, with("grant_type", "password").Encode(), "token.unsupported-grant", "unsupported_grant_type", titleUnsupportedGrant},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.post(tc.contentType, tc.body)

			refused(t, rec, http.StatusBadRequest, tc.code, tc.oauth, tc.title)
		})
	}
	if n := e.submitTokens(); n != 0 {
		t.Errorf("the refused requests left %d submit tokens", n)
	}
	t.Run("a body of 17 KiB that gives no length is refused as well", func(t *testing.T) {
		rec := e.post(formType, valid.Encode()+"&padding="+strings.Repeat("a", 17<<10), func(r *http.Request) { r.ContentLength = -1 })

		refused(t, rec, http.StatusBadRequest, "token.invalid-request", "invalid_request", titleInvalidRequest)
	})
	t.Run("a content type with a charset is the form", func(t *testing.T) {
		issued(t, e.post(formType+"; charset=UTF-8", valid.Encode()))
	})
}

func TestTheAnswerIsNeverCached(t *testing.T) {
	e := newEnv(t)
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"a token issued":  e.exchange(e.form(e.token())),
		"a token refused": e.exchange(url.Values{}),
	} {
		if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
			t.Errorf("%s (%d): Cache-Control %q and Pragma %q, want no-store and no-cache", name, rec.Code,
				rec.Header().Get("Cache-Control"), rec.Header().Get("Pragma"))
		}
	}
}

// The exchange of a CI's token is counted, in the source's bucket and the server's, as is every request but the poll of a
// device code that a sign-in is stored for, which TestAPollOfAStoredDeviceCodeIsNotCounted holds apart.
func TestTheTokenServiceIsLimitedPerSource(t *testing.T) {
	e := newEnv(t)
	for i := range 20 {
		if rec := e.exchange(url.Values{}); rec.Code != http.StatusBadRequest {
			t.Fatalf("request %d of the burst answered %d %q, want 400", i+1, rec.Code, rec.Body)
		}
	}

	rec := e.exchange(e.form(e.token()))

	body := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
		t.Fatalf("the 21st request in a second answered %d %v, want 429 request.throttled", rec.Code, body)
	}
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After is %q, want whole seconds", rec.Header().Get("Retry-After"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Error("the throttled answer may be cached")
	}
	if n := e.submitTokens(); n != 0 {
		t.Errorf("a throttled request left %d submit tokens", n)
	}
	t.Run("another source has its own allowance", func(t *testing.T) {
		other := e.post(formType, url.Values{}.Encode(), func(r *http.Request) { r.RemoteAddr = "192.0.2.77:40000" })

		if other.Code != http.StatusBadRequest {
			t.Errorf("a request from another address answered %d, want 400: the limit is of one source", other.Code)
		}
	})
	t.Run("the allowance refills", func(t *testing.T) {
		e.clock.Advance(2 * time.Second)

		issued(t, e.exchange(e.form(e.token())))
	})
}

func TestTheTokenServiceAsksTheStateChangeHeader(t *testing.T) {
	e := newEnv(t)

	rec := e.post(formType, e.form(e.token()).Encode(), func(r *http.Request) { r.Header.Del("X-Quorum-Platform") })

	body := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusForbidden || body["code"] != "request.cross-site" {
		t.Errorf("answered %d %v, want 403 request.cross-site", rec.Code, body)
	}
	if n := e.submitTokens(); n != 0 {
		t.Errorf("a request with no header left %d submit tokens", n)
	}
}

func TestAnIssuerThatDoesNotAnswerIsServiceUnavailable(t *testing.T) {
	forge, server := serveForge(t)
	e := newEnvOf(t, forge)
	subject := e.token()
	server.Close()

	rec := e.exchange(e.form(subject))

	refused(t, rec, http.StatusServiceUnavailable, "token.issuer-unavailable", "temporarily_unavailable", titleUnavailable)
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Errorf("Retry-After is %q, want 30", got)
	}
	line := exchangeLog(t, e.Logs.String(), "token.issuer-unavailable")
	if line["issuer_host"] != strings.TrimPrefix(forge.URL(), "http://") || line["cause"] == nil || line["cause"] == "" {
		t.Errorf("the log line is %v, want the issuer's host and the cause", line)
	}
	if strings.Contains(e.Logs.String(), subject) {
		t.Error("the log holds the subject token")
	}
	if n := e.submitTokens(); n != 0 {
		t.Errorf("an unverified token left %d submit tokens", n)
	}
}

// exchangeLog is the "token exchange" record of the outcome, and of the reason when one is named, which the log
// holds once.
func exchangeLog(t testing.TB, logs, outcome string, reason ...string) map[string]any {
	t.Helper()
	var found []map[string]any
	for _, line := range strings.Split(logs, "\n") {
		var record map[string]any
		if line == "" || json.Unmarshal([]byte(line), &record) != nil {
			continue
		}
		if record["msg"] == "token exchange" && record["outcome"] == outcome && (len(reason) == 0 || reason[0] == "" || record["reason"] == reason[0]) {
			found = append(found, record)
		}
	}
	if len(found) != 1 {
		t.Fatalf("the log holds %d token exchange records of outcome %s %v, want one:\n%s", len(found), outcome, reason, logs)
	}
	return found[0]
}

func TestNoTokenIsWrittenToTheLog(t *testing.T) {
	untrusted, _ := serveForge(t)
	gone, server := serveForge(t)
	e := newEnv(t, gone.URL())
	var secrets []string
	exchange := func(subject string, edit func(url.Values)) {
		secrets = append(secrets, subject)
		form := e.form(subject)
		if edit != nil {
			edit(form)
		}
		if rec := e.exchange(form); rec.Code == http.StatusOK {
			secrets = append(secrets, decode[tokens.Answer](t, rec).AccessToken)
		}
	}
	goneSubject := e.tokenOf(gone)
	server.Close()
	once := e.token()
	exchange(once, nil)
	exchange(once, nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.Event = "pull_request_target" }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.RepositoryID = 75 }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.Audience = wrongTarget }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) {
		c.IssuedAt, c.Lifetime = e.clock.Now().Add(-11*time.Minute), 15*time.Minute
	}), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.IssuedAt = e.clock.Now().Add(-370 * time.Second) }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.IssuedAt = e.clock.Now().Add(70 * time.Second) }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.ForeignKey = true }), nil)
	exchange(e.token(func(c *oidctest.CIClaims) { c.Omit = []string{"jti"} }), nil)
	exchange(e.token(), func(form url.Values) { form.Set("audience", wrongTarget) })
	exchange(e.tokenOf(untrusted), nil)
	exchange(goneSubject, nil)
	exchange("not.a.token", nil)

	logs := e.Logs.String()
	var leaked []string
	for _, secret := range secrets {
		sum := sha256.Sum256([]byte(secret))
		for _, text := range []string{
			secret, base64.RawURLEncoding.EncodeToString(sum[:]), base64.URLEncoding.EncodeToString(sum[:]),
			base64.StdEncoding.EncodeToString(sum[:]), hex.EncodeToString(sum[:]),
		} {
			if strings.Contains(logs, text) {
				leaked = append(leaked, text)
			}
		}
	}
	if len(leaked) != 0 {
		t.Errorf("the log holds %d values of a token: %q", len(leaked), leaked)
	}
	if strings.Contains(logs, "repo:example/project:ref:refs/heads/main") {
		t.Error("the log holds a sub")
	}
	// What each exchange says of itself: its outcome and, once the claims verified, which of them and what the
	// refusal was, and the project the form named once the form was read that far. The issuer's host is there for every
	// token of an issuer the platform trusts, whatever refused it: with two issuers, it is what says whose tokens fail.
	for _, tc := range []struct {
		outcome, reason                 string
		repository, project, issuerHost bool
	}{
		{"issued", "", true, true, true},
		{"token.replayed", "replayed", true, true, true},
		{"token.event-refused", "event", true, true, true},
		{"token.no-binding", "binding", true, true, true},
		{"token.invalid", "audience", false, true, true},
		{"token.invalid", "expired", false, true, true},
		{"token.invalid", "not-yet-valid", false, true, true},
		{"token.invalid", "signature", false, true, true},
		{"token.invalid", "claims-missing", false, true, true},
		{"token.stale", "stale", false, true, true},
		{"token.invalid", "malformed", false, true, false},
		{"token.untrusted-issuer", "issuer-unknown", false, true, false},
		{"token.audience", "", false, false, false},
		{"token.issuer-unavailable", "", false, true, true},
	} {
		t.Run(tc.outcome+" "+tc.reason, func(t *testing.T) {
			line := exchangeLog(t, logs, tc.outcome, tc.reason)

			if tc.reason != "" && line["reason"] != tc.reason {
				t.Errorf("the record is %v, want reason %s", line, tc.reason)
			}
			if got := line["repository"] == "example/project"; got != tc.repository {
				t.Errorf("the record is %v, want its repository named: %v", line, tc.repository)
			}
			if got := line["project"] == slug; got != tc.project {
				t.Errorf("the record is %v, want its project named: %v", line, tc.project)
			}
			host, got := line["issuer_host"].(string)
			if got != tc.issuerHost || got && host != strings.TrimPrefix(e.forge.URL(), "http://") && host != strings.TrimPrefix(gone.URL(), "http://") {
				t.Errorf("the record is %v, want the host of a trusted issuer: %v", line, tc.issuerHost)
			}
		})
	}
}

// A binding that is being changed holds the project's row until it commits. An exchange waits for it and reads the
// binding as the change left it, so that a binding that was narrowed never gives a token for what it no longer allows:
// the token is not issued for the push the binding listed a moment before.
func TestAnExchangeReadsABindingAsAChangeInFlightLeavesIt(t *testing.T) {
	e := newEnv(t)
	form := e.form(e.token())
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.OwnerConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"select set_config('app.org', $1, true)", []any{e.Store.Org().String()}},
		{"select 1 from projects where slug = $1 for no key update", []any{slug}},
		{"update trust_bindings set events = array['workflow_dispatch'] where name = $1", []any{bindingName}},
	} {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatalf("%s: %v", statement.sql, err)
		}
	}
	var answered atomic.Bool
	done := make(chan *httptest.ResponseRecorder, 1)

	go func() {
		rec := e.exchange(form)
		answered.Store(true)
		done <- rec
	}()
	time.Sleep(300 * time.Millisecond)

	if answered.Load() {
		t.Fatal("the exchange answered while the change was in flight")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case rec := <-done:
		refused(t, rec, http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding)
	case <-time.After(10 * time.Second):
		t.Fatal("the exchange never answered after the change committed")
	}
	if n := e.submitTokens(); n != 0 {
		t.Errorf("the exchange left %d submit tokens under a binding that no longer lists the event", n)
	}
}

func TestAnExchangeNeverReachesAnAddressTheTokenNames(t *testing.T) {
	var asked atomic.Int64
	spy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		http.NotFound(w, nil)
	}))
	t.Cleanup(spy.Close)
	e := newEnv(t)

	rec := e.exchange(e.form(e.token(func(c *oidctest.CIClaims) { c.Issuer = spy.URL })))

	refused(t, rec, http.StatusBadRequest, "token.untrusted-issuer", "invalid_request", titleUntrustedIssuer)
	if n := asked.Load(); n != 0 {
		t.Errorf("the platform sent %d requests to the address the token named", n)
	}
}

func TestTheSweepDeletesTokensExpiredAnHourAgo(t *testing.T) {
	e := newEnv(t)
	now := e.clock.Now()
	ctx := context.Background()
	hashes := map[string][]byte{}
	err := e.Store.WithOrg(ctx, func(q *db.Queries) error {
		binding, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: e.project, Name: bindingName})
		if err != nil {
			return err
		}
		for i, row := range []struct {
			name string
			end  time.Duration
		}{
			{"ended two hours ago", -2 * time.Hour}, {"ended 61 minutes ago", -61 * time.Minute},
			{"ended 59 minutes ago", -59 * time.Minute}, {"ended a minute ago", -time.Minute}, {"lives", 5 * time.Minute},
		} {
			hash := sha256.Sum256([]byte(row.name))
			issuer, subject := e.forge.URL(), fmt.Sprintf("jti-%d", i)
			hashes[row.name] = hash[:]
			if _, err := q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
				ProjectID: e.project, TokenHash: hash[:], BindingID: &binding.ID, Issuer: &issuer, SubjectID: &subject,
				ExpiresAt: store.Timestamp(now.Add(row.end)),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := e.Store.WithOrg(ctx, func(q *db.Queries) error { return tokens.Sweep(ctx, q, now) }); err != nil {
		t.Fatal(err)
	}

	for name, hash := range hashes {
		var held int
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&held}, "select count(*) from submit_tokens where token_hash = $1", hash)
		})
		want := 1
		if name == "ended two hours ago" || name == "ended 61 minutes ago" {
			want = 0
		}
		if held != want {
			t.Errorf("the token that %s has %d rows after the sweep, want %d: an ended token keeps its record for an hour", name, held, want)
		}
	}
}

func TestOAuthProblemCarriesItsErrorAndItsTitleAsTheDescription(t *testing.T) {
	p := tokens.OAuthProblem(http.StatusBadRequest, "token.audience", "invalid_target", "The audience is not this platform's address.")

	if p.Status != http.StatusBadRequest || p.Code != "token.audience" || p.OAuthError != "invalid_target" ||
		p.Title != "The audience is not this platform's address." || p.ErrorDescription != p.Title {
		t.Errorf("the problem is %+v", p)
	}
	var _ error = p
}

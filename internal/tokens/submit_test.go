package tokens_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

const (
	uploadPath = "/v1/projects/" + slug + "/runs"
	otherSlug  = "other-project"

	insufficientScope = `Bearer error="insufficient_scope"`
	invalidToken      = `Bearer error="invalid_token"`

	titleNotAccepted = "This address takes a signed-in session, not a token."
	titleTokenScope  = "The submit token is for another project, or for submitting alone."
	titleTokenGone   = "The submit token is unknown or has expired: exchange a new one."
)

// asBearer is the Authorization header of a submit token.
func asBearer(token string) http.Header { return http.Header{"Authorization": {"Bearer " + token}} }

// result is a quorum result of the ingest's fixtures whose bytes differ from every other's by n, with its meta changed by
// what edits say.
func result(t testing.TB, n int, edits ...func(meta map[string]any)) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	meta, _ := doc["meta"].(map[string]any)
	meta["durationMs"] = float64(n)
	for _, edit := range edits {
		edit(meta)
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// submitToken is the submit token the exchange of a CI token gives, as a runner asks for it.
func (e *env) submitToken(edits ...func(*oidctest.CIClaims)) string {
	e.T.Helper()
	return issued(e.T, e.exchange(e.form(e.token(edits...)))).AccessToken
}

// submit posts a result to a project with a submit token as a bearer, as a CI job does.
func (e *env) submit(token, project string, body []byte) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.DoWith(http.MethodPost, "/v1/projects/"+project+"/runs", nil, string(body), asBearer(token))
}

func (e *env) runs() int { return e.count("select count(*) from runs") }

// body is a response's JSON object.
func body(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	return decode[map[string]any](t, rec)
}

// run is a run of the project as the admin reads it.
func (e *env) run(number string) map[string]any {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/"+slug+"/runs/"+number, e.admin, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("reading run %s answered %d %q, want 200", number, rec.Code, rec.Body)
	}
	return body(e.T, rec)
}

// problemIs holds a response to a problem of the status, the code and the title, whose challenge is the header given, none
// when it is empty.
func problemIs(t testing.TB, rec *httptest.ResponseRecorder, status int, code, title, challenge string) {
	t.Helper()
	got := platformtest.ProblemOf(t, rec)
	if rec.Code != status || got["code"] != code || got["title"] != title {
		t.Errorf("answered %d %v, want %d %s %q", rec.Code, got, status, code, title)
	}
	if header := rec.Header().Get("WWW-Authenticate"); header != challenge {
		t.Errorf("WWW-Authenticate is %q, want %q", header, challenge)
	}
}

// pushClaims are the claims of the push to main of newEnv's forge, as a run keeps them.
func (e *env) pushClaims() map[string]any {
	return map[string]any{
		"forge": "github", "host": strings.TrimPrefix(e.forge.URL(), "http://"), "repository": "example/project",
		"repositoryId": float64(74), "workflow": workflowPath, "ref": "refs/heads/main", "event": "push",
		"commit": strings.Repeat("a", 40), "runId": float64(9001), "runAttempt": float64(1), "actor": "octocat",
		"runnerEnvironment": "github-hosted",
	}
}

func TestASubmissionToAnotherProjectIsRefused(t *testing.T) {
	e := newEnv(t)
	e.AddProject(otherSlug)
	token := e.submitToken()

	rec := e.submit(token, otherSlug, result(t, 1))

	problemIs(t, rec, http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	if n := e.runs(); n != 0 {
		t.Errorf("a token of %s left %d runs in %s, want none", slug, n, otherSlug)
	}
	// A project that does not exist is refused as another project is, so that a token tells nobody which projects exist.
	rec = e.submit(token, "no-such-project", result(t, 2))
	problemIs(t, rec, http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	// And the token is good for its own project, which the refusals did not spend.
	if rec := e.submit(token, slug, result(t, 3)); rec.Code != http.StatusCreated {
		t.Errorf("the token's own project answered %d %q, want 201", rec.Code, rec.Body)
	}
}

func TestEveryRunNamesItsProvenance(t *testing.T) {
	e := newEnv(t)
	triager, person := e.SignIn("tia", authz.Triager)
	if rec := e.Do(http.MethodPost, uploadPath, triager, string(result(t, 1))); rec.Code != http.StatusCreated {
		t.Fatalf("a triager's upload answered %d %q, want 201", rec.Code, rec.Body)
	}
	if rec := e.submit(e.submitToken(), slug, result(t, 2)); rec.Code != http.StatusCreated {
		t.Fatalf("a submission answered %d %q, want 201", rec.Code, rec.Body)
	}

	uploaded, submitted := e.run("1"), e.run("2")

	if uploaded["provenance"] != "upload" || uploaded["uploadedBy"] != person.Name {
		t.Errorf("the upload's run says %v by %v, want upload by %q", uploaded["provenance"], uploaded["uploadedBy"], person.Name)
	}
	if claims, held := uploaded["claims"]; held {
		t.Errorf("a person's upload holds the claims %v of a job", claims)
	}
	if submitted["provenance"] != "ci" || submitted["uploadedBy"] != "" {
		t.Errorf("the submission's run says %v by %q, want ci by no one", submitted["provenance"], submitted["uploadedBy"])
	}
	if !reflect.DeepEqual(submitted["claims"], e.pushClaims()) {
		t.Errorf("the submission's claims are %v, want %v", submitted["claims"], e.pushClaims())
	}

	// The list of the project's runs says the same of each, the newest first.
	rec := e.Do(http.MethodGet, "/v1/projects/"+slug+"/runs", e.admin, "")
	rows, _ := body(t, rec)["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("the list holds %d runs, want 2: %s", len(rows), rec.Body)
	}
	newest, oldest := rows[0].(map[string]any), rows[1].(map[string]any)
	if newest["provenance"] != "ci" || newest["uploadedBy"] != "" || !reflect.DeepEqual(newest["claims"], e.pushClaims()) {
		t.Errorf("the list's newest run is %v, want the submission's provenance and claims", newest)
	}
	if _, held := oldest["claims"]; oldest["provenance"] != "upload" || oldest["uploadedBy"] != person.Name || held {
		t.Errorf("the list's oldest run is %v, want the upload's provenance and uploader, and no claims", oldest)
	}
}

func TestTheClaimsOfARunAreTheTokensOwn(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()
	if rec := e.submit(token, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("the submission answered %d %q, want 201", rec.Code, rec.Body)
	}

	var same bool
	var event, ref string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&same, &event, &ref}, "select r.claims = s.claims, r.claims ->> 'event', r.claims ->> 'ref' from runs r, submit_tokens s")
	})

	if !same {
		t.Error("the run's claims are not the token's, which it copies as they were kept")
	}
	if event != "push" || ref != "refs/heads/main" {
		t.Errorf("the run's row holds the event %q and the ref %q, want push on refs/heads/main: a rule reads them there", event, ref)
	}
}

// The token service and the API write claims in one shape, which two types name: what the one stores the other reads, with no
// member left over on either side.
func TestTheStoredClaimsAreTheClaimsOfARun(t *testing.T) {
	stored := tokens.StoredClaims{
		Forge: "github", Host: "github.com", Repository: "example/project", RepositoryID: 74, Workflow: workflowPath,
		Ref: "refs/pull/231/merge", Event: "pull_request", PullRequest: 231, Commit: strings.Repeat("a", 40), RunID: 9001,
		RunAttempt: 2, Actor: "octocat", RunnerEnvironment: "github-hosted",
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}

	var shown ingest.CIClaims
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&shown); err != nil {
		t.Fatalf("a run's claims do not read what the token stores: %v", err)
	}
	again, err := json.Marshal(shown)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(again, raw) {
		t.Errorf("a run shows %s of what the token stored as %s", again, raw)
	}
	if kept, wrote := reflect.TypeFor[tokens.StoredClaims]().NumField(), reflect.TypeFor[ingest.CIClaims]().NumField(); kept != wrote {
		t.Errorf("the token stores %d members of the claims and a run shows %d", kept, wrote)
	}
}

func TestAPullRequestsNumberIsReadFromItsRef(t *testing.T) {
	e := newEnv(t)
	pullRequest := e.submitToken(func(c *oidctest.CIClaims) { c.Event, c.Ref = "pull_request", "refs/pull/231/merge" })
	push := e.submitToken()
	if rec := e.submit(pullRequest, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("the pull request's submission answered %d %q, want 201", rec.Code, rec.Body)
	}
	if rec := e.submit(push, slug, result(t, 2)); rec.Code != http.StatusCreated {
		t.Fatalf("the push's submission answered %d %q, want 201", rec.Code, rec.Body)
	}

	merged, _ := e.run("1")["claims"].(map[string]any)
	main, _ := e.run("2")["claims"].(map[string]any)

	if merged["pullRequest"] != float64(231) || merged["event"] != "pull_request" || merged["ref"] != "refs/pull/231/merge" {
		t.Errorf("the pull request's claims are %v, want pull request 231 on its ref", merged)
	}
	if number, held := main["pullRequest"]; held || main["ref"] != "refs/heads/main" {
		t.Errorf("the push's claims are %v (pullRequest %v), want none for refs/heads/main", main, number)
	}
}

func TestABearerOnARouteThatTakesNoneIsRefused(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()

	for _, tc := range []struct{ name, method, target string }{
		{"the list of projects", http.MethodGet, "/v1/projects"},
		{"the project", http.MethodGet, "/v1/projects/" + slug},
		{"the sign-out", http.MethodPost, "/auth/logout"},
		{"the account of the token's holder", http.MethodGet, "/v1/me"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.DoWith(tc.method, tc.target, nil, "", asBearer(token))

			problemIs(t, rec, http.StatusUnauthorized, "auth.token-not-accepted", titleNotAccepted, "")
		})
	}

	// A public route serves whoever asks, and reads no credential.
	if rec := e.DoWith(http.MethodGet, "/v1/config", nil, "", asBearer(token)); rec.Code != http.StatusOK {
		t.Errorf("a public route answered %d %q to a request with a token, want 200", rec.Code, rec.Body)
	}
}

func TestACIScopeHoldsOnePermissionOnOneProject(t *testing.T) {
	e := newEnv(t)
	e.AddProject(otherSlug)
	token := e.submitToken()

	t.Run("reading the runs of its own project", func(t *testing.T) {
		rec := e.DoWith(http.MethodGet, uploadPath, nil, "", asBearer(token))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-not-accepted", titleNotAccepted, "")
	})
	t.Run("uploading to another project", func(t *testing.T) {
		rec := e.submit(token, otherSlug, result(t, 1))

		problemIs(t, rec, http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	})
	t.Run("uploading to its own", func(t *testing.T) {
		if rec := e.submit(token, slug, result(t, 2)); rec.Code != http.StatusCreated {
			t.Errorf("answered %d %q, want 201", rec.Code, rec.Body)
		}
	})
}

// The cookie of an admin beside a token is never read: the token alone decides, and never gains what the cookie holds.
func TestABearerIsReadAloneBesideACookie(t *testing.T) {
	e := newEnv(t)
	e.AddProject(otherSlug)
	token := e.submitToken()
	other := "/v1/projects/" + otherSlug + "/runs"

	t.Run("the cookie alone is the admin's rights", func(t *testing.T) {
		if rec := e.Do(http.MethodPost, other, e.admin, string(result(t, 1))); rec.Code != http.StatusCreated {
			t.Fatalf("the admin's own upload answered %d %q, want 201: the test's cookie holds nothing", rec.Code, rec.Body)
		}
	})
	t.Run("another project's token beside it is refused", func(t *testing.T) {
		rec := e.DoWith(http.MethodPost, other, e.admin, string(result(t, 2)), asBearer(token))

		problemIs(t, rec, http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	})
	t.Run("a token that is none beside it is refused", func(t *testing.T) {
		rec := e.DoWith(http.MethodPost, other, e.admin, string(result(t, 3)), asBearer("qps_"+strings.Repeat("A", 43)))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
	})
	t.Run("a route that takes no token refuses it beside it", func(t *testing.T) {
		rec := e.DoWith(http.MethodGet, "/v1/projects", e.admin, "", asBearer(token))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-not-accepted", titleNotAccepted, "")
	})
	t.Run("the token's own project is the token's, never the admin's", func(t *testing.T) {
		rec := e.DoWith(http.MethodPost, uploadPath, e.admin, string(result(t, 4)), asBearer(token))

		if rec.Code != http.StatusCreated {
			t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
		}
		if claims := e.run("1")["claims"]; claims == nil {
			t.Error("a submission with the admin's cookie beside its token is the admin's upload: its run holds no claims")
		}
	})
}

func TestASubmitTokenIsReadAsABearerWhateverTheCaseOfItsScheme(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()

	rec := e.DoWith(http.MethodPost, uploadPath, nil, string(result(t, 1)), http.Header{"Authorization": {"bearer " + token}})

	if rec.Code != http.StatusCreated {
		t.Errorf("a token under the scheme bearer answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// A submit token lives for ten minutes by the platform's clock, and carries any number of uploads within them.
func TestAnExpiredSubmitTokenIsRefused(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()
	if rec := e.submit(token, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("the first upload answered %d %q, want 201", rec.Code, rec.Body)
	}

	e.clock.Advance(599 * time.Second)
	if rec := e.submit(token, slug, result(t, 2)); rec.Code != http.StatusCreated {
		t.Fatalf("an upload 599 seconds after the exchange answered %d %q, want 201: the token carries several uploads", rec.Code, rec.Body)
	}

	e.clock.Advance(2 * time.Second)
	rec := e.submit(token, slug, result(t, 3))

	problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
	if n := e.runs(); n != 2 {
		t.Errorf("the project holds %d runs, want the two the token made while it lasted", n)
	}
}

// A binding that is replaced or taken away ends the tokens it gave, which the lookup does not find: the bearer reads no
// binding.
func TestATokenWhoseBindingWasReplacedOrDeletedIsRefused(t *testing.T) {
	binding := "/v1/projects/" + slug + "/trust-bindings/" + bindingName

	t.Run("replaced", func(t *testing.T) {
		e := newEnv(t)
		token := e.submitToken()
		narrowed, err := json.Marshal(map[string]any{
			"issuer": e.forge.URL(), "repository": "example/project", "repositoryId": 74, "ownerId": 65, "workflow": workflowPath,
			"events": []string{"push"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if rec := e.Do(http.MethodPut, binding, e.admin, string(narrowed)); rec.Code != http.StatusOK {
			t.Fatalf("replacing the binding answered %d %q, want 200", rec.Code, rec.Body)
		}

		rec := e.submit(token, slug, result(t, 1))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
		if rec := e.submit(e.submitToken(), slug, result(t, 2)); rec.Code != http.StatusCreated {
			t.Errorf("a token exchanged under the new binding answered %d %q, want 201", rec.Code, rec.Body)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		e := newEnv(t)
		token := e.submitToken()
		if rec := e.Do(http.MethodDelete, binding, e.admin, ""); rec.Code != http.StatusNoContent {
			t.Fatalf("deleting the binding answered %d %q, want 204", rec.Code, rec.Body)
		}

		rec := e.submit(token, slug, result(t, 1))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
		if n := e.runs(); n != 0 {
			t.Errorf("a token of a deleted binding left %d runs", n)
		}
	})
}

// A token that no binding gave, or that kept no claims, is no token the platform issued to a CI job: the bearer refuses it
// whatever its row says of its life.
func TestATokenThatNoBindingGaveOrThatKeptNoClaimsIsRefused(t *testing.T) {
	t.Run("a person's token", func(t *testing.T) {
		e := newEnv(t)
		_, person := e.SignIn("tia", authz.Triager)
		raw, hash, err := tokens.Mint()
		if err != nil {
			t.Fatal(err)
		}
		// Whatever else the row says, a token that names a person and no binding is not a CI job's.
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec("insert into submit_tokens (org_id, project_id, token_hash, person_id, issuer, claims, expires_at) values ($1, $2, $3, $4, $5, $6, $7)",
				e.Store.Org(), e.project, hash, person.ID, e.forge.URL(), `{"repository": "example/project"}`, e.clock.Now().Add(5*time.Minute))
		})

		rec := e.submit(raw, slug, result(t, 1))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
	})
	t.Run("a token with no claims", func(t *testing.T) {
		e := newEnv(t)
		token := e.submitToken()
		e.AsOwner(func(o platformtest.Owner) { o.Exec("update submit_tokens set claims = null") })

		rec := e.submit(token, slug, result(t, 1))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
		if n := e.runs(); n != 0 {
			t.Errorf("a token that kept no claims left %d runs", n)
		}
	})
}

func TestTheSameResultSubmittedTwiceIsOneRun(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()
	same := result(t, 1)

	first := e.submit(token, slug, same)
	second := e.submit(token, slug, same)

	if first.Code != http.StatusCreated || second.Code != http.StatusOK {
		t.Fatalf("the two submissions answered %d and %d, want 201 then 200", first.Code, second.Code)
	}
	created, duplicate := body(t, first), body(t, second)
	if duplicate["status"] != "duplicate" || duplicate["duplicate"] != true {
		t.Errorf("the second outcome is %v, want a duplicate", duplicate)
	}
	if !reflect.DeepEqual(created["run"].(map[string]any)["number"], duplicate["run"].(map[string]any)["number"]) {
		t.Errorf("the two outcomes name the runs %v and %v, want one", created["run"], duplicate["run"])
	}
	if n := e.runs(); n != 1 {
		t.Errorf("the project holds %d runs, want one", n)
	}
}

// An archived project takes no new result, whether it was archived before the token was issued, which the token service does not
// decide, or after, as the token was in its hands.
func TestAnArchivedProjectRefusesASubmission(t *testing.T) {
	e := newEnv(t)
	token := e.submitToken()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+slug+"/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q, want 200", rec.Code, rec.Body)
	}

	rec := e.submit(token, slug, result(t, 1))

	if got := platformtest.ProblemOf(t, rec); rec.Code != http.StatusConflict || got["code"] != "project.archived" {
		t.Errorf("answered %d %v, want 409 project.archived", rec.Code, got)
	}
	if n := e.runs(); n != 0 {
		t.Errorf("an archived project holds %d runs of the submission, want none", n)
	}
}

func TestTheOutcomeNamesItsProjectAndItsGaps(t *testing.T) {
	e := newEnv(t)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update projects set name = 'Example project' where slug = $1", slug)
	})
	token := e.submitToken()
	gap := func(detail string) map[string]any {
		return map[string]any{"profile": "code-review", "reason": "vote-failed", "file": "src/handler.ts", "detail": detail}
	}
	withGaps := result(t, 1, func(meta map[string]any) {
		meta["incomplete"] = []any{gap("one vote failed"), gap("another vote failed")}
	})

	created := e.submit(token, slug, withGaps)
	again := e.submit(token, slug, withGaps)
	clean := e.submit(token, slug, result(t, 2))

	for name, rec := range map[string]*httptest.ResponseRecorder{"a new run": created, "the same bytes again": again} {
		outcome := body(t, rec)
		if project, _ := outcome["project"].(map[string]any); project["slug"] != slug || project["name"] != "Example project" {
			t.Errorf("%s names the project %v, want %s as Example project", name, outcome["project"], slug)
		}
		if outcome["gaps"] != float64(2) {
			t.Errorf("%s says %v gaps, want the 2 its result lists", name, outcome["gaps"])
		}
	}
	if outcome := body(t, clean); outcome["gaps"] != float64(0) {
		t.Errorf("a result that lists no gap says %v, want 0", outcome["gaps"])
	}
}

// The platform's harness serves a request in the process as a connection does: the token service refuses a request whose read
// deadline it cannot set, and a recorder has none.
func TestAnExchangeThroughTheHarnessIsServedLikeOneOverAConnection(t *testing.T) {
	e := newEnv(t)

	rec := e.DoWith(http.MethodPost, tokenPath, nil, e.form(e.token()).Encode(), http.Header{"Content-Type": {formType}})

	if answer := issued(t, rec); answer.AccessToken == "" {
		t.Error("the exchange gave no token")
	}
}

// submitWhileItIsRead posts a result with a submit token, as a slow client does: its body arrives in two parts, and what
// between says is done once the first is read, which is once the request is admitted, and before the second is sent.
func (e *env) submitWhileItIsRead(token string, body []byte, between func()) *httptest.ResponseRecorder {
	e.T.Helper()
	pipeReader, pipeWriter := io.Pipe()
	e.T.Cleanup(func() { _ = pipeReader.Close() })
	header := asBearer(token)
	header.Set("Content-Type", "application/json")
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- e.DoBody(http.MethodPost, uploadPath, nil, pipeReader, header) }()

	half := len(body) / 2
	first := make(chan error, 1)
	go func() { _, err := pipeWriter.Write(body[:half]); first <- err }()
	select {
	case err := <-first:
		if err != nil {
			e.T.Fatalf("the first half of the body was not read: %v", err)
		}
	case rec := <-answered:
		e.T.Fatalf("the request was answered %d %q before its body was read", rec.Code, rec.Body)
	case <-time.After(10 * time.Second):
		e.T.Fatal("the first half of the body was not read within 10 seconds")
	}

	between()

	go func() { _, _ = pipeWriter.Write(body[half:]); _ = pipeWriter.Close() }()
	select {
	case rec := <-answered:
		return rec
	case <-time.After(30 * time.Second):
		e.T.Fatal("the request was not answered within 30 seconds of its body")
		return nil
	}
}

// A request holds the authority it was admitted with while its body is read, which a slow client makes last. A token that
// ends in that time, because its binding was replaced or taken away or because it ran out, writes no run: the platform asks
// for the token again where the run is written, with its row held, as it does for the project's archive.
func TestATokenThatEndsWhileItsBodyIsReadWritesNoRun(t *testing.T) {
	binding := "/v1/projects/" + slug + "/trust-bindings/" + bindingName
	for _, tc := range []struct {
		name string
		end  func(e *env)
		// ended is whether the token is gone by the time the body is whole.
		ended bool
	}{
		{"nothing changes", func(*env) {}, false},
		{"the binding is replaced", func(e *env) {
			narrowed, err := json.Marshal(map[string]any{
				"issuer": e.forge.URL(), "repository": "example/project", "repositoryId": 74, "ownerId": 65, "workflow": workflowPath,
				"events": []string{"push"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if rec := e.Do(http.MethodPut, binding, e.admin, string(narrowed)); rec.Code != http.StatusOK {
				t.Fatalf("replacing the binding answered %d %q, want 200", rec.Code, rec.Body)
			}
		}, true},
		{"the binding is taken away", func(e *env) {
			if rec := e.Do(http.MethodDelete, binding, e.admin, ""); rec.Code != http.StatusNoContent {
				t.Fatalf("deleting the binding answered %d %q, want 204", rec.Code, rec.Body)
			}
		}, true},
		{"the token runs out", func(e *env) {
			e.AsOwner(func(o platformtest.Owner) { o.Exec("update submit_tokens set expires_at = now()") })
		}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			token := e.submitToken()

			rec := e.submitWhileItIsRead(token, result(t, 1), func() { tc.end(e) })

			if !tc.ended {
				if rec.Code != http.StatusCreated || e.runs() != 1 {
					t.Errorf("a token that lasted answered %d %q and left %d runs, want 201 and 1", rec.Code, rec.Body, e.runs())
				}
				return
			}
			problemIs(t, rec, http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
			if n := e.runs(); n != 0 {
				t.Errorf("a token that ended while its body was read left %d runs", n)
			}
		})
	}
}

// The log of a request that carries a submit token is the one line every request has: its method, its route, its status,
// how long it took and its id. No token, no hash of one and no value of the claims the token carried is written, whether
// the token was accepted, refused, held to another project or ran out.
func TestNoSubmitTokenOrClaimIsWrittenToTheLogOfASubmission(t *testing.T) {
	e := newEnv(t)
	e.AddProject(otherSlug)

	accepted, wrongScope, expired := e.submitToken(), e.submitToken(), e.submitToken()
	unknown, _, err := tokens.Mint()
	if err != nil {
		t.Fatal(err)
	}
	forgeToken := e.token()
	secrets := []string{accepted, wrongScope, expired, unknown, forgeToken, "not-a-token"}
	// What the exchange logged of these claims is its own record, which names the repository and the project by design:
	// what the submissions log is all that is read, from here.
	logged := len(e.Logs.String())

	for _, tc := range []struct {
		name, token, project string
		status               int
	}{
		{"accepted", accepted, slug, http.StatusCreated},
		{"unknown", unknown, slug, http.StatusUnauthorized},
		{"no token", "not-a-token", slug, http.StatusUnauthorized},
		{"the forge's own token", forgeToken, slug, http.StatusUnauthorized},
		{"another project's", wrongScope, otherSlug, http.StatusForbidden},
	} {
		if rec := e.submit(tc.token, tc.project, result(t, 1)); rec.Code != tc.status {
			t.Fatalf("%s answered %d %q, want %d", tc.name, rec.Code, rec.Body, tc.status)
		}
	}
	e.clock.Advance(11 * time.Minute)
	if rec := e.submit(expired, slug, result(t, 2)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("a token that ran out answered %d %q, want 401", rec.Code, rec.Body)
	}

	logs := e.Logs.String()[logged:]
	if requests := strings.Count(logs, `"msg":"request"`); requests < 6 {
		t.Fatalf("the log holds %d requests of the 6 made, want all: nothing below proves their silence\n%s", requests, logs)
	}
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
	// The values of the claims that name something: the short ones, a number or a word like push, are in any log.
	for name, value := range e.pushClaims() {
		if text, ok := value.(string); ok && len(text) >= 7 && strings.Contains(logs, text) {
			leaked = append(leaked, name+" "+text)
		}
	}
	if len(leaked) != 0 {
		t.Errorf("the log of the submissions holds %d values of a token or of its claims: %q\n%s", len(leaked), leaked, logs)
	}
}

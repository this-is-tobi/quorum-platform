package trust_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
)

const (
	slug        = "example-project"
	bindingsURL = "/v1/projects/" + slug + "/trust-bindings"
	deniedTitle = "Your role cannot do this."
)

// env is a platform that trusts one issuer, with the project example-project and a person for each role.
type env struct {
	*platformtest.Platform
	admin, triager, viewer *http.Cookie
	project                uuid.UUID
}

func newEnv(t *testing.T) *env {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{CI: config.CI{Issuers: []string{issuer}}})
	e := &env{Platform: p, project: p.AddProject(slug)}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, _ = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

// valid is the body of a binding for the repository of the fixtures.
func valid() map[string]any {
	return map[string]any{
		"issuer": issuer, "repository": "example/project", "repositoryId": 74, "ownerId": 65,
		"workflow": ".github/workflows/quorum.yml", "events": []string{"push", "pull_request"},
	}
}

func (e *env) put(name string, body map[string]any, header http.Header) *httptest.ResponseRecorder {
	e.T.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.T.Fatal(err)
	}
	return e.DoWith(http.MethodPut, bindingsURL+"/"+url.PathEscape(name), e.admin, string(data), header)
}

// add puts the valid binding under a name, which must be new.
func (e *env) add(name string) {
	e.T.Helper()
	if rec := e.put(name, valid(), nil); rec.Code != http.StatusCreated {
		e.T.Fatalf("adding %s answered %d %q, want 201", name, rec.Code, rec.Body)
	}
}

func (e *env) get(name string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodGet, bindingsURL+"/"+url.PathEscape(name), e.admin, "")
}

func (e *env) list() trust.Bindings {
	e.T.Helper()
	rec := e.Do(http.MethodGet, bindingsURL, e.admin, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("listing answered %d %q, want 200", rec.Code, rec.Body)
	}
	return decode[trust.Bindings](e.T, rec)
}

func decode[T any](t testing.TB, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return out
}

// refused holds a response to the problem a request is answered with.
func refused(t testing.TB, rec *httptest.ResponseRecorder, status int, code, title string) {
	t.Helper()
	body := platformtest.ProblemOf(t, rec)
	if rec.Code != status || body["code"] != code || body["title"] != title {
		t.Errorf("answered %d %v, want %d %s %q", rec.Code, body, status, code, title)
	}
}

// secondsAhead is a time that many seconds from now, which a token expires at: a negative number is one that did.
func secondsAhead(seconds int) time.Time { return time.Now().Add(time.Duration(seconds) * time.Second) }

// submitToken is a row the exchange of a CI token leaves: what the token is found by, and the issuer's token it
// was exchanged for, named by its subject id.
type submitToken struct {
	hash    []byte
	subject string
}

// insertToken gives the binding a token that lives until expiresAt, whose subject id is the one named.
func (e *env) insertToken(name string, expiresAt time.Time, n byte, subject string) (submitToken, error) {
	e.T.Helper()
	ctx := context.Background()
	token := submitToken{hash: make([]byte, 32), subject: subject}
	token.hash[0] = n
	err := e.Store.WithOrg(ctx, func(q *db.Queries) error {
		held, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: e.project, Name: name})
		if err != nil {
			return err
		}
		from := issuer
		_, err = q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
			ProjectID: e.project, TokenHash: token.hash, ExpiresAt: expiresAt, BindingID: &held.ID, Issuer: &from, SubjectID: &subject,
		})
		return err
	})
	return token, err
}

// issue is insertToken for a token the test needs to exist.
func (e *env) issue(name string, expiresAt time.Time, n byte) submitToken {
	e.T.Helper()
	token, err := e.insertToken(name, expiresAt, n, fmt.Sprintf("%s-%d", name, n))
	if err != nil {
		e.T.Fatalf("giving %s a token: %v", name, err)
	}
	return token
}

// works says whether the token is found by its hash, which is what a submission is let in by.
func (e *env) works(token submitToken) bool {
	e.T.Helper()
	ctx := context.Background()
	found := true
	err := e.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		_, err := q.SubmitTokenByHash(ctx, token.hash)
		if errors.Is(err, store.ErrNoRows) {
			found = false
			return nil
		}
		return err
	})
	if err != nil {
		e.T.Fatal(err)
	}
	return found
}

// count is what a query of the owner's counts, with the organization bound.
func (e *env) count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql, args...) })
	return n
}

func (e *env) tokens(name string) int {
	e.T.Helper()
	return e.count("select count(*) from submit_tokens t join trust_bindings b on b.id = t.binding_id where b.name = $1", name)
}

func TestAnAdminPutsListsAndDeletesABinding(t *testing.T) {
	e := newEnv(t)

	created := e.put("ci", valid(), nil)

	if created.Code != http.StatusCreated {
		t.Fatalf("the first put answered %d %q, want 201", created.Code, created.Body)
	}
	var wire map[string]any
	if err := json.Unmarshal(created.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"name": "ci", "issuer": issuer, "repository": "example/project", "repositoryId": float64(74), "ownerId": float64(65),
		"workflow": ".github/workflows/quorum.yml",
	} {
		if wire[key] != want {
			t.Errorf("the binding's %s is %v, want %v", key, wire[key], want)
		}
	}
	if events, _ := json.Marshal(wire["events"]); string(events) != `["push","pull_request"]` || wire["createdAt"] == nil || wire["updatedAt"] == nil || len(wire) != 9 {
		t.Errorf("the binding is %v, want its name, issuer, repository, both ids, workflow, events and two times", wire)
	}
	first := decode[trust.Binding](t, created)

	changed := valid()
	changed["workflow"] = ".github/workflows/review.yaml"
	changed["events"] = []string{"workflow_dispatch"}
	replaced := e.put("ci", changed, nil)

	if replaced.Code != http.StatusOK {
		t.Fatalf("the second put answered %d %q, want 200", replaced.Code, replaced.Body)
	}
	second := decode[trust.Binding](t, replaced)
	if second.Workflow != ".github/workflows/review.yaml" || len(second.Events) != 1 || !second.CreatedAt.Equal(first.CreatedAt) || !second.UpdatedAt.After(first.UpdatedAt) {
		t.Errorf("the replaced binding is %+v after %+v, want the new workflow and events, the creation time kept and a later update", second, first)
	}
	if listed := e.list(); len(listed.Items) != 1 || listed.Items[0].Workflow != second.Workflow {
		t.Errorf("the list holds %+v, want the one binding as replaced", listed.Items)
	}
	if got := e.get("ci"); got.Code != http.StatusOK || decode[trust.Binding](t, got).Workflow != second.Workflow {
		t.Errorf("reading it answered %d %q, want 200 and the binding as replaced", got.Code, got.Body)
	}

	deleted := e.Do(http.MethodDelete, bindingsURL+"/ci", e.admin, "")

	if deleted.Code != http.StatusNoContent || deleted.Body.Len() != 0 {
		t.Errorf("the delete answered %d %q, want 204 and nothing", deleted.Code, deleted.Body)
	}
	if body := e.Do(http.MethodGet, bindingsURL, e.admin, "").Body.String(); !strings.Contains(body, `"items":[]`) || len(e.list().Items) != 0 {
		t.Errorf("the list after the delete is %s, want an empty list of items, never null", body)
	}
	refused(t, e.get("ci"), http.StatusNotFound, "trust-binding.not-found", "No trust binding of this name.")
	refused(t, e.Do(http.MethodDelete, bindingsURL+"/ci", e.admin, ""), http.StatusNotFound, "trust-binding.not-found", "No trust binding of this name.")
}

func TestABindingOfNoProjectIsNotFound(t *testing.T) {
	e := newEnv(t)
	base := "/v1/projects/no-such-project/trust-bindings"
	data, _ := json.Marshal(valid())

	for _, rec := range []*httptest.ResponseRecorder{
		e.Do(http.MethodGet, base, e.admin, ""),
		e.Do(http.MethodGet, base+"/ci", e.admin, ""),
		e.Do(http.MethodPut, base+"/ci", e.admin, string(data)),
		e.Do(http.MethodDelete, base+"/ci", e.admin, ""),
	} {
		refused(t, rec, http.StatusNotFound, "project.not-found", "No such project.")
	}
}

func TestATriagerCannotReadTheBindings(t *testing.T) {
	e := newEnv(t)
	e.add("ci")
	data, _ := json.Marshal(valid())

	for who, cookie := range map[string]*http.Cookie{"a triager": e.triager, "a viewer": e.viewer} {
		for _, call := range []struct{ method, path, body string }{
			{http.MethodGet, bindingsURL, ""},
			{http.MethodGet, bindingsURL + "/ci", ""},
			{http.MethodPut, bindingsURL + "/other", string(data)},
			{http.MethodDelete, bindingsURL + "/ci", ""},
		} {
			t.Run(who+" "+call.method+" "+call.path, func(t *testing.T) {
				refused(t, e.Do(call.method, call.path, cookie, call.body), http.StatusForbidden, "authz.denied", deniedTitle)
			})
		}
	}
	refused(t, e.Do(http.MethodGet, bindingsURL, nil, ""), http.StatusUnauthorized, "auth.required", "Sign in first.")
	if listed := e.list(); len(listed.Items) != 1 || listed.Items[0].Name != "ci" {
		t.Errorf("the list is %+v, want the one binding, which no refused request changed", listed.Items)
	}
}

func TestEachInvalidFieldHasItsProblem(t *testing.T) {
	const (
		nameTitle       = "The name is 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit."
		issuerTitle     = "The issuer is not one this platform trusts."
		repositoryTitle = "The repository must read <owner>/<name>."
		idsTitle        = "The repository id and the owner id are positive whole numbers."
		workflowTitle   = "The workflow must read .github/workflows/<file>.yml or .yaml."
		eventsTitle     = "The events are one to four of push, pull_request, workflow_dispatch and schedule: pull_request_target never submits."
	)
	e := newEnv(t)
	set := func(key string, value any) func(map[string]any) {
		return func(body map[string]any) { body[key] = value }
	}
	tests := []struct {
		name, binding string
		change        func(map[string]any)
		code, title   string
	}{
		{"a name in capitals", "Ci", nil, "trust-binding.name-invalid", nameTitle},
		{"a name with an underscore", "ci_one", nil, "trust-binding.name-invalid", nameTitle},
		{"a name that starts with a hyphen", "-ci", nil, "trust-binding.name-invalid", nameTitle},
		{"a name of 41 characters", strings.Repeat("a", 41), nil, "trust-binding.name-invalid", nameTitle},
		{"a name with a dot", "ci.one", nil, "trust-binding.name-invalid", nameTitle},

		{"an issuer the platform does not trust", "ci", set("issuer", "https://other.example.com"), "trust-binding.issuer-unknown", issuerTitle},
		{"an issuer written another way", "ci", set("issuer", issuer+"/"), "trust-binding.issuer-unknown", issuerTitle},
		{"no issuer", "ci", set("issuer", ""), "trust-binding.issuer-unknown", issuerTitle},

		{"a repository with no owner", "ci", set("repository", "project"), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository of three parts", "ci", set("repository", "example/project/more"), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository of dots", "ci", set("repository", "../project"), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository named by a dot", "ci", set("repository", "example/."), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository with a space", "ci", set("repository", "exam ple/project"), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository of an address", "ci", set("repository", "https://github.com/example/project"), "trust-binding.repository-invalid", repositoryTitle},
		{"a repository over 100 characters", "ci", set("repository", "example/"+strings.Repeat("p", 101)), "trust-binding.repository-invalid", repositoryTitle},
		{"no repository", "ci", set("repository", ""), "trust-binding.repository-invalid", repositoryTitle},

		{"a repository id of zero", "ci", set("repositoryId", 0), "trust-binding.ids-invalid", idsTitle},
		{"a negative repository id", "ci", set("repositoryId", -74), "trust-binding.ids-invalid", idsTitle},
		{"an owner id of zero", "ci", set("ownerId", 0), "trust-binding.ids-invalid", idsTitle},
		{"a negative owner id", "ci", set("ownerId", -1), "trust-binding.ids-invalid", idsTitle},

		{"a workflow with no directory", "ci", set("workflow", "quorum.yml"), "trust-binding.workflow-invalid", workflowTitle},
		{"a workflow that is no YAML", "ci", set("workflow", ".github/workflows/quorum.txt"), "trust-binding.workflow-invalid", workflowTitle},
		{"a workflow in a subdirectory", "ci", set("workflow", ".github/workflows/dir/quorum.yml"), "trust-binding.workflow-invalid", workflowTitle},
		{"a workflow that climbs out", "ci", set("workflow", ".github/workflows/../quorum.yml"), "trust-binding.workflow-invalid", workflowTitle},
		{"a workflow of a reusable workflow's address", "ci", set("workflow", "other/shared/.github/workflows/quorum.yml@main"), "trust-binding.workflow-invalid", workflowTitle},
		{"no workflow", "ci", set("workflow", ""), "trust-binding.workflow-invalid", workflowTitle},

		{"no event", "ci", set("events", []string{}), "trust-binding.events-invalid", eventsTitle},
		{"pull_request_target", "ci", set("events", []string{"pull_request_target"}), "trust-binding.events-invalid", eventsTitle},
		{"an event that is none", "ci", set("events", []string{"push", "tag"}), "trust-binding.events-invalid", eventsTitle},
		{"an event twice", "ci", set("events", []string{"push", "push"}), "trust-binding.events-invalid", eventsTitle},
		{"five events", "ci", set("events", []string{"push", "pull_request", "workflow_dispatch", "schedule", "push"}), "trust-binding.events-invalid", eventsTitle},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := valid()
			if tt.change != nil {
				tt.change(body)
			}

			rec := e.put(tt.binding, body, nil)

			refused(t, rec, http.StatusUnprocessableEntity, tt.code, tt.title)
		})
	}

	if listed := e.list(); len(listed.Items) != 0 {
		t.Errorf("the list holds %+v after every refusal, want none", listed.Items)
	}
}

func TestABodyOfAnotherShapeIsRefusedBySchema(t *testing.T) {
	e := newEnv(t)
	tests := []struct {
		name   string
		change func(map[string]any)
	}{
		{"a member the schema does not list", func(b map[string]any) { b["name"] = "elsewhere" }},
		{"a member of the row that is the platform's", func(b map[string]any) { b["createdBy"] = "ada" }},
		{"a repository id that is text", func(b map[string]any) { b["repositoryId"] = "74" }},
		{"an owner id that is no whole number", func(b map[string]any) { b["ownerId"] = 65.5 }},
		{"events that are no list", func(b map[string]any) { b["events"] = "push" }},
		{"events that are null", func(b map[string]any) { b["events"] = nil }},
		{"a missing repository", func(b map[string]any) { delete(b, "repository") }},
		{"a missing list of events", func(b map[string]any) { delete(b, "events") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := valid()
			tt.change(body)

			rec := e.put("ci", body, nil)

			if got := platformtest.ProblemOf(t, rec); rec.Code != http.StatusUnprocessableEntity || got["code"] != "request.invalid" {
				t.Errorf("answered %d %v, want 422 request.invalid", rec.Code, got)
			}
		})
	}

	if rec := e.DoWith(http.MethodPut, bindingsURL+"/ci", e.admin, "", nil); rec.Code < 400 {
		t.Errorf("a put with no body answered %d %q, want a refusal", rec.Code, rec.Body)
	}
	if listed := e.list(); len(listed.Items) != 0 {
		t.Errorf("the list holds %+v after every refusal, want none", listed.Items)
	}
}

func TestANinthBindingIsRefused(t *testing.T) {
	e := newEnv(t)
	for i := 1; i <= trust.MaxBindings; i++ {
		e.add(fmt.Sprintf("ci-%d", i))
	}

	refused(t, e.put("ci-9", valid(), nil), http.StatusConflict, "trust-binding.too-many", "A project holds at most 8 trust bindings.")

	if rec := e.put("ci-1", valid(), nil); rec.Code != http.StatusOK {
		t.Errorf("replacing one of the eight answered %d %q, want 200: the limit counts bindings, not writes", rec.Code, rec.Body)
	}
	if got := len(e.list().Items); got != trust.MaxBindings {
		t.Errorf("the project holds %d bindings, want 8", got)
	}
	if rec := e.Do(http.MethodDelete, bindingsURL+"/ci-8", e.admin, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("deleting one answered %d %q", rec.Code, rec.Body)
	}
	e.add("ci-9")
}

func TestBindingsAddedAtOnceNeverPassTheLimit(t *testing.T) {
	e := newEnv(t)
	for i := 1; i < trust.MaxBindings; i++ {
		e.add(fmt.Sprintf("ci-%d", i))
	}
	data, _ := json.Marshal(valid())
	// The project's row is held, so that the five adds all meet it before any of them counts the bindings: each
	// must then wait its turn, whatever the order the database lets them in.
	release := e.LockProject(slug)
	answered := make(chan int, 5)
	for i := range cap(answered) {
		go func() {
			answered <- e.DoWith(http.MethodPut, fmt.Sprintf("%s/late-%d", bindingsURL, i), e.admin, string(data), nil).Code
		}()
	}
	select {
	case status := <-answered:
		t.Fatalf("an add answered %d while the project's row was held: a write waits for it", status)
	case <-time.After(300 * time.Millisecond):
	}

	release()

	var statuses []int
	for range cap(answered) {
		statuses = append(statuses, <-answered)
	}
	slices.Sort(statuses)
	if want := []int{201, 409, 409, 409, 409}; !slices.Equal(statuses, want) || len(e.list().Items) != trust.MaxBindings {
		t.Errorf("five adds at the seventh binding answered %v and the project holds %d, want %v and 8", statuses, len(e.list().Items), want)
	}
}

func TestAnArchivedProjectsBindingsCannotChange(t *testing.T) {
	e := newEnv(t)
	e.add("ci")
	if rec := e.Do(http.MethodPost, "/v1/projects/"+slug+"/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
	}
	archived := slug + " is archived: it takes no new result."

	refused(t, e.put("ci", valid(), nil), http.StatusConflict, "project.archived", archived)
	refused(t, e.put("another", valid(), nil), http.StatusConflict, "project.archived", archived)
	refused(t, e.Do(http.MethodDelete, bindingsURL+"/ci", e.admin, ""), http.StatusConflict, "project.archived", archived)
	refused(t, e.Do(http.MethodDelete, bindingsURL+"/none", e.admin, ""), http.StatusConflict, "project.archived", archived)

	if listed := e.list(); len(listed.Items) != 1 || listed.Items[0].Name != "ci" {
		t.Errorf("the archived project's list is %+v, want its binding, read as it was", listed.Items)
	}
	if rec := e.get("ci"); rec.Code != http.StatusOK {
		t.Errorf("reading its binding answered %d %q, want 200", rec.Code, rec.Body)
	}
}

func TestDeletingABindingEndsItsSubmitTokens(t *testing.T) {
	e := newEnv(t)
	e.add("ci")
	e.add("other")
	e.issue("ci", secondsAhead(600), 1)
	e.issue("ci", secondsAhead(-7200), 2)
	e.issue("other", secondsAhead(600), 3)

	rec := e.Do(http.MethodDelete, bindingsURL+"/ci", e.admin, "")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("the delete answered %d %q, want 204: a token, live or expired, must not hold the binding", rec.Code, rec.Body)
	}
	var left int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&left}, "select count(*) from submit_tokens where project_id = $1", e.project)
	})
	if left != 1 || e.tokens("other") != 1 {
		t.Errorf("%d tokens are left, %d of the other binding's, want the one of the binding that stays", left, e.tokens("other"))
	}
	refused(t, e.get("ci"), http.StatusNotFound, "trust-binding.not-found", "No trust binding of this name.")
}

func TestReplacingABindingEndsItsSubmitTokensAndKeepsTheirRecords(t *testing.T) {
	e := newEnv(t)
	e.add("ci")
	e.add("other")
	live := e.issue("ci", secondsAhead(600), 1)
	ended := e.issue("ci", secondsAhead(-7200), 2)
	theirs := e.issue("other", secondsAhead(600), 3)
	if !e.works(live) || !e.works(theirs) || e.works(ended) {
		t.Fatal("the tokens as the test gives them are not a live one, an ended one and another binding's live one")
	}
	narrowed := valid()
	narrowed["events"] = []string{"push"}

	rec := e.put("ci", narrowed, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("the replace answered %d %q, want 200", rec.Code, rec.Body)
	}
	if e.works(live) {
		t.Error("the replaced binding's token is still found: a narrowed binding narrows at once")
	}
	if !e.works(theirs) {
		t.Error("another binding's token ended with the replaced one's")
	}
	if got := e.tokens("ci"); got != 2 {
		t.Errorf("the replaced binding holds %d token rows, want its two: a replace ends a token and keeps it", got)
	}
	if got := e.count("select count(*) from submit_tokens where token_hash = $1 and expires_at <= now() and expires_at > now() - interval '1 minute'", live.hash); got != 1 {
		t.Error("the replaced binding's live token does not end at the time of the replace")
	}
	if got := e.count("select count(*) from submit_tokens where token_hash = $1 and expires_at < now() - interval '1 hour'", ended.hash); got != 1 {
		t.Error("a token that had ended before the replace was moved: it is left as it was")
	}
	if got := e.count("select count(*) from submit_tokens where issuer = $1 and subject_id = $2", issuer, live.subject); got != 1 {
		t.Errorf("%d records of the ended token's subject id are kept, want 1: the issuer's token it was exchanged for must not be exchanged again", got)
	}
	_, err := e.insertToken("ci", secondsAhead(600), 9, live.subject)
	var violated *pgconn.PgError
	if !errors.As(err, &violated) || violated.Code != "23505" {
		t.Errorf("a second token for the ended one's subject id ended with %v, want the unique key's refusal", err)
	}
}

func TestAddingOverAnExistingNameIsRefused(t *testing.T) {
	e := newEnv(t)
	e.add("ci")
	before := decode[trust.Binding](t, e.get("ci"))
	other := valid()
	other["repository"] = "example/other"
	other["repositoryId"] = 99
	add := http.Header{"If-None-Match": {"*"}}

	rec := e.put("ci", other, add)

	refused(t, rec, http.StatusPreconditionFailed, "trust-binding.name-taken", "A trust binding of this name exists: choose another name, or edit that one.")
	if after := decode[trust.Binding](t, e.get("ci")); after.Repository != "example/project" || after.RepositoryID != 74 || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("the binding is %+v after the refusal, want it as it was, %+v", after, before)
	}

	t.Run("a free name is added", func(t *testing.T) {
		if rec := e.put("ci-2", other, add); rec.Code != http.StatusCreated {
			t.Errorf("adding a free name with the header answered %d %q, want 201", rec.Code, rec.Body)
		}
	})
	t.Run("without the header the name is replaced", func(t *testing.T) {
		if rec := e.put("ci", other, nil); rec.Code != http.StatusOK || decode[trust.Binding](t, rec).Repository != "example/other" {
			t.Errorf("a put with no header answered %d %q, want 200 and the replacement", rec.Code, rec.Body)
		}
	})
	t.Run("an entity tag matches no representation, which carries none", func(t *testing.T) {
		if rec := e.put("ci", valid(), http.Header{"If-None-Match": {`"abc"`}}); rec.Code != http.StatusOK {
			t.Errorf("a put with a tag answered %d %q, want 200: RFC 9110 reads the condition true when no tag matches", rec.Code, rec.Body)
		}
	})
	t.Run("an invalid body is refused before the name is looked at", func(t *testing.T) {
		bad := valid()
		bad["workflow"] = "quorum.yml"
		refused(t, e.put("ci", bad, add), http.StatusUnprocessableEntity, "trust-binding.workflow-invalid",
			"The workflow must read .github/workflows/<file>.yml or .yaml.")
	})
}

func TestTheListIsInTheOrderOfTheNames(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"charlie", "alpha", "bravo"} {
		e.add(name)
	}

	var names []string
	for _, item := range e.list().Items {
		names = append(names, item.Name)
	}

	if !slices.Equal(names, []string{"alpha", "bravo", "charlie"}) {
		t.Errorf("the list holds %v, want the bindings by name", names)
	}
}

func TestAPlatformThatTrustsNoIssuerListsNoneAndRefusesEveryBinding(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject(slug)
	admin, _ := p.SignIn("ada", authz.Admin)

	rec := p.Do(http.MethodGet, bindingsURL, admin, "")

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"issuers":[]`) || !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("the list answered %d %q, want 200 with issuers and items written as empty lists, never null", rec.Code, rec.Body)
	}
	data, _ := json.Marshal(valid())
	refused(t, p.Do(http.MethodPut, bindingsURL+"/ci", admin, string(data)), http.StatusUnprocessableEntity, "trust-binding.issuer-unknown",
		"The issuer is not one this platform trusts.")
}

func TestTheListSaysTheSubmitURLAndTheLastSubmission(t *testing.T) {
	e := newEnv(t)

	empty := e.Do(http.MethodGet, bindingsURL, e.admin, "")

	var wire map[string]any
	if err := json.Unmarshal(empty.Body.Bytes(), &wire); err != nil {
		t.Fatal(err)
	}
	if _, found := wire["lastSubmission"]; found || wire["submitURL"] != e.Config.PublicURL.String() || wire["project"] != slug {
		t.Errorf("the list is %v, want the public URL, the slug and no lastSubmission", wire)
	}
	if issuers, _ := json.Marshal(wire["issuers"]); string(issuers) != `["`+issuer+`"]` {
		t.Errorf("the list's issuers are %s, want the one the platform trusts", issuers)
	}
	if e.Config.PublicURL.String() != "https://platform.example.com" {
		t.Fatalf("the platform is opened at %s, which this test names", e.Config.PublicURL)
	}

	var received time.Time
	ctx := context.Background()
	err := e.Store.WithOrg(ctx, func(q *db.Queries) error {
		for _, run := range []struct {
			number     int32
			provenance string
		}{{1, "upload"}, {2, "ci"}, {3, "ci"}, {4, "upload"}} {
			digest := make([]byte, 32)
			digest[0] = byte(run.number)
			row, err := q.InsertRun(ctx, db.InsertRunParams{
				ProjectID: e.project, Number: run.number, Provenance: run.provenance, QuorumVersion: "0.19.0",
				Digest: digest, BytesGz: []byte{0}, SizeBytes: 2,
			})
			if err != nil {
				return err
			}
			if run.number == 3 {
				received = row.ReceivedAt
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	listed := e.list()

	if listed.LastSubmission == nil || listed.LastSubmission.Run != 3 || !listed.LastSubmission.At.Equal(received) {
		t.Errorf("lastSubmission is %+v, want run 3 and when it was received, %v: the newest run CI submitted", listed.LastSubmission, received)
	}
	if listed.SubmitURL != "https://platform.example.com" || listed.Project != slug || len(listed.Issuers) != 1 {
		t.Errorf("the list is %+v, want the public URL, the slug and the issuer", listed)
	}
}

func TestTheOperationsAreInTheDocumentUnderProjectsWrite(t *testing.T) {
	e := newEnv(t)
	registered := map[string]string{}
	for _, route := range e.Registry.Routes() {
		registered[route.Method+" "+route.Pattern] = string(route.Permission)
	}
	paths := e.API.OpenAPI().Paths
	const collection, member = "/v1/projects/{project}/trust-bindings", "/v1/projects/{project}/trust-bindings/{binding}"

	tests := []struct {
		id, method, path string
		operation        *huma.Operation
	}{
		{"list-trust-bindings", http.MethodGet, collection, paths[collection].Get},
		{"get-trust-binding", http.MethodGet, member, paths[member].Get},
		{"put-trust-binding", http.MethodPut, member, paths[member].Put},
		{"delete-trust-binding", http.MethodDelete, member, paths[member].Delete},
	}
	for _, tt := range tests {
		if tt.operation == nil || tt.operation.OperationID != tt.id || tt.operation.Extensions["x-permission"] != "projects.write" {
			t.Errorf("the document's %s %s is %+v, want %s under x-permission projects.write", tt.method, tt.path, tt.operation, tt.id)
		}
		if got := registered[tt.method+" "+tt.path]; got != "projects.write" {
			t.Errorf("the registry holds %s %s with %q, want projects.write", tt.method, tt.path, got)
		}
	}

	var named bool
	for _, parameter := range paths[member].Put.Parameters {
		named = named || (parameter.In == "header" && parameter.Name == "If-None-Match")
	}
	if !named {
		t.Error("the document's put-trust-binding names no If-None-Match header")
	}
}

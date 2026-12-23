package rules_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	rulesPath = "/v1/projects/alpha/rules"

	titleNeedsBranch = "The rule needs the project's default branch: set it in the project's details first."
	titleRunsInvalid = "A rule resolves after 2 to 20 complete runs."
)

// rulesEnv is a platform with the project alpha, an admin, and the default branch of the project when it is given.
type rulesEnv struct {
	*env
	admin *http.Cookie
}

func newRulesEnv(t *testing.T, branch string) *rulesEnv {
	t.Helper()
	e := &rulesEnv{env: newEnv(t)}
	e.admin, _ = e.SignIn("ada", authz.Admin)
	if branch != "" {
		if rec := e.Do(http.MethodPatch, "/v1/projects/alpha", e.admin, `{"defaultBranch":"`+branch+`"}`); rec.Code != http.StatusOK {
			t.Fatalf("setting the default branch answered %d %q, want 200", rec.Code, rec.Body)
		}
	}
	return e
}

func (e *rulesEnv) read(cookie *http.Cookie) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodGet, rulesPath, cookie, "")
}

func (e *rulesEnv) put(cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPut, rulesPath, cookie, body)
}

// requireRule holds a response to the rule of the project: the count, none when it is 0, and the branch.
func requireRule(t *testing.T, rec *httptest.ResponseRecorder, runs int, branch string) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("answered %d %q, want 200", rec.Code, rec.Body)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	var want any
	if runs > 0 {
		want = float64(runs)
	}
	if len(got) != 2 || got["resolveAfterRuns"] != want || got["defaultBranch"] != branch {
		t.Errorf("the rule is %v, want resolveAfterRuns %v on %q and nothing else", got, want, branch)
	}
}

func requireProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code, title string) {
	t.Helper()
	body := platformtest.ProblemOf(t, rec)
	if rec.Code != status || body["code"] != code || (title != "" && body["title"] != title) {
		t.Errorf("answered %d %v, want %d %s %q", rec.Code, body, status, code, title)
	}
}

func TestAProjectWithNoRuleReadsNoCount(t *testing.T) {
	e := newRulesEnv(t, "main")

	requireRule(t, e.read(e.admin), 0, "main")
}

func TestAnAdminSetsChangesAndRemovesTheRule(t *testing.T) {
	e := newRulesEnv(t, "main")

	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":3}`), 3, "main")
	requireRule(t, e.read(e.viewer), 3, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":20}`), 20, "main")
	requireRule(t, e.read(e.viewer), 20, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":2}`), 2, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":null}`), 0, "main")
	requireRule(t, e.read(e.viewer), 0, "main")
	// Turning off a rule that is off is no error.
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":null}`), 0, "main")

	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*)::int from lifecycle_rules") })
	if held != 0 {
		t.Errorf("the database holds %d rules after the last was turned off, want none", held)
	}
}

func TestARuleResolvesAfterTwoToTwentyCompleteRuns(t *testing.T) {
	e := newRulesEnv(t, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":5}`), 5, "main")

	for _, body := range []string{`{"resolveAfterRuns":1}`, `{"resolveAfterRuns":0}`, `{"resolveAfterRuns":21}`, `{"resolveAfterRuns":-3}`, `{"resolveAfterRuns":100000}`} {
		requireProblem(t, e.put(e.admin, body), http.StatusUnprocessableEntity, "rules.runs-invalid", titleRunsInvalid)
	}
	// A body that gives no count, or a count that is no whole number, is the request's fault in the platform's words, and turns nothing off.
	for _, body := range []string{`{}`, `{"resolveAfterRuns":"3"}`, `{"resolveAfterRuns":2.5}`, `[]`, ``} {
		if rec := e.put(e.admin, body); rec.Code != http.StatusUnprocessableEntity && rec.Code != http.StatusBadRequest {
			t.Errorf("%q answered %d %q, want it refused", body, rec.Code, rec.Body)
		}
	}
	requireRule(t, e.read(e.admin), 5, "main")
}

func TestARuleNeedsTheDefaultBranch(t *testing.T) {
	e := newRulesEnv(t, "")

	requireProblem(t, e.put(e.admin, `{"resolveAfterRuns":3}`), http.StatusUnprocessableEntity, "rules.needs-default-branch", titleNeedsBranch)
	requireRule(t, e.read(e.admin), 0, "")
	// A value out of its bounds is refused as such, whether or not the project has a branch.
	requireProblem(t, e.put(e.admin, `{"resolveAfterRuns":1}`), http.StatusUnprocessableEntity, "rules.runs-invalid", titleRunsInvalid)
	// Turning a rule off needs no branch.
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":null}`), 0, "")

	if rec := e.Do(http.MethodPatch, "/v1/projects/alpha", e.admin, `{"defaultBranch":"trunk"}`); rec.Code != http.StatusOK {
		t.Fatalf("setting the default branch answered %d %q", rec.Code, rec.Body)
	}
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":3}`), 3, "trunk")
}

func TestAViewerReadsButCannotSetTheRule(t *testing.T) {
	e := newRulesEnv(t, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":4}`), 4, "main")

	for name, cookie := range map[string]*http.Cookie{"a viewer": e.viewer, "a triager": e.triager, "an admin": e.admin} {
		if rec := e.read(cookie); rec.Code != http.StatusOK {
			t.Errorf("%s reading the rule got %d %q, want 200", name, rec.Code, rec.Body)
		}
	}
	// A person with no role on a project is not told it exists.
	noRole, _ := e.SignIn("nora", "")
	requireProblem(t, e.read(noRole), http.StatusNotFound, "project.not-found", "")
	for _, cookie := range []*http.Cookie{e.viewer, e.triager} {
		requireProblem(t, e.put(cookie, `{"resolveAfterRuns":null}`), http.StatusForbidden, "authz.denied", "")
		requireProblem(t, e.put(cookie, `{"resolveAfterRuns":9}`), http.StatusForbidden, "authz.denied", "")
	}
	requireRule(t, e.read(e.viewer), 4, "main")

	if rec := e.Do(http.MethodGet, rulesPath, nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("reading the rule with no session got %d, want 401", rec.Code)
	}
}

func TestAnArchivedProjectsRuleCannotChange(t *testing.T) {
	e := newRulesEnv(t, "main")
	requireRule(t, e.put(e.admin, `{"resolveAfterRuns":4}`), 4, "main")
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
	}

	requireProblem(t, e.put(e.admin, `{"resolveAfterRuns":6}`), http.StatusConflict, "project.archived", "")
	requireProblem(t, e.put(e.admin, `{"resolveAfterRuns":null}`), http.StatusConflict, "project.archived", "")
	// It is read as it was.
	requireRule(t, e.read(e.viewer), 4, "main")
}

func TestTheRuleOfAProjectThatIsNoneIsNotFound(t *testing.T) {
	e := newRulesEnv(t, "main")

	requireProblem(t, e.Do(http.MethodGet, "/v1/projects/nothing/rules", e.admin, ""), http.StatusNotFound, "project.not-found", "")
	requireProblem(t, e.Do(http.MethodPut, "/v1/projects/nothing/rules", e.admin, `{"resolveAfterRuns":3}`), http.StatusNotFound, "project.not-found", "")
}

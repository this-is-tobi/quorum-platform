package tokens_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// An archived project still gets a token: the exchange does not decide what an archive refuses, the upload does, twice,
// whichever way the archive and the upload raced (T27), so the token is of no use to a project that takes no result and
// the exchange does not tell a holder of any CI token which projects are archived. The row of the token says whose it is.
// The upload refuses the token it was issued, 409 project.archived, which the end of this test holds.
func TestAnExchangeForAnArchivedProjectIssuesATokenTheUploadWillRefuse(t *testing.T) {
	e := newEnv(t)
	if rec := e.Do(http.MethodPost, "/v1/projects/"+slug+"/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q, want 200", rec.Code, rec.Body)
	}

	answer := issued(t, e.exchange(e.form(e.token())))

	if answer.AccessToken == "" || e.submitTokens() != 1 {
		t.Errorf("an exchange for an archived project left %d submit tokens, want one", e.submitTokens())
	}
	if n := e.count("select count(*) from submit_tokens where project_id = $1 and binding_id is not null", e.project); n != 1 {
		t.Errorf("the token belongs to the archived project's binding %d times, want once", n)
	}
	if n := e.count("select count(*) from projects where id = $1 and archived_at is not null", e.project); n != 1 {
		t.Error("the project is not archived")
	}

	rec := e.submit(answer.AccessToken, slug, result(t, 1))

	if got := platformtest.ProblemOf(t, rec); rec.Code != http.StatusConflict || got["code"] != "project.archived" {
		t.Errorf("the token issued for the archived project answered %d %v, want 409 project.archived", rec.Code, got)
	}
	if n := e.runs(); n != 0 {
		t.Errorf("the archived project holds %d runs of the submission, want none", n)
	}
}

// A token that no binding accepts is refused on the bindings as they stand, with no lock on the project's row: an
// upload holds that row for the whole read of a result, and whoever holds a CI token of a trusted issuer, which is
// anyone who runs a workflow of that forge, must not be able to make the exchange wait on it, nor to keep one of the
// platform's connections while it does.
func TestAnExchangeNoBindingAcceptsNeverWaitsForAnUploadsLock(t *testing.T) {
	e := newEnv(t)
	release := e.LockProject(slug)
	mismatch := e.form(e.token(func(c *oidctest.CIClaims) { c.RepositoryID = 75 }))
	matching := e.form(e.token())
	unknown := e.form(e.token())
	unknown.Set("resource", e.audience+"/v1/projects/no-such-project")

	for name, form := range map[string]url.Values{"a token no binding accepts": mismatch, "a project that does not exist": unknown} {
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- e.exchange(form) }()
		select {
		case rec := <-done:
			refused(t, rec, http.StatusBadRequest, "token.no-binding", "invalid_target", titleNoBinding)
		case <-time.After(5 * time.Second):
			t.Fatalf("%s waited for the upload's hold of the project's row", name)
		}
	}

	// A token a binding accepts is the one that waits, since it is about to write under the binding's project.
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- e.exchange(matching) }()
	select {
	case <-done:
		t.Fatal("a token a binding accepts was answered while the upload held the project's row")
	case <-time.After(300 * time.Millisecond):
	}
	release()
	select {
	case rec := <-done:
		issued(t, rec)
	case <-time.After(10 * time.Second):
		t.Fatal("the exchange never answered after the upload released the project's row")
	}
}

// The exchange reads the slug a resource names with a copy of the pattern the project's own routes hold a slug to, which a
// struct tag cannot share. The two are held to the same slugs here: each is added as a project, which asks the project's
// pattern, and named by an exchange, which asks the copy. The exchange takes a slug when it answers about the project, and
// refuses one as a malformed request when it does not.
func TestTheSlugTheExchangeReadsIsTheOneProjectsAreGiven(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		slug string
		ok   bool
	}{
		{"a", true}, {"ab", true}, {"a-b", true}, {"a--b", true}, {"a.b_c", true}, {"9", true}, {"0a", true},
		{strings.Repeat("a", 64), true}, {strings.Repeat("a", 65), false}, {"", false}, {"-a", false}, {"a-", false},
		{".a", false}, {"a.", false}, {"_a", false}, {"a_", false}, {"A", false}, {"aB", false}, {"a b", false},
		{"a/b", false}, {"a\n", false}, {"é", false}, {"a%", false},
	} {
		body, err := json.Marshal(map[string]string{"repository": "https://github.com/example/project", "name": "A project", "slug": tc.slug})
		if err != nil {
			t.Fatal(err)
		}
		given := e.Do(http.MethodPost, "/v1/projects", e.admin, string(body)).Code == http.StatusCreated

		e.clock.Advance(time.Second)
		form := e.form(e.token())
		form.Set("resource", e.audience+"/v1/projects/"+tc.slug)
		rec := e.exchange(form)
		named := platformtest.ProblemOf(t, rec)["code"] == "token.no-binding"

		if given != tc.ok || named != tc.ok {
			t.Errorf("the slug %q: given to a project %v, named by the exchange %v (%d %s), want both %v", tc.slug, given, named, rec.Code, rec.Body, tc.ok)
		}
	}
}

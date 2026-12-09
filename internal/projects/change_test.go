package projects_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func patch(p *platformtest.Platform, cookie *http.Cookie, slug, body string) *httptest.ResponseRecorder {
	return p.Do(http.MethodPatch, "/v1/projects/"+slug, cookie, body)
}

// acme adds the project acme, as the admin does, and returns what it was added as.
func acme(t *testing.T, p *platformtest.Platform, admin *http.Cookie) map[string]any {
	t.Helper()
	body := valid()
	body["slug"] = "acme"
	body["name"] = "Acme"
	rec := create(t, p, admin, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("adding acme answered %d %q", rec.Code, rec.Body)
	}
	var made map[string]any
	decode(t, rec, &made)
	return made
}

func TestUpdateProjectChangesWhatItIsGiven(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	triager, _ := p.SignIn("tia", authz.Triager)
	viewer, _ := p.SignIn("vic", authz.Viewer)
	made := acme(t, p, admin)

	t.Run("each field alone and all three", func(t *testing.T) {
		want := map[string]any{}
		for key, value := range made {
			want[key] = value
		}
		for _, step := range []map[string]any{
			{"name": "Acme Corp"},
			{"repository": "https://code.example.com/acme/other"},
			{"defaultBranch": "release/1.x"},
			{"name": "Third", "repository": "https://code.example.com/acme/third", "defaultBranch": "trunk"},
		} {
			for key, value := range step {
				want[key] = value
			}

			rec := patch(p, admin, "acme", string(mustJSON(t, step)))

			var got map[string]any
			decode(t, rec, &got)
			if rec.Code != http.StatusOK {
				t.Fatalf("changing %v answered %d %q, want 200", step, rec.Code, rec.Body)
			}
			for key, value := range want {
				if got[key] != value {
					t.Errorf("after %v: %s = %v, want %v", step, key, got[key], value)
				}
			}
			if len(got) != len(want) {
				t.Errorf("after %v the project has %d members, want %d: %v", step, len(got), len(want), got)
			}
			if read := p.Do(http.MethodGet, "/v1/projects/acme", viewer, ""); !strings.Contains(read.Body.String(), `"slug":"acme"`) {
				t.Errorf("the project reads %q after %v, want its slug kept", read.Body, step)
			}
		}
	})

	t.Run("a change that gives nothing", func(t *testing.T) {
		rec := patch(p, admin, "acme", `{}`)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" ||
			problem["title"] != "The request is not valid: body: name, repository or defaultBranch, at least one." {
			t.Errorf("answered %d %v, want 422 request.invalid with its words", rec.Code, problem)
		}
	})

	t.Run("a field the schema does not list", func(t *testing.T) {
		for name, body := range map[string]string{
			"the slug":          `{"slug":"x"}`,
			"the slug with one": `{"name":"Acme","slug":"x"}`,
			"a made-up field":   `{"owner":"x"}`,
		} {
			rec := patch(p, admin, "acme", body)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("%s answered %d %v, want 422 request.invalid from the schema", name, rec.Code, problem)
			}
		}
		var slug string
		p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&slug}, "select slug from projects") })
		if slug != "acme" {
			t.Errorf("the slug is %q after a change that named one, want acme", slug)
		}
	})

	t.Run("a repository that does not read right", func(t *testing.T) {
		rec := patch(p, admin, "acme", `{"repository":"https://user:secret@code.example.com/acme/app"}`)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "project.repository-invalid" || problem["title"] != repositoryTitle {
			t.Errorf("answered %d %v, want 422 project.repository-invalid with its words", rec.Code, problem)
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Errorf("the refusal %q repeats the credential it was given", rec.Body)
		}
	})

	t.Run("a name or a branch that the addition refuses", func(t *testing.T) {
		for name, body := range map[string]map[string]any{
			"an empty name":            {"name": ""},
			"a name of 101 characters": {"name": strings.Repeat("n", 101)},
			"a name holding a tab":     {"name": "a\tb"},
			"a name holding U+0000":    {"name": "a" + string(rune(0)) + "b"},
			"a name holding U+009B":    {"name": "a" + string(rune(0x9B)) + "b"},
			"a branch with a space":    {"defaultBranch": "my branch"},
			"an empty branch":          {"defaultBranch": ""},
		} {
			rec := patch(p, admin, "acme", string(mustJSON(t, body)))

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("%s answered %d %v, want 422 request.invalid from the schema", name, rec.Code, problem)
			}
		}
	})

	t.Run("only an admin changes a project", func(t *testing.T) {
		for name, cookie := range map[string]*http.Cookie{"a triager": triager, "a viewer": viewer} {
			rec := patch(p, cookie, "acme", `{"name":"Mine"}`)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusForbidden || problem["code"] != "authz.denied" {
				t.Errorf("%s answered %d %v, want 403 authz.denied", name, rec.Code, problem)
			}
		}
		var name string
		p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&name}, "select name from projects") })
		if name != "Third" {
			t.Errorf("the name is %q, want what the admin's last change gave", name)
		}
	})

	t.Run("a project nobody added", func(t *testing.T) {
		rec := patch(p, admin, "nowhere", `{"name":"Mine"}`)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusNotFound || problem["code"] != "project.not-found" || problem["title"] != "No such project." {
			t.Errorf("answered %d %v, want 404 project.not-found", rec.Code, problem)
		}
	})

	t.Run("a project that is archived", func(t *testing.T) {
		if rec := p.Do(http.MethodPost, "/v1/projects/acme/archive", admin, ""); rec.Code != http.StatusOK {
			t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
		}

		rec := patch(p, admin, "acme", `{"name":"Mine"}`)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusConflict || problem["code"] != "project.archived" || problem["title"] != "acme is archived: it takes no new result." {
			t.Errorf("answered %d %v, want 409 project.archived with its words", rec.Code, problem)
		}
		var name string
		p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&name}, "select name from projects") })
		if name != "Third" {
			t.Errorf("the name is %q, want it kept: an archived project is not changed", name)
		}
	})
}

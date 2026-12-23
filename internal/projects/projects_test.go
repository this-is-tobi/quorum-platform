package projects_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/projects"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

const repositoryTitle = "The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment."

func create(t *testing.T, p *platformtest.Platform, cookie *http.Cookie, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return p.Do("POST", "/v1/projects", cookie, string(data))
}

func valid() map[string]any {
	return map[string]any{
		"repository":    "https://github.com/example/project",
		"name":          "Example project",
		"slug":          "example-project",
		"defaultBranch": "main",
	}
}

func decode(t testing.TB, rec *httptest.ResponseRecorder, into any) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
}

func TestAProjectIsAddedAndReadBack(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	viewer, _ := p.SignIn("vic", authz.Viewer)
	before := store.Timestamp(time.Now())

	rec := create(t, p, admin, valid())

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	var made map[string]any
	decode(t, rec, &made)
	want := valid()
	for key, value := range want {
		if made[key] != value {
			t.Errorf("%s = %v, want %v", key, made[key], value)
		}
	}
	created, err := time.Parse(time.RFC3339Nano, made["createdAt"].(string))
	if err != nil || created.Before(before.Add(-time.Minute)) {
		t.Errorf("createdAt = %v (%v), want the time it was made", made["createdAt"], err)
	}
	if len(made) != 5 {
		t.Errorf("the project has %d members, want slug, name, repository, defaultBranch and createdAt: %v", len(made), made)
	}

	got := p.Do("GET", "/v1/projects/example-project", viewer, "")
	var one map[string]any
	decode(t, got, &one)
	if got.Code != http.StatusOK || one["slug"] != "example-project" || one["createdAt"] != made["createdAt"] {
		t.Errorf("GET answered %d %v, want the project as it was made", got.Code, one)
	}

	list := p.Do("GET", "/v1/projects", viewer, "")
	var all []map[string]any
	decode(t, list, &all)
	if list.Code != http.StatusOK || len(all) != 1 || all[0]["slug"] != "example-project" {
		t.Errorf("GET /v1/projects answered %d %v, want the one project", list.Code, all)
	}
}

func TestTheProjectsOfTheOrganizationAreListedBySlug(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	for _, slug := range []string{"zulu", "alpha", "mike"} {
		body := valid()
		body["slug"] = slug
		if rec := create(t, p, admin, body); rec.Code != http.StatusCreated {
			t.Fatalf("adding %s answered %d %q", slug, rec.Code, rec.Body)
		}
	}

	rec := p.Do("GET", "/v1/projects", admin, "")

	var all []struct{ Slug string }
	decode(t, rec, &all)
	var slugs []string
	for _, project := range all {
		slugs = append(slugs, project.Slug)
	}
	if strings.Join(slugs, " ") != "alpha mike zulu" {
		t.Errorf("listed %v, want them by slug", slugs)
	}
}

func TestADefaultBranchLeftOutIsMain(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	body := valid()
	delete(body, "defaultBranch")

	rec := create(t, p, admin, body)

	var made map[string]any
	decode(t, rec, &made)
	if rec.Code != http.StatusCreated || made["defaultBranch"] != "main" {
		t.Errorf("answered %d %v, want 201 and the branch main", rec.Code, made)
	}
}

func TestAProjectsRepositoryMustReadHTTPSHostOwnerName(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)

	for name, repository := range map[string]string{
		"credentials":         "https://user:secret@github.com/example/project",
		"a user name alone":   "https://user@github.com/example/project",
		"a port":              "https://github.com:8443/example/project",
		"a query":             "https://github.com/example/project?ref=main",
		"a fragment":          "https://github.com/example/project#readme",
		"http":                "http://github.com/example/project",
		"one segment":         "https://github.com/example",
		"three segments":      "https://github.com/example/group/project",
		"no segment":          "https://github.com/",
		"a trailing slash":    "https://github.com/example/project/",
		"an empty owner":      "https://github.com//project",
		"a dot segment":       "https://github.com/example/..",
		"no host":             "https:///example/project",
		"a space":             "https://github.com/example/my project",
		"no scheme":           "github.com/example/project",
		"another scheme":      "ssh://github.com/example/project",
		"an empty value":      "",
		"a host with a colon": "https://[::1]/example/project",
		"over 200 characters": "https://github.com/example/" + strings.Repeat("a", 200),
	} {
		t.Run(name, func(t *testing.T) {
			body := valid()
			body["repository"] = repository

			rec := create(t, p, admin, body)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "project.repository-invalid" || problem["title"] != repositoryTitle {
				t.Errorf("answered %d %v, want 422 project.repository-invalid with its words", rec.Code, problem)
			}
			if strings.Contains(rec.Body.String(), "secret") {
				t.Errorf("the refusal %q repeats the credential it was given", rec.Body)
			}
		})
	}

	t.Run("a repository that reads right", func(t *testing.T) {
		for slug, repository := range map[string]string{
			"example-project": "https://github.com/example/project",
			"some-owner-app":  "https://gitlab.example.com/some-owner/my_project.js",
			"example-2":       "https://github.com/Example/Project-2",
		} {
			body := valid()
			body["repository"] = repository
			body["slug"] = slug

			if rec := create(t, p, admin, body); rec.Code != http.StatusCreated {
				t.Errorf("%s answered %d %q, want 201", repository, rec.Code, rec.Body)
			}
		}
	})
}

func TestAProjectKeepsNoCloneSuffixOfItsRepository(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)

	t.Run("one that is added", func(t *testing.T) {
		body := valid()
		body["repository"] = "https://github.com/example/project.git"

		rec := create(t, p, admin, body)

		var made map[string]any
		decode(t, rec, &made)
		if rec.Code != http.StatusCreated || made["repository"] != "https://github.com/example/project" {
			t.Errorf("answered %d %v, want 201 and the repository without its .git", rec.Code, made)
		}
	})

	t.Run("one whose repository is changed", func(t *testing.T) {
		rec := patch(p, admin, "example-project", `{"repository":"https://github.com/example/renamed.git"}`)

		var changed map[string]any
		decode(t, rec, &changed)
		if rec.Code != http.StatusOK || changed["repository"] != "https://github.com/example/renamed" {
			t.Errorf("answered %d %v, want 200 and the repository without its .git", rec.Code, changed)
		}
	})

	t.Run("a suffix that is the whole name", func(t *testing.T) {
		rec := patch(p, admin, "example-project", `{"repository":"https://github.com/example/.git"}`)

		var problem map[string]any
		decode(t, rec, &problem)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "project.repository-invalid" {
			t.Errorf("answered %d %v, want 422 project.repository-invalid", rec.Code, problem)
		}
	})
}

func TestASlugIsUniqueInTheOrganization(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)
	if rec := create(t, p, admin, valid()); rec.Code != http.StatusCreated {
		t.Fatalf("the first project answered %d %q", rec.Code, rec.Body)
	}
	other := valid()
	other["name"] = "Another"

	rec := create(t, p, admin, other)

	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusConflict || problem["code"] != "project.slug-taken" ||
		problem["title"] != "Another project of the organization is called example-project." {
		t.Errorf("answered %d %v, want 409 project.slug-taken with its words", rec.Code, problem)
	}
	var count int
	p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&count}, "select count(*) from projects") })
	if count != 1 {
		t.Errorf("the organization holds %d projects, want the first alone", count)
	}
}

func TestAnInvalidSlugNameOrBranchIsRefusedAsAnInvalidRequest(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, _ := p.SignIn("ada", authz.Admin)

	for name, edit := range map[string]func(map[string]any){
		"an upper-case slug":        func(b map[string]any) { b["slug"] = "Example" },
		"a slug with a slash":       func(b map[string]any) { b["slug"] = "a/b" },
		"a slug with a space":       func(b map[string]any) { b["slug"] = "a b" },
		"an empty slug":             func(b map[string]any) { b["slug"] = "" },
		"a slug of 65 characters":   func(b map[string]any) { b["slug"] = strings.Repeat("a", 65) },
		"a slug starting with dash": func(b map[string]any) { b["slug"] = "-a" },
		"an empty name":             func(b map[string]any) { b["name"] = "" },
		"a name of 101 characters":  func(b map[string]any) { b["name"] = strings.Repeat("n", 101) },
		"a name holding U+0000":     func(b map[string]any) { b["name"] = "a" + string(rune(0)) + "b" },
		"a name holding a tab":      func(b map[string]any) { b["name"] = "a\tb" },
		"a name holding U+009B":     func(b map[string]any) { b["name"] = "a" + string(rune(0x9B)) + "b" },
		"a branch with a space":     func(b map[string]any) { b["defaultBranch"] = "my branch" },
		"no slug":                   func(b map[string]any) { delete(b, "slug") },
		"no name":                   func(b map[string]any) { delete(b, "name") },
		"no repository":             func(b map[string]any) { delete(b, "repository") },
	} {
		t.Run(name, func(t *testing.T) {
			body := valid()
			edit(body)

			rec := create(t, p, admin, body)

			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("answered %d %v, want 422 request.invalid", rec.Code, problem)
			}
		})
	}
}

func TestAProjectThatDoesNotExistIsNotFound(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	viewer, _ := p.SignIn("vic", authz.Viewer)

	rec := p.Do("GET", "/v1/projects/nowhere", viewer, "")

	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusNotFound || problem["code"] != "project.not-found" || problem["title"] != "No such project." {
		t.Errorf("answered %d %v, want 404 project.not-found", rec.Code, problem)
	}
}

func TestOnlyAnAdminAddsAProjectAndAViewerReadsThem(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	triager, _ := p.SignIn("tia", authz.Triager)
	viewer, _ := p.SignIn("vic", authz.Viewer)
	nobody, _ := p.SignIn("nina", "")
	p.AddProject("alpha")

	for name, cookie := range map[string]*http.Cookie{"a triager": triager, "a viewer": viewer, "a person with no role": nobody} {
		if rec := create(t, p, cookie, valid()); rec.Code != http.StatusForbidden {
			t.Errorf("%s adding a project got %d, want 403", name, rec.Code)
		}
	}
	if rec := p.Do("GET", "/v1/projects/alpha", viewer, ""); rec.Code != http.StatusOK {
		t.Errorf("a viewer reading a project got %d, want 200", rec.Code)
	}
	if rec := p.Do("GET", "/v1/projects", nobody, ""); rec.Code != http.StatusForbidden {
		t.Errorf("a person with no role listing the projects got %d, want 403", rec.Code)
	}
}

func TestAProjectIsMadeByThePersonWhoAddedIt(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	admin, person := p.SignIn("ada", authz.Admin)
	if rec := create(t, p, admin, valid()); rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q", rec.Code, rec.Body)
	}

	var by string
	p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&by}, "select created_by::text from projects") })

	if by != person.ID.String() {
		t.Errorf("created_by = %s, want %s", by, person.ID)
	}
}

// A project says what the person who reads it may do there, which is what a page draws its controls by.
func TestAProjectSaysWhatItsReaderMayDo(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	p.AddProject("beta")
	organization, _ := p.SignIn("ada", authz.Admin)
	viewer, _ := p.SignIn("vic", authz.Viewer)
	own, _ := p.SignInOn("one", authz.Admin, "alpha")
	raised, raisedPerson := p.SignIn("two", authz.Viewer)
	p.SetRoleOn(raisedPerson.ID, authz.Triager, "beta")

	reads := []string{"projects.read", "runs.read", "findings.read"}
	decides := append(slices.Clone(reads), "runs.upload", "decisions.write", "findings.export")
	projectAdmin := append(slices.Clone(decides), "projects.write", "settings.write", "members.read", "members.write")
	organizationAdmin := append(slices.Clone(projectAdmin), "projects.manage", "settings.read", "audit.read")
	type may struct {
		role        string
		permissions []string
	}
	for name, row := range map[string]struct {
		cookie *http.Cookie
		want   map[string]may
	}{
		"the organization's admin":         {organization, map[string]may{"alpha": {"admin", organizationAdmin}, "beta": {"admin", organizationAdmin}}},
		"the organization's viewer":        {viewer, map[string]may{"alpha": {"viewer", reads}, "beta": {"viewer", reads}}},
		"alpha's admin":                    {own, map[string]may{"alpha": {"admin", projectAdmin}}},
		"a viewer who is a triager on one": {raised, map[string]may{"alpha": {"viewer", reads}, "beta": {"triager", decides}}},
	} {
		var listed []projects.Project
		decode(t, p.Do(http.MethodGet, "/v1/projects", row.cookie, ""), &listed)
		if len(listed) != len(row.want) {
			t.Errorf("%s is listed %d projects, want %d", name, len(listed), len(row.want))
		}
		for _, project := range listed {
			var one projects.Project
			decode(t, p.Do(http.MethodGet, "/v1/projects/"+project.Slug, row.cookie, ""), &one)
			for from, got := range map[string]projects.Project{"the list": project, "the project": one} {
				want := row.want[project.Slug]
				if got, want := slices.Sorted(slices.Values(got.Permissions)), slices.Sorted(slices.Values(want.permissions)); !slices.Equal(got, want) {
					t.Errorf("%s says %s may do %q on %s, want %q", from, name, got, project.Slug, want)
				}
				if got.Role != want.role {
					t.Errorf("%s says %s is %q on %s, want %q", from, name, got.Role, project.Slug, want.role)
				}
			}
		}
	}
}

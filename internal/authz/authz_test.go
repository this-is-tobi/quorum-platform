package authz_test

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

var placeholder = regexp.MustCompile(`\{[^}]*\}`)

// concrete is a route's pattern as a request would name it: the project a slug, the
// principal an id, every other wildcard a word.
func concrete(pattern string) string {
	named := strings.NewReplacer("{project}", "alpha", "{principal}", uuid.NewString(), "{run}", "1", "{finding}", "1", "{$}", "").Replace(pattern)
	return placeholder.ReplaceAllString(named, "x")
}

func TestEveryRouteNamesAPermissionTheTableKnows(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})

	// What the roles' table grants to anyone: the admin holds every permission of it.
	granted := authz.PermissionsOf(authz.Admin)
	atoms := 0
	for _, route := range p.Registry.Routes() {
		name := route.Method + " " + route.Pattern
		if !routes.KnownPermission(route.Permission) {
			t.Errorf("%s names %q, which no route may name", name, route.Permission)
			continue
		}
		if route.Permission == routes.Public || route.Permission == routes.Session {
			continue
		}
		atoms++
		if !slices.Contains(granted, route.Permission) {
			t.Errorf("%s names %q, which no role of the table holds: nobody could reach it", name, route.Permission)
		}
	}
	if atoms < 2 {
		t.Errorf("the registry holds %d routes that need a role, want at least the two of the members", atoms)
	}

	// The document says what the registry says: each operation's x-permission is its route's.
	registered := map[string]routes.Route{}
	for _, route := range p.Registry.Routes() {
		registered[route.Method+" "+route.Pattern] = route
	}
	operations := 0
	for path, item := range p.API.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{
			http.MethodGet: item.Get, http.MethodPut: item.Put, http.MethodPost: item.Post, http.MethodDelete: item.Delete, http.MethodPatch: item.Patch,
		} {
			if op == nil {
				continue
			}
			operations++
			route := registered[method+" "+path]
			if got := op.Extensions["x-permission"]; got != string(route.Permission) {
				t.Errorf("%s %s: the document says x-permission %v, the registry %q", method, path, got, route.Permission)
			}
			if got, said := op.Extensions["x-permission-of"]; said != (route.Of() != "") || (said && got != string(route.Of())) {
				t.Errorf("%s %s: the document says x-permission-of %v, the registry %q", method, path, got, route.Of())
			}
			if got := op.Extensions["x-step-up"] == true; got != route.StepUp {
				t.Errorf("%s %s: the document says it asks for a step-up: %v, the registry: %v", method, path, got, route.StepUp)
			}
		}
	}
	if operations == 0 {
		t.Error("the document describes no operation, which cannot be right")
	}

	for _, reserved := range []routes.Permission{"findings.export", "proofs.view", "keys.manage"} {
		if routes.KnownPermission(reserved) {
			t.Errorf("%s is known, but it is reserved for a later version: a route naming it would be served to nobody", reserved)
		}
	}
}

func TestEveryRouteButThePublicOnesRefusesAnAnonymousRequest(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})

	refused := 0
	for _, route := range p.Registry.Routes() {
		if route.Permission == routes.Public {
			continue
		}
		refused++
		t.Run(route.Method+" "+route.Pattern, func(t *testing.T) {
			rec := p.Do(route.Method, concrete(route.Pattern), nil, "")

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("answered %d %q, want 401", rec.Code, rec.Body)
			}
			if body := platformtest.ProblemOf(t, rec); body["code"] != "auth.required" || body["title"] != "Sign in first." {
				t.Errorf("problem %v, want auth.required with Decision 34's title", body)
			}
		})
	}
	if refused < 4 {
		t.Errorf("checked %d routes, want at least the sign-out, /v1/me and the two of the members", refused)
	}
}

func TestAPersonWithNoRoleReachesTheSessionRoutesAlone(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})

	checked := map[routes.Permission]int{}
	for _, route := range p.Registry.Routes() {
		if route.Permission == routes.Public {
			continue
		}
		t.Run(route.Method+" "+route.Pattern, func(t *testing.T) {
			cookie, _ := p.SignIn("nobody", "")
			checked[route.Permission]++

			rec := p.Do(route.Method, concrete(route.Pattern), cookie, "")

			if route.Permission == routes.Session {
				if rec.Code != http.StatusOK {
					t.Fatalf("a session route answered %d %q to a person with no role, want 200", rec.Code, rec.Body)
				}
				return
			}
			status, code, title := http.StatusForbidden, "authz.denied", "Your role cannot do this."
			if route.Of() == routes.Project {
				// They hold nothing on any project, so none is there for them.
				status, code, title = http.StatusNotFound, "project.not-found", "No such project."
			}
			if rec.Code != status {
				t.Fatalf("%s answered %d %q to a person with no role, want %d", route.Permission, rec.Code, rec.Body, status)
			}
			if body := platformtest.ProblemOf(t, rec); body["code"] != code || body["title"] != title {
				t.Errorf("problem %v, want %s: %s", body, code, title)
			}
		})
	}
	if checked[routes.Session] < 2 || len(checked) < 3 {
		t.Errorf("checked %v, want the sign-out and /v1/me and at least two atoms", checked)
	}
}

func TestPermissionsOfEachRoleAreDecision21s(t *testing.T) {
	viewer := []routes.Permission{"projects.read", "runs.read", "findings.read"}
	triager := append(slices.Clone(viewer), "runs.upload", "decisions.write")
	admin := append(slices.Clone(triager), "projects.write", "projects.manage", "members.read", "members.write", "settings.read", "settings.write", "audit.read")

	for _, tc := range []struct {
		role authz.Role
		want []routes.Permission
	}{
		{authz.Viewer, viewer},
		{authz.Triager, triager},
		{authz.Admin, admin},
		{"", nil},
		{"owner", nil},
		{"ADMIN", nil},
	} {
		t.Run("role "+string(tc.role), func(t *testing.T) {
			got := authz.PermissionsOf(tc.role)

			if len(got) != len(tc.want) || !slices.Equal(sorted(got), sorted(tc.want)) {
				t.Errorf("PermissionsOf(%q) = %v, want %v", tc.role, got, tc.want)
			}
		})
	}

	t.Run("the list is the caller's to change", func(t *testing.T) {
		first := authz.PermissionsOf(authz.Viewer)
		first[0] = "members.write"

		if second := authz.PermissionsOf(authz.Viewer); slices.Contains(second, "members.write") {
			t.Errorf("a caller's change to the list reached the next: %v", second)
		}
	})

	t.Run("a reserved name is granted to no role", func(t *testing.T) {
		for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin} {
			for _, reserved := range []routes.Permission{"findings.export", "proofs.view", "keys.manage"} {
				if slices.Contains(authz.PermissionsOf(role), reserved) {
					t.Errorf("%s holds %s, which is reserved for a later version", role, reserved)
				}
			}
		}
	})

	t.Run("every atom is known to the routes", func(t *testing.T) {
		for _, permission := range admin {
			if !routes.KnownPermission(permission) {
				t.Errorf("%s is in the table and no route may name it", permission)
			}
		}
	})
}

func TestOnlyAnAdminHoldsSettingsWrite(t *testing.T) {
	if authz.SettingsWrite != "settings.write" {
		t.Errorf("SettingsWrite is %q, want settings.write", authz.SettingsWrite)
	}
	if !routes.KnownPermission(authz.SettingsWrite) {
		t.Error("settings.write is no atom the routes know, so no route may name it")
	}
	for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin, "", "owner"} {
		if held, want := slices.Contains(authz.PermissionsOf(role), authz.SettingsWrite), role == authz.Admin; held != want {
			t.Errorf("role %q holds settings.write: %v, want %v", role, held, want)
		}
	}
}

// A submit token holds the permission the upload names, and authn, which cannot import authz, names it as well.
func TestASubmitTokenHoldsTheUploadsPermission(t *testing.T) {
	if authn.SubmitTokenPermission != authz.RunsUpload {
		t.Errorf("a submit token holds %q, want %q", authn.SubmitTokenPermission, authz.RunsUpload)
	}
}

func sorted(permissions []routes.Permission) []routes.Permission {
	out := slices.Clone(permissions)
	slices.Sort(out)
	return out
}

func TestCheckDecidesEachPermissionAsItsNamesItAndFailsClosed(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	ctx := context.Background()
	checker := authz.New(p.Store)
	_, viewer := p.SignIn("viewer", authz.Viewer)
	_, admin := p.SignIn("admin", authz.Admin)
	_, nobody := p.SignIn("nobody", "")
	_, triager := p.SignIn("triager", authz.Triager)
	organization := authz.Object{Kind: authz.KindOrganization, ID: p.Store.Org()}
	project := authz.Object{Kind: authz.KindProject, ID: uuid.New()}
	// ci is the principal of a CI job's submit token: no row, and a scope.
	ci := func(project uuid.UUID, permission routes.Permission) authn.Principal {
		return authn.Principal{Scope: &authn.Scope{Project: project, Permission: permission}}
	}
	// scoped is a person who holds a scope, as the token of a person's terminal will be.
	scoped := func(person authn.Principal, project uuid.UUID, permission routes.Permission) authn.Principal {
		person.Scope = &authn.Scope{Project: project, Permission: permission}
		return person
	}

	cases := []struct {
		name       string
		checker    *authz.Checker
		principal  authn.Principal
		permission routes.Permission
		object     authz.Object
		status     int
		code       string
	}{
		{"public, to anyone", checker, authn.Principal{}, routes.Public, organization, 0, ""},
		{"session, to a person with no role", checker, nobody, routes.Session, organization, 0, ""},
		{"session, with no one", checker, authn.Principal{}, routes.Session, organization, 401, "auth.required"},
		{"an atom, with no one", checker, authn.Principal{}, authz.ProjectsRead, organization, 401, "auth.required"},
		{"an atom a viewer holds", checker, viewer, authz.ProjectsRead, organization, 0, ""},
		{"an atom a viewer holds, of a project", checker, viewer, authz.ProjectsRead, project, 0, ""},
		{"an atom a viewer does not hold", checker, viewer, authz.MembersWrite, organization, 403, "authz.denied"},
		{"an atom a viewer does not hold, of a project", checker, viewer, authz.RunsUpload, project, 403, "authz.denied"},
		{"an atom, to a person with no role", checker, nobody, authz.ProjectsRead, organization, 403, "authz.denied"},
		{"an atom, of a project, to a person with no role", checker, nobody, authz.ProjectsRead, project, 404, "project.not-found"},
		{"an atom, of a project, with no database", authz.New(nil), admin, authz.ProjectsRead, project, 404, "project.not-found"},
		{"an atom an admin holds", checker, admin, authz.MembersWrite, organization, 0, ""},
		{"a permission no route may name", checker, admin, "findings.export", organization, 403, "authz.denied"},
		{"an empty permission", checker, admin, "", organization, 403, "authz.denied"},
		{"an object of no known kind", checker, admin, authz.ProjectsRead, authz.Object{Kind: "team", ID: uuid.New()}, 403, "authz.denied"},
		{"an object of no kind", checker, admin, authz.ProjectsRead, authz.Object{}, 403, "authz.denied"},
		{"an atom, with no database to read the role from", authz.New(nil), admin, authz.ProjectsRead, organization, 403, "authz.denied"},
		{"public, with no database", authz.New(nil), authn.Principal{}, routes.Public, organization, 0, ""},
		{"session, with no database", authz.New(nil), nobody, routes.Session, organization, 0, ""},

		// A submit token's scope is read before any role, and a CI job has none.
		{"a CI scope, for its permission over its project", checker, ci(project.ID, authz.RunsUpload), authz.RunsUpload, project, 0, ""},
		{"a CI scope, over another project", checker, ci(uuid.New(), authz.RunsUpload), authz.RunsUpload, project, 403, "auth.token-scope"},
		{"a CI scope, over the organization", checker, ci(project.ID, authz.RunsUpload), authz.RunsUpload, organization, 403, "auth.token-scope"},
		{"a CI scope, for another permission", checker, ci(project.ID, authz.RunsUpload), authz.RunsRead, project, 403, "auth.token-scope"},
		{"a CI scope, for a session", checker, ci(project.ID, authz.RunsUpload), routes.Session, project, 403, "auth.token-scope"},
		{"a CI scope, for a project that does not exist", checker, ci(uuid.Nil, authz.RunsUpload), authz.RunsUpload, authz.Object{Kind: authz.KindProject}, 403, "auth.token-scope"},
		{"a CI scope, for a scope of another permission than its own", checker, ci(project.ID, authz.ProjectsWrite), authz.RunsUpload, project, 403, "auth.token-scope"},
		{"a CI scope, for what anyone may do", checker, ci(project.ID, authz.RunsUpload), routes.Public, organization, 0, ""},
		{"a person's scope, whose role holds its permission", checker, scoped(triager, project.ID, authz.RunsUpload), authz.RunsUpload, project, 0, ""},
		{"a person's scope, whose role does not", checker, scoped(viewer, project.ID, authz.RunsUpload), authz.RunsUpload, project, 403, "authz.denied"},
		{"a person's scope, who holds nothing on its project", checker, scoped(nobody, project.ID, authz.RunsUpload), authz.RunsUpload, project, 404, "project.not-found"},
		{"a person's scope, over another project", checker, scoped(triager, uuid.New(), authz.RunsUpload), authz.RunsUpload, project, 403, "auth.token-scope"},
		{"a person's scope, for a permission their role holds and the scope does not", checker, scoped(admin, project.ID, authz.RunsUpload), authz.MembersWrite, organization, 403, "auth.token-scope"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.checker.Check(ctx, tc.principal, tc.permission, tc.object)

			if tc.status == 0 {
				if err != nil {
					t.Fatalf("Check refused: %v", err)
				}
				return
			}
			var refusal interface{ GetStatus() int }
			if err == nil || !asStatus(err, &refusal) || refusal.GetStatus() != tc.status {
				t.Fatalf("Check = %v, want a %d problem", err, tc.status)
			}
			if got := fmt.Sprint(err); !strings.HasPrefix(got, tc.code+": ") {
				t.Errorf("Check = %q, want the code %s", got, tc.code)
			}
		})
	}
}

// asStatus finds the status of the problem an error is.
func asStatus(err error, target *interface{ GetStatus() int }) bool {
	status, ok := err.(interface{ GetStatus() int })
	if ok {
		*target = status
	}
	return ok
}

func TestARoleThatCannotBeReadIsNeverAnOpenDoor(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	_, admin := p.SignIn("admin", authz.Admin)
	checker := authz.New(p.Store)
	organization := authz.Object{Kind: authz.KindOrganization, ID: p.Store.Org()}
	if err := checker.Check(context.Background(), admin, authz.MembersRead, organization); err != nil {
		t.Fatalf("an admin was refused: %v", err)
	}

	// The database goes away between the sign-in and the next request.
	p.Store.Close()
	err := checker.Check(context.Background(), admin, authz.MembersRead, organization)

	var refusal interface{ GetStatus() int }
	if err == nil {
		t.Fatal("Check allowed a request whose role it could not read")
	}
	if asStatus(err, &refusal) {
		t.Errorf("Check answered %v, a problem of status %d, where the platform's own failure is no refusal of the person's", err, refusal.GetStatus())
	}
}

func TestARoleReadIsAsCurrentAsTheRequest(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	cookie, person := p.SignIn("ada", authz.Admin)
	if rec := p.Do("GET", "/v1/admin/members", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("an admin's GET /v1/admin/members answered %d %q, want 200", rec.Code, rec.Body)
	}

	ctx := context.Background()
	err := p.Store.WithOrg(ctx, func(q *db.Queries) error {
		return q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: person.ID, Relation: "viewer"})
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := p.Do("GET", "/v1/admin/members", cookie, "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("the same session answered %d %q after the role was lowered, want 403 at once", rec.Code, rec.Body)
	}
}

func TestTheObjectOfARouteIsTheOrganizationOrTheProjectItsPathNames(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	ctx := context.Background()
	checker := authz.New(p.Store)
	project := p.AddProject("alpha")
	_, viewer := p.SignIn("viewer", authz.Viewer)

	cases := []struct {
		name    string
		pattern string
		slug    string
		want    authz.Object
	}{
		{"a route of the organization", "/v1/projects", "", authz.Object{Kind: authz.KindOrganization, ID: p.Store.Org()}},
		{"a route of the admin", "/v1/admin/members/{principal}", "", authz.Object{Kind: authz.KindOrganization, ID: p.Store.Org()}},
		{"a route of a project", "/v1/projects/{project}/runs", "alpha", authz.Object{Kind: authz.KindProject, ID: project}},
		{"a route of a project that does not exist", "/v1/projects/{project}", "nowhere", authz.Object{Kind: authz.KindProject}},
		{"a route of a project, with no name", "/v1/projects/{project}", "", authz.Object{Kind: authz.KindProject}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, held, err := checker.Access(ctx, viewer, routes.Route{Method: "GET", Pattern: tc.pattern}, tc.slug)

			if err != nil || got != tc.want {
				t.Errorf("Access = %+v, %v, want %+v", got, err, tc.want)
			}
			if held.Organization != authz.Viewer || (got.Kind == authz.KindProject && held.Project != authz.Viewer) {
				t.Errorf("Access read the roles %+v, want viewer in the organization and on any project", held)
			}
		})
	}
}

// countingStore is the store, with the reads a request makes counted.
type countingStore struct {
	*store.Store
	reads atomic.Int32
}

func (s *countingStore) WithOrgRead(ctx context.Context, fn func(*db.Queries) error) error {
	s.reads.Add(1)
	return s.Store.WithOrgRead(ctx, fn)
}

func TestARouteOfAProjectReadsTheProjectAndTheRoleInOneTransaction(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	ctx := context.Background()
	project := p.AddProject("alpha")
	_, triager := p.SignIn("triager", authz.Triager)
	counted := &countingStore{Store: p.Store}
	checker := authz.NewOn(counted)

	for name, route := range map[string]routes.Route{
		"a route of a project":        {Method: "POST", Pattern: "/v1/projects/{project}/runs", Permission: authz.RunsUpload},
		"a route of the organization": {Method: "GET", Pattern: "/v1/projects", Permission: authz.ProjectsRead},
	} {
		t.Run(name, func(t *testing.T) {
			counted.reads.Store(0)

			object, held, err := checker.Access(ctx, triager, route, "alpha")

			if err != nil || held.Organization != authz.Triager || (object.Kind == authz.KindProject && object.ID != project) {
				t.Fatalf("Access = %+v, %q, %v, want the object and the triager's role", object, held, err)
			}
			if got := counted.reads.Load(); got != 1 {
				t.Errorf("the check opened %d read transactions, want one for the project and the role together", got)
			}
		})
	}
}

func TestARouteWhoseProjectAndRoleCannotBeReadIsNeverAnOpenDoor(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	_, admin := p.SignIn("admin", authz.Admin)
	checker := authz.New(p.Store)
	route := routes.Route{Method: "POST", Pattern: "/v1/projects/{project}/runs", Permission: authz.RunsUpload}
	if _, _, err := checker.Access(context.Background(), admin, route, "alpha"); err != nil {
		t.Fatalf("an admin's read failed: %v", err)
	}

	// The database goes away between the sign-in and the next request.
	p.Store.Close()
	object, held, err := checker.Access(context.Background(), admin, route, "alpha")

	if err == nil {
		t.Fatalf("Access answered %+v and the roles %+v for a request whose project and role it could not read", object, held)
	}
	var refusal interface{ GetStatus() int }
	if asStatus(err, &refusal) {
		t.Errorf("Access answered %v, a problem of status %d, where the platform's own failure is no refusal of the person's", err, refusal.GetStatus())
	}
}

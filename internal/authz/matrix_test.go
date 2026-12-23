package authz_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

// matrixRoute is a route that needs a role: the permission it asks, and what it asks it of.
type matrixRoute struct {
	method, pattern string
	permission      routes.Permission
	of              routes.Of
}

// table is every route that needs an atom, written out here and read from nothing the platform
// holds, so that a route that names another permission than its row, or asks it of something
// else, is found, and so is one that has no row.
var table = []matrixRoute{
	{"GET", "/v1/projects", "projects.read", "held"},
	{"GET", "/v1/projects/{project}", "projects.read", "project"},
	{"POST", "/v1/projects", "projects.manage", "organization"},
	{"PATCH", "/v1/projects/{project}", "projects.write", "project"},
	{"POST", "/v1/projects/{project}/archive", "projects.manage", "project"},
	{"POST", "/v1/projects/{project}/restore", "projects.manage", "project"},
	{"GET", "/v1/projects/{project}/rules", "projects.read", "project"},
	{"PUT", "/v1/projects/{project}/rules", "settings.write", "project"},
	{"GET", "/v1/projects/{project}/trust-bindings", "projects.write", "project"},
	{"GET", "/v1/projects/{project}/trust-bindings/{binding}", "projects.write", "project"},
	{"PUT", "/v1/projects/{project}/trust-bindings/{binding}", "projects.write", "project"},
	{"DELETE", "/v1/projects/{project}/trust-bindings/{binding}", "projects.write", "project"},
	{"GET", "/v1/projects/{project}/runs", "runs.read", "project"},
	{"GET", "/v1/projects/{project}/runs/{run}", "runs.read", "project"},
	{"GET", "/v1/projects/{project}/runs/{run}/result", "runs.read", "project"},
	{"POST", "/v1/projects/{project}/runs", "runs.upload", "project"},
	{"POST", "/v1/projects/{project}/device-sign-ins/check", "runs.upload", "project"},
	{"POST", "/v1/projects/{project}/device-sign-ins", "runs.upload", "project"},
	{"GET", "/v1/projects/{project}/findings", "findings.read", "project"},
	{"GET", "/v1/projects/{project}/findings/{finding}", "findings.read", "project"},
	{"POST", "/v1/projects/{project}/findings/{finding}/decisions", "decisions.write", "project"},
	{"GET", "/v1/projects/{project}/findings/{finding}/proposals", "findings.read", "project"},
	{"POST", "/v1/projects/{project}/findings/{finding}/proposals/{proposal}/confirm", "decisions.write", "project"},
	{"POST", "/v1/projects/{project}/findings/{finding}/proposals/{proposal}/split", "decisions.write", "project"},
	{"GET", "/v1/findings", "findings.read", "held"},
	{"POST", "/v1/decisions", "decisions.write", "held"},
	{"GET", "/v1/attention", "findings.read", "held"},
	{"GET", "/v1/stats/summary", "findings.read", "held"},
	{"GET", "/v1/stats/open", "findings.read", "held"},
	{"GET", "/v1/stats/runs", "runs.read", "held"},
	{"GET", "/v1/stats/age", "findings.read", "held"},
	{"GET", "/v1/stats/judgement-time", "findings.read", "held"},
	{"GET", "/v1/stats/held", "findings.read", "held"},
	{"GET", "/v1/stats/proposals", "findings.read", "held"},
	{"GET", "/v1/admin/choices", "settings.read", "organization"},
	{"GET", "/v1/settings/triage", "findings.read", "held"},
	{"PUT", "/v1/settings/triage", "settings.write", "organization"},
	{"GET", "/v1/admin/members", "members.read", "organization"},
	{"PUT", "/v1/admin/members/{principal}", "members.write", "organization"},
}

// holds is Decision 21's table: what each role may do, written out the same way.
var holds = map[authz.Role][]routes.Permission{
	authz.Viewer:  {"projects.read", "runs.read", "findings.read"},
	authz.Triager: {"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write"},
	authz.Admin: {
		"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write",
		"projects.write", "projects.manage", "members.read", "members.write", "settings.read", "settings.write",
	},
	"": {},
}

// asked is a route as the table and the registry are compared: its method and pattern, the permission, and what it asks it of.
func asked(method, pattern string, permission routes.Permission, of routes.Of) string {
	return fmt.Sprintf("%s %s asks %s of: %s", method, pattern, permission, of)
}

func TestTheTableNamesEveryRouteThatNeedsAnAtom(t *testing.T) {
	registry, _ := server.Build(platformtest.LocalConfig(), server.Deps{Web: http.NotFoundHandler()})
	var registered, named []string
	for _, route := range registry.Routes() {
		if route.Permission != routes.Public && route.Permission != routes.Session {
			registered = append(registered, asked(route.Method, route.Pattern, route.Permission, route.Of()))
		}
	}
	for _, row := range table {
		named = append(named, asked(row.method, row.pattern, row.permission, row.of))
	}
	for _, route := range registered {
		if !slices.Contains(named, route) {
			t.Errorf("%s, and the table has no such row: the matrix never asks it", route)
		}
	}
	for _, row := range named {
		if !slices.Contains(registered, row) {
			t.Errorf("%s in the table, and the registry has no such route", row)
		}
	}
}

func TestTheMatrixOfRolesRoutesAndProjects(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	p.AddProject("beta")

	people := map[authz.Role]struct {
		cookie *http.Cookie
		name   string
	}{}
	for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin, ""} {
		name := string(role)
		if role == "" {
			name = "norole"
		}
		cookie, _ := p.SignIn(name, role)
		people[role] = struct {
			cookie *http.Cookie
			name   string
		}{cookie, name}
	}

	rows := 0
	for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin, ""} {
		person := people[role]
		for _, row := range table {
			projects := []string{""}
			if row.of == routes.Project {
				projects = []string{"alpha", "beta"}
			}
			allowed := slices.Contains(holds[role], row.permission)
			var statuses []int
			for _, project := range projects {
				path := strings.NewReplacer("{project}", project, "{principal}", uuid.NewString(), "{run}", "1", "{finding}", "1", "{proposal}", uuid.NewString(), "{binding}", "ci").Replace(row.pattern)
				name := fmt.Sprintf("%s, %s %s", person.name, row.method, path)
				rows++
				t.Run(name, func(t *testing.T) {
					rec := p.Do(row.method, path, person.cookie, "{}")
					statuses = append(statuses, rec.Code)

					if !allowed {
						if rec.Code != http.StatusForbidden {
							t.Fatalf("answered %d %q, want 403: %s does not hold %s", rec.Code, rec.Body, person.name, row.permission)
						}
						if body := platformtest.ProblemOf(t, rec); body["code"] != "authz.denied" {
							t.Errorf("problem %v, want authz.denied", body)
						}
						return
					}
					if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
						t.Fatalf("answered %d %q, want the route reached: %s holds %s", rec.Code, rec.Body, person.name, row.permission)
					}
				})
			}
			// A project inherits the organization's role: one answer for both.
			if len(statuses) == 2 && (statuses[0] == http.StatusForbidden) != (statuses[1] == http.StatusForbidden) {
				t.Errorf("%s, %s %s: %v for the two projects, want the same answer", person.name, row.method, row.pattern, statuses)
			}
		}
	}
	want := 0
	for _, row := range table {
		want += len(people)
		if row.of == routes.Project {
			want += len(people)
		}
	}
	if rows != want {
		t.Errorf("ran %d rows, want %d: one for each role and route, two for each route of a project", rows, want)
	}
}

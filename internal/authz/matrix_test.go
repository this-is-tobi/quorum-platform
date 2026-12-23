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
	{"GET", "/v1/projects/{project}/audit-queue", "decisions.write", "project"},
	{"GET", "/v1/projects/{project}/labels", "findings.read", "project"},
	{"GET", "/v1/projects/{project}/exports", "findings.export", "project"},
	{"GET", "/v1/projects/{project}/exports/sarif", "findings.export", "project"},
	{"GET", "/v1/projects/{project}/exports/bench-cases", "findings.export", "project"},
	{"POST", "/v1/projects/{project}/audit-answers", "decisions.write", "project"},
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
	{"GET", "/v1/audit", "audit.read", "organization"},
	{"GET", "/v1/settings/triage", "findings.read", "held"},
	{"PUT", "/v1/settings/triage", "settings.write", "organization"},
	{"GET", "/v1/admin/members", "members.read", "organization"},
	{"PUT", "/v1/admin/members/{principal}", "members.write", "organization"},
	{"GET", "/v1/teams", "members.read", "organization"},
	{"POST", "/v1/teams", "members.write", "organization"},
	{"GET", "/v1/teams/{team}", "members.read", "organization"},
	{"PATCH", "/v1/teams/{team}", "members.write", "organization"},
	{"DELETE", "/v1/teams/{team}", "members.write", "organization"},
	{"PUT", "/v1/teams/{team}/members/{principal}", "members.write", "organization"},
	{"DELETE", "/v1/teams/{team}/members/{principal}", "members.write", "organization"},
	{"GET", "/v1/projects/{project}/members", "members.read", "project"},
	{"PUT", "/v1/projects/{project}/members/{principal}", "members.write", "project"},
	{"PUT", "/v1/projects/{project}/teams/{team}", "members.write", "project"},
}

// holds is Decision 21's table: what each role may do, written out the same way.
var holds = map[authz.Role][]routes.Permission{
	authz.Viewer:  {"projects.read", "runs.read", "findings.read"},
	authz.Triager: {"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write", "findings.export"},
	authz.Admin: {
		"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write", "findings.export",
		"projects.write", "projects.manage", "members.read", "members.write", "settings.read", "settings.write", "audit.read",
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

// organizationAlone is what no role on a project holds, however high: the organization's admin's.
var organizationAlone = []routes.Permission{"projects.manage", "settings.read", "audit.read"}

// The three ways a person comes to hold a role on a project.
const (
	fromTheOrganization = "the organization"
	fromTheProject      = "the project"
	fromATeam           = "a team"
)

// What a request of the matrix is answered.
const (
	reached = "reached"
	denied  = "denied"
	hidden  = "hidden"
)

// expected is the answer the table asks for a request: a role of the organization's reaches both projects, and one held
// on alpha, by the person or through a team, reaches alpha and is told nothing of beta.
func expected(role authz.Role, source string, row matrixRoute, project string) string {
	held := slices.Contains(holds[role], row.permission)
	ofTheOrganization := role != "" && source == fromTheOrganization
	switch row.of {
	case routes.Project:
		if !ofTheOrganization && (role == "" || project != "alpha") {
			return hidden
		}
		held = held && (ofTheOrganization || !slices.Contains(organizationAlone, row.permission))
	case routes.Organization:
		held = held && ofTheOrganization
	}
	if held {
		return reached
	}
	return denied
}

func TestTheMatrixOfRolesRoutesAndProjects(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	p.AddProject("beta")

	type person struct {
		role         authz.Role
		source, name string
		cookie       *http.Cookie
	}
	nobody, _ := p.SignIn("norole", "")
	people := []person{{"", fromTheOrganization, "norole", nobody}}
	for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin} {
		organization, _ := p.SignIn(string(role), role)
		project, _ := p.SignInOn("project-"+string(role), role, "alpha")
		team, _ := p.SignInThroughTeam("team-"+string(role), "the-"+string(role)+"s", role, "alpha")
		people = append(people,
			person{role, fromTheOrganization, string(role), organization},
			person{role, fromTheProject, "project-" + string(role), project},
			person{role, fromATeam, "team-" + string(role), team})
	}

	rows, want := 0, 0
	for _, person := range people {
		for _, row := range table {
			projects := []string{""}
			if row.of == routes.Project {
				projects = []string{"alpha", "beta"}
			}
			want += len(projects)
			for _, project := range projects {
				address := func(project string) string {
					return strings.NewReplacer("{project}", project, "{principal}", uuid.NewString(), "{run}", "1", "{finding}", "1",
						"{proposal}", uuid.NewString(), "{binding}", "ci", "{team}", "no-such-team").Replace(row.pattern)
				}
				rows++
				t.Run(fmt.Sprintf("%s from %s, %s %s", person.name, person.source, row.method, address(project)), func(t *testing.T) {
					rec := p.Do(row.method, address(project), person.cookie, "{}")

					switch expected(person.role, person.source, row, project) {
					case reached:
						if rec.Code == http.StatusForbidden || rec.Code == http.StatusUnauthorized {
							t.Fatalf("answered %d %q, want the route reached: they hold %s", rec.Code, rec.Body, row.permission)
						}
					case denied:
						if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusForbidden || body["code"] != "authz.denied" {
							t.Fatalf("answered %d %v, want 403 authz.denied: they do not hold %s", rec.Code, body, row.permission)
						}
					case hidden:
						if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusNotFound || body["code"] != "project.not-found" {
							t.Fatalf("answered %d %v, want 404 project.not-found: they hold nothing there", rec.Code, body)
						}
						// What a project that does not exist is answered, to the byte.
						if absent := p.Do(row.method, address("no-such-project"), person.cookie, "{}"); absent.Code != rec.Code || absent.Body.String() != rec.Body.String() {
							t.Errorf("a hidden project is answered %d %q and an absent one %d %q, want the two alike",
								rec.Code, rec.Body, absent.Code, absent.Body)
						}
					}
				})
			}
		}
	}
	if rows != want || rows < len(people)*len(table) {
		t.Errorf("ran %d rows, want %d: one for each person and route, two for each route of a project", rows, want)
	}
}

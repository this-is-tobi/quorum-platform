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

// matrixRoute is a route of Decision 11's table that needs a role.
type matrixRoute struct {
	method, pattern string
	permission      routes.Permission
	// inProject says whether the path names a project, which the matrix asks of two.
	inProject bool
}

// table is Decision 11's table of routes, the atoms alone, written out here and read from
// nothing the platform holds, so that a route that names another permission than its
// row is found.
var table = []matrixRoute{
	{"GET", "/v1/projects", "projects.read", false},
	{"GET", "/v1/projects/{project}", "projects.read", true},
	{"POST", "/v1/projects", "projects.write", false},
	{"PATCH", "/v1/projects/{project}", "projects.write", true},
	{"POST", "/v1/projects/{project}/archive", "projects.write", true},
	{"POST", "/v1/projects/{project}/restore", "projects.write", true},
	{"GET", "/v1/projects/{project}/rules", "projects.read", true},
	{"PUT", "/v1/projects/{project}/rules", "settings.write", true},
	{"GET", "/v1/projects/{project}/runs", "runs.read", true},
	{"GET", "/v1/projects/{project}/runs/{run}", "runs.read", true},
	{"GET", "/v1/projects/{project}/runs/{run}/result", "runs.read", true},
	{"POST", "/v1/projects/{project}/runs", "runs.upload", true},
	{"GET", "/v1/projects/{project}/findings", "findings.read", true},
	{"GET", "/v1/projects/{project}/findings/{finding}", "findings.read", true},
	{"POST", "/v1/projects/{project}/findings/{finding}/decisions", "decisions.write", true},
	{"GET", "/v1/projects/{project}/findings/{finding}/proposals", "findings.read", true},
	{"POST", "/v1/projects/{project}/findings/{finding}/proposals/{proposal}/confirm", "decisions.write", true},
	{"POST", "/v1/projects/{project}/findings/{finding}/proposals/{proposal}/split", "decisions.write", true},
	{"GET", "/v1/admin/choices", "settings.read", false},
	{"GET", "/v1/settings/triage", "findings.read", false},
	{"PUT", "/v1/settings/triage", "settings.write", false},
	{"GET", "/v1/admin/members", "members.read", false},
	{"PUT", "/v1/admin/members/{principal}", "members.write", false},
}

// holds is Decision 21's table: what each role may do, written out the same way.
var holds = map[authz.Role][]routes.Permission{
	authz.Viewer:  {"projects.read", "runs.read", "findings.read"},
	authz.Triager: {"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write"},
	authz.Admin: {
		"projects.read", "runs.read", "findings.read", "runs.upload", "decisions.write",
		"projects.write", "members.read", "members.write", "settings.read", "settings.write",
	},
	"": {},
}

// standIn answers where a route of the table is not the platform's yet: a request that
// reaches it is a request the check let through.
var standIn = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("X-Stand-In", "reached")
	fmt.Fprint(w, "reached")
})

// matrixPlatform is the platform with a stand-in for each route of the table it does not
// hold yet, and the routes of the table it does hold checked against their rows. It also
// returns the routes that are stand-ins, by method and pattern.
func matrixPlatform(t *testing.T) (*platformtest.Platform, map[string]bool) {
	t.Helper()
	held := map[string]routes.Permission{}
	registry, _ := server.Build(platformtest.LocalConfig(), server.Deps{Web: http.NotFoundHandler()})
	for _, route := range registry.Routes() {
		held[route.Method+" "+route.Pattern] = route.Permission
	}
	missing := &routes.Registry{}
	standIns := map[string]bool{}
	for _, row := range table {
		name := row.method + " " + row.pattern
		got, found := held[name]
		switch {
		case !found:
			missing.Add(routes.Route{Method: row.method, Pattern: row.pattern, Permission: row.permission, Handler: standIn})
			standIns[name] = true
		case got != row.permission:
			t.Errorf("%s is registered with %q, Decision 11's table says %q", name, got, row.permission)
		}
	}
	return platformtest.New(t, platformtest.Options{Routes: missing}), standIns
}

func TestTheMatrixOfRolesRoutesAndProjects(t *testing.T) {
	p, standIns := matrixPlatform(t)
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
			if row.inProject {
				projects = []string{"alpha", "beta"}
			}
			allowed := slices.Contains(holds[role], row.permission)
			var statuses []int
			for _, project := range projects {
				path := strings.NewReplacer("{project}", project, "{principal}", uuid.NewString(), "{run}", "1", "{finding}", "1", "{proposal}", uuid.NewString()).Replace(row.pattern)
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
					if standIns[row.method+" "+row.pattern] && rec.Header().Get("X-Stand-In") != "reached" {
						t.Errorf("answered %d %q, which is not the route's: the check let the request through to nothing", rec.Code, rec.Body)
					}
				})
			}
			// A project inherits the organization's role: one answer for both.
			if len(statuses) == 2 && (statuses[0] == http.StatusForbidden) != (statuses[1] == http.StatusForbidden) {
				t.Errorf("%s, %s %s: %v for the two projects, want the same answer", person.name, row.method, row.pattern, statuses)
			}
		}
	}
	// 4 roles, 23 routes, 16 of which name a project twice.
	if want := 4 * (23 + 16); rows != want {
		t.Errorf("ran %d rows, want %d: one for each role and route, two for each route of a project", rows, want)
	}
}

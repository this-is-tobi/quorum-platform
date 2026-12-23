package authz_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// rolesOn is what the platform reads of a person on a project.
func rolesOn(t *testing.T, p *platformtest.Platform, person authn.Principal, project uuid.UUID) (roles authz.Roles) {
	t.Helper()
	ctx := context.Background()
	if err := p.Store.WithOrgRead(ctx, func(q *db.Queries) (err error) {
		roles, err = authz.RolesOn(ctx, q, person, project)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return roles
}

func reachOf(t *testing.T, p *platformtest.Platform, person authn.Principal, permission routes.Permission) (reach authz.Reach) {
	t.Helper()
	ctx := context.Background()
	if err := p.Store.WithOrgRead(ctx, func(q *db.Queries) (err error) {
		reach, err = authz.ReachOf(ctx, q, person, permission)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return reach
}

func TestARoleOnAProjectIsTheHighestOfItsThreeSources(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	alpha, beta := p.AddProject("alpha"), p.AddProject("beta")
	_, ada := p.SignIn("ada", "")
	p.JoinTeam(ada.ID, "one")
	p.JoinTeam(ada.ID, "two")
	// What a team she is not in holds, and what she holds elsewhere, never counts.
	_, other := p.SignIn("other", "")
	p.JoinTeam(other.ID, "strangers")
	p.SetTeamRoleOn("strangers", authz.Admin, "alpha")

	ranks := []authz.Role{"", authz.Viewer, authz.Triager, authz.Admin}
	for _, organization := range ranks {
		if organization != "" {
			p.SetRole(ada.ID, organization)
		}
		for _, own := range ranks {
			p.SetRoleOn(ada.ID, own, "alpha")
			for _, team := range ranks {
				p.SetTeamRoleOn("one", team, "alpha")
				second := ranks[(slices.Index(ranks, team)+1)%len(ranks)]
				p.SetTeamRoleOn("two", second, "alpha")

				want := authz.Roles{Organization: organization}
				for _, role := range []authz.Role{organization, own, team, second} {
					if slices.Index(ranks, role) > slices.Index(ranks, want.Project) {
						want.Project = role
					}
				}
				if got := rolesOn(t, p, ada, alpha); got != want {
					t.Errorf("the organization %q, the project %q, the teams %q and %q: read %+v, want %+v", organization, own, team, second, got, want)
				}
				if got := rolesOn(t, p, ada, beta); got != (authz.Roles{Organization: organization, Project: organization}) {
					t.Errorf("on the other project: read %+v, want the organization's %q alone", got, organization)
				}
			}
		}
	}
}

func TestThePermissionsOnAProjectLeaveOutTheOrganizations(t *testing.T) {
	inBoth := authz.PermissionsOf(authz.Admin)
	for _, tc := range []struct {
		name  string
		roles authz.Roles
		want  []routes.Permission
	}{
		{"no role", authz.Roles{}, nil},
		{"a project's viewer", authz.Roles{Project: authz.Viewer}, authz.PermissionsOf(authz.Viewer)},
		{"a project's triager, viewer in the organization", authz.Roles{Organization: authz.Viewer, Project: authz.Triager}, authz.PermissionsOf(authz.Triager)},
		{"a project's admin", authz.Roles{Project: authz.Admin}, slices.DeleteFunc(slices.Clone(inBoth), func(p routes.Permission) bool { return slices.Contains(organizationAlone, p) })},
		{"the organization's admin", authz.Roles{Organization: authz.Admin, Project: authz.Admin}, inBoth},
		{"a role the table does not know", authz.Roles{Organization: "owner", Project: "owner"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := authz.PermissionsOn(tc.roles); !slices.Equal(got, tc.want) {
				t.Errorf("PermissionsOn(%+v) = %v, want %v", tc.roles, got, tc.want)
			}
		})
	}
}

func TestAZeroReachReadsNothing(t *testing.T) {
	var none authz.Reach
	if none.All || len(none.Projects) != 0 || none.Holds(uuid.New()) || none.Holds(uuid.Nil) {
		t.Errorf("the zero reach is %+v, want one that holds no project", none)
	}
}

func TestAReachHoldsTheProjectsWhoseRoleHoldsThePermission(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	alpha, beta, gamma := p.AddProject("alpha"), p.AddProject("beta"), p.AddProject("gamma")
	_, admin := p.SignIn("admin", authz.Admin)
	_, viewer := p.SignIn("viewer", authz.Viewer)
	_, nobody := p.SignIn("nobody", "")
	_, mixed := p.SignInOn("mixed", authz.Viewer, "alpha")
	p.JoinTeam(mixed.ID, "one")
	p.SetTeamRoleOn("one", authz.Triager, "beta")
	p.JoinTeam(mixed.ID, "two")
	p.SetTeamRoleOn("two", authz.Viewer, "beta")
	// A viewer of the organization who decides on one project alone.
	_, both := p.SignIn("both", authz.Viewer)
	p.SetRoleOn(both.ID, authz.Triager, "gamma")
	scoped := admin
	scoped.Scope = &authn.Scope{Project: alpha, Permission: authz.FindingsRead}

	for _, tc := range []struct {
		name       string
		person     authn.Principal
		permission routes.Permission
		all        bool
		projects   []uuid.UUID
	}{
		{"an admin reads every project", admin, authz.FindingsRead, true, nil},
		{"an admin decides on every project", admin, authz.DecisionsWrite, true, nil},
		{"a viewer reads every project", viewer, authz.FindingsRead, true, nil},
		{"a viewer decides on none", viewer, authz.DecisionsWrite, false, nil},
		{"a person of two projects reads both, each once", mixed, authz.FindingsRead, false, []uuid.UUID{alpha, beta}},
		{"and decides on the one where they are triager", mixed, authz.DecisionsWrite, false, []uuid.UUID{beta}},
		{"a viewer decides where a project says so", both, authz.DecisionsWrite, false, []uuid.UUID{gamma}},
		{"and reads every project all the same", both, authz.FindingsRead, true, nil},
		{"a person with no role reaches none", nobody, authz.FindingsRead, false, nil},
		{"no one reaches none", authn.Principal{}, authz.FindingsRead, false, nil},
		{"a submit token reaches none", scoped, authz.FindingsRead, false, nil},
		{"a permission of the organization's alone reaches no project", mixed, authz.ProjectsManage, false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := reachOf(t, p, tc.person, tc.permission)

			if got.All != tc.all || len(got.Projects) != len(tc.projects) {
				t.Fatalf("the reach is %+v, want all %v and the projects %v", got, tc.all, tc.projects)
			}
			for _, project := range []uuid.UUID{alpha, beta, gamma} {
				if held, want := got.Holds(project), tc.all || slices.Contains(tc.projects, project); held != want {
					t.Errorf("Holds(%s) is %v, want %v", project, held, want)
				}
			}
		})
	}
}

func TestHoldsInAsksTheProject(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	alpha, beta := p.AddProject("alpha"), p.AddProject("beta")
	_, admin := p.SignInOn("admin", authz.Admin, "alpha")
	scoped := admin
	scoped.Scope = &authn.Scope{Project: alpha, Permission: authz.SettingsWrite}
	ctx := context.Background()

	for _, tc := range []struct {
		name    string
		person  authn.Principal
		project uuid.UUID
		want    bool
	}{
		{"the project they are admin of", admin, alpha, true},
		{"another", admin, beta, false},
		{"no project", admin, uuid.Nil, false},
		{"with a submit token", scoped, alpha, false},
		{"no one", authn.Principal{}, alpha, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var held bool
			err := p.Store.WithOrgRead(ctx, func(q *db.Queries) (err error) {
				held, err = authz.HoldsIn(ctx, q, tc.person, authz.SettingsWrite, tc.project)
				return err
			})
			if err != nil || held != tc.want {
				t.Errorf("HoldsIn is %v (%v), want %v", held, err, tc.want)
			}
		})
	}
}

func TestARoleOnAProjectTakenAwayEndsAtTheNextRequest(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	cookie, ada := p.SignIn("ada", "")
	reads := func() int { return p.Do("GET", "/v1/projects/alpha/findings", cookie, "").Code }
	if got := reads(); got != http.StatusNotFound {
		t.Fatalf("with no role the findings answered %d, want 404", got)
	}

	for name, way := range map[string]struct{ give, take func() }{
		"their own role": {
			func() { p.SetRoleOn(ada.ID, authz.Viewer, "alpha") },
			func() { p.SetRoleOn(ada.ID, "", "alpha") },
		},
		"their team's role": {
			func() { p.JoinTeam(ada.ID, "one"); p.SetTeamRoleOn("one", authz.Viewer, "alpha") },
			func() { p.SetTeamRoleOn("one", "", "alpha") },
		},
		"their place in the team": {
			func() { p.JoinTeam(ada.ID, "two"); p.SetTeamRoleOn("two", authz.Viewer, "alpha") },
			func() { p.LeaveTeam(ada.ID, "two") },
		},
		"the team": {
			func() { p.JoinTeam(ada.ID, "three"); p.SetTeamRoleOn("three", authz.Viewer, "alpha") },
			func() {
				p.AsOwner(func(o platformtest.Owner) { o.Exec("delete from teams where slug = 'three'") })
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			way.give()
			if got := reads(); got != http.StatusOK {
				t.Fatalf("with the role the findings answered %d, want 200", got)
			}
			way.take()
			if got := reads(); got != http.StatusNotFound {
				t.Errorf("without it the same session was answered %d, want 404 at once", got)
			}
		})
	}
}

func TestADeviceTokenHoldsWhileTheRoleOnItsProjectDoes(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	alpha := p.AddProject("alpha")
	_, person := p.SignInThroughTeam("ada", "one", authz.Triager, "alpha")
	person.Scope = &authn.Scope{Project: alpha, Permission: authz.RunsUpload}
	checker, ctx := authz.New(p.Store), context.Background()
	upload := func() string {
		return fmt.Sprint(checker.Check(ctx, person, authz.RunsUpload, authz.Object{Kind: authz.KindProject, ID: alpha}))
	}
	if got := upload(); got != "<nil>" {
		t.Fatalf("the token of a project's triager was refused: %s", got)
	}

	p.SetTeamRoleOn("one", authz.Viewer, "alpha")
	if got := upload(); got != "authz.denied: Your role cannot do this." {
		t.Errorf("once the team is viewer the token is answered %s, want authz.denied", got)
	}
	p.LeaveTeam(person.ID, "one")
	if got := upload(); got != "project.not-found: No such project." {
		t.Errorf("once they hold nothing there the token is answered %s, want project.not-found", got)
	}
}

// A platform upgraded from the version before the teams answers every person as it did: whoever holds a role in the
// organization holds it on every project, and whoever holds none reads none.
func TestAnUpgradeToTeamsKeepsWhatEveryoneMayDo(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	ctx := context.Background()
	p.AddProject("alpha")
	p.AddProject("beta")
	cookies := map[authz.Role]*http.Cookie{}
	for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin, ""} {
		cookies[role], _ = p.SignIn("the-"+string(role), role)
	}
	// They signed in before, since a sign-in of this version writes to tables that one has not.
	if err := store.MigrateDown(ctx, p.DB.OwnerConfig, 16, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	if err := store.Migrate(ctx, p.DB.OwnerConfig, "default", &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	for _, project := range []string{"alpha", "beta"} {
		for role, want := range map[authz.Role][3]int{
			authz.Viewer:  {200, 403, 403},
			authz.Triager: {200, 422, 403},
			authz.Admin:   {200, 422, 200},
			"":            {404, 404, 404},
		} {
			got := [3]int{
				p.Do("GET", "/v1/projects/"+project+"/findings", cookies[role], "").Code,
				p.Do("POST", "/v1/projects/"+project+"/findings/1/decisions", cookies[role], "{}").Code,
				p.Do("GET", "/v1/projects/"+project+"/trust-bindings", cookies[role], "").Code,
			}
			if got != want {
				t.Errorf("role %q on %s: reading, deciding and reading what CI may submit answer %v, want %v", role, project, got, want)
			}
		}
	}
}

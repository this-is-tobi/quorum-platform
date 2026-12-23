package teams_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/teams"
)

// env is a platform of two projects, with an admin and a viewer of the organization.
type env struct {
	*platformtest.Platform
	admin, viewer *http.Cookie
}

func newEnv(t *testing.T) *env {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	p.AddProject("beta")
	e := &env{Platform: p}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

// want sends a request and fails the test unless it is answered with the status.
func (e *env) want(cookie *http.Cookie, method, target, body string, status int) *httptest.ResponseRecorder {
	e.T.Helper()
	rec := e.Do(method, target, cookie, body)
	if rec.Code != status {
		e.T.Fatalf("%s %s answered %d %q, want %d", method, target, rec.Code, rec.Body, status)
	}
	return rec
}

// refused sends a request and fails the test unless it is refused with the problem.
func (e *env) refused(t testing.TB, cookie *http.Cookie, method, target, body string, status int, code, title string) {
	t.Helper()
	rec := e.Do(method, target, cookie, body)
	if problem := platformtest.ProblemOf(t, rec); rec.Code != status || problem["code"] != code || (title != "" && problem["title"] != title) {
		t.Errorf("%s %s answered %d %v, want %d %s %q", method, target, rec.Code, problem, status, code, title)
	}
}

// strictly reads an answer, where a field the type does not name is one the document does not promise.
func strictly[T any](t testing.TB, rec *httptest.ResponseRecorder) (out T) {
	t.Helper()
	decoder := json.NewDecoder(strings.NewReader(rec.Body.String()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("body %q is not what the document promises: %v", rec.Body, err)
	}
	return out
}

func (e *env) team(slug string) teams.Team {
	e.T.Helper()
	return strictly[teams.Team](e.T, e.want(e.admin, http.MethodGet, "/v1/teams/"+slug, "", http.StatusOK))
}

func (e *env) newTeam(slug string, people ...authn.Principal) {
	e.T.Helper()
	e.want(e.admin, http.MethodPost, "/v1/teams", fmt.Sprintf(`{"slug":%q,"name":"The %s"}`, slug, slug), http.StatusCreated)
	for _, person := range people {
		e.want(e.admin, http.MethodPut, "/v1/teams/"+slug+"/members/"+person.ID.String(), "", http.StatusNoContent)
	}
}

// on is what a person of the cookie reads of who holds what on a project.
func (e *env) on(cookie *http.Cookie, project string) teams.ProjectMembers {
	e.T.Helper()
	return strictly[teams.ProjectMembers](e.T, e.want(cookie, http.MethodGet, "/v1/projects/"+project+"/members", "", http.StatusOK))
}

func (e *env) memberOn(cookie *http.Cookie, project string, person authn.Principal) teams.ProjectMember {
	e.T.Helper()
	for _, member := range e.on(cookie, project).People {
		if member.ID == person.ID {
			return member
		}
	}
	e.T.Fatalf("%s is not among the people of %s", person.Subject, project)
	return teams.ProjectMember{}
}

func role(name string) string { return fmt.Sprintf(`{"role":%q}`, name) }

func TestATeamIsMadeNamedFilledAndRead(t *testing.T) {
	e := newEnv(t)
	_, bob := e.SignIn("bob", "")
	_, eve := e.SignIn("eve", "")

	made := strictly[teams.TeamSummary](t, e.want(e.admin, http.MethodPost, "/v1/teams", `{"slug":"payments","name":"Payments"}`, http.StatusCreated))
	if made != (teams.TeamSummary{Slug: "payments", Name: "Payments"}) {
		t.Errorf("the team made is %+v, want payments with nobody and no project", made)
	}
	e.newTeam("audit", eve)
	for _, person := range []authn.Principal{bob, eve} {
		e.want(e.admin, http.MethodPut, "/v1/teams/payments/members/"+person.ID.String(), "", http.StatusNoContent)
	}
	e.want(e.admin, http.MethodPut, "/v1/projects/alpha/teams/payments", role("triager"), http.StatusNoContent)
	e.want(e.admin, http.MethodPut, "/v1/projects/beta/teams/payments", role("viewer"), http.StatusNoContent)

	renamed := strictly[teams.TeamSummary](t, e.want(e.admin, http.MethodPatch, "/v1/teams/payments", `{"name":"Zahlungen"}`, http.StatusOK))
	if renamed != (teams.TeamSummary{Slug: "payments", Name: "Zahlungen", People: 2, Projects: 2}) {
		t.Errorf("the team renamed is %+v, want Zahlungen, the same slug, 2 people and 2 projects", renamed)
	}
	listed := strictly[[]teams.TeamSummary](t, e.want(e.admin, http.MethodGet, "/v1/teams", "", http.StatusOK))
	if want := []teams.TeamSummary{{Slug: "audit", Name: "The audit", People: 1}, renamed}; !slices.Equal(listed, want) {
		t.Errorf("the teams are %+v, want %+v, by name", listed, want)
	}

	e.want(e.admin, http.MethodPost, "/v1/projects/beta/archive", "", http.StatusOK)
	got := e.team("payments")
	if len(got.Members) != 2 || got.Members[0].Subject != "bob" || got.Members[1].Subject != "eve" || got.Members[0].IssuerHost != e.IssuerHost || got.Members[0].ID != bob.ID {
		t.Errorf("the team's people are %+v, want bob and eve with who they are", got.Members)
	}
	if want := []teams.TeamProject{{Slug: "alpha", Name: "alpha", Role: "triager"}, {Slug: "beta", Name: "beta", Role: "viewer", Archived: true}}; !slices.Equal(got.Projects, want) {
		t.Errorf("the team's projects are %+v, want %+v", got.Projects, want)
	}

	e.want(e.admin, http.MethodDelete, "/v1/teams/payments/members/"+bob.ID.String(), "", http.StatusNoContent)
	e.want(e.admin, http.MethodDelete, "/v1/teams/payments/members/"+bob.ID.String(), "", http.StatusNoContent)
	if got := e.team("payments"); len(got.Members) != 1 || got.Members[0].Subject != "eve" {
		t.Errorf("with bob taken out the people are %+v, want eve", got.Members)
	}
}

func TestATeamsRefusals(t *testing.T) {
	e := newEnv(t)
	_, bob := e.SignIn("bob", "")
	e.newTeam("payments")
	stranger := uuid.NewString()

	for _, row := range []struct {
		name, method, target, body string
		status                     int
		code, title                string
	}{
		{"a slug a team has", http.MethodPost, "/v1/teams", `{"slug":"payments","name":"Other"}`, http.StatusConflict, "team.slug-taken", "A team has this slug already."},
		{"a slug that is none", http.MethodPost, "/v1/teams", `{"slug":"Pay Ments","name":"Other"}`, http.StatusUnprocessableEntity, "request.invalid", ""},
		{"a team with no name", http.MethodPost, "/v1/teams", `{"slug":"other","name":""}`, http.StatusUnprocessableEntity, "request.invalid", ""},
		{"a name of spaces", http.MethodPost, "/v1/teams", `{"slug":"other","name":"   "}`, http.StatusUnprocessableEntity, "request.invalid", ""},
		{"a name with a line's end", http.MethodPatch, "/v1/teams/payments", `{"name":"a\nb"}`, http.StatusUnprocessableEntity, "request.invalid", ""},
		{"reading no team", http.MethodGet, "/v1/teams/none", "", http.StatusNotFound, "team.not-found", "No such team."},
		{"naming no team", http.MethodPatch, "/v1/teams/none", `{"name":"Other"}`, http.StatusNotFound, "team.not-found", "No such team."},
		{"deleting no team", http.MethodDelete, "/v1/teams/none", "", http.StatusNotFound, "team.not-found", "No such team."},
		{"filling no team", http.MethodPut, "/v1/teams/none/members/" + bob.ID.String(), "", http.StatusNotFound, "team.not-found", "No such team."},
		{"emptying no team", http.MethodDelete, "/v1/teams/none/members/" + bob.ID.String(), "", http.StatusNotFound, "team.not-found", "No such team."},
		{"adding no one", http.MethodPut, "/v1/teams/payments/members/" + stranger, "", http.StatusNotFound, "member.not-found", "No such member."},
		{"a role for no team", http.MethodPut, "/v1/projects/alpha/teams/none", role("viewer"), http.StatusNotFound, "team.not-found", "No such team."},
		{"a role for no one", http.MethodPut, "/v1/projects/alpha/members/" + stranger, role("viewer"), http.StatusNotFound, "member.not-found", "No such member."},
		{"a role that is none of the three", http.MethodPut, "/v1/projects/alpha/teams/payments", role("owner"), http.StatusUnprocessableEntity, "request.invalid", ""},
		{"a role on no project", http.MethodPut, "/v1/projects/none/teams/payments", role("viewer"), http.StatusNotFound, "project.not-found", "No such project."},
	} {
		t.Run(row.name, func(t *testing.T) {
			e.refused(t, e.admin, row.method, row.target, row.body, row.status, row.code, row.title)
		})
	}

	e.want(e.admin, http.MethodPost, "/v1/projects/beta/archive", "", http.StatusOK)
	e.refused(t, e.admin, http.MethodPut, "/v1/projects/beta/teams/payments", role("viewer"), http.StatusConflict, "project.archived", "")
	e.refused(t, e.admin, http.MethodPut, "/v1/projects/beta/members/"+bob.ID.String(), role("viewer"), http.StatusConflict, "project.archived", "")
}

func TestARoleOnAProjectIsGivenChangedAndTakenAway(t *testing.T) {
	e := newEnv(t)
	cookie, bob := e.SignIn("bob", "")
	target := "/v1/projects/alpha/members/" + bob.ID.String()
	upload := func() int { return e.Do(http.MethodPost, "/v1/projects/alpha/runs", cookie, "{}").Code }

	if got := upload(); got != http.StatusNotFound {
		t.Errorf("with no role an upload answered %d, want 404", got)
	}
	e.want(e.admin, http.MethodPut, target, role("viewer"), http.StatusNoContent)
	if got := upload(); got != http.StatusForbidden {
		t.Errorf("a viewer's upload answered %d, want 403", got)
	}
	e.want(e.admin, http.MethodPut, target, role("triager"), http.StatusNoContent)
	if got := upload(); got != http.StatusUnprocessableEntity {
		t.Errorf("a triager's upload of no result answered %d, want it read and refused, 422", got)
	}
	if got := e.memberOn(e.admin, "alpha", bob); got.Role != "triager" || got.Own != "triager" || len(got.Sources) != 1 || got.Sources[0].From != "project" {
		t.Errorf("bob reads %+v on alpha, want triager of his own", got)
	}
	e.want(e.admin, http.MethodPut, target, role("none"), http.StatusNoContent)
	e.want(e.admin, http.MethodPut, target, role("none"), http.StatusNoContent)
	if got := upload(); got != http.StatusNotFound {
		t.Errorf("with the role taken away an upload answered %d, want 404", got)
	}
	if got := e.memberOn(e.admin, "alpha", bob); got.Role != "none" || got.Own != "none" || len(got.Sources) != 0 {
		t.Errorf("bob reads %+v on alpha, want no role", got)
	}
}

// Whoever may give a role on a project holds admin there already: the one thing they could gain is to make a role that
// passes, a team's, stay when the team is taken away.
func TestNobodyMakesTheirOwnRoleLast(t *testing.T) {
	e := newEnv(t)
	cookie, bob := e.SignIn("bob", "")
	_, other := e.SignInOn("olga", authz.Admin, "alpha")
	e.newTeam("payments", bob)
	e.newTeam("second", bob)
	e.newTeam("strangers")
	e.want(e.admin, http.MethodPut, "/v1/projects/alpha/teams/payments", role("admin"), http.StatusNoContent)

	const title = "You cannot change your own role on this project: ask another admin."
	for name, target := range map[string]string{
		"themself": "/v1/projects/alpha/members/" + bob.ID.String(), "the team that gives it": "/v1/projects/alpha/teams/payments", "a second team they are in": "/v1/projects/alpha/teams/second",
	} {
		for _, asked := range []string{"admin", "viewer", "none"} {
			t.Run(name+" "+asked, func(t *testing.T) {
				e.refused(t, cookie, http.MethodPut, target, role(asked), http.StatusConflict, "member.own-role", title)
			})
		}
	}
	if got := e.memberOn(e.admin, "alpha", bob); got.Own != "none" || got.Role != "admin" {
		t.Errorf("bob reads %+v, want admin by the team and nothing of his own", got)
	}
	// Another admin's role, and a team they are not in, are theirs to change.
	e.want(cookie, http.MethodPut, "/v1/projects/alpha/members/"+other.ID.String(), role("viewer"), http.StatusNoContent)
	e.want(cookie, http.MethodPut, "/v1/projects/alpha/teams/strangers", role("admin"), http.StatusNoContent)
	// An admin of the organization holds every project: their own role on one gains them nothing.
	_, ada := e.SignIn("ada", authz.Admin)
	e.want(e.admin, http.MethodPut, "/v1/projects/alpha/members/"+ada.ID.String(), role("viewer"), http.StatusNoContent)
}

func TestAProjectsAdminGivesRolesOnThatProjectAlone(t *testing.T) {
	e := newEnv(t)
	cookie, _ := e.SignInOn("olga", authz.Admin, "alpha")
	_, bob := e.SignIn("bob", "")
	e.newTeam("payments")

	e.want(cookie, http.MethodPut, "/v1/projects/alpha/members/"+bob.ID.String(), role("admin"), http.StatusNoContent)
	e.want(cookie, http.MethodPut, "/v1/projects/alpha/teams/payments", role("viewer"), http.StatusNoContent)
	for _, target := range []string{"/v1/projects/beta/members/" + bob.ID.String(), "/v1/projects/beta/teams/payments"} {
		e.refused(t, cookie, http.MethodPut, target, role("viewer"), http.StatusNotFound, "project.not-found", "No such project.")
	}
	// The teams, and the roles of the organization, are the organization's admins'.
	e.refused(t, cookie, http.MethodGet, "/v1/teams", "", http.StatusForbidden, "authz.denied", "")
	e.refused(t, cookie, http.MethodPut, "/v1/teams/payments/members/"+bob.ID.String(), "", http.StatusForbidden, "authz.denied", "")
	e.refused(t, cookie, http.MethodPut, "/v1/admin/members/"+bob.ID.String(), role("admin"), http.StatusForbidden, "authz.denied", "")
}

func TestAProjectsAdminReadsPeopleAndNotTheirOtherRoles(t *testing.T) {
	e := newEnv(t)
	cookie, _ := e.SignInOn("olga", authz.Admin, "alpha")
	_, bob := e.SignInOn("bob", authz.Triager, "beta")
	e.newTeam("payments", bob)
	e.want(e.admin, http.MethodPut, "/v1/projects/beta/teams/payments", role("admin"), http.StatusNoContent)

	rec := e.want(cookie, http.MethodGet, "/v1/projects/alpha/members", "", http.StatusOK)

	if body := rec.Body.String(); strings.Contains(body, "beta") || strings.Contains(strings.ToLower(body), "seen") {
		t.Errorf("the answer names another project or a last visit: %s", body)
	}
	if got := e.memberOn(cookie, "alpha", bob); got.Role != "none" || got.Own != "none" || len(got.Sources) != 0 || got.Name != "Bob" || got.IssuerHost != e.IssuerHost {
		t.Errorf("bob reads %+v, want his name and identity and no role: those he holds are on another project", got)
	}
	if got := e.on(cookie, "alpha").Teams; len(got) != 1 || got[0] != (teams.ProjectTeam{Slug: "payments", Name: "The payments", People: 1, Role: "none"}) {
		t.Errorf("the teams read %+v, want payments of one person with no role here", got)
	}
}

func TestTheHighestSourceIsShownWithEveryOther(t *testing.T) {
	e := newEnv(t)
	_, bob := e.SignIn("bob", authz.Viewer)
	e.newTeam("second", bob)
	e.newTeam("first", bob)
	for _, step := range [][2]string{{"teams/first", "triager"}, {"teams/second", "viewer"}, {"members/" + bob.ID.String(), "viewer"}} {
		e.want(e.admin, http.MethodPut, "/v1/projects/alpha/"+step[0], role(step[1]), http.StatusNoContent)
	}

	got := e.memberOn(e.admin, "alpha", bob)

	var said []string
	for _, source := range got.Sources {
		words := source.From
		if source.Team != nil {
			words += " " + source.Team.Slug + " " + source.Team.Name
		}
		said = append(said, words+": "+source.Role)
	}
	if want := []string{"organization: viewer", "project: viewer", "team first The first: triager", "team second The second: viewer"}; got.Role != "triager" || got.Own != "viewer" || !slices.Equal(said, want) {
		t.Errorf("bob reads %s, his own %s, from %q, want triager, his own viewer, from %q", got.Role, got.Own, said, want)
	}
}

// The app lets a person in on a role anywhere: the organization's or one project's.
func TestTheSessionSaysOnHowManyProjectsAPersonHoldsARole(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	for _, slug := range []string{"alpha", "beta", "gamma"} {
		p.AddProject(slug)
	}
	nobody, _ := p.SignIn("nora", "")
	both, person := p.SignInThroughTeam("tom", "payments", authz.Triager, "alpha")
	p.SetRoleOn(person.ID, authz.Viewer, "alpha")
	p.SetRoleOn(person.ID, authz.Viewer, "beta")
	viewer, viewerPerson := p.SignIn("vic", authz.Viewer)
	p.SetRoleOn(viewerPerson.ID, authz.Admin, "gamma")

	for name, row := range map[string]struct {
		cookie      *http.Cookie
		role        string
		projects    int
		permissions int
		noAdmin     bool
	}{
		"a person with no role":                     {nobody, "", 0, 0, true},
		"a person with roles on two projects alone": {both, "", 2, 0, false},
		"a viewer who is an admin on one":           {viewer, "viewer", 1, 3, false},
	} {
		me := strictly[authn.Me](t, p.Do(http.MethodGet, "/v1/me", row.cookie, ""))
		if me.Role != row.role || me.Projects != row.projects || len(me.Permissions) != row.permissions || me.NoAdmin != row.noAdmin {
			t.Errorf("%s reads %+v, want the role %q, %d projects, %d permissions and noAdmin %t", name, me, row.role, row.projects, row.permissions, row.noAdmin)
		}
	}
}

func TestDeletingATeamEndsWhatItGave(t *testing.T) {
	e := newEnv(t)
	cookie, bob := e.SignIn("bob", "")
	e.newTeam("payments", bob)
	e.want(e.admin, http.MethodPut, "/v1/projects/alpha/teams/payments", role("viewer"), http.StatusNoContent)
	e.want(cookie, http.MethodGet, "/v1/projects/alpha", "", http.StatusOK)

	e.want(e.admin, http.MethodDelete, "/v1/teams/payments", "", http.StatusNoContent)

	e.refused(t, cookie, http.MethodGet, "/v1/projects/alpha", "", http.StatusNotFound, "project.not-found", "")
	var left int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&left}, "select (select count(*) from memberships where object_type = 'team') + (select count(*) from team_projects) + (select count(*) from teams)")
	})
	if left != 0 {
		t.Errorf("%d rows of the team are left, want none", left)
	}
	// A team made again under the slug is another team: it has nobody and no project.
	e.newTeam("payments")
	if got := e.team("payments"); len(got.Members) != 0 || len(got.Projects) != 0 {
		t.Errorf("the team made again reads %+v, want it empty", got)
	}
}

// atOnce sends requests at the same time and answers their statuses, sorted.
func (e *env) atOnce(requests ...func() int) []int {
	e.T.Helper()
	statuses := make([]int, len(requests))
	var wg sync.WaitGroup
	for i, request := range requests {
		wg.Go(func() { statuses[i] = request() })
	}
	wg.Wait()
	slices.Sort(statuses)
	return statuses
}

func TestTwoAdminsAtOnce(t *testing.T) {
	e := newEnv(t)
	_, bob := e.SignIn("bob", "")
	send := func(method, target, body string) func() int {
		return func() int { return e.Do(method, target, e.admin, body).Code }
	}

	made := send(http.MethodPost, "/v1/teams", `{"slug":"payments","name":"Payments"}`)
	if got := e.atOnce(made, made); !slices.Equal(got, []int{http.StatusCreated, http.StatusConflict}) {
		t.Errorf("the same team made twice at once answered %v, want one 201 and one 409", got)
	}
	added := send(http.MethodPut, "/v1/teams/payments/members/"+bob.ID.String(), "")
	if got := e.atOnce(added, added, added); !slices.Equal(got, []int{http.StatusNoContent, http.StatusNoContent, http.StatusNoContent}) {
		t.Errorf("the same person added three times at once answered %v, want 204 each", got)
	}
	if got := e.team("payments"); len(got.Members) != 1 {
		t.Errorf("the team holds %+v, want bob once", got.Members)
	}
	// A team deleted while it is filled and given a role leaves nothing of itself, whichever is first.
	for i := range 10 {
		slug := fmt.Sprintf("team-%d", i)
		e.newTeam(slug)
		got := e.atOnce(send(http.MethodDelete, "/v1/teams/"+slug, ""), send(http.MethodPut, "/v1/teams/"+slug+"/members/"+bob.ID.String(), ""),
			send(http.MethodPut, "/v1/projects/alpha/teams/"+slug, role("viewer")))
		for _, status := range got {
			if status != http.StatusNoContent && status != http.StatusNotFound {
				t.Errorf("a team deleted while it is filled answered %v, want 204 or 404 of each", got)
			}
		}
	}
	var left int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&left}, `select (select count(*) from memberships m where m.object_type = 'team' and not exists (select 1 from teams t where t.id = m.object_id)) + (select count(*) from team_projects)`)
	})
	if left != 0 {
		t.Errorf("%d rows name a team that is gone, want none", left)
	}
}

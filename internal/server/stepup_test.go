package server_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// accessAct is an act that changes who can do what, as an admin asks for it.
type accessAct struct {
	route, target, body string
	done                int
}

// accessActs are every operation that needs a recent sign-in, written out here and not read from the registry, in an order in
// which each finds what it changes.
func accessActs(vic uuid.UUID) []accessAct {
	return []accessAct{
		{"PUT /v1/admin/members/{principal}", "/v1/admin/members/" + vic.String(), `{"role":"viewer"}`, http.StatusOK},
		{"POST /v1/teams", "/v1/teams", `{"slug":"review","name":"Review"}`, http.StatusCreated},
		{"PATCH /v1/teams/{team}", "/v1/teams/review", `{"name":"Reviewers"}`, http.StatusOK},
		{"PUT /v1/teams/{team}/members/{principal}", "/v1/teams/review/members/" + vic.String(), "", http.StatusNoContent},
		{"PUT /v1/projects/{project}/teams/{team}", "/v1/projects/alpha/teams/review", `{"role":"triager"}`, http.StatusNoContent},
		{"PUT /v1/projects/{project}/members/{principal}", "/v1/projects/alpha/members/" + vic.String(), `{"role":"admin"}`, http.StatusNoContent},
		{"DELETE /v1/teams/{team}/members/{principal}", "/v1/teams/review/members/" + vic.String(), "", http.StatusNoContent},
		{"DELETE /v1/teams/{team}", "/v1/teams/review", "", http.StatusNoContent},
		{"PUT /v1/projects/{project}/trust-bindings/{binding}", "/v1/projects/alpha/trust-bindings/ci", binding, http.StatusCreated},
		{"DELETE /v1/projects/{project}/trust-bindings/{binding}", "/v1/projects/alpha/trust-bindings/ci", "", http.StatusNoContent},
	}
}

func (a accessAct) method() string {
	method, _, _ := strings.Cut(a.route, " ")
	return method
}

// stepUpPlatform is a platform whose clock stands still, with the project alpha.
func stepUpPlatform(t *testing.T) (*platformtest.Platform, *platformtest.Clock) {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now, CI: config.CI{Issuers: []string{ciIssuer}}})
	p.AddProject("alpha")
	return p, clock
}

// signedInAt says when every session's person signed in, or that no one knows when it is nil.
func signedInAt(p *platformtest.Platform, at *time.Time) {
	p.T.Helper()
	p.AsOwner(func(o platformtest.Owner) { o.Exec("update sessions set auth_at = $1", at) })
}

// access is every row that says who can do what, as text.
func access(p *platformtest.Platform) string {
	p.T.Helper()
	var rows string
	p.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&rows}, `select coalesce(string_agg(r.row, e'\n' order by r.row), '') from (
			select m::text as row from memberships m union all select t::text from teams t
			union all select x::text from team_projects x union all select b::text from trust_bindings b) r`)
	})
	return rows
}

func codeOf(t *testing.T, body []byte) string {
	t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("%q is no problem: %v", body, err)
	}
	return problem.Code
}

func TestAnActOnAccessNeedsARecentSignIn(t *testing.T) {
	p, clock := stepUpPlatform(t)
	admin, _ := p.SignIn("ada", authz.Admin)
	_, vic := p.SignIn("vic", "")
	acts := accessActs(vic.ID)

	var asked, listed []string
	for _, route := range p.Registry.Routes() {
		if route.StepUp {
			asked = append(asked, route.Method+" "+route.Pattern)
		}
	}
	for _, act := range acts {
		listed = append(listed, act.route)
	}
	slices.Sort(asked)
	slices.Sort(listed)
	if !slices.Equal(asked, listed) {
		t.Fatalf("the routes that need a recent sign-in are\n%v\nwant\n%v", asked, listed)
	}

	old, recent := clock.Now().Add(-10*time.Minute-time.Second), clock.Now().Add(-9*time.Minute-59*time.Second)
	for _, act := range acts {
		t.Run(act.route, func(t *testing.T) {
			trail, rows := len(trailOf(t, p.Store, 0)), access(p)
			for name, at := range map[string]*time.Time{"ten minutes and a second old": &old, "of a time no one knows": nil} {
				signedInAt(p, at)

				rec := p.Do(act.method(), act.target, admin, act.body)

				if code := codeOf(t, rec.Body.Bytes()); rec.Code != http.StatusForbidden || code != "auth.step-up-required" {
					t.Errorf("a sign-in %s: %d %s, want 403 auth.step-up-required", name, rec.Code, code)
				}
				if got := access(p); got != rows {
					t.Errorf("a sign-in %s: the refused act wrote\n%s\nover\n%s", name, got, rows)
				}
				if got := len(trailOf(t, p.Store, 0)); got != trail {
					t.Errorf("a sign-in %s: the refused act left %d entries", name, got-trail)
				}
			}

			signedInAt(p, &recent)
			if rec := p.Do(act.method(), act.target, admin, act.body); rec.Code != act.done {
				t.Fatalf("a sign-in 9 minutes and 59 seconds old: %d %q, want %d", rec.Code, rec.Body, act.done)
			}
			if got := len(trailOf(t, p.Store, 0)); got != trail+1 {
				t.Errorf("the act left %d entries, want one", got-trail)
			}
		})
	}
}

// Who may not do an act is told so, and what they may not see is not there for them: neither is asked to sign in again for
// nothing, nor learns from the question that there is something to change.
func TestAViewerIsRefusedBeforeBeingAskedToConfirm(t *testing.T) {
	p, _ := stepUpPlatform(t)
	_, vic := p.SignIn("vic", "")
	viewer, _ := p.SignIn("eve", authz.Viewer)
	outsider, _ := p.SignIn("oz", "")
	signedInAt(p, nil)

	for _, act := range accessActs(vic.ID) {
		rec := p.Do(act.method(), act.target, viewer, act.body)
		if code := codeOf(t, rec.Body.Bytes()); rec.Code != http.StatusForbidden || code != "authz.denied" {
			t.Errorf("%s by a viewer: %d %s, want 403 authz.denied", act.route, rec.Code, code)
		}
		if rec := p.Do(act.method(), act.target, outsider, act.body); codeOf(t, rec.Body.Bytes()) == "auth.step-up-required" {
			t.Errorf("%s by a person with no role: %d %q, want no question", act.route, rec.Code, rec.Body)
		}
		if rec := p.Do(act.method(), act.target, nil, act.body); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s by no one: %d %q, want 401", act.route, rec.Code, rec.Body)
		}
	}
}

// What changes no one's access asks for nothing, however old the sign-in: a decision, a project's name.
func TestAnActThatChangesNoAccessNeedsNoRecentSignIn(t *testing.T) {
	p, _ := stepUpPlatform(t)
	admin, _ := p.SignIn("ada", authz.Admin)
	signedInAt(p, nil)

	rec := p.Do(http.MethodPatch, "/v1/projects/alpha", admin, `{"name":"Alpha one","repository":"https://github.com/example/project","defaultBranch":"main"}`)

	if rec.Code != http.StatusOK {
		t.Errorf("renaming a project answered %d %q, want it done", rec.Code, rec.Body)
	}
}

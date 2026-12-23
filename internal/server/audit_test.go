package server_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ciIssuer is the issuer the bindings of these tests trust. Nothing asks it anything: the submit tokens are the tests' own.
const ciIssuer = "https://ci.example.com"

// trailOf is the organization's trail after the entry numbered after.
func trailOf(t *testing.T, s *store.Store, after int64) []audit.Recorded {
	t.Helper()
	var read []audit.Recorded
	err := s.WithOrgRead(t.Context(), func(q *db.Queries) error {
		var err error
		read, err = audit.Read(t.Context(), q, after, 10_000)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// audited is a platform with what the acts of these tests are done to and by.
type audited struct {
	*platformtest.Platform
	t                 *testing.T
	admin, triager    *http.Cookie
	ada, tia, vic     authn.Principal
	alpha             uuid.UUID
	seen              int64
	results, findings int
}

func newAudited(t *testing.T) *audited {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{CI: config.CI{Issuers: []string{ciIssuer}}})
	a := &audited{Platform: p, t: t, alpha: p.AddProject("alpha")}
	a.AsOwner(func(o platformtest.Owner) { o.Exec("update projects set default_branch = 'main'") })
	a.admin, a.ada = p.SignIn("ada", authz.Admin)
	a.triager, a.tia = p.SignIn("tia", authz.Triager)
	_, a.vic = p.SignIn("vic", "")
	a.fresh()
	return a
}

// fresh is the entries recorded since it was last asked.
func (a *audited) fresh() []audit.Recorded {
	a.t.Helper()
	read := trailOf(a.t, a.Store, a.seen)
	if len(read) > 0 {
		a.seen = read[len(read)-1].Seq
	}
	return read
}

// ask sends a request and holds its answer to the status.
func (a *audited) ask(method, target string, cookie *http.Cookie, body string, status int) *httptest.ResponseRecorder {
	a.t.Helper()
	rec := a.Do(method, target, cookie, body)
	if rec.Code != status {
		a.t.Fatalf("%s %s answered %d %q, want %d", method, target, rec.Code, rec.Body, status)
	}
	return rec
}

// upload sends a new result to alpha, with one finding in the function given, or the one of a fingerprint of its own.
func (a *audited) upload(function string) string {
	a.t.Helper()
	a.results++
	a.findings++
	body := resultOf(a.t, 1000+a.results, function, fmt.Sprintf("%016x:1", a.findings))
	a.ask(http.MethodPost, "/v1/projects/alpha/runs", a.triager, body, http.StatusCreated)
	return body
}

// id reads the one id a query of the owner finds.
func (a *audited) id(query string, args ...any) uuid.UUID {
	a.t.Helper()
	var id uuid.UUID
	a.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&id}, query, args...) })
	return id
}

func (a *audited) count(query string) int {
	a.t.Helper()
	var n int
	a.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, query) })
	return n
}

// sha256Of is the digest a run keeps of its bytes, as the trail writes it.
func sha256Of(result string) string {
	sum := sha256.Sum256([]byte(result))
	return hex.EncodeToString(sum[:])
}

// submitToken is a submit token of a binding of alpha's, as the exchange of a CI job's token gives one.
func (a *audited) submitToken(binding uuid.UUID) string {
	a.t.Helper()
	raw := authn.SubmitTokenPrefix + strings.Repeat("A", 43)
	a.AsOwner(func(o platformtest.Owner) {
		o.Exec(`insert into submit_tokens (org_id, project_id, token_hash, binding_id, issuer, subject_id, claims, expires_at)
			values (app_org(), $1, $2, $3, $4, 'a-job', '{"forge":"github","repository":"example/project","repositoryId":74}', now() + interval '10 minutes')`,
			a.alpha, authn.HashSubmitToken(raw), binding, ciIssuer)
	})
	return raw
}

// startDevice begins a device sign-in at alpha, and returns the code a person types.
func (a *audited) startDevice() string {
	a.t.Helper()
	form := url.Values{"client_id": {"quorum-runner"}, "resource": {a.Config.PublicURL.String() + "/v1/projects/alpha"}}
	rec := a.DoWith(http.MethodPost, "/auth/device", nil, form.Encode(), http.Header{"Content-Type": {"application/x-www-form-urlencoded"}})
	var started struct {
		UserCode string `json:"user_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &started); err != nil || started.UserCode == "" {
		a.t.Fatalf("starting a device sign-in answered %d %q", rec.Code, rec.Body)
	}
	return started.UserCode
}

const binding = `{"issuer":"` + ciIssuer + `","repository":"example/project","repositoryId":74,"ownerId":75,"workflow":".github/workflows/quorum.yml","events":["push"]}`

func sameEntry(got, want audit.Entry) bool {
	return got.Actor == want.Actor && got.Action == want.Action && got.ObjectType == want.ObjectType && got.ObjectID == want.ObjectID &&
		got.Project == want.Project && fmt.Sprint(got.Detail) == fmt.Sprint(want.Detail)
}

// act is an act of the platform, by the operation that does it, and the entries it leaves.
type act struct {
	route string
	do    func()
	want  func() []audit.Entry
}

// Every operation that writes leaves the entry of its act, or is listed here with why it leaves none: one that is neither fails,
// so that none is added without its entry.
func TestEveryOperationThatWritesLeavesItsEntry(t *testing.T) {
	leavesNone := map[string]string{
		"POST /auth/local/code":                             "a code is printed on the console and signs nobody in",
		"POST /auth/device":                                 "a terminal asks, and a person has yet to allow it",
		"POST /v1/csp-reports":                              "a browser's report changes nothing",
		"POST /v1/projects/{project}/device-sign-ins/check": "it reads a code and decides nothing",
		"POST /v1/token":                                    "the run it is exchanged for names the binding or the person",
	}
	// A sign-in has a test of its own: TestASignInLeavesItsEntry, TestALocalSignInLeavesItsEntry.
	elsewhere := []string{"GET /auth/callback", "POST /auth/local"}

	a := newAudited(t)
	var out *http.Cookie
	var leaver authn.Principal
	var run string
	ada, tia := audit.Actor{Type: audit.Person, ID: a.ada.ID}, audit.Actor{Type: audit.Person, ID: a.tia.ID}
	team := func() string { return a.id("select id from teams where slug = 'review'").String() }
	var teamID, bindingID string
	one := func(e audit.Entry) func() []audit.Entry { return func() []audit.Entry { return []audit.Entry{e} } }
	acts := []act{
		{
			"PUT /v1/admin/members/{principal}",
			func() {
				a.ask(http.MethodPut, "/v1/admin/members/"+a.vic.ID.String(), a.admin, `{"role":"viewer"}`, http.StatusOK)
			},
			one(audit.Entry{Actor: ada, Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: a.vic.ID.String(), Detail: map[string]any{"from": "none", "to": "viewer"}}),
		},
		{
			"PUT /v1/admin/members/{principal}",
			func() {
				a.ask(http.MethodPut, "/v1/admin/members/"+a.vic.ID.String(), a.admin, `{"role":"none"}`, http.StatusOK)
			},
			one(audit.Entry{Actor: ada, Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: a.vic.ID.String(), Detail: map[string]any{"from": "viewer", "to": "none"}}),
		},
		{
			"POST /v1/projects",
			func() {
				a.ask(http.MethodPost, "/v1/projects", a.admin, `{"slug":"beta","name":"Beta","repository":"https://github.com/example/beta"}`, http.StatusCreated)
			},
			func() []audit.Entry {
				beta := a.id("select id from projects where slug = 'beta'")
				return []audit.Entry{{Actor: ada, Action: audit.ProjectCreated, ObjectType: "project", ObjectID: beta.String(), Project: beta, Detail: map[string]any{"slug": "beta"}}}
			},
		},
		{
			"PATCH /v1/projects/{project}",
			func() {
				a.ask(http.MethodPatch, "/v1/projects/alpha", a.admin, `{"name":"Alpha one","repository":"https://github.com/example/project","defaultBranch":"main"}`, http.StatusOK)
			},
			// The branch was main already.
			one(audit.Entry{Actor: ada, Action: audit.ProjectChanged, ObjectType: "project", ObjectID: a.alpha.String(), Project: a.alpha, Detail: map[string]any{"slug": "alpha", "fields": "name repository"}}),
		},
		{
			"POST /v1/projects/{project}/archive",
			func() { a.ask(http.MethodPost, "/v1/projects/alpha/archive", a.admin, "", http.StatusOK) },
			one(audit.Entry{Actor: ada, Action: audit.ProjectArchived, ObjectType: "project", ObjectID: a.alpha.String(), Project: a.alpha, Detail: map[string]any{"slug": "alpha"}}),
		},
		{
			"POST /v1/projects/{project}/restore",
			func() { a.ask(http.MethodPost, "/v1/projects/alpha/restore", a.admin, "", http.StatusOK) },
			one(audit.Entry{Actor: ada, Action: audit.ProjectRestored, ObjectType: "project", ObjectID: a.alpha.String(), Project: a.alpha, Detail: map[string]any{"slug": "alpha"}}),
		},
		{
			"POST /v1/teams",
			func() {
				a.ask(http.MethodPost, "/v1/teams", a.admin, `{"slug":"review","name":"Review"}`, http.StatusCreated)
				teamID = team()
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TeamCreated, ObjectType: "team", ObjectID: teamID, Detail: map[string]any{"team": "review"}}}
			},
		},
		{
			"PATCH /v1/teams/{team}",
			func() {
				a.ask(http.MethodPatch, "/v1/teams/review", a.admin, `{"name":"Reviewers"}`, http.StatusOK)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TeamRenamed, ObjectType: "team", ObjectID: teamID, Detail: map[string]any{"team": "review"}}}
			},
		},
		{
			"PUT /v1/teams/{team}/members/{principal}",
			func() {
				a.ask(http.MethodPut, "/v1/teams/review/members/"+a.vic.ID.String(), a.admin, "", http.StatusNoContent)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TeamMemberAdded, ObjectType: "team", ObjectID: teamID, Detail: map[string]any{"team": "review", "person": a.vic.ID.String()}}}
			},
		},
		{
			"PUT /v1/projects/{project}/teams/{team}",
			func() {
				a.ask(http.MethodPut, "/v1/projects/alpha/teams/review", a.admin, `{"role":"triager"}`, http.StatusNoContent)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.ProjectTeamRoleChanged, ObjectType: "team", ObjectID: teamID, Project: a.alpha, Detail: map[string]any{"team": "review", "from": "none", "to": "triager"}}}
			},
		},
		{
			"PUT /v1/projects/{project}/members/{principal}",
			func() {
				a.ask(http.MethodPut, "/v1/projects/alpha/members/"+a.vic.ID.String(), a.admin, `{"role":"admin"}`, http.StatusNoContent)
			},
			one(audit.Entry{Actor: ada, Action: audit.ProjectMemberRoleChanged, ObjectType: "person", ObjectID: a.vic.ID.String(), Project: a.alpha, Detail: map[string]any{"from": "none", "to": "admin"}}),
		},
		{
			"DELETE /v1/teams/{team}/members/{principal}",
			func() {
				a.ask(http.MethodPut, "/v1/teams/review/members/"+a.tia.ID.String(), a.admin, "", http.StatusNoContent)
				a.fresh()
				a.ask(http.MethodDelete, "/v1/teams/review/members/"+a.vic.ID.String(), a.admin, "", http.StatusNoContent)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TeamMemberRemoved, ObjectType: "team", ObjectID: teamID, Detail: map[string]any{"team": "review", "person": a.vic.ID.String()}}}
			},
		},
		{
			"DELETE /v1/teams/{team}",
			func() { a.ask(http.MethodDelete, "/v1/teams/review", a.admin, "", http.StatusNoContent) },
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TeamDeleted, ObjectType: "team", ObjectID: teamID, Detail: map[string]any{"team": "review", "people": 1, "projects": 1}}}
			},
		},
		{
			"PUT /v1/projects/{project}/trust-bindings/{binding}",
			func() {
				a.ask(http.MethodPut, "/v1/projects/alpha/trust-bindings/ci", a.admin, binding, http.StatusCreated)
				bindingID = a.id("select id from trust_bindings").String()
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TrustBindingSaved, ObjectType: "trust-binding", ObjectID: bindingID, Project: a.alpha, Detail: map[string]any{"binding": "ci", "repositoryId": "74"}}}
			},
		},
		{
			"POST /v1/projects/{project}/runs",
			func() { run = a.upload("handleUpload") },
			func() []audit.Entry {
				return []audit.Entry{{Actor: tia, Action: audit.RunReceived, ObjectType: "run", ObjectID: "1", Project: a.alpha, Detail: map[string]any{
					"run": 1, "sha256": sha256Of(run), "provenance": "upload", "view": "full", "status": "read",
				}}}
			},
		},
		{
			"POST /v1/projects/{project}/runs",
			func() {
				run = resultOf(t, 1, "handleUpload", "00000000000000aa:1")
				bearer := http.Header{"Authorization": {"Bearer " + a.submitToken(uuid.MustParse(bindingID))}}
				if rec := a.DoWith(http.MethodPost, "/v1/projects/alpha/runs", nil, run, bearer); rec.Code != http.StatusCreated {
					t.Fatalf("a job's submission answered %d %q", rec.Code, rec.Body)
				}
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: audit.Actor{Type: audit.CI, ID: uuid.MustParse(bindingID)}, Action: audit.RunReceived, ObjectType: "run", ObjectID: "2", Project: a.alpha, Detail: map[string]any{
					"run": 2, "sha256": sha256Of(run), "provenance": "ci", "view": "full", "status": "read", "binding": "ci",
				}}}
			},
		},
		{
			"DELETE /v1/projects/{project}/trust-bindings/{binding}",
			func() {
				a.ask(http.MethodDelete, "/v1/projects/alpha/trust-bindings/ci", a.admin, "", http.StatusNoContent)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: ada, Action: audit.TrustBindingRemoved, ObjectType: "trust-binding", ObjectID: bindingID, Project: a.alpha, Detail: map[string]any{"binding": "ci", "repositoryId": "74"}}}
			},
		},
		{
			"PUT /v1/projects/{project}/rules",
			func() {
				a.ask(http.MethodPut, "/v1/projects/alpha/rules", a.admin, `{"resolveAfterRuns":3}`, http.StatusOK)
			},
			one(audit.Entry{Actor: ada, Action: audit.RulesChanged, ObjectType: "project", ObjectID: a.alpha.String(), Project: a.alpha, Detail: map[string]any{"resolveAfterRunsTo": 3}}),
		},
		{
			"PUT /v1/projects/{project}/rules",
			func() {
				a.ask(http.MethodPut, "/v1/projects/alpha/rules", a.admin, `{"resolveAfterRuns":null}`, http.StatusOK)
			},
			one(audit.Entry{Actor: ada, Action: audit.RulesChanged, ObjectType: "project", ObjectID: a.alpha.String(), Project: a.alpha, Detail: map[string]any{"resolveAfterRunsFrom": 3}}),
		},
		{
			"PUT /v1/settings/triage",
			func() {
				a.ask(http.MethodPut, "/v1/settings/triage", a.admin, `{"notExploitableDays":180,"suppressionDays":90}`, http.StatusOK)
			},
			one(audit.Entry{Actor: ada, Action: audit.TriageSettingsChanged, ObjectType: "organization", ObjectID: a.Store.Org().String(), Detail: map[string]any{"suppressionDaysFrom": 180, "suppressionDaysTo": 90}}),
		},
		{
			// Before any decision of the person's on the finding, after which their answer would not be blind.
			"POST /v1/projects/{project}/audit-answers",
			func() {
				claim := a.id("select o.id from occurrences o join findings f on f.id = o.finding_id where f.number = 1 limit 1")
				a.ask(http.MethodPost, "/v1/projects/alpha/audit-answers", a.triager, fmt.Sprintf(`{"occurrence":%q,"stage":"blind","answer":"true"}`, claim), http.StatusCreated)
			},
			one(audit.Entry{Actor: tia, Action: audit.LabelAnswered, ObjectType: "finding", ObjectID: "1", Project: a.alpha, Detail: map[string]any{"finding": 1, "stage": "blind"}}),
		},
		{
			"POST /v1/projects/{project}/findings/{finding}/decisions",
			func() {
				a.ask(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", a.triager, `{"axis":"lifecycle","value":"resolved","note":"Fixed in the next release."}`, http.StatusCreated)
			},
			one(audit.Entry{Actor: tia, Action: audit.DecisionRecorded, ObjectType: "finding", ObjectID: "1", Project: a.alpha, Detail: map[string]any{
				"finding": 1, "axis": "lifecycle", "from": "open", "to": "resolved",
			}}),
		},
		{
			"POST /v1/decisions",
			func() {
				a.ask(http.MethodPost, "/v1/decisions", a.triager, `{"axis":"judgement","value":"false","reason":"wrong-claim","items":[{"project":"alpha","finding":1}]}`, http.StatusOK)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: tia, Action: audit.DecisionRecorded, ObjectType: "finding", ObjectID: "1", Project: a.alpha, Detail: map[string]any{
					"finding": 1, "axis": "judgement", "from": "undecided", "to": "false", "reason": "wrong-claim",
					"batch": a.id("select batch from decisions where batch is not null").String(),
				}}}
			},
		},
		{
			"POST /v1/projects/{project}/findings/{finding}/proposals/{proposal}/split",
			func() { a.answer(2, "split") },
			one(audit.Entry{Actor: tia, Action: audit.MatchSplit, ObjectType: "finding", ObjectID: "2", Project: a.alpha, Detail: map[string]any{"finding": 2, "other": 1}}),
		},
		{
			"POST /v1/projects/{project}/findings/{finding}/proposals/{proposal}/confirm",
			func() {
				a.upload("handleUpload")
				a.fresh()
				a.answer(3, "confirm")
			},
			one(audit.Entry{Actor: tia, Action: audit.MatchConfirmed, ObjectType: "finding", ObjectID: "3", Project: a.alpha, Detail: map[string]any{"finding": 3, "other": 2}}),
		},
		{
			"POST /v1/projects/{project}/device-sign-ins",
			func() { a.decideDevice("allow") },
			func() []audit.Entry {
				return []audit.Entry{{Actor: tia, Action: audit.DeviceSignInAllowed, ObjectType: "device-sign-in", Project: a.alpha, ObjectID: a.id("select id from device_logins where state = 'allowed'").String()}}
			},
		},
		{
			"POST /v1/projects/{project}/device-sign-ins",
			func() { a.decideDevice("deny") },
			func() []audit.Entry {
				return []audit.Entry{{Actor: tia, Action: audit.DeviceSignInDenied, ObjectType: "device-sign-in", Project: a.alpha, ObjectID: a.id("select id from device_logins where state = 'denied'").String()}}
			},
		},
		{
			"POST /auth/logout",
			func() {
				out, leaver = a.SignIn("lea", "")
				a.fresh()
				a.ask(http.MethodPost, "/auth/logout", out, "", http.StatusOK)
			},
			func() []audit.Entry {
				return []audit.Entry{{Actor: audit.Actor{Type: audit.Person, ID: leaver.ID}, Action: audit.SessionEnded, ObjectType: "person", ObjectID: leaver.ID.String()}}
			},
		},
	}

	covered := map[string]bool{}
	for _, route := range elsewhere {
		covered[route] = true
	}
	for route := range leavesNone {
		covered[route] = true
	}
	for _, act := range acts {
		covered[act.route] = true
		act.do()
		got, want := a.fresh(), act.want()
		if len(got) != len(want) {
			t.Errorf("%s left %d entries %+v, want %d", act.route, len(got), got, len(want))
			continue
		}
		for i := range want {
			if want[i].Detail == nil {
				want[i].Detail = map[string]any{}
			}
			if !sameEntry(got[i].Entry, want[i]) {
				t.Errorf("%s left the entry\n%+v, want\n%+v", act.route, got[i].Entry, want[i])
			}
		}
	}

	registered := map[string]bool{"GET /auth/callback": true}
	for _, route := range a.Registry.Routes() {
		if route.Method != http.MethodGet && route.Method != http.MethodHead {
			registered[route.Method+" "+route.Pattern] = true
		}
	}
	for route := range registered {
		if !covered[route] {
			t.Errorf("%s writes and is not in this test: give it the entry it leaves, or say why it leaves none", route)
		}
	}
	for route := range covered {
		if !registered[route] {
			t.Errorf("%s is in this test and is no operation that writes", route)
		}
	}
}

// answer is the triager's answer to the one proposal that waits of a finding of alpha's.
func (a *audited) answer(finding int, verb string) {
	a.t.Helper()
	proposal := a.id("select m.id from match_proposals m join findings f on f.id = m.finding_id where f.number = $1 and m.state = 'pending'", finding)
	a.ask(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/proposals/%s/%s", finding, proposal, verb), a.triager, `{}`, http.StatusOK)
}

func (a *audited) decideDevice(decision string) {
	a.t.Helper()
	code := a.startDevice()
	a.ask(http.MethodPost, "/v1/projects/alpha/device-sign-ins", a.triager, fmt.Sprintf(`{"userCode":%q,"decision":%q}`, code, decision), http.StatusOK)
}

// A sign-in through the provider: the first admin is made by the platform, and then the session began, in one transaction.
func TestASignInLeavesItsEntry(t *testing.T) {
	var logs platformtest.LockedBuffer
	s := startSignIn(t, &logs)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	send := func(target string, cookies []*http.Cookie) *http.Response {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cookies {
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp
	}
	signIn := func(path string, session []*http.Cookie) []*http.Cookie {
		t.Helper()
		login := send(s.cfg.PublicURL.String()+path, session)
		callback, err := s.provider.Authorize(nil, login.Header.Get("Location"), "ada")
		if err != nil {
			t.Fatal(err)
		}
		resp := send(callback.String(), login.Cookies())
		if resp.StatusCode != http.StatusFound {
			t.Fatalf("the callback answered %d", resp.StatusCode)
		}
		return resp.Cookies()
	}

	signIn("/auth/login", nil)
	session := signIn("/auth/login", nil)
	signIn("/auth/login?step-up=true", session)

	var ada uuid.UUID
	platformtest.AsOwner(t, s.db, s.deps.Store, func(o platformtest.Owner) { o.Scan([]any{&ada}, "select id from principals where subject = 'ada'") })
	person := audit.Actor{Type: audit.Person, ID: ada}
	// The test provider says of every sign-in that it was of level 1, by a password.
	began := audit.Entry{Actor: person, Action: audit.SessionBegan, ObjectType: "person", ObjectID: ada.String(), Detail: map[string]any{"mode": "oidc", "stepUp": false, "acr": "1", "amr": "pwd"}}
	steppedUp := began
	steppedUp.Detail = map[string]any{"mode": "oidc", "stepUp": true, "acr": "1", "amr": "pwd"}
	want := []audit.Entry{
		{Actor: audit.Actor{Type: audit.Platform}, Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: ada.String(), Detail: map[string]any{"from": "none", "to": "admin", "bootstrap": true}},
		began, began, steppedUp,
	}
	got := trailOf(t, s.deps.Store, 0)
	if len(got) != len(want) {
		t.Fatalf("two sign-ins and a step-up left %+v, want %d entries", got, len(want))
	}
	for i := range want {
		if !sameEntry(got[i].Entry, want[i]) {
			t.Errorf("entry %d is\n%+v, want\n%+v", i+1, got[i].Entry, want[i])
		}
	}
}

// What the provider says of how a person signed in is kept with the sign-in, cut where a provider writes more than an entry holds:
// a claim of theirs is no reason to refuse a person.
func TestASignInKeepsHowThePersonSignedIn(t *testing.T) {
	a := newAudited(t)
	for _, tc := range []struct {
		acr  string
		amr  []string
		want map[string]any
	}{
		{"phr", []string{"pwd", "otp"}, map[string]any{"mode": "oidc", "stepUp": false, "acr": "phr", "amr": "pwd otp"}},
		{strings.Repeat("a", 600), nil, map[string]any{"mode": "oidc", "stepUp": false, "acr": strings.Repeat("a", 512)}},
	} {
		vic := a.vic
		vic.ACR = tc.acr
		if err := a.Sessions.Begin(t.Context(), httptest.NewRecorder(), vic, authn.Arrival{Mode: "oidc", AMR: tc.amr}); err != nil {
			t.Fatal(err)
		}
		if got := a.fresh(); len(got) != 1 || fmt.Sprint(got[0].Detail) != fmt.Sprint(tc.want) {
			t.Errorf("a sign-in with the acr %.8q and the amr %v left %+v, want the detail %v", tc.acr, tc.amr, got, tc.want)
		}
	}
}

func TestALocalSignInLeavesItsEntry(t *testing.T) {
	var logs, console platformtest.LockedBuffer
	st := dbtest.New(t).Store(t)
	cfg := platformtest.LocalConfig()
	cfg.SessionIdle, cfg.SessionMax = time.Hour, 12*time.Hour
	clock := platformtest.NewClock(time.Now())
	s := platformtest.Start(t, cfg, server.Deps{Logger: platformtest.NewLogger(&logs), Store: st, Console: &console, Clock: clock.Now})
	post := func(path, body string, session ...*http.Cookie) []*http.Cookie {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+s.App+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range session {
			req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		}
		req.Header.Set("X-Quorum-Platform", "1")
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("POST %s answered %d", path, resp.StatusCode)
		}
		return resp.Cookies()
	}
	printed := regexp.MustCompile(`with the code (\S+) `)
	signIn := func(session ...*http.Cookie) []*http.Cookie {
		t.Helper()
		codes := printed.FindAllStringSubmatch(console.String(), -1)
		return post("/auth/local", fmt.Sprintf(`{"code":%q}`, codes[len(codes)-1][1]), session...)
	}
	another := func() {
		t.Helper()
		clock.Advance(2 * time.Minute)
		post("/auth/local/code", "")
	}

	signIn()
	another()
	session := signIn()
	another()
	signIn(session...)

	got := trailOf(t, st, 0)
	if len(got) != 4 {
		t.Fatalf("two local sign-ins and one with a session open left %+v, want the role given once and three sessions", got)
	}
	local := audit.Actor{Type: audit.Person, ID: got[1].Actor.ID}
	began := audit.Entry{Actor: local, Action: audit.SessionBegan, ObjectType: "person", ObjectID: local.ID.String(), Detail: map[string]any{"mode": "local", "stepUp": false}}
	steppedUp := began
	steppedUp.Detail = map[string]any{"mode": "local", "stepUp": true}
	for i, want := range []audit.Entry{
		{Actor: audit.Actor{Type: audit.Platform}, Action: audit.MemberRoleChanged, ObjectType: "person", ObjectID: local.ID.String(), Detail: map[string]any{"from": "none", "to": "admin"}},
		began, began, steppedUp,
	} {
		if !sameEntry(got[i].Entry, want) {
			t.Errorf("entry %d is\n%+v, want\n%+v", i+1, got[i].Entry, want)
		}
	}
}

func TestARefusedActLeavesNoEntry(t *testing.T) {
	a := newAudited(t)
	a.upload("handleUpload")
	a.ask(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", a.triager, `{"axis":"judgement","value":"true"}`, http.StatusCreated)
	a.AddProject("closed")
	a.ask(http.MethodPost, "/v1/projects/closed/archive", a.admin, "", http.StatusOK)
	a.fresh()

	for _, refused := range []struct {
		method, target, body string
		cookie               *http.Cookie
		status               int
	}{
		{http.MethodPut, "/v1/admin/members/" + a.ada.ID.String(), `{"role":"viewer"}`, a.admin, http.StatusConflict},
		{http.MethodPut, "/v1/admin/members/" + a.vic.ID.String(), `{"role":"admin"}`, a.triager, http.StatusForbidden},
		{http.MethodPost, "/v1/projects", `{"slug":"alpha","name":"Alpha","repository":"https://github.com/example/alpha"}`, a.admin, http.StatusConflict},
		{http.MethodPatch, "/v1/projects/closed", `{"name":"Closed"}`, a.admin, http.StatusConflict},
		{http.MethodPut, "/v1/projects/closed/members/" + a.vic.ID.String(), `{"role":"viewer"}`, a.admin, http.StatusConflict},
		{http.MethodPost, "/v1/projects/alpha/findings/1/decisions", `{"axis":"judgement","value":"true"}`, a.triager, http.StatusConflict},
		{http.MethodPost, "/v1/projects/alpha/runs", `{"hello":"world"}`, a.triager, http.StatusUnprocessableEntity},
		{http.MethodPost, "/v1/projects/closed/runs", resultOf(t, 1, "handleUpload", "00000000000000bb:1"), a.triager, http.StatusConflict},
		{http.MethodPost, "/v1/projects/alpha/device-sign-ins", `{"userCode":"BBBB-BBBB","decision":"allow"}`, a.triager, http.StatusNotFound},
	} {
		a.ask(refused.method, refused.target, refused.cookie, refused.body, refused.status)
		if got := a.fresh(); len(got) != 0 {
			t.Errorf("%s %s was refused %d and left %+v, want no entry", refused.method, refused.target, refused.status, got)
		}
	}
}

// Asking for what is so already is no act: the trail says what changed.
func TestAnActThatChangesNothingLeavesNoEntry(t *testing.T) {
	a := newAudited(t)
	result := a.upload("handleUpload")
	vic := a.vic.ID.String()
	for _, again := range []struct {
		method, target, body string
		status               int
	}{
		{http.MethodPut, "/v1/admin/members/" + vic, `{"role":"viewer"}`, http.StatusOK},
		{http.MethodPost, "/v1/teams", `{"slug":"review","name":"Review"}`, http.StatusCreated},
		{http.MethodPut, "/v1/teams/review/members/" + vic, "", http.StatusNoContent},
		{http.MethodPut, "/v1/projects/alpha/teams/review", `{"role":"viewer"}`, http.StatusNoContent},
		{http.MethodPut, "/v1/projects/alpha/members/" + vic, `{"role":"viewer"}`, http.StatusNoContent},
		{http.MethodPut, "/v1/projects/alpha/rules", `{"resolveAfterRuns":3}`, http.StatusOK},
		{http.MethodPut, "/v1/settings/triage", `{"notExploitableDays":30,"suppressionDays":30}`, http.StatusOK},
		{http.MethodPatch, "/v1/projects/alpha", `{"name":"Alpha one"}`, http.StatusOK},
	} {
		a.ask(again.method, again.target, a.admin, again.body, again.status)
		if got := a.fresh(); len(got) == 0 {
			t.Errorf("%s %s left no entry the first time", again.method, again.target)
		}
		if again.target == "/v1/teams" {
			continue
		}
		a.ask(again.method, again.target, a.admin, again.body, again.status)
		if got := a.fresh(); len(got) != 0 {
			t.Errorf("%s %s changed nothing the second time and left %+v", again.method, again.target, got)
		}
	}
	for _, nothing := range []struct {
		method, target, body string
		status               int
	}{
		{http.MethodPatch, "/v1/teams/review", `{"name":"Review"}`, http.StatusOK},
		{http.MethodDelete, "/v1/teams/review/members/" + a.tia.ID.String(), "", http.StatusNoContent},
		{http.MethodPost, "/v1/projects/alpha/restore", "", http.StatusOK},
		{http.MethodPost, "/v1/projects/alpha/runs", result, http.StatusOK},
	} {
		a.ask(nothing.method, nothing.target, a.admin, nothing.body, nothing.status)
		if got := a.fresh(); len(got) != 0 {
			t.Errorf("%s %s changed nothing and left %+v", nothing.method, nothing.target, got)
		}
	}
	a.ask(http.MethodPost, "/v1/projects/alpha/archive", a.admin, "", http.StatusOK)
	a.fresh()
	a.ask(http.MethodPost, "/v1/projects/alpha/archive", a.admin, "", http.StatusOK)
	if got := a.fresh(); len(got) != 0 {
		t.Errorf("archiving an archived project left %+v", got)
	}
}

// Nothing is done that the trail does not hold: an act whose entry cannot be written is undone.
func TestAnActWhoseEntryFailsIsUndone(t *testing.T) {
	a := newAudited(t)
	a.upload("handleUpload")
	a.fresh()
	a.AsOwner(func(o platformtest.Owner) {
		o.Exec(`create function refuse() returns trigger language plpgsql as $$ begin raise exception 'the trail takes no entry'; end $$`)
		o.Exec(`create trigger refuse before insert on audit_entries for each row execute function refuse()`)
	})

	a.ask(http.MethodPut, "/v1/admin/members/"+a.vic.ID.String(), a.admin, `{"role":"admin"}`, http.StatusInternalServerError)
	a.ask(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", a.triager, `{"axis":"judgement","value":"true"}`, http.StatusInternalServerError)
	a.ask(http.MethodPost, "/v1/projects/alpha/runs", a.triager, resultOf(t, 9, "handleUpload", "00000000000000cc:1"), http.StatusInternalServerError)

	for what, query := range map[string]string{
		"a role":   "select count(*) from memberships m join principals p on p.id = m.subject_id where p.subject = 'vic'",
		"decision": "select count(*) from decisions",
		"run":      "select count(*) - 1 from runs",
	} {
		if n := a.count(query); n != 0 {
			t.Errorf("%d %s stayed after its entry failed, want none", n, what)
		}
	}
}

func TestABatchLeavesAnEntryForEachDecision(t *testing.T) {
	a := newAudited(t)
	a.upload("handleUpload")
	a.upload("readToken")
	a.fresh()

	rec := a.ask(http.MethodPost, "/v1/decisions", a.triager,
		`{"axis":"judgement","value":"true","items":[{"project":"alpha","finding":1},{"project":"alpha","finding":9},{"project":"alpha","finding":2}]}`, http.StatusOK)

	var made struct{ Batch string }
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	got := a.fresh()
	if len(got) != 2 {
		t.Fatalf("a batch that recorded two decisions left %+v, want two entries", got)
	}
	for i, finding := range []string{"1", "2"} {
		if got[i].Action != audit.DecisionRecorded || got[i].ObjectID != finding || got[i].Detail["batch"] != made.Batch {
			t.Errorf("entry %d is %+v, want finding %s and the batch %s", i, got[i].Entry, finding, made.Batch)
		}
	}
}

// What a rule does when a run is read is one entry, after the run's, with how many findings it decided: each has its decision.
func TestARulesDecisionsAreOneEntry(t *testing.T) {
	a := newAudited(t)
	a.upload("handleUpload")
	a.upload("readToken")
	for finding := 1; finding <= 2; finding++ {
		a.ask(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), a.triager,
			`{"axis":"suppression","value":"suppressed","recheck":"file"}`, http.StatusCreated)
	}
	a.fresh()

	a.upload("another")

	got := a.fresh()
	if len(got) != 2 || got[0].Action != audit.RunReceived {
		t.Fatalf("the run left %+v, want its own entry and the rules'", got)
	}
	want := audit.Entry{Actor: audit.Actor{Type: audit.Rule}, Action: audit.RulesApplied, ObjectType: "run", ObjectID: "3", Project: a.alpha,
		Detail: map[string]any{"run": 3, "resolved": 0, "reopened": 0, "unsuppressed": 2}}
	if !sameEntry(got[1].Entry, want) {
		t.Errorf("the rules left\n%+v, want\n%+v", got[1].Entry, want)
	}
}

// Every act takes the end of the trail last, after the rows it holds, so that no two wait for each other.
func TestActsThatLockRowsNeverDeadlockOnTheChain(t *testing.T) {
	const each = 20
	a := newAudited(t)
	a.upload("handleUpload")
	before := len(trailOf(t, a.Store, 0))
	results := make([]string, each)
	for i := range results {
		results[i] = resultOf(t, 5000+i, "handleUpload", fmt.Sprintf("%016x:1", 5000+i))
	}

	var all sync.WaitGroup
	answered := make(chan string, 5*each)
	send := func(method, target string, cookie *http.Cookie, body string) {
		all.Go(func() {
			if rec := a.Do(method, target, cookie, body); rec.Code >= http.StatusInternalServerError {
				answered <- fmt.Sprintf("%s %s answered %d %s", method, target, rec.Code, rec.Body)
			}
		})
	}
	for i := range each {
		verb, role, runs := "archive", "viewer", 2+i%2
		if i%2 == 1 {
			verb, role = "restore", "none"
		}
		send(http.MethodPost, "/v1/projects/alpha/"+verb, a.admin, "")
		send(http.MethodPost, "/v1/projects/alpha/runs", a.triager, results[i])
		send(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", a.triager, `{"axis":"lifecycle","value":"resolved"}`)
		send(http.MethodPut, "/v1/projects/alpha/members/"+a.vic.ID.String(), a.admin, fmt.Sprintf(`{"role":%q}`, role))
		send(http.MethodPut, "/v1/projects/alpha/rules", a.admin, fmt.Sprintf(`{"resolveAfterRuns":%d}`, runs))
	}
	all.Wait()
	close(answered)

	for failure := range answered {
		t.Error(failure)
	}
	if strings.Contains(a.Logs.String(), "deadlock") {
		t.Errorf("an act met a deadlock:\n%s", a.Logs.String())
	}
	trail := trailOf(t, a.Store, 0)
	if len(trail) <= before {
		t.Fatalf("%d entries after %d acts at once, want more than the %d before", len(trail), 5*each, before)
	}
	for i, entry := range trail {
		if entry.Seq != int64(i+1) {
			t.Fatalf("entry %d is numbered %d", i+1, entry.Seq)
		}
	}
}

// What a person or a model wrote, a name and a secret have no key to go in: each is planted in an act that keeps it, and looked
// for in every column of the trail.
func TestNoEntryHoldsATokenANoteOrAClaim(t *testing.T) {
	a := newAudited(t)
	a.ask(http.MethodPut, "/v1/projects/alpha/trust-bindings/ci", a.admin, binding, http.StatusCreated)
	token := a.submitToken(a.id("select id from trust_bindings"))
	result := strings.Replace(resultOf(t, 1, "plantedFunction", "00000000000000dd:1"), `"summary":"`, `"summary":"planted-claim `, 1)
	if rec := a.DoWith(http.MethodPost, "/v1/projects/alpha/runs", nil, result, http.Header{"Authorization": {"Bearer " + token}}); rec.Code != http.StatusCreated {
		t.Fatalf("the submission answered %d %q", rec.Code, rec.Body)
	}
	a.ask(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", a.triager,
		`{"axis":"judgement","value":"false","reason":"checked-elsewhere","locations":["src/planted-location.ts:4-9"],"note":"planted-note"}`, http.StatusCreated)
	a.ask(http.MethodPost, "/v1/teams", a.admin, `{"slug":"review","name":"planted-team-name"}`, http.StatusCreated)
	a.ask(http.MethodPatch, "/v1/projects/alpha", a.admin, `{"name":"planted-project-name"}`, http.StatusOK)
	code := a.startDevice()
	a.ask(http.MethodPost, "/v1/projects/alpha/device-sign-ins", a.triager, fmt.Sprintf(`{"userCode":%q,"decision":"allow"}`, code), http.StatusOK)

	var trail string
	a.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&trail}, "select string_agg(e::text, chr(10)) from audit_entries e")
	})
	if !strings.Contains(trail, "checked-elsewhere") || !strings.Contains(trail, "run.received") {
		t.Fatalf("the trail does not hold the acts this looks through:\n%s", trail)
	}
	for what, planted := range map[string]string{
		"a claim": "planted-claim", "a note": "planted-note", "a location": "planted-location", "a function's name": "plantedFunction",
		"a team's name": "planted-team-name", "a project's name": "planted-project-name", "a submit token": token,
		"a user code": code, "a user code with no dash": strings.ReplaceAll(code, "-", ""), "a session": a.triager.Value,
		"a person's name": a.tia.Name, "a repository": "example/project",
	} {
		if strings.Contains(trail, planted) {
			t.Errorf("the trail holds %s, %q", what, planted)
		}
	}
}

// The check nobody asks for: the server reads the chain when it starts and each day after, whatever the number of its replicas,
// and says a broken one in the log and in its metrics, on every replica.
func TestAlteringOneEntryFailsTheScheduledCheck(t *testing.T) {
	d := dbtest.New(t)
	st := d.Store(t)
	p := &platformtest.Platform{T: t, DB: d, Store: st}
	err := st.WithOrg(t.Context(), func(q *db.Queries) error {
		for range 50 {
			e := audit.Entry{Actor: audit.Actor{Type: audit.Platform}, Action: audit.TeamCreated, ObjectType: audit.ObjectTeam, ObjectID: uuid.NewString(), Detail: map[string]any{"team": "payments"}}
			if err := audit.Append(t.Context(), q, time.Now(), e); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var now atomic.Int64
	now.Store(time.Now().Unix())
	clock := func() time.Time { return time.Unix(now.Load(), 0) }
	type replica struct {
		logs    platformtest.LockedBuffer
		running *platformtest.Running
	}
	replicas := []*replica{{}, {}}
	for _, r := range replicas {
		r.running = platformtest.Start(t, platformtest.LocalConfig(), server.Deps{
			Logger: platformtest.NewLogger(&r.logs), Store: d.Store(t), Console: &platformtest.LockedBuffer{},
			Clock: clock, HousekeepEvery: 20 * time.Millisecond,
		})
	}
	// says waits for the gauges of both replicas to say what the check of now found.
	says := func(broken int) {
		t.Helper()
		for _, r := range replicas {
			platformtest.WaitFor(t, func() bool {
				_, body := get(t, "http://"+r.running.Internal+"/metrics")
				return strings.Contains(body, fmt.Sprintf("\nquorum_platform_audit_chain_broken %d\n", broken)) &&
					strings.Contains(body, fmt.Sprintf("\nquorum_platform_audit_checked_timestamp_seconds %s\n", strconv.FormatFloat(float64(now.Load()), 'g', -1, 64)))
			})
		}
	}
	const message = "the audit trail's chain is broken"
	logged := func() (n int) {
		for _, r := range replicas {
			n += strings.Count(r.logs.String(), message)
		}
		return n
	}

	says(0)
	if logged() != 0 {
		t.Errorf("a chain that holds was said broken: %s%s", replicas[0].logs.String(), replicas[1].logs.String())
	}

	p.AsOwner(func(o platformtest.Owner) {
		o.Exec("create table kept as select * from audit_entries where seq = 20")
		o.Exec(`update audit_entries set detail = '{"team": "platform"}' where seq = 20`)
	})
	now.Add(int64(24 * time.Hour / time.Second))
	says(1)
	if n := logged(); n != 1 {
		t.Errorf("the broken chain is said %d times in the logs of the two replicas, want once, by the one that checked", n)
	}
	for _, r := range replicas {
		for line := range strings.Lines(r.logs.String()) {
			if !strings.Contains(line, message) {
				continue
			}
			var record map[string]any
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				t.Fatal(err)
			}
			if record["level"] != "ERROR" || record["entry"] != float64(20) || record["why"] != "changed" {
				t.Errorf("the log says %v, want an error that names the entry 20, changed", record)
			}
		}
	}

	p.AsOwner(func(o platformtest.Owner) {
		o.Exec("update audit_entries set detail = kept.detail from kept where audit_entries.seq = kept.seq")
	})
	now.Add(int64(24 * time.Hour / time.Second))
	says(0)

	var checks int
	p.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&checks}, "select count(*) from audit_checks") })
	if checks != 3 {
		t.Errorf("two replicas over three days kept %d checks, want one a day", checks)
	}
}

package auditlog_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/auditlog"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

var at = time.Date(2026, 12, 23, 9, 30, 0, 123456000, time.UTC)

// env is a platform with an admin, and a trail that starts empty: what signing them in recorded is taken away.
type env struct {
	*platformtest.Platform
	t      *testing.T
	cookie *http.Cookie
	ada    authn.Principal
}

func newEnv(t *testing.T) *env {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{})
	e := &env{Platform: p, t: t}
	e.cookie, e.ada = p.SignIn("ada", authz.Admin)
	e.AsOwner(func(o platformtest.Owner) { o.Exec("delete from audit_entries") })
	return e
}

func (e *env) record(entries ...audit.Entry) {
	e.t.Helper()
	err := e.Store.WithOrg(e.t.Context(), func(q *db.Queries) error {
		for _, entry := range entries {
			if err := audit.Append(e.t.Context(), q, at, entry); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
}

// page reads the trail with a query, where a field the type does not name is one the document does not promise.
func (e *env) page(query url.Values) (page auditlog.AuditPage) {
	e.t.Helper()
	rec := e.Do(http.MethodGet, "/v1/audit?"+query.Encode(), e.cookie, "")
	if rec.Code != http.StatusOK {
		e.t.Fatalf("the trail with %v answered %d %q", query, rec.Code, rec.Body)
	}
	decoder := json.NewDecoder(strings.NewReader(rec.Body.String()))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&page); err != nil {
		e.t.Fatalf("body %q is not what the document promises: %v", rec.Body, err)
	}
	return page
}

func numbers(page auditlog.AuditPage) (seqs []int64) {
	for _, entry := range page.Entries {
		seqs = append(seqs, entry.Seq)
	}
	return seqs
}

func (e *env) signedOut() audit.Entry {
	return audit.Entry{Actor: e.ada.Actor(), Action: audit.SessionEnded, ObjectType: audit.ObjectPerson, ObjectID: e.ada.ID.String()}
}

// The pages hold every entry once, newest first, while others are added between one page and the next.
func TestThePagesNeitherRepeatNorSkipAnEntry(t *testing.T) {
	e := newEnv(t)
	e.record(slices.Repeat([]audit.Entry{e.signedOut()}, 120)...)

	var read []int64
	query := url.Values{}
	for pages := 1; ; pages++ {
		page := e.page(query)
		read = append(read, numbers(page)...)
		if page.Next == "" {
			if pages != 3 {
				t.Errorf("120 entries were read in %d pages, want 3", pages)
			}
			break
		}
		if len(page.Entries) != 50 {
			t.Errorf("a page that is not the last holds %d entries, want 50", len(page.Entries))
		}
		query.Set("cursor", page.Next)
		e.record(e.signedOut(), e.signedOut())
	}

	want := make([]int64, 120)
	for i := range want {
		want[i] = int64(120 - i)
	}
	if !slices.Equal(read, want) {
		t.Errorf("the pages hold %v, want 120 down to 1", read)
	}
}

func TestTheTrailIsFiltered(t *testing.T) {
	e := newEnv(t)
	alpha, beta := e.AddProject("alpha"), e.AddProject("beta")
	_, bob := e.SignIn("bob", "")
	e.AsOwner(func(o platformtest.Owner) { o.Exec("delete from audit_entries") })
	team := uuid.New()
	e.record(
		e.signedOut(), // 1
		audit.Entry{Actor: bob.Actor(), Action: audit.SessionEnded, ObjectType: audit.ObjectPerson, ObjectID: bob.ID.String()},                                                                                   // 2
		audit.Entry{Actor: e.ada.Actor(), Action: audit.TeamCreated, ObjectType: audit.ObjectTeam, ObjectID: team.String(), Detail: map[string]any{"team": "payments"}},                                          // 3
		audit.Entry{Actor: e.ada.Actor(), Action: audit.TeamMemberAdded, ObjectType: audit.ObjectTeam, ObjectID: team.String(), Detail: map[string]any{"team": "payments", "person": bob.ID.String()}},           // 4
		audit.Entry{Actor: e.ada.Actor(), Action: audit.MemberRoleChanged, ObjectType: audit.ObjectPerson, ObjectID: bob.ID.String(), Detail: map[string]any{"from": "none", "to": "viewer"}},                    // 5
		audit.Entry{Actor: e.ada.Actor(), Action: audit.ProjectArchived, ObjectType: audit.ObjectProject, ObjectID: alpha.String(), Project: alpha, Detail: map[string]any{"slug": "alpha"}},                     // 6
		audit.Entry{Actor: e.ada.Actor(), Action: audit.ProjectRestored, ObjectType: audit.ObjectProject, ObjectID: alpha.String(), Project: alpha, Detail: map[string]any{"slug": "alpha"}},                     // 7
		audit.Entry{Actor: bob.Actor(), Action: audit.DecisionRecorded, ObjectType: audit.ObjectFinding, ObjectID: "3", Project: beta, Detail: map[string]any{"finding": 3, "axis": "judgement", "to": "false"}}, // 8
	)

	for _, tc := range []struct {
		query string
		want  []int64
	}{
		{"", []int64{8, 7, 6, 5, 4, 3, 2, 1}},
		{"action=project.archived", []int64{6}},
		{"action=project", []int64{7, 6}},
		{"action=team", []int64{4, 3}},
		{"action=session", []int64{2, 1}},
		{"action=match", nil},
		// Several at once, an action and a kind, one of them said twice.
		{"action=team,member.role-changed,team", []int64{5, 4, 3}},
		{"project=alpha", []int64{7, 6}},
		{"project=beta", []int64{8}},
		{"project=gamma", nil},
		{"project=alpha&action=project.restored", []int64{7}},
		// What a person did, and what was done to them.
		{"person=" + bob.ID.String(), []int64{8, 5, 4, 2}},
		{"person=" + bob.ID.String() + "&action=decision", []int64{8}},
		{"person=" + uuid.NewString(), nil},
	} {
		query, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		if got := numbers(e.page(query)); !slices.Equal(got, tc.want) {
			t.Errorf("?%s lists %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestARequestTheTrailDoesNotUnderstandIsRefused(t *testing.T) {
	e := newEnv(t)
	for query, names := range map[string]string{
		"cursor=x":        "cursor",
		"cursor=MA":       "cursor", // 0
		"cursor=LTE":      "cursor", // -1
		"cursor=MDE":      "cursor", // 01
		"action=nonsense": "action",
		"action=project.": "action",
		"action=pro":      "action",
		"action=team,pro": "action",
		"action=team,":    "action",
		"person=bob":      "person",
		"project=A%20B":   "project",
	} {
		rec := e.Do(http.MethodGet, "/v1/audit?"+query, e.cookie, "")
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" || !strings.Contains(fmt.Sprint(problem["title"], problem["detail"], problem["errors"]), names) {
			t.Errorf("?%s answered %d %v, want 422 request.invalid that names %s", query, rec.Code, problem, names)
		}
	}
}

// The trail is the organization's: a role on one project, however high, does not open it.
func TestOnlyAnAdminOfTheOrganizationReadsTheTrail(t *testing.T) {
	e := newEnv(t)
	e.AddProject("alpha")
	for name, cookie := range map[string]*http.Cookie{
		"a triager":            first(e.SignIn("tia", authz.Triager)),
		"a viewer":             first(e.SignIn("vic", authz.Viewer)),
		"an admin of alpha":    first(e.SignInOn("pat", authz.Admin, "alpha")),
		"a person with no one": first(e.SignIn("nob", "")),
	} {
		rec := e.Do(http.MethodGet, "/v1/audit", cookie, "")
		if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusForbidden || problem["code"] != "authz.denied" {
			t.Errorf("%s was answered %d %v, want 403", name, rec.Code, problem)
		}
	}
}

func first(cookie *http.Cookie, _ authn.Principal) *http.Cookie { return cookie }

// The trail holds ids, and the page the names those ids have now.
func TestAnEntryIsShownWithTheNamesOfToday(t *testing.T) {
	e := newEnv(t)
	alpha := e.AddProject("alpha")
	_, bob := e.SignIn("bob", "")
	var team uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("delete from audit_entries")
		o.Scan([]any{&team}, "insert into teams (org_id, slug, name) values (app_org(), 'payments', 'Payments') returning id")
		o.Exec("update projects set name = 'Alpha' where id = $1", alpha)
	})
	gone, binding := uuid.New(), uuid.New()
	e.record(
		audit.Entry{Actor: e.ada.Actor(), Action: audit.TeamMemberAdded, ObjectType: audit.ObjectTeam, ObjectID: team.String(), Detail: map[string]any{"team": "payments", "person": bob.ID.String()}},
		audit.Entry{Actor: e.ada.Actor(), Action: audit.TeamDeleted, ObjectType: audit.ObjectTeam, ObjectID: gone.String(), Detail: map[string]any{"team": "ledger", "people": 2, "projects": 0}},
		audit.Entry{Actor: bob.Actor(), Action: audit.MemberRoleChanged, ObjectType: audit.ObjectPerson, ObjectID: e.ada.ID.String(), Detail: map[string]any{"from": "admin", "to": "none"}},
		audit.Entry{Actor: audit.Actor{Type: audit.CI, ID: binding}, Action: audit.RunReceived, ObjectType: audit.ObjectRun, ObjectID: "12", Project: alpha, Detail: map[string]any{"run": 12, "binding": "main"}},
		audit.Entry{Actor: audit.Actor{Type: audit.Rule}, Action: audit.RulesApplied, ObjectType: audit.ObjectRun, ObjectID: "12", Project: alpha, Detail: map[string]any{"run": 12, "resolved": 3}},
	)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update principals set name = 'Bob the renamed' where id = $1", bob.ID)
		o.Exec("update principals set name = '' where id = $1", e.ada.ID)
	})

	read := e.page(nil).Entries

	ada := auditlog.AuditSubject{Type: "person", ID: e.ada.ID.String(), Name: "ada", IssuerHost: e.IssuerHost}
	renamed := auditlog.AuditSubject{Type: "person", ID: bob.ID.String(), Name: "Bob the renamed", IssuerHost: e.IssuerHost}
	project := &auditlog.AuditProject{ID: alpha, Slug: "alpha", Name: "Alpha"}
	run := auditlog.AuditSubject{Type: "run", ID: "12"}
	for i, want := range []struct {
		actor, object auditlog.AuditSubject
		person        *auditlog.AuditSubject
		project       *auditlog.AuditProject
		detail        string
	}{
		{actor: auditlog.AuditSubject{Type: "rule"}, object: run, project: project, detail: "map[resolved:3 run:12]"},
		{actor: auditlog.AuditSubject{Type: "ci", ID: binding.String(), Name: "main"}, object: run, project: project, detail: "map[binding:main run:12]"},
		{actor: renamed, object: ada, detail: "map[from:admin to:none]"},
		// A team that was deleted has no name left, and its slug is in what the entry says.
		{actor: ada, object: auditlog.AuditSubject{Type: "team", ID: gone.String()}, detail: "map[people:2 projects:0 team:ledger]"},
		{actor: ada, object: auditlog.AuditSubject{Type: "team", ID: team.String(), Name: "Payments"}, person: &renamed, detail: "map[person:" + bob.ID.String() + " team:payments]"},
	} {
		got := read[i]
		if got.Seq != int64(5-i) || !got.At.Equal(at) || len(got.Hash) != 64 {
			t.Errorf("entry %d is %d at %v with the hash %q", 5-i, got.Seq, got.At, got.Hash)
		}
		if got.Actor != want.actor || got.Object != want.object || fmt.Sprint(got.Detail) != want.detail {
			t.Errorf("entry %d is by %+v on %+v with %v,\nwant by %+v on %+v with %s", got.Seq, got.Actor, got.Object, got.Detail, want.actor, want.object, want.detail)
		}
		if (got.Person == nil) != (want.person == nil) || (got.Person != nil && *got.Person != *want.person) {
			t.Errorf("entry %d names the person %+v, want %+v", got.Seq, got.Person, want.person)
		}
		if (got.Project == nil) != (want.project == nil) || (got.Project != nil && *got.Project != *want.project) {
			t.Errorf("entry %d is on the project %+v, want %+v", got.Seq, got.Project, want.project)
		}
	}
}

// What the last check found is on every page, and an entry that was altered past reading does not take the page with it.
func TestThePageSaysWhatTheLastCheckFound(t *testing.T) {
	e := newEnv(t)
	e.record(e.signedOut(), e.signedOut(), e.signedOut())
	if check := e.page(nil).Check; check != nil {
		t.Errorf("before the first check, the page says %+v, want nothing", check)
	}

	check := func(at time.Time) {
		t.Helper()
		if _, made, err := audit.CheckChain(t.Context(), e.Store, at); err != nil || !made {
			t.Fatalf("no check was made: %v", err)
		}
	}
	check(at)
	if check := e.page(nil).Check; check == nil || *check != (audit.ChainCheck{At: at, Entries: 3, Holds: true}) {
		t.Errorf("the page says %+v, want 3 entries that hold", check)
	}

	e.AsOwner(func(o platformtest.Owner) { o.Exec("update audit_entries set detail = '[1]' where seq = 2") })
	check(at.Add(24 * time.Hour))
	page := e.page(nil)
	if page.Check == nil || *page.Check != (audit.ChainCheck{At: at.Add(24 * time.Hour), Entries: 1, BrokenAt: 2, Why: "changed"}) {
		t.Errorf("the page says %+v, want the entry 2 changed", page.Check)
	}
	if got := numbers(page); !slices.Equal(got, []int64{3, 2, 1}) || len(page.Entries[1].Detail) != 0 {
		t.Errorf("the page holds %v, want the three entries, the altered one with no detail", page.Entries)
	}
}

// Who draws the trail learns of an action from the document, so that one added here with no words there is seen.
func TestTheDocumentListsEveryAction(t *testing.T) {
	p := platformtest.New(t, platformtest.Options{})
	var listed []string
	for _, action := range p.API.OpenAPI().Components.Schemas.Map()["AuditEntry"].Properties["action"].Enum {
		listed = append(listed, fmt.Sprint(action))
	}
	var want []string
	for _, action := range slices.Sorted(maps.Keys(audit.Details)) {
		want = append(want, string(action))
	}
	if !slices.Equal(listed, want) {
		t.Errorf("the document lists the actions %v, want %v", listed, want)
	}
}

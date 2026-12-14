package triage_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

// env is a platform with one project, and a person for each role that reads, uploads or decides.
type env struct {
	*platformtest.Platform
	admin, triager, viewer *http.Cookie
	// person is the triager, and boss the admin, as the platform knows them.
	person, boss authn.Principal
}

func newEnv(t *testing.T, opts platformtest.Options) *env {
	t.Helper()
	p := platformtest.New(t, opts)
	p.AddProject("alpha")
	e := &env{Platform: p}
	e.admin, e.boss = p.SignIn("ada", authz.Admin)
	e.triager, e.person = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

// minimal is the result of the fixtures that holds one kept finding of 3 votes.
func minimal(t *testing.T) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", "minimal.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func encode(t testing.TB, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// findingsOf is a result that holds n kept findings, each of the fingerprint and the id its number gives it.
func findingsOf(t *testing.T, n int) []byte {
	t.Helper()
	doc := minimal(t)
	first, _ := doc["kept"].([]any)[0].(map[string]any)
	kept := make([]any, n)
	for i := range kept {
		var verdict map[string]any
		if err := json.Unmarshal(encode(t, first), &verdict); err != nil {
			t.Fatal(err)
		}
		verdict["fingerprint"] = fmt.Sprintf("%016x:1", i+1)
		verdict["id"] = fmt.Sprintf("%012x", i+1)
		kept[i] = verdict
	}
	doc["kept"] = kept
	return encode(t, doc)
}

// upload sends a result to the project as a triager does, and fails the test unless it is read.
func (e *env) upload(body []byte) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
	}
}

// decide sends a decision on a finding of the project as the person of the cookie does.
func (e *env) decide(cookie *http.Cookie, finding int, body map[string]any) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), cookie, string(encode(e.T, body)))
}

// decision is what the API answers a decision with.
type decision struct {
	ID           uuid.UUID             `json:"id"`
	Axis         string                `json:"axis"`
	Value        string                `json:"value"`
	Reason       string                `json:"reason"`
	Locations    []string              `json:"locations"`
	Note         string                `json:"note"`
	Decider      struct{ Name string } `json:"decider"`
	CreatedAt    time.Time             `json:"createdAt"`
	ExpiresAt    *time.Time            `json:"expiresAt"`
	Supersedes   *uuid.UUID            `json:"supersedes"`
	SupersededBy *uuid.UUID            `json:"supersededBy"`
	Recheck      string                `json:"recheck"`
	DeciderType  string                `json:"deciderType"`
	Run          int                   `json:"run"`
	Batch        *struct {
		ID   uuid.UUID `json:"id"`
		Size int       `json:"size"`
	} `json:"batch"`
}

func decoded[T any](t testing.TB, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return out
}

// recorded decides and fails the test unless the decision is recorded, 201.
func (e *env) recorded(finding int, body map[string]any) decision {
	e.T.Helper()
	rec := e.decide(e.triager, finding, body)
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision %v answered %d %q", body, rec.Code, rec.Body)
	}
	return decoded[decision](e.T, rec)
}

func places(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("src/file%d.ts:%d-%d", i, i+1, i+4)
	}
	return out
}

func TestAJudgementNeedsItsReasonAndCheckedElsewhereItsLocations(t *testing.T) {
	notExploitableReasons := "reason: not-exploitable needs not-in-execute-path, not-controllable or mitigated"
	mustLocate := "locations: checked-elsewhere needs 1 to 16, each path:start-end"
	rows := []struct {
		name string
		body map[string]any
		// words is the title of the decision.invalid the decision is refused with, empty for a decision that is recorded.
		words string
	}{
		{"true", map[string]any{"axis": "judgement", "value": "true"}, ""},
		{"undecided", map[string]any{"axis": "judgement", "value": "undecided"}, ""},
		{"false, a wrong claim", map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim"}, ""},
		{"false, checked elsewhere in one place", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": places(1)}, ""},
		{"false, checked elsewhere in 16 places", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": places(16)}, ""},
		{"not exploitable, not in the execute path", map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "not-in-execute-path"}, ""},
		{"not exploitable, not controllable", map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "not-controllable"}, ""},
		{"not exploitable, mitigated, with a note", map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "note": "The gateway rejects it."}, ""},
		{"a note of 2,000 code points", map[string]any{"axis": "judgement", "value": "true", "note": strings.Repeat("é", 2000)}, ""},
		{"resolved", map[string]any{"axis": "lifecycle", "value": "resolved"}, ""},
		{"open", map[string]any{"axis": "lifecycle", "value": "open"}, ""},

		{"false with no reason", map[string]any{"axis": "judgement", "value": "false"}, "reason: false needs wrong-claim or checked-elsewhere"},
		{"false for a reason of no judgement", map[string]any{"axis": "judgement", "value": "false", "reason": "mitigated"}, "reason: false needs wrong-claim or checked-elsewhere"},
		{"checked elsewhere with no location", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere"}, mustLocate},
		{"checked elsewhere with an empty list", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{}}, mustLocate},
		{"checked elsewhere with 17 locations", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": places(17)}, mustLocate},
		{"checked elsewhere with a range that runs backward", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"a.ts:9-3"}}, mustLocate},
		{"checked elsewhere with a place that has no range", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"a.ts"}}, mustLocate},
		{"checked elsewhere with a range from line 0", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"a.ts:0-3"}}, mustLocate},
		{"checked elsewhere with a control character in a place", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"a\n.ts:1-3"}}, mustLocate},
		{"checked elsewhere with a place of more than 1,024 bytes", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{strings.Repeat("a", 1100) + ".ts:1-3"}}, mustLocate},
		{"locations beside another reason", map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "locations": places(1)}, "locations: only checked-elsewhere takes places"},
		{"not exploitable with a false judgement's reason", map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "wrong-claim"}, notExploitableReasons},
		{"not exploitable with no reason", map[string]any{"axis": "judgement", "value": "not-exploitable"}, notExploitableReasons},
		{"true with a reason", map[string]any{"axis": "judgement", "value": "true", "reason": "wrong-claim"}, "reason: true takes none"},
		{"undecided with a reason", map[string]any{"axis": "judgement", "value": "undecided", "reason": "mitigated"}, "reason: undecided takes none"},
		{"a lifecycle decision with a reason", map[string]any{"axis": "lifecycle", "value": "resolved", "reason": "mitigated"}, "reason: a lifecycle decision takes none"},
		{"a note of 2,001 code points", map[string]any{"axis": "judgement", "value": "true", "note": strings.Repeat("é", 2001)}, "note: at most 2000 characters"},
		{"a note that holds U+0000", map[string]any{"axis": "judgement", "value": "true", "note": "a" + string(rune(0)) + "b"}, "note: it may not hold U+0000"},
		{"a place that holds U+0000", map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"a" + string(rune(0)) + ".ts:1-3"}}, mustLocate},
		{"a reason that holds U+0000", map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim" + string(rune(0))}, "reason: false needs wrong-claim or checked-elsewhere"},
		{"a value that holds U+0000", map[string]any{"axis": "judgement", "value": "true" + string(rune(0))}, "value: the judgement is undecided, true, false or not-exploitable"},
		{"an axis that holds U+0000", map[string]any{"axis": "judgement" + string(rune(0)), "value": "true"}, "axis: judgement, lifecycle or suppression"},
		{"a follows that holds U+0000", map[string]any{"axis": "judgement", "value": "true", "follows": uuid.NewString() + string(rune(0))}, "follows: the id of the decision you were shown, or none"},
		{"an axis of no decision", map[string]any{"axis": "triage", "value": "true"}, "axis: judgement, lifecycle or suppression"},
		{"a run of no number", map[string]any{"axis": "judgement", "value": "true", "run": 0}, "run: the number of a run that holds an occurrence of this finding"},
		{"no axis", map[string]any{"value": "true"}, "axis: judgement, lifecycle or suppression"},
		{"a value the judgement does not take", map[string]any{"axis": "judgement", "value": "resolved"}, "value: the judgement is undecided, true, false or not-exploitable"},
		{"a value the lifecycle does not take", map[string]any{"axis": "lifecycle", "value": "true"}, "value: the lifecycle is open or resolved"},
		{"a follows that is no id", map[string]any{"axis": "judgement", "value": "true", "follows": "the-last-one"}, "follows: the id of the decision you were shown, or none"},
		{"a follows on an axis nothing has decided", map[string]any{"axis": "judgement", "value": "true", "follows": uuid.NewString()}, "follows: this finding has no decision on that axis to follow"},
	}
	e := newEnv(t, platformtest.Options{})
	// Each row decides a finding of its own, so that a row's decision is the first of its axis.
	e.upload(findingsOf(t, len(rows)))

	for i, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			rec := e.decide(e.triager, i+1, row.body)
			if row.words == "" {
				if rec.Code != http.StatusCreated {
					t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
				}
				return
			}
			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "decision.invalid" || problem["title"] != row.words {
				t.Fatalf("answered %d %v, want 422 decision.invalid %q", rec.Code, problem, row.words)
			}
		})
	}
	// A refused decision is no decision.
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	recorded := 0
	for _, row := range rows {
		if row.words == "" {
			recorded++
		}
	}
	if held != recorded {
		t.Errorf("the database holds %d decisions, want the %d that were recorded", held, recorded)
	}
}

func TestAnInvalidByteInATextIsKeptAsTheReplacementCharacter(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 1))

	// The body's string holds a byte that is no UTF-8, which the JSON decoder reads as U+FFFD: no text that reaches the
	// database holds bytes that are no text, whatever the client sent.
	body := `{"axis":"judgement","value":"true","note":"a` + "\xff" + `b"}`
	rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("the decision answered %d %q, want 201", rec.Code, rec.Body)
	}
	var note string
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&note}, "select note from decisions") })
	if want := "a" + string(rune(0xFFFD)) + "b"; note != want {
		t.Errorf("the note is kept as %q, want %q", note, want)
	}
}

func TestOnlyATriagerOrAnAdminDecides(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))
	body := map[string]any{"axis": "judgement", "value": "true"}

	if rec := e.decide(e.viewer, 1, body); rec.Code != http.StatusForbidden || platformtest.ProblemOf(t, rec)["code"] != "authz.denied" {
		t.Errorf("a viewer's decision answered %d %q, want 403 authz.denied", rec.Code, rec.Body)
	}
	if rec := e.decide(nil, 1, body); rec.Code != http.StatusUnauthorized {
		t.Errorf("a decision with no session answered %d %q, want 401", rec.Code, rec.Body)
	}
	for name, cookie := range map[string]*http.Cookie{"a triager": e.triager, "an admin": e.admin} {
		finding := map[string]int{"a triager": 2, "an admin": 3}[name]
		rec := e.decide(cookie, finding, body)
		if rec.Code != http.StatusCreated {
			t.Errorf("%s's decision answered %d %q, want 201", name, rec.Code, rec.Body)
		}
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&held}, "select count(*) from decisions where finding_id = (select id from findings where number = 1)")
	})
	if held != 0 {
		t.Errorf("the refused decisions left %d rows", held)
	}
}

func TestADecisionRecordsWhoDecidedItAndWhenWithAnAnswerThatShowsIt(t *testing.T) {
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 1))

	got := e.recorded(1, map[string]any{
		"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": places(2), "note": "See the guard.", "elapsedMs": 4200,
	})

	if got.Axis != "judgement" || got.Value != "false" || got.Reason != "checked-elsewhere" || got.Note != "See the guard." || got.Decider.Name != "Tia" ||
		!reflect.DeepEqual(got.Locations, places(2)) || got.Supersedes != nil || got.ExpiresAt != nil {
		t.Errorf("the answer is %+v", got)
	}
	if want := store.Timestamp(clock.Now()); !got.CreatedAt.Equal(want) {
		t.Errorf("the decision is dated %s, want the clock's %s taken at the database's precision", got.CreatedAt, want)
	}
	var kind, note, locations string
	var decider uuid.UUID
	var blind bool
	var created time.Time
	var ms int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&kind, &decider, &blind, &note, &locations, &created, &ms},
			"select decider_type, decider_id, blind, note, locations::text, created_at, decision_ms from decisions where id = $1", got.ID)
	})
	if kind != "person" || decider != e.person.ID || blind || note != "See the guard." || ms != 4200 || !created.Equal(got.CreatedAt) {
		t.Errorf("the row is %s by %s, blind %v, %q, %d ms, at %s", kind, decider, blind, note, ms, created)
	}
	if want := encode(t, places(2)); !jsonEqual(t, locations, string(want)) {
		t.Errorf("the row keeps the locations %s, want %s", locations, want)
	}
}

func jsonEqual(t *testing.T, a, b string) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal([]byte(a), &x); err != nil {
		t.Fatalf("%q: %v", a, err)
	}
	if err := json.Unmarshal([]byte(b), &y); err != nil {
		t.Fatalf("%q: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

// conflictOf is the 409 a decision answers, read whole.
type conflictOf struct {
	Type, Title, Code string
	Status            int
	Current           decision `json:"current"`
}

func TestTwoDecisionsFollowingTheSameOneConflict(t *testing.T) {
	const title = "Someone decided this finding since you opened it."
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 4))
	first := e.recorded(1, map[string]any{"axis": "judgement", "value": "true"})

	// Two people were shown the first decision. One decides, and the other follows it all the same.
	winner := e.recorded(1, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "follows": first.ID})
	rec := e.decide(e.admin, 1, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "follows": first.ID})

	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusConflict || problem["code"] != "decision.conflict" || problem["title"] != title {
		t.Fatalf("the second decision answered %d %v, want 409 decision.conflict", rec.Code, problem)
	}
	lost := decoded[conflictOf](t, rec)
	if lost.Current.ID != winner.ID || lost.Current.Value != "false" || lost.Current.Reason != "wrong-claim" || lost.Current.Decider.Name != "Tia" ||
		lost.Current.Supersedes == nil || *lost.Current.Supersedes != first.ID {
		t.Errorf("the conflict carries %+v, want the winner's decision %s", lost.Current, winner.ID)
	}
	assertOneChain(t, e, 1, "judgement", []uuid.UUID{first.ID, winner.ID})

	// A person who was shown none, of an axis that has a decision, has not seen it.
	rec = e.decide(e.admin, 1, map[string]any{"axis": "judgement", "value": "true"})
	if rec.Code != http.StatusConflict || decoded[conflictOf](t, rec).Current.ID != winner.ID {
		t.Errorf("a decision that followed none answered %d %q, want 409 with the decision that holds the axis", rec.Code, rec.Body)
	}
	// A person who follows a decision that was superseded has not seen the one that superseded it.
	rec = e.decide(e.admin, 1, map[string]any{"axis": "judgement", "value": "true", "follows": first.ID})
	if rec.Code != http.StatusConflict || decoded[conflictOf](t, rec).Current.ID != winner.ID {
		t.Errorf("a decision that followed a superseded one answered %d %q, want 409 with the decision that holds the axis", rec.Code, rec.Body)
	}
	// The other axis is a chain of its own, and the conflict is on one axis.
	if rec := e.decide(e.admin, 1, map[string]any{"axis": "lifecycle", "value": "resolved"}); rec.Code != http.StatusCreated {
		t.Errorf("the first decision of the lifecycle answered %d %q, want 201", rec.Code, rec.Body)
	}

	// The refusal that makes the chain one line is the database's, and these reach it whatever the scheduler does:
	// the competitor's decision is inserted and not committed, the request is held at the key it holds, and only
	// then does the competitor end. Each runs on a finding of its own.
	t.Run("two decisions following the same one", func(t *testing.T) {
		base := e.recorded(2, map[string]any{"axis": "judgement", "value": "true"})
		// The admin decides first, and has not committed when the triager's request reads the axis: it reads the
		// decision that holds the axis still, follows it, and meets the key the admin's row holds.
		competitor, commit := competing(t, e, 2, "judgement", "false", &base.ID)

		rec := decideWhileBlocked(t, e, 2, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "follows": base.ID}, commit)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusConflict || problem["code"] != "decision.conflict" {
			t.Fatalf("the decision answered %d %v, want 409 decision.conflict", rec.Code, problem)
		}
		lost := decoded[conflictOf](t, rec)
		if lost.Current.ID != competitor || lost.Current.Value != "false" || lost.Current.Decider.Name != "Ada" ||
			lost.Current.Supersedes == nil || *lost.Current.Supersedes != base.ID {
			t.Errorf("the conflict carries %+v, want the competitor's decision %s, by Ada, following %s", lost.Current, competitor, base.ID)
		}
		assertOneChain(t, e, 2, "judgement", []uuid.UUID{base.ID, competitor})
	})

	t.Run("two first decisions of an axis", func(t *testing.T) {
		competitor, commit := competing(t, e, 3, "judgement", "true", nil)

		rec := decideWhileBlocked(t, e, 3, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim"}, commit)

		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusConflict || problem["code"] != "decision.conflict" {
			t.Fatalf("the decision answered %d %v, want 409 decision.conflict", rec.Code, problem)
		}
		if lost := decoded[conflictOf](t, rec); lost.Current.ID != competitor || lost.Current.Value != "true" || lost.Current.Supersedes != nil {
			t.Errorf("the conflict carries %+v, want the competitor's first decision %s", lost.Current, competitor)
		}
		assertOneChain(t, e, 3, "judgement", []uuid.UUID{competitor})
	})

	t.Run("a competitor that rolls back leaves the axis to the decision that waited", func(t *testing.T) {
		_, _, rollback := competingUntil(t, e, 4, "judgement", "true", nil)

		rec := decideWhileBlocked(t, e, 4, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim"}, rollback)

		if rec.Code != http.StatusCreated {
			t.Fatalf("the decision answered %d %q, want 201: nothing was decided against it", rec.Code, rec.Body)
		}
		assertChainOf(t, e, 4, "judgement", 1)
	})
}

// competing is another person deciding the same finding at the same moment, as the database sees it: a decision
// the admin's connection has inserted as the app's role and has not committed, so that nothing else sees it yet
// and whatever another connection inserts against the same key waits for it. It returns the competitor's decision
// and the function that commits it.
func competing(t *testing.T, e *env, finding int, axis, value string, follows *uuid.UUID) (uuid.UUID, func()) {
	t.Helper()
	id, commit, _ := competingUntil(t, e, finding, axis, value, follows)
	return id, commit
}

// competingUntil is competing, with the function that rolls the competitor's decision back too.
func competingUntil(t *testing.T, e *env, finding int, axis, value string, follows *uuid.UUID) (id uuid.UUID, commit, rollback func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
		t.Fatal(err)
	}
	err = tx.QueryRow(ctx, `insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, supersedes)
		select app_org(), f.id, $2, $3, 'person', $4, $5 from findings f where f.number = $1 returning id`,
		finding, axis, value, e.boss.ID, follows).Scan(&id)
	if err != nil {
		t.Fatalf("the competing decision: %v", err)
	}
	commit = func() {
		t.Helper()
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rollback = func() {
		t.Helper()
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return id, commit, rollback
}

// decideWhileBlocked sends a decision as the triager, waits until the database has it stopped on the lock of the
// competitor's uncommitted row, which is the moment it has read the axis and has not yet been told it lost, then
// has the competitor end its transaction, committing or rolling back, and returns what the triager's request answered.
func decideWhileBlocked(t *testing.T, e *env, finding int, body map[string]any, end func()) *httptest.ResponseRecorder {
	t.Helper()
	return decideWhileBlockedOn(t, e, finding, body, "insert into decisions", end)
}

// decideWhileBlockedOn is decideWhileBlocked for a decision that stops at the statement its text holds: the insert of
// the decision, or the read that locks the finding the decision is on.
func decideWhileBlockedOn(t *testing.T, e *env, finding int, body map[string]any, statement string, end func()) *httptest.ResponseRecorder {
	t.Helper()
	answered := make(chan *httptest.ResponseRecorder, 1)
	go func() { answered <- e.decide(e.triager, finding, body) }()

	super := e.DB.Super(t)
	for deadline := time.Now().Add(10 * time.Second); ; {
		var waiting int
		if err := super.QueryRow(context.Background(),
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and query like '%' || $2 || '%'",
			e.DB.Name, statement).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the decision never stopped at %q on the competitor's lock", statement)
		}
		time.Sleep(10 * time.Millisecond)
	}
	end()
	select {
	case rec := <-answered:
		return rec
	case <-time.After(10 * time.Second):
		t.Fatal("the decision did not answer once the competitor committed")
		return nil
	}
}

// merged makes finding alias an alias of finding canonical, as a confirmed proposal leaves them.
func (e *env) merged(alias, canonical int) {
	e.T.Helper()
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set merged_into = (select id from findings where number = $2), merged_at = now() where number = $1`, alias, canonical)
	})
}

// merging is a person's confirm, as the database sees it: a transaction of the app's role that holds the alias's row
// for update, as a confirm does, and has made it an alias of the canonical without committing, so that whatever locks
// the row waits for it. It returns the functions that commit the merge and that roll it back.
func merging(t *testing.T, e *env, alias, canonical int) (commit, rollback func()) {
	t.Helper()
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "select id from findings where number = $1 for update", alias); err != nil {
		t.Fatalf("the confirm's lock of the alias: %v", err)
	}
	if _, err := tx.Exec(ctx, `update findings set merged_into = (select id from findings where number = $2), merged_at = now() where number = $1`, alias, canonical); err != nil {
		t.Fatalf("the confirm's merge: %v", err)
	}
	commit = func() {
		t.Helper()
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	rollback = func() {
		t.Helper()
		if err := tx.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
	}
	return commit, rollback
}

// lockOfTheFinding is the statement a decision locks its finding with, which a confirm's lock of the same row holds up.
const lockOfTheFinding = "for key share"

func TestADecisionOnAnAliasIsRefused(t *testing.T) {
	const title = "This finding was merged into another; record the decision on that one."
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))
	before := e.recorded(1, map[string]any{"axis": "judgement", "value": "true"})
	e.merged(2, 1)

	rec := e.decide(e.triager, 2, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim"})

	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusConflict || problem["code"] != "finding.merged" || problem["title"] != title {
		t.Fatalf("the decision on the alias answered %d %v, want 409 finding.merged, %q", rec.Code, problem, title)
	}
	if detail, _ := problem["detail"].(string); !strings.Contains(detail, "1") {
		t.Errorf("the problem's detail is %q, want it to name the finding it was merged into, 1", detail)
	}
	if got := e.count("select count(*) from decisions d join findings f on f.id = d.finding_id where f.number = 2"); got != 0 {
		t.Errorf("the alias holds %d decisions, want none: the refusal writes nothing", got)
	}
	// Every kind of decision on it is refused, the lifecycle as the judgement, one that follows none as one that follows one.
	if rec := e.decide(e.triager, 2, map[string]any{"axis": "lifecycle", "value": "resolved"}); rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "finding.merged" {
		t.Errorf("a lifecycle decision on the alias answered %d %q, want 409 finding.merged", rec.Code, rec.Body)
	}

	// The canonical and a finding that was merged into nothing are decided as they were.
	if rec := e.decide(e.triager, 1, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "follows": before.ID}); rec.Code != http.StatusCreated {
		t.Errorf("a decision on the canonical answered %d %q, want 201", rec.Code, rec.Body)
	}
	if rec := e.decide(e.triager, 3, map[string]any{"axis": "judgement", "value": "true"}); rec.Code != http.StatusCreated {
		t.Errorf("a decision on a finding that is no alias answered %d %q, want 201", rec.Code, rec.Body)
	}
	// An alias is refused whatever the decision would have been, but the finding that is not there is still not found.
	if rec := e.decide(e.triager, 99, map[string]any{"axis": "judgement", "value": "true"}); rec.Code != http.StatusNotFound {
		t.Errorf("a decision on a finding that is not there answered %d %q, want 404", rec.Code, rec.Body)
	}
	if got := e.count("select count(*) from decisions"); got != 3 {
		t.Errorf("the database holds %d decisions, want the canonical's 2 and the third finding's 1", got)
	}
}

func TestADecisionAndAConfirmAtOnceNeverLandsAfterTheMerge(t *testing.T) {
	// The refusal is made under the finding's row, which a confirm holds for update: a decision either waits for the confirm
	// and is refused, or is recorded before the confirm has the row. These reach the first at the database, whatever the
	// scheduler does: the confirm has the row and has merged it, and has not committed, when the request reads the finding.
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))

	t.Run("a confirm that commits first refuses the decision that waited for it", func(t *testing.T) {
		commit, _ := merging(t, e, 2, 1)

		rec := decideWhileBlockedOn(t, e, 2, map[string]any{"axis": "judgement", "value": "true"}, lockOfTheFinding, commit)

		if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusConflict || problem["code"] != "finding.merged" {
			t.Fatalf("the decision answered %d %v, want 409 finding.merged", rec.Code, problem)
		}
		if got := e.count("select count(*) from decisions d join findings f on f.id = d.finding_id where f.number = 2"); got != 0 {
			t.Errorf("the alias holds %d decisions, want none: a decision never lands after the merge", got)
		}
	})

	t.Run("a confirm that rolls back leaves the decision that waited for it to land", func(t *testing.T) {
		_, rollback := merging(t, e, 3, 1)

		rec := decideWhileBlockedOn(t, e, 3, map[string]any{"axis": "judgement", "value": "true"}, lockOfTheFinding, rollback)

		if rec.Code != http.StatusCreated {
			t.Fatalf("the decision answered %d %q, want 201: nothing was merged", rec.Code, rec.Body)
		}
		assertChainOf(t, e, 3, "judgement", 1)
	})
}

// chain is a finding's decisions of an axis as the owner reads them, from the first the others follow.
func chain(t *testing.T, e *env, finding int, axis string) []uuid.UUID {
	t.Helper()
	type link struct{ id, follows *uuid.UUID }
	var links []link
	e.AsOwner(func(o platformtest.Owner) {
		var raw string
		o.Scan([]any{&raw}, `select coalesce(json_agg(json_build_array(d.id, d.supersedes))::text, '[]')
			from decisions d join findings f on f.id = d.finding_id where f.number = $1 and d.axis = $2`, finding, axis)
		var rows [][]*uuid.UUID
		if err := json.Unmarshal([]byte(raw), &rows); err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			links = append(links, link{r[0], r[1]})
		}
	})
	followers := map[uuid.UUID]uuid.UUID{}
	var first []uuid.UUID
	for _, l := range links {
		if l.follows == nil {
			first = append(first, *l.id)
			continue
		}
		if _, twice := followers[*l.follows]; twice {
			t.Errorf("two decisions of the %s of finding %d follow %s: the chain forks", axis, finding, l.follows)
		}
		followers[*l.follows] = *l.id
	}
	if len(links) > 0 && len(first) != 1 {
		t.Fatalf("the %s of finding %d has %d first decisions, want 1", axis, finding, len(first))
	}
	var ordered []uuid.UUID
	for next, found := first, true; found && len(next) == 1; {
		ordered = append(ordered, next[0])
		var follower uuid.UUID
		if follower, found = followers[next[0]]; found {
			next = []uuid.UUID{follower}
		}
	}
	return ordered
}

func assertChainOf(t *testing.T, e *env, finding int, axis string, length int) {
	t.Helper()
	if got := chain(t, e, finding, axis); len(got) != length {
		t.Errorf("the %s of finding %d is a chain of %d decisions, want %d, all of them linked", axis, finding, len(got), length)
	}
}

func assertOneChain(t *testing.T, e *env, finding int, axis string, want []uuid.UUID) {
	t.Helper()
	if got := chain(t, e, finding, axis); !slices.Equal(got, want) {
		t.Errorf("the %s of finding %d is the chain %v, want %v", axis, finding, got, want)
	}
}

func TestADecisionKeepsItsEvidenceSnapshot(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	run1 := encode(t, minimal(t))
	e.upload(run1)

	first := e.recorded(1, map[string]any{"axis": "judgement", "value": "true"})
	var evidence string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&evidence}, "select evidence::text from decisions where id = $1", first.ID)
	})
	votes := func(keep ...any) []any {
		out := []any{}
		for i, lens := range []string{"real", "introduced", "consequential"} {
			out = append(out, map[string]any{"lens": lens, "keep": keep[i], "failure": nil})
		}
		return out
	}
	want := map[string]any{
		"run": 1.0, "digest": digestOf(run1), "validation": nil,
		"occurrence": map[string]any{
			"list": "kept", "line": 42.0, "citedLine": nil, "summary": "The handler returns before the response is written.",
			"evidence":    " function handle(request) {\n+  return;\n   respond(request);\n }",
			"evidenceRow": 1.0, "quoteMatched": true, "keptVotes": 3.0, "totalVotes": 3.0, "confidence": "high", "function": "handle",
			"votes": votes(true, true, true),
		},
	}
	if !jsonEqual(t, evidence, string(encode(t, want))) {
		t.Errorf("the decision keeps the evidence\n%s\nwant\n%s", evidence, encode(t, want))
	}

	// A later run moves the finding and a vote of it fails: the next decision keeps what the page showed then.
	doc := minimal(t)
	moved, _ := doc["kept"].([]any)[0].(map[string]any)
	moved["line"], moved["citedLine"], moved["keptVotes"], moved["confidence"] = 50, 42, 2, "medium"
	moved["votes"].([]any)[2] = map[string]any{
		"angle": "consequential", "vote": nil, "error": "the request timed out", "failure": map[string]any{"kind": "timeout"},
	}
	doc["meta"].(map[string]any)["durationMs"] = 4300
	run2 := encode(t, doc)
	e.upload(run2)

	second := e.recorded(1, map[string]any{"axis": "lifecycle", "value": "resolved"})
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&evidence}, "select evidence::text from decisions where id = $1", second.ID)
	})
	want["run"], want["digest"] = 2.0, digestOf(run2)
	occurrence, _ := want["occurrence"].(map[string]any)
	occurrence["line"], occurrence["citedLine"], occurrence["keptVotes"], occurrence["confidence"] = 50.0, 42.0, 2.0, "medium"
	occurrence["votes"] = votes(true, true, false)
	occurrence["votes"].([]any)[2].(map[string]any)["failure"] = map[string]any{"kind": "timeout"}
	if !jsonEqual(t, evidence, string(encode(t, want))) {
		t.Errorf("the second decision keeps the evidence\n%s\nwant\n%s", evidence, encode(t, want))
	}
}

func TestADecisionKeepsTheOccurrenceOfTheRunItsPersonNames(t *testing.T) {
	const holdsNone = "run: the number of a run that holds an occurrence of this finding"
	e := newEnv(t, platformtest.Options{})
	run1 := encode(t, minimal(t))
	e.upload(run1)
	// Run 2 finds the finding again, moved. Run 3 finds nothing.
	doc := minimal(t)
	moved, _ := doc["kept"].([]any)[0].(map[string]any)
	moved["line"] = 50
	doc["meta"].(map[string]any)["durationMs"] = 4300
	run2 := encode(t, doc)
	e.upload(run2)
	silent := minimal(t)
	silent["kept"] = []any{}
	silent["meta"].(map[string]any)["durationMs"] = 4301
	e.upload(encode(t, silent))

	keptOf := func(id uuid.UUID) (run int, digest string, line int) {
		t.Helper()
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&run, &digest, &line},
				"select (evidence->>'run')::int, evidence->>'digest', (evidence->'occurrence'->>'line')::int from decisions where id = $1", id)
		})
		return run, digest, line
	}

	// A person whose page showed run 1 decides after run 2 arrived: the decision keeps run 1's occurrence.
	a := e.recorded(1, map[string]any{"axis": "judgement", "value": "true", "run": 1})
	if run, digest, line := keptOf(a.ID); run != 1 || digest != digestOf(run1) || line != 42 {
		t.Errorf("a decision of run 1 keeps run %d, %s, line %d, want run 1, %s, line 42", run, digest, line, digestOf(run1))
	}
	b := e.recorded(1, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "follows": a.ID, "run": 2})
	if run, digest, line := keptOf(b.ID); run != 2 || digest != digestOf(run2) || line != 50 {
		t.Errorf("a decision of run 2 keeps run %d, %s, line %d, want run 2, %s, line 50", run, digest, line, digestOf(run2))
	}
	// A decision that names no run keeps the finding's last occurrence when it is recorded: run 3 holds none, so run 2's.
	c := e.recorded(1, map[string]any{"axis": "lifecycle", "value": "resolved"})
	if run, digest, line := keptOf(c.ID); run != 2 || digest != digestOf(run2) || line != 50 {
		t.Errorf("a decision of no run keeps run %d, %s, line %d, want the last occurrence, run 2, %s, line 50", run, digest, line, digestOf(run2))
	}

	for _, row := range []struct {
		name string
		run  any
	}{
		{"a run that holds no occurrence of the finding", 3},
		{"a run no one uploaded", 99},
		{"run 0", 0},
		{"a negative run", -1},
		{"a run past what a number holds", 5000000000},
	} {
		t.Run(row.name, func(t *testing.T) {
			rec := e.decide(e.triager, 1, map[string]any{"axis": "judgement", "value": "true", "follows": b.ID, "run": row.run})
			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "decision.invalid" || problem["title"] != holdsNone {
				t.Errorf("answered %d %v, want 422 decision.invalid %q", rec.Code, problem, holdsNone)
			}
		})
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	if held != 3 {
		t.Errorf("the database holds %d decisions, want the 3 that were recorded: a refused decision is none", held)
	}
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestANotExploitableJudgementExpiresAfter180Days(t *testing.T) {
	const day = 24 * time.Hour
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 2))

	made := e.recorded(1, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "note": "Behind the gateway."})
	forever := e.recorded(2, map[string]any{"axis": "judgement", "value": "true"})
	if want := store.Timestamp(clock.Now()).Add(180 * day); made.ExpiresAt == nil || !made.ExpiresAt.Equal(want) {
		t.Fatalf("the judgement expires at %v, want 180 days after it was made, %s", made.ExpiresAt, want)
	}
	if forever.ExpiresAt != nil {
		t.Errorf("a true judgement expires at %v, want never", forever.ExpiresAt)
	}

	type state struct {
		Judgement struct {
			Value   string
			Reason  string
			Expired *struct{ On time.Time }
		}
	}
	judgementOf := func(finding int) state {
		t.Helper()
		rec := e.Do(http.MethodGet, fmt.Sprintf("/v1/projects/alpha/findings/%d", finding), e.viewer, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("the finding page answered %d %q", rec.Code, rec.Body)
		}
		return decoded[state](t, rec)
	}
	queued := func(q string) []int {
		t.Helper()
		rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?q="+strings.ReplaceAll(q, " ", "%20"), e.viewer, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("the queue answered %d %q", rec.Code, rec.Body)
		}
		queue := decoded[struct{ Rows []struct{ Number int } }](t, rec)
		var numbers []int
		for _, r := range queue.Rows {
			numbers = append(numbers, r.Number)
		}
		return numbers
	}

	// The day before, it holds.
	clock.Advance(179 * day)
	if got := judgementOf(1); got.Judgement.Value != "not-exploitable" || got.Judgement.Reason != "mitigated" || got.Judgement.Expired != nil {
		t.Errorf("179 days after, the judgement is %+v, want not exploitable, mitigated", got.Judgement)
	}
	if got := queued("judgement:not-exploitable"); !slices.Equal(got, []int{1}) {
		t.Errorf("179 days after, judgement:not-exploitable keeps %v, want finding 1", got)
	}
	if got := queued("judgement:undecided"); len(got) != 0 {
		t.Errorf("179 days after, judgement:undecided keeps %v, want none: finding 2 is true, finding 1 not exploitable", got)
	}

	// At the time it expires, 180 days to the microsecond the database keeps, it holds no more.
	clock.Advance(day)
	if got := judgementOf(1); got.Judgement.Value != "undecided" || got.Judgement.Expired == nil || !got.Judgement.Expired.On.Equal(*made.ExpiresAt) {
		t.Errorf("180 days after, the judgement is %+v, want undecided, expired on %s: it holds until it expires, and not at it", got.Judgement, made.ExpiresAt)
	}
	if got := queued("judgement:not-exploitable"); len(got) != 0 {
		t.Errorf("180 days after, judgement:not-exploitable keeps %v, want none", got)
	}

	// The day after, it reads as undecided, and says when it expired.
	clock.Advance(day)
	got := judgementOf(1)
	if got.Judgement.Value != "undecided" || got.Judgement.Reason != "" || got.Judgement.Expired == nil || !got.Judgement.Expired.On.Equal(*made.ExpiresAt) {
		t.Errorf("181 days after, the judgement is %+v, want undecided, expired on %s", got.Judgement, made.ExpiresAt)
	}
	if got := queued("judgement:undecided"); !slices.Equal(got, []int{1}) {
		t.Errorf("181 days after, judgement:undecided keeps %v, want finding 1", got)
	}
	if got := queued("judgement:not-exploitable"); len(got) != 0 {
		t.Errorf("181 days after, judgement:not-exploitable keeps %v, want none", got)
	}
	// The row still names the expired decision, which is what a decision made from it follows.
	row := decoded[struct {
		Rows []struct{ JudgementDecision *uuid.UUID }
	}](t, e.Do(http.MethodGet, "/v1/projects/alpha/findings?q=judgement:undecided", e.viewer, ""))
	if len(row.Rows) != 1 || row.Rows[0].JudgementDecision == nil || *row.Rows[0].JudgementDecision != made.ID {
		t.Errorf("181 days after, the queue's row names the decision %+v, want the expired one, %s", row.Rows, made.ID)
	}
	// A judgement that is not not exploitable stays as it is.
	if got := judgementOf(2); got.Judgement.Value != "true" || got.Judgement.Expired != nil {
		t.Errorf("181 days after, a true judgement is %+v, want true", got.Judgement)
	}

	// The expired judgement is still what the next decision follows: it is the last of its chain.
	next := e.recorded(1, map[string]any{"axis": "judgement", "value": "true", "follows": made.ID})
	if next.Supersedes == nil || *next.Supersedes != made.ID {
		t.Errorf("the next decision follows %v, want the expired one, %s", next.Supersedes, made.ID)
	}
	if got := judgementOf(1); got.Judgement.Value != "true" || got.Judgement.Expired != nil {
		t.Errorf("after the next decision, the judgement is %+v, want true", got.Judgement)
	}
}

func TestANotExploitableJudgementTakesTheSettingsDays(t *testing.T) {
	const day = 24 * time.Hour
	clock := platformtest.NewClockWithNanoseconds()
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 3))
	notExploitable := map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated"}
	setDays := func(days int) {
		t.Helper()
		if rec := e.setSettings(e.admin, fmt.Sprintf(`{"notExploitableDays": %d, "suppressionDays": 7}`, days)); rec.Code != http.StatusOK {
			t.Fatalf("setting %d days answered %d %q", days, rec.Code, rec.Body)
		}
	}

	setDays(90)
	ninety := e.recorded(1, notExploitable)
	if want := store.Timestamp(clock.Now()).Add(90 * day); ninety.ExpiresAt == nil || !ninety.ExpiresAt.Equal(want) {
		t.Fatalf("with 90 days set, the judgement expires at %v, want 90 days after it was made, %s", ninety.ExpiresAt, want)
	}

	t.Run("the days are those of the time it is recorded", func(t *testing.T) {
		setDays(30)
		clock.Advance(day)
		thirty := e.recorded(2, notExploitable)
		if want := store.Timestamp(clock.Now()).Add(30 * day); thirty.ExpiresAt == nil || !thirty.ExpiresAt.Equal(want) {
			t.Errorf("with 30 days set, the judgement expires at %v, want 30 days after it was made, %s", thirty.ExpiresAt, want)
		}
		var kept time.Time
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&kept}, "select expires_at from decisions where id = $1", ninety.ID)
		})
		if !kept.Equal(*ninety.ExpiresAt) {
			t.Errorf("the earlier judgement expires at %v now, want %v as it was recorded", kept, ninety.ExpiresAt)
		}
	})

	t.Run("a batch takes them too", func(t *testing.T) {
		setDays(365)
		result := e.batched([]map[string]any{item("alpha", 3)}, map[string]any{"value": "not-exploitable", "reason": "mitigated"})

		got := result.Outcomes[0].Decision
		if want := store.Timestamp(clock.Now()).Add(365 * day); got == nil || got.ExpiresAt == nil || !got.ExpiresAt.Equal(want) {
			t.Errorf("with 365 days set, the batch's judgement is %+v, want one that expires 365 days after, %s", got, want)
		}
	})

	t.Run("no other decision expires", func(t *testing.T) {
		e.upload(findingsOf(t, 4))
		for _, body := range []map[string]any{
			{"axis": "judgement", "value": "true"},
			{"axis": "lifecycle", "value": "resolved"},
		} {
			if got := e.recorded(4, body); got.ExpiresAt != nil {
				t.Errorf("%v expires at %v, want never: only a not exploitable judgement takes the days", body, got.ExpiresAt)
			}
		}
	})
}

func TestAnAdminsNeverHasNoExpiry(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 1))

	rec := e.decide(e.admin, 1, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "never": true})

	if rec.Code != http.StatusCreated {
		t.Fatalf("the admin's decision answered %d %q, want 201", rec.Code, rec.Body)
	}
	var raw map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if _, present := raw["expiresAt"]; present {
		t.Errorf("the decision shows expiresAt %v, want none for a decision that never expires", raw["expiresAt"])
	}
	var expires *time.Time
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&expires}, "select expires_at from decisions where id = $1", decoded[decision](t, rec).ID)
	})
	if expires != nil {
		t.Errorf("the row keeps expires_at %v, want null", expires)
	}

	t.Run("it holds past the days the settings give", func(t *testing.T) {
		clock := platformtest.NewClockWithNanoseconds()
		later := newEnv(t, platformtest.Options{Clock: clock.Now})
		later.upload(findingsOf(t, 1))
		if got := later.decide(later.admin, 1, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "never": true}); got.Code != http.StatusCreated {
			t.Fatalf("answered %d %q", got.Code, got.Body)
		}

		clock.Advance(300 * 24 * time.Hour)

		type state struct {
			Judgement struct {
				Value   string
				Expired *struct{}
			}
		}
		if got := decoded[state](t, later.Do(http.MethodGet, "/v1/projects/alpha/findings/1", later.viewer, "")); got.Judgement.Value != "not-exploitable" || got.Judgement.Expired != nil {
			t.Errorf("300 days after, the judgement is %+v, want not exploitable", got.Judgement)
		}
	})

	t.Run("never false is the settings' days", func(t *testing.T) {
		e.upload(findingsOf(t, 2))
		rec := e.decide(e.admin, 2, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "never": false})

		if got := decoded[decision](t, rec); rec.Code != http.StatusCreated || got.ExpiresAt == nil {
			t.Errorf("answered %d with expiresAt %v, want 201 with the days' expiry", rec.Code, got.ExpiresAt)
		}
	})
}

func TestATriagersNeverIsRefused(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 2))
	forever := map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "never": true}

	rec := e.decide(e.triager, 1, forever)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("the triager's decision answered %d %q, want 403", rec.Code, rec.Body)
	}
	if body := platformtest.ProblemOf(t, rec); body["code"] != "decision.never-needs-admin" || body["title"] != "Only an admin decides that a decision never expires." {
		t.Errorf("problem %v, want decision.never-needs-admin with its words", body)
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	if held != 0 {
		t.Errorf("the refused decision left %d rows, want none", held)
	}

	t.Run("the same decision without never is recorded", func(t *testing.T) {
		if got := e.recorded(1, map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated"}); got.ExpiresAt == nil {
			t.Error("the decision has no expiry, want the settings' days")
		}
	})

	t.Run("a viewer is refused as one who may not decide at all", func(t *testing.T) {
		if rec := e.decide(e.viewer, 2, forever); rec.Code != http.StatusForbidden || platformtest.ProblemOf(t, rec)["code"] != "authz.denied" {
			t.Errorf("the viewer's decision answered %d %q, want 403 authz.denied", rec.Code, rec.Body)
		}
	})

	t.Run("a decision on an alias is refused as merged before never is read", func(t *testing.T) {
		e.merged(2, 1)
		rec := e.decide(e.triager, 2, forever)

		if rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "finding.merged" {
			t.Errorf("a triager's never on an alias answered %d %q, want 409 finding.merged", rec.Code, rec.Body)
		}
	})

	t.Run("never is for a decision that expires", func(t *testing.T) {
		for _, body := range []map[string]any{
			{"axis": "judgement", "value": "true", "never": true},
			{"axis": "judgement", "value": "false", "reason": "wrong-claim", "never": true},
			{"axis": "lifecycle", "value": "resolved", "never": true},
		} {
			for name, cookie := range map[string]*http.Cookie{"an admin": e.admin, "a triager": e.triager} {
				rec := e.decide(cookie, 2, body)

				if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "decision.invalid" {
					t.Errorf("%s's %v answered %d %q, want 422 decision.invalid", name, body, rec.Code, rec.Body)
				}
			}
		}
	})
}

func TestUnknownFieldsAreRefusedOnTheDecisionsBodies(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 2))

	t.Run("a single decision", func(t *testing.T) {
		rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, `{"axis": "judgement", "value": "true", "extra": 1}`)

		if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "decision.invalid" {
			t.Errorf("answered %d %q, want 422 decision.invalid", rec.Code, rec.Body)
		}
	})

	t.Run("a batch", func(t *testing.T) {
		rec := e.batch(e.triager, []map[string]any{item("alpha", 1)}, map[string]any{"extra": 1})

		if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "decision.invalid" {
			t.Errorf("answered %d %q, want 422 decision.invalid", rec.Code, rec.Body)
		}
	})

	t.Run("an item of a batch", func(t *testing.T) {
		rec := e.batch(e.triager, []map[string]any{item("alpha", 1, "extra", true)}, nil)

		if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "decision.invalid" {
			t.Errorf("answered %d %q, want 422 decision.invalid", rec.Code, rec.Body)
		}
	})

	t.Run("the words hold nothing the person sent", func(t *testing.T) {
		rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, `{"axis": "judgement", "value": "true", "needle-field": 1}`)

		if strings.Contains(rec.Body.String(), "needle-field") {
			t.Errorf("the refusal %q repeats the field the person sent", rec.Body)
		}
	})

	t.Run("nothing is recorded by a refused body, and each field the API names is taken", func(t *testing.T) {
		var held int
		e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
		if held != 0 {
			t.Errorf("the refused bodies left %d decisions, want none", held)
		}
		full := map[string]any{"axis": "judgement", "value": "true", "note": "n", "run": 1, "elapsedMs": 1200}
		if rec := e.decide(e.triager, 1, full); rec.Code != http.StatusCreated {
			t.Errorf("a body of the fields the document names answered %d %q, want 201", rec.Code, rec.Body)
		}
		whole := map[string]any{"items": []map[string]any{item("alpha", 2, "run", 1)}, "axis": "judgement", "value": "true", "note": "n"}
		if rec := e.Do(http.MethodPost, "/v1/decisions", e.triager, string(encode(t, whole))); rec.Code != http.StatusOK {
			t.Errorf("a batch of the fields the document names answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
}

func TestDecisionsAreAppendOnlyAndSupersededByIsRead(t *testing.T) {
	clock := platformtest.NewClock(time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC))
	e := newEnv(t, platformtest.Options{Clock: clock.Now})
	e.upload(findingsOf(t, 1))

	// Three decisions made in the same instant: a chain reads in the order it was made, never by the clock alone.
	// The lifecycle's, a minute later, is the newest.
	a := e.recorded(1, map[string]any{"axis": "judgement", "value": "true"})
	b := e.recorded(1, map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "follows": a.ID})
	c := e.recorded(1, map[string]any{"axis": "judgement", "value": "undecided", "follows": b.ID})
	clock.Advance(time.Minute)
	r := e.recorded(1, map[string]any{"axis": "lifecycle", "value": "resolved"})

	if !a.CreatedAt.Before(b.CreatedAt) || !b.CreatedAt.Before(c.CreatedAt) {
		t.Errorf("the chain is dated %s, %s, %s on one clock, want each after the one it follows", a.CreatedAt, b.CreatedAt, c.CreatedAt)
	}

	// The app's role can read a decision and add one, and can change or remove none.
	conn := e.DB.Connect(t, e.DB.AppConfig)
	ctx := context.Background()
	for _, statement := range []string{
		"update decisions set note = 'rewritten'",
		"update decisions set supersedes = null",
		"delete from decisions",
		"truncate decisions",
	} {
		tx, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, statement)
		_ = tx.Rollback(ctx)
		if err == nil || !strings.Contains(err.Error(), "permission denied") {
			t.Errorf("%q as the app's role: %v, want permission denied", statement, err)
		}
	}
	var column int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&column}, "select count(*) from information_schema.columns where table_name = 'decisions' and column_name like '%superseded%'")
	})
	if column != 0 {
		t.Errorf("the decisions table has a column for what supersedes a decision: superseded by is read from the decision that names it")
	}

	// The page reads superseded by from the decision that follows: newest first, each with who follows it.
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings/1", e.viewer, "")
	page := decoded[struct{ Decisions []decision }](t, rec)
	if len(page.Decisions) != 4 {
		t.Fatalf("the page lists %d decisions, want 4: %s", len(page.Decisions), rec.Body)
	}
	// The lifecycle's decision is the newest, and the judgement's chain follows it from the newest to the first.
	byID := map[uuid.UUID]decision{}
	var order []uuid.UUID
	for _, d := range page.Decisions {
		byID[d.ID] = d
		order = append(order, d.ID)
	}
	if want := []uuid.UUID{r.ID, c.ID, b.ID, a.ID}; !slices.Equal(order, want) {
		t.Errorf("the page lists the decisions %v, want the newest first, %v", order, want)
	}
	for _, link := range []struct {
		name         string
		d            uuid.UUID
		supersedes   *uuid.UUID
		supersededBy *uuid.UUID
	}{
		{"the first", a.ID, nil, &b.ID},
		{"the second", b.ID, &a.ID, &c.ID},
		{"the third", c.ID, &b.ID, nil},
		{"the lifecycle's", r.ID, nil, nil},
	} {
		got := byID[link.d]
		if !reflect.DeepEqual(got.Supersedes, link.supersedes) || !reflect.DeepEqual(got.SupersededBy, link.supersededBy) {
			t.Errorf("%s decision supersedes %v and is superseded by %v, want %v and %v", link.name, got.Supersedes, got.SupersededBy, link.supersedes, link.supersededBy)
		}
	}
}

func TestTheTimeToDecideIsKeptClamped(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	rows := []struct {
		name    string
		elapsed any
		want    *int
	}{
		{"as sent", 1234, new(1234)},
		{"zero", 0, new(0)},
		{"negative", -5, new(0)},
		{"over a day", 90000000, new(86400000)},
		{"a day", 86400000, new(86400000)},
		{"not sent", nil, nil},
	}
	e.upload(findingsOf(t, len(rows)))

	for i, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			body := map[string]any{"axis": "judgement", "value": "true"}
			if row.elapsed != nil {
				body["elapsedMs"] = row.elapsed
			}
			got := e.recorded(i+1, body)
			var kept *int
			e.AsOwner(func(o platformtest.Owner) {
				o.Scan([]any{&kept}, "select decision_ms from decisions where id = $1", got.ID)
			})
			switch {
			case row.want == nil && kept != nil:
				t.Errorf("the time to decide is kept as %d, want none", *kept)
			case row.want != nil && (kept == nil || *kept != *row.want):
				t.Errorf("the time to decide is kept as %v, want %d", kept, *row.want)
			}
		})
	}
}

func TestADecisionOfAFindingThatIsNotThereIsNotFound(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 1))
	body := string(encode(t, map[string]any{"axis": "judgement", "value": "true"}))

	for _, row := range []struct{ name, target, code, title string }{
		{"a finding the project does not hold", "/v1/projects/alpha/findings/2/decisions", "finding.not-found", "No such finding."},
		{"a project no one added", "/v1/projects/nowhere/findings/1/decisions", "project.not-found", "No such project."},
	} {
		rec := e.Do(http.MethodPost, row.target, e.triager, body)
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusNotFound || problem["code"] != row.code || problem["title"] != row.title {
			t.Errorf("%s: answered %d %v, want 404 %s %q", row.name, rec.Code, problem, row.code, row.title)
		}
	}
	var held int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&held}, "select count(*) from decisions") })
	if held != 0 {
		t.Errorf("a decision of nothing left %d rows", held)
	}
}

func TestAFindingOfAnotherProjectIsNotDecidedByNumber(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.AddProject("beta")
	e.upload(findingsOf(t, 1))

	// Finding 1 is alpha's: beta holds none, whatever the number says.
	rec := e.Do(http.MethodPost, "/v1/projects/beta/findings/1/decisions", e.triager, string(encode(t, map[string]any{"axis": "judgement", "value": "true"})))
	if rec.Code != http.StatusNotFound || platformtest.ProblemOf(t, rec)["code"] != "finding.not-found" {
		t.Errorf("a decision of beta's finding 1 answered %d %q, want 404 finding.not-found", rec.Code, rec.Body)
	}
}

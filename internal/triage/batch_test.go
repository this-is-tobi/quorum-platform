package triage_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// batchResult is what a batch answers.
type batchResult struct {
	Batch    uuid.UUID `json:"batch"`
	Recorded int       `json:"recorded"`
	Outcomes []struct {
		Project  string    `json:"project"`
		Finding  int       `json:"finding"`
		Outcome  string    `json:"outcome"`
		Decision *decision `json:"decision"`
		Current  *decision `json:"current"`
	} `json:"outcomes"`
}

// item is a finding of a batch.
func item(project string, finding int, extra ...any) map[string]any {
	out := map[string]any{"project": project, "finding": finding}
	for i := 0; i+1 < len(extra); i += 2 {
		out[extra[i].(string)] = extra[i+1]
	}
	return out
}

// batch sends a batch as the person of the cookie does.
func (e *env) batch(cookie *http.Cookie, items []map[string]any, rest map[string]any) *httptest.ResponseRecorder {
	e.T.Helper()
	body := map[string]any{"items": items, "axis": "judgement", "value": "true"}
	for k, v := range rest {
		body[k] = v
	}
	return e.Do(http.MethodPost, "/v1/decisions", cookie, string(encode(e.T, body)))
}

// batched sends a batch as the triager, and fails the test unless it answers 200.
func (e *env) batched(items []map[string]any, rest map[string]any) batchResult {
	e.T.Helper()
	rec := e.batch(e.triager, items, rest)
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the batch answered %d %q", rec.Code, rec.Body)
	}
	return decoded[batchResult](e.T, rec)
}

// uploadTo sends a result to a project as a triager does, and fails the test unless it is read.
func (e *env) uploadTo(project string, body []byte) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+project+"/runs", e.triager, string(body)); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload to %s answered %d %q", project, rec.Code, rec.Body)
	}
}

// count is how many rows a query of the owner's counts.
func (e *env) count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql, args...) })
	return n
}

func TestABatchRecordsOneDecisionAFinding(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 10))
	// A second run finds all of them again, so that a person who was shown the first can say so.
	later := minimal(t)
	later["kept"] = decodedKept(t, findingsOf(t, 10))
	later["meta"].(map[string]any)["durationMs"] = 4300
	e.upload(encode(t, later))

	first := make([]decision, 10)
	items := make([]map[string]any, 10)
	for i := range items {
		first[i] = e.recorded(i+1, map[string]any{"axis": "judgement", "value": "true", "elapsedMs": 3000})
		items[i] = item("alpha", i+1, "follows", first[i].ID.String())
		if i < 5 {
			items[i]["run"] = 1
		}
	}

	result := e.batched(items, map[string]any{"value": "false", "reason": "wrong-claim", "note": "The gateway rejects it."})

	if result.Recorded != 10 || len(result.Outcomes) != 10 || result.Batch == uuid.Nil {
		t.Fatalf("the batch recorded %d of %d items under %s, want 10 of 10", result.Recorded, len(result.Outcomes), result.Batch)
	}
	for i, out := range result.Outcomes {
		d := out.Decision
		if out.Outcome != "recorded" || out.Project != "alpha" || out.Finding != i+1 || d == nil || d.Value != "false" || d.Reason != "wrong-claim" ||
			d.Note != "The gateway rejects it." || d.Decider.Name != "Tia" || d.Supersedes == nil || *d.Supersedes != first[i].ID {
			t.Fatalf("item %d is %+v, want a recorded decision that follows %s", i, out, first[i].ID)
		}
		if d.Batch == nil || d.Batch.ID != result.Batch || d.Batch.Size != 10 {
			t.Errorf("item %d's decision names the batch %+v, want %s of 10", i, d.Batch, result.Batch)
		}
		assertOneChain(t, e, i+1, "judgement", []uuid.UUID{first[i].ID, d.ID})
	}

	// Read back, each decision has the batch's id and no time: the person was shown none of them alone.
	if got := e.count("select count(*) from decisions where batch = $1 and decision_ms is null", result.Batch); got != 10 {
		t.Errorf("%d decisions hold the batch and no time, want 10", got)
	}
	if got := e.count("select count(*) from decisions where batch is null and decision_ms = 3000"); got != 10 {
		t.Errorf("%d decisions made on their own hold their time and no batch, want 10", got)
	}
	// The evidence is the run an item names, and the finding's last occurrence for the others.
	for i, out := range result.Outcomes {
		want := 2
		if i < 5 {
			want = 1
		}
		if got := e.count("select (evidence->>'run')::int from decisions where id = $1", out.Decision.ID); got != want {
			t.Errorf("item %d keeps the occurrence of run %d, want %d", i, got, want)
		}
	}
	// A finding's page reads the batch's size back from the database.
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings/3", e.viewer, "")
	page := decoded[struct{ Decisions []decision }](t, rec)
	if len(page.Decisions) != 2 || page.Decisions[0].Batch == nil || page.Decisions[0].Batch.ID != result.Batch || page.Decisions[0].Batch.Size != 10 ||
		page.Decisions[1].Batch != nil {
		t.Errorf("the page's decisions are %+v, want the batch's, of size 10, and the single decision's, of none", page.Decisions)
	}
}

// decodedKept is the kept findings of a result.
func decodedKept(t *testing.T, result []byte) []any {
	t.Helper()
	var doc struct{ Kept []any }
	if err := json.Unmarshal(result, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Kept
}

func TestABatchReportsEachItemsOutcome(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.AddProject("beta")
	e.upload(findingsOf(t, 6))
	e.uploadTo("beta", findingsOf(t, 2))
	// Finding 2 was decided twice since its page loaded.
	seen := e.recorded(2, map[string]any{"axis": "judgement", "value": "true"})
	won := e.recorded(2, map[string]any{"axis": "judgement", "value": "undecided", "follows": seen.ID})
	if rec := e.Do(http.MethodPost, "/v1/projects/beta/archive", e.admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving beta answered %d %q", rec.Code, rec.Body)
	}

	items := []map[string]any{
		item("alpha", 1),
		item("alpha", 2, "follows", seen.ID.String()),
		item("beta", 1),
		item("alpha", 99),
		item("nowhere", 1),
		item("alpha", 3),
		item("alpha", 4, "run", 99),
		item("alpha", 5, "follows", uuid.NewString()),
	}
	result := e.batched(items, nil)

	want := []string{"recorded", "conflict", "archived", "not-found", "not-found", "recorded", "not-found", "not-found"}
	if result.Recorded != 2 || len(result.Outcomes) != len(want) {
		t.Fatalf("the batch recorded %d of %d outcomes, want 2 of %d", result.Recorded, len(result.Outcomes), len(want))
	}
	for i, out := range result.Outcomes {
		if out.Outcome != want[i] || out.Project != items[i]["project"] || out.Finding != items[i]["finding"] {
			t.Errorf("item %d is %+v, want %s of %v/%v, in the items' order", i, out, want[i], items[i]["project"], items[i]["finding"])
		}
		if (out.Decision != nil) != (want[i] == "recorded") || (out.Current != nil) != (want[i] == "conflict") {
			t.Errorf("item %d holds the decision %v and the current %v", i, out.Decision, out.Current)
		}
	}
	if current := result.Outcomes[1].Current; current == nil || current.ID != won.ID || current.Value != "undecided" || current.Decider.Name != "Tia" {
		t.Errorf("the conflict carries %+v, want the decision that holds the axis, %s", current, won.ID)
	}

	// The recorded ones are recorded although the others were not, and only they.
	if got := e.count("select count(*) from decisions where batch = $1", result.Batch); got != 2 {
		t.Errorf("%d decisions hold the batch, want 2", got)
	}
	if got := e.count("select count(*) from decisions"); got != 4 {
		t.Errorf("the database holds %d decisions, want the 2 of finding 2 and the 2 of the batch", got)
	}
	for _, i := range []int{0, 5} {
		if d := result.Outcomes[i].Decision; d.Batch == nil || d.Batch.Size != 2 {
			t.Errorf("item %d's decision names the batch %+v, want its size to be what was recorded, 2", i, d.Batch)
		}
	}
}

func TestABatchDecidesNothingOnAnAliasAndTheRestStillRecords(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 5))
	e.merged(2, 1)
	e.merged(4, 3)

	// An alias is an item that is not decided, as an archived project's is: the others are recorded, in a transaction each.
	items := []map[string]any{item("alpha", 1), item("alpha", 2), item("alpha", 3), item("alpha", 4), item("alpha", 5)}
	result := e.batched(items, nil)

	want := []string{"recorded", "merged", "recorded", "merged", "recorded"}
	if result.Recorded != 3 || len(result.Outcomes) != len(want) {
		t.Fatalf("the batch recorded %d of %d outcomes, want 3 of %d", result.Recorded, len(result.Outcomes), len(want))
	}
	for i, out := range result.Outcomes {
		if out.Outcome != want[i] || out.Finding != i+1 {
			t.Errorf("item %d is %+v, want %s of finding %d, in the items' order", i, out, want[i], i+1)
		}
		if (out.Decision != nil) != (want[i] == "recorded") || out.Current != nil {
			t.Errorf("item %d holds the decision %v and the current %v", i, out.Decision, out.Current)
		}
	}
	if got := e.count("select count(*) from decisions d join findings f on f.id = d.finding_id where f.merged_into is not null"); got != 0 {
		t.Errorf("the aliases hold %d decisions, want none", got)
	}
	if got := e.count("select count(*) from decisions where batch = $1", result.Batch); got != 3 {
		t.Errorf("%d decisions hold the batch, want 3", got)
	}
	for _, i := range []int{0, 2, 4} {
		if d := result.Outcomes[i].Decision; d.Batch == nil || d.Batch.Size != 3 {
			t.Errorf("item %d's decision names the batch %+v, want its size to be what was recorded, 3", i, d.Batch)
		}
	}
}

// refusing is a checker that holds every person's access but one project's write, and one project's read when it names it.
type refusing struct {
	write, read uuid.UUID
	failure     error
	asked       []string
}

func (r *refusing) Check(_ context.Context, _ authn.Principal, permission routes.Permission, obj authz.Object) error {
	r.asked = append(r.asked, fmt.Sprintf("%s %s", permission, obj.ID))
	switch {
	case r.failure != nil:
		return r.failure
	case obj.ID == r.write && permission == authz.DecisionsWrite, obj.ID == r.read && permission == authz.ProjectsRead:
		return problem.New(http.StatusForbidden, "authz.denied", "Your role cannot do this.")
	}
	return nil
}

func TestABatchRefusedForOneProjectRecordsNothing(t *testing.T) {
	check := &refusing{}
	e := newEnv(t, platformtest.Options{Checker: check})
	beta := e.AddProject("beta")
	e.upload(findingsOf(t, 3))
	e.uploadTo("beta", findingsOf(t, 3))
	items := []map[string]any{item("alpha", 1), item("alpha", 2), item("beta", 1), item("beta", 2)}

	t.Run("a project the person may read and not decide in", func(t *testing.T) {
		check.write = beta
		rec := e.batch(e.triager, items, nil)
		if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusForbidden || problem["code"] != "authz.denied" {
			t.Fatalf("the batch answered %d %v, want 403 authz.denied", rec.Code, problem)
		}
		if got := e.count("select count(*) from decisions"); got != 0 {
			t.Errorf("the refused batch left %d decisions, want none in either project", got)
		}
	})

	t.Run("a project the person may not read is not found, and the rest is decided", func(t *testing.T) {
		check.write, check.read = uuid.Nil, beta
		result := e.batched(items, nil)
		if result.Recorded != 2 {
			t.Fatalf("the batch recorded %d, want alpha's 2", result.Recorded)
		}
		for i, want := range []string{"recorded", "recorded", "not-found", "not-found"} {
			if got := result.Outcomes[i].Outcome; got != want {
				t.Errorf("item %d is %s, want %s: a project that cannot be read looks as one that does not exist", i, got, want)
			}
		}
		if got := e.count("select count(*) from decisions d join findings f on f.id = d.finding_id join projects p on p.id = f.project_id where p.slug = 'beta'"); got != 0 {
			t.Errorf("%d decisions of beta were recorded, want none", got)
		}
	})

	t.Run("each distinct project is asked about once, reads first and writes after", func(t *testing.T) {
		*check = refusing{}
		e.batched(items, map[string]any{"value": "undecided"})
		var kinds []string
		for _, asked := range check.asked {
			kinds = append(kinds, strings.Fields(asked)[0])
		}
		if want := []string{"projects.read", "projects.read", "decisions.write", "decisions.write"}; !slices.Equal(kinds, want) {
			t.Errorf("the checker was asked %v, want %v: each of the 2 projects once, reads before writes", kinds, want)
		}
	})

	t.Run("a checker that fails refuses the whole batch", func(t *testing.T) {
		*check = refusing{failure: errors.New("the source is down")}
		before := e.count("select count(*) from decisions")
		rec := e.batch(e.triager, items, nil)
		if rec.Code != http.StatusInternalServerError {
			t.Errorf("a failed check answered %d %q, want 500", rec.Code, rec.Body)
		}
		if got := e.count("select count(*) from decisions"); got != before {
			t.Errorf("a failed check left %d new decisions, want none", got-before)
		}
		*check = refusing{}
	})
}

func TestOnlyATriagerOrAnAdminDecidesABatch(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))
	items := []map[string]any{item("alpha", 1)}
	if rec := e.batch(e.viewer, items, nil); rec.Code != http.StatusForbidden || platformtest.ProblemOf(t, rec)["code"] != "authz.denied" {
		t.Errorf("a viewer's batch answered %d %q, want 403 authz.denied", rec.Code, rec.Body)
	}
	if rec := e.batch(nil, items, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("a batch with no session answered %d %q, want 401", rec.Code, rec.Body)
	}
	if rec := e.batch(e.admin, items, nil); rec.Code != http.StatusOK {
		t.Errorf("an admin's batch answered %d %q, want 200", rec.Code, rec.Body)
	}
	if got := e.count("select count(*) from decisions"); got != 1 {
		t.Errorf("the database holds %d decisions, want the admin's 1", got)
	}
}

func TestABatchOfMoreThan100IsRefused(t *testing.T) {
	const (
		tooMany  = "At most 100 findings at once: narrow the filter."
		oneToHun = "items: 1 to 100 findings, each once"
	)
	e := newEnv(t, platformtest.Options{})
	e.upload(findingsOf(t, 3))
	many := func(n int) []map[string]any {
		items := make([]map[string]any, n)
		for i := range items {
			items[i] = item("alpha", i+1)
		}
		return items
	}
	rows := []struct {
		name  string
		items []map[string]any
		rest  map[string]any
		code  string
		title string
	}{
		{"101 findings", many(101), nil, "decision.too-many", tooMany},
		{"none", []map[string]any{}, nil, "decision.invalid", oneToHun},
		{"a finding twice", []map[string]any{item("alpha", 1), item("alpha", 2), item("alpha", 1)}, nil, "decision.invalid", oneToHun},
		{"a project with no slug", []map[string]any{item("", 1)}, nil, "decision.invalid", "items: each a project's slug and a finding's number"},
		{"a finding of no number", []map[string]any{item("alpha", 0)}, nil, "decision.invalid", "items: each a project's slug and a finding's number"},
		{"a slug that holds U+0000", []map[string]any{item("alpha"+string(rune(0)), 1)}, nil, "decision.invalid", "items: each a project's slug and a finding's number"},
		{"false with no reason", many(2), map[string]any{"value": "false"}, "decision.invalid", "reason: false needs wrong-claim or checked-elsewhere"},
		{"a value no axis has", many(2), map[string]any{"value": "resolved"}, "decision.invalid", "value: the judgement is undecided, true, false or not-exploitable"},
		{"a lifecycle decision with a reason", many(2), map[string]any{"axis": "lifecycle", "value": "resolved", "reason": "mitigated"}, "decision.invalid", "reason: a lifecycle decision takes none"},
		{"a follows that is no id", []map[string]any{item("alpha", 1, "follows", "not-an-id")}, nil, "decision.invalid", "follows: the id of the decision you were shown, or none"},
		{"a run that is no number", []map[string]any{item("alpha", 1, "run", 0)}, nil, "decision.invalid", "run: the number of a run that holds an occurrence of this finding"},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			rec := e.batch(e.triager, row.items, row.rest)
			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != row.code || problem["title"] != row.title {
				t.Errorf("answered %d %v, want 422 %s %q", rec.Code, problem, row.code, row.title)
			}
		})
	}
	if got := e.count("select count(*) from decisions"); got != 0 {
		t.Errorf("the refused batches left %d decisions, want none", got)
	}
	// 100 is the most, and is read: the findings that do not exist are not found, and the 3 that do are recorded.
	if result := e.batched(many(100), nil); result.Recorded != 3 || len(result.Outcomes) != 100 {
		t.Errorf("a batch of 100 recorded %d of %d, want 3 of 100", result.Recorded, len(result.Outcomes))
	}
}

// An item of a project the person does not hold is answered as an item of a project that does not exist, and the others are
// decided: neither the answer nor what it leaves undone says the project is there.
func TestABatchSaysNothingOfAHiddenProjectsItem(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.AddProject("beta")
	e.upload(findingsOf(t, 2))
	e.uploadTo("beta", findingsOf(t, 2))
	cookie, _ := e.SignInOn("one", authz.Triager, "alpha")

	rec := e.batch(cookie, []map[string]any{item("alpha", 1), item("beta", 1), item("no-such", 1), item("alpha", 2)}, nil)

	if rec.Code != http.StatusOK {
		t.Fatalf("the batch answered %d %q, want 200", rec.Code, rec.Body)
	}
	result := decoded[batchResult](t, rec)
	outcomes := make([]string, len(result.Outcomes))
	for i, out := range result.Outcomes {
		outcomes[i] = out.Outcome
		if out.Outcome == "not-found" && (out.Decision != nil || out.Current != nil) {
			t.Errorf("item %d of %s says %+v, want nothing but that it is not found", i, out.Project, out)
		}
	}
	if want := []string{"recorded", "not-found", "not-found", "recorded"}; !slices.Equal(outcomes, want) || result.Recorded != 2 {
		t.Errorf("the outcomes are %q with %d recorded, want %q with 2", outcomes, result.Recorded, want)
	}
	if got := e.count("select count(*) from decisions d join findings f on f.id = d.finding_id join projects p on p.id = f.project_id where p.slug = 'beta'"); got != 0 {
		t.Errorf("beta holds %d decisions, want none", got)
	}
}

// A decision says how many decisions its batch made on its own project, and never that it reached another: the whole
// number would tell a person of one project that there are others.
func TestABatchsSizeIsItsProjectsOwn(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.AddProject("beta")
	e.upload(findingsOf(t, 2))
	e.uploadTo("beta", findingsOf(t, 3))
	items := []map[string]any{item("alpha", 1), item("alpha", 2), item("beta", 1), item("beta", 2), item("beta", 3)}

	result := e.batched(items, nil)

	own, _ := e.SignInOn("one", authz.Viewer, "alpha")
	for name, row := range map[string]struct {
		cookie  *http.Cookie
		project string
		want    int
	}{
		"alpha's viewer":               {own, "alpha", 2},
		"the organization's, of alpha": {e.admin, "alpha", 2},
		"the organization's, of beta":  {e.admin, "beta", 3},
	} {
		rec := e.Do(http.MethodGet, "/v1/projects/"+row.project+"/findings/1", row.cookie, "")
		page := decoded[struct {
			Decisions []decision `json:"decisions"`
		}](t, rec)
		if rec.Code != http.StatusOK || len(page.Decisions) != 1 || page.Decisions[0].Batch == nil || page.Decisions[0].Batch.ID != result.Batch || page.Decisions[0].Batch.Size != row.want {
			t.Errorf("%s: the page answered %d with the decisions %+v, want one of the batch %s, which made %d here", name, rec.Code, page.Decisions, result.Batch, row.want)
		}
	}
	// The answer to who recorded it says the same.
	for i, out := range result.Outcomes {
		want := map[string]int{"alpha": 2, "beta": 3}[out.Project]
		if out.Decision == nil || out.Decision.Batch == nil || out.Decision.Batch.Size != want {
			t.Errorf("item %d of %s says %+v, want a batch of %d", i, out.Project, out.Decision, want)
		}
	}
}

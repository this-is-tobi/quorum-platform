package identity_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// The tests read the API as a client does, as JSON, so that what they hold is the document's words and no Go type's.

// at is the value of a document at a path of keys and indexes.
func at(t testing.TB, doc any, path ...any) any {
	t.Helper()
	for _, step := range path {
		switch step := step.(type) {
		case string:
			object, ok := doc.(map[string]any)
			if !ok {
				t.Fatalf("%v is no object, which has no %q", doc, step)
			}
			doc = object[step]
		case int:
			list, ok := doc.([]any)
			if !ok || step >= len(list) {
				t.Fatalf("%v holds no item %d", doc, step)
			}
			doc = list[step]
		}
	}
	return doc
}

func count(t testing.TB, doc any, path ...any) int {
	t.Helper()
	n, ok := at(t, doc, path...).(float64)
	if !ok {
		t.Fatalf("%v is no number at %v", doc, path)
	}
	return int(n)
}

func text(t testing.TB, doc any, path ...any) string {
	t.Helper()
	s, _ := at(t, doc, path...).(string)
	return s
}

// numbersAt is the integers of a list of a document.
func numbersAt(t testing.TB, doc any, path ...any) []int {
	t.Helper()
	list, _ := at(t, doc, path...).([]any)
	out := make([]int, len(list))
	for i, item := range list {
		out[i] = int(item.(float64))
	}
	return out
}

// get reads a path as the triager does, which must answer 200.
func (e *env) get(path string) map[string]any {
	e.T.Helper()
	rec := e.Do(http.MethodGet, path, e.triager, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("GET %s answered %d %q, want 200", path, rec.Code, rec.Body)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		e.T.Fatalf("GET %s answered %q: %v", path, rec.Body, err)
	}
	return doc
}

func queueQuery(q string) string { return "q=" + url.QueryEscape(q) + "&limit=200" }

const everything = "status:all judgement:all"

// queued is the numbers of the findings a project's queue lists for a filter, the lowest first.
func (e *env) queued(q string) []int {
	e.T.Helper()
	queue := e.get("/v1/projects/alpha/findings?" + queueQuery(q))
	rows, _ := queue["rows"].([]any)
	out := make([]int, len(rows))
	for i, row := range rows {
		out[i] = count(e.T, row, "number")
	}
	slices.Sort(out)
	return out
}

func (e *env) page(finding int) map[string]any {
	e.T.Helper()
	return e.get(fmt.Sprintf("/v1/projects/alpha/findings/%d", finding))
}

// proposalsOf are the proposals of a finding, either side, as the API lists them.
func (e *env) proposalsOf(finding int) []any {
	e.T.Helper()
	list, _ := e.get(fmt.Sprintf("/v1/projects/alpha/findings/%d/proposals", finding))["proposals"].([]any)
	return list
}

// proposalOf is the id of the one proposal that made a finding new, which the finding is the new side of.
func (e *env) proposalOf(finding int) string {
	e.T.Helper()
	var ids []string
	for _, p := range e.proposalsOf(finding) {
		if count(e.T, p, "finding", "number") == finding {
			ids = append(ids, text(e.T, p, "id"))
		}
	}
	if len(ids) != 1 {
		e.T.Fatalf("finding %d is the new side of %d proposals, want 1: %v", finding, len(ids), e.proposalsOf(finding))
	}
	return ids[0]
}

// answer sends a person's answer to a proposal, seen from the finding's page: confirm or split.
func (e *env) answer(cookie *http.Cookie, verb string, finding int, proposal, body string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/proposals/%s/%s", finding, proposal, verb), cookie, body)
}

// confirm confirms the proposal of finding as the triager, which must answer 200 with the proposal confirmed.
func (e *env) confirm(finding int) map[string]any {
	e.T.Helper()
	return e.accept("confirm", "confirmed", finding)
}

func (e *env) split(finding int) map[string]any {
	e.T.Helper()
	return e.accept("split", "split", finding)
}

func (e *env) accept(verb, state string, finding int) map[string]any {
	e.T.Helper()
	rec := e.answer(e.triager, verb, finding, e.proposalOf(finding), "{}")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the %s answered %d %q, want 200", verb, rec.Code, rec.Body)
	}
	var proposal map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &proposal); err != nil {
		e.T.Fatal(err)
	}
	if got := text(e.T, proposal, "state"); got != state {
		e.T.Fatalf("the %s answered the proposal %s, want %s: %v", verb, got, state, proposal)
	}
	return proposal
}

// refused requires an answer to be a problem of the status and the code.
func refused(t testing.TB, rec *httptest.ResponseRecorder, status int, code, title string) {
	t.Helper()
	problem := platformtest.ProblemOf(t, rec)
	if rec.Code != status || problem["code"] != code || (title != "" && problem["title"] != title) {
		t.Errorf("answered %d %v, want %d %s %q", rec.Code, problem, status, code, title)
	}
}

// judge records a judgement of the triager's on a finding.
func (e *env) judge(finding int, value string) {
	e.T.Helper()
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager,
		fmt.Sprintf(`{"axis":"judgement","value":%q}`, value))
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("judging finding %d answered %d %q, want 201", finding, rec.Code, rec.Body)
	}
}

// edited is a project whose finding an edit moved: run 1 finds the first, run 2 the second, which is proposed as the same.
func (e *env) edited(t *testing.T) {
	t.Helper()
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.upload(result(t, 2, nil, verdict(t, second)))
}

func historyStates(t testing.TB, page map[string]any) []string {
	t.Helper()
	items, _ := page["history"].([]any)
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = fmt.Sprintf("%d:%s", count(t, item, "run"), text(t, item, "state"))
	}
	return out
}

func (e *env) deciderName() string {
	if e.person.Name != "" {
		return e.person.Name
	}
	return e.person.Subject
}

func TestConfirmMergesHistoryAndTriage(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first)))
	e.judge(1, "true")
	e.upload(result(t, 2, nil, verdict(t, second)))
	e.upload(result(t, 3, nil, verdict(t, second)))
	if got, want := historyStates(t, e.page(1)), []string{"1:found", "2:not-seen", "3:not-seen"}; !slices.Equal(got, want) {
		t.Fatalf("before the answer #1's history reads %v, want %v", got, want)
	}

	proposal := e.accept("confirm", "confirmed", 2)

	if name := text(t, proposal, "decidedBy", "name"); name != e.deciderName() || text(t, proposal, "decidedAt") == "" {
		t.Errorf("the confirmed proposal says %v, want the person who confirmed it, %q, and when", proposal, e.deciderName())
	}
	canonical := e.page(1)
	if got, want := historyStates(t, canonical), []string{"1:found", "2:found", "3:found"}; !slices.Equal(got, want) {
		t.Errorf("#1's history reads %v, want %v: the runs of #2 are its own", got, want)
	}
	if got := text(t, canonical, "judgement", "value"); got != "true" || len(at(t, canonical, "decisions").([]any)) != 1 {
		t.Errorf("#1's judgement is %q with %v, want the decision it held to hold", got, canonical["decisions"])
	}
	if got := numbersAt(t, canonical, "aliases"); !slices.Equal(got, []int{2}) {
		t.Errorf("#1's aliases are %v, want [2]", got)
	}
	if canonical["mergedInto"] != nil {
		t.Errorf("#1 says it was merged into %v, want it the canonical finding", canonical["mergedInto"])
	}
	if lastRun, runs, shown := count(t, canonical, "lastRun"), count(t, canonical, "runs"), count(t, canonical, "occurrence", "run", "number"); lastRun != 3 || runs != 3 || shown != 3 {
		t.Errorf("#1 was last found in run %d by %d runs and shows run %d, want 3, 3 and 3: its own run and the two of #2", lastRun, runs, shown)
	}

	alias := e.page(2)
	merged := at(t, alias, "mergedInto")
	if count(t, merged, "number") != 1 || text(t, merged, "by", "name") != e.deciderName() || text(t, merged, "at") == "" {
		t.Errorf("#2 says it was merged into %v, want #1, by the person who confirmed it and when", merged)
	}
	if aliases, _ := alias["aliases"].([]any); len(aliases) != 0 {
		t.Errorf("#2 has the aliases %v, want none", aliases)
	}

	if got := e.queued(everything); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue lists %v, want #1 alone: #2 is in no queue", got)
	}
	across := e.get("/v1/findings?" + queueQuery(everything))
	if got := count(t, across, "shown"); got != 1 {
		t.Errorf("the queue across projects shows %d findings, want 1", got)
	}
	if got := e.proposalsOf(1); len(got) != 1 || text(t, got[0], "state") != "confirmed" {
		t.Errorf("#1's proposals are %v, want the one, confirmed: a proposal is listed from either of its findings", got)
	}
}

func TestAConfirmKeepsHowLongThePersonTook(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		want       *int32
	}{
		{"as sent", `{"elapsedMs":4200}`, ptr[int32](4200)},
		{"a day at most", `{"elapsedMs":9000000000}`, ptr[int32](86_400_000)},
		{"never below none", `{"elapsedMs":-5}`, ptr[int32](0)},
		{"none sent", `{}`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, platformtest.Options{})
			e.edited(t)

			rec := e.answer(e.triager, "confirm", 2, e.proposalOf(2), tc.body)

			if rec.Code != http.StatusOK {
				t.Fatalf("the confirm answered %d %q, want 200", rec.Code, rec.Body)
			}
			var kept *int32
			e.AsOwner(func(o platformtest.Owner) {
				o.Scan([]any{&kept}, "select decision_ms from match_proposals where state = 'confirmed'")
			})
			if (kept == nil) != (tc.want == nil) || (kept != nil && *kept != *tc.want) {
				t.Errorf("the proposal kept %v ms, want %v", kept, tc.want)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

// A decision's body is required, and answers an empty request 400 request.invalid, which is what the answer to a
// proposal does as well: the body is a JSON object, {} when the person gives no time, and never nothing.
func TestTheAnswersBodyIsRequiredAsADecisionsIs(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)

	decided := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, "")
	want := platformtest.ProblemOf(t, decided)
	if decided.Code != http.StatusBadRequest || want["code"] != "request.invalid" {
		t.Fatalf("a decision with no body answered %d %q, want 400 request.invalid", decided.Code, decided.Body)
	}
	for _, verb := range []string{"confirm", "split"} {
		rec := e.answer(e.triager, verb, 2, id, "")
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusBadRequest || problem["code"] != want["code"] || problem["title"] != want["title"] {
			t.Errorf("a %s with no body answered %d %q, want %q, as a decision's is", verb, rec.Code, rec.Body, decided.Body)
		}
	}
	if got := text(t, e.proposalsOf(2)[0], "state"); got != "pending" {
		t.Errorf("the proposal is %s after two refused answers, want it pending", got)
	}
	// {} is the answer that gives no time.
	if rec := e.answer(e.triager, "split", 2, id, "{}"); rec.Code != http.StatusOK {
		t.Errorf("a split with {} answered %d %q, want 200", rec.Code, rec.Body)
	}
}

func TestTheAnswersBodyRefusesWhatItDoesNotKnow(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)

	for _, verb := range []string{"confirm", "split"} {
		rec := e.answer(e.triager, verb, 2, id, `{"elapsedMs":10,"decidedBy":"someone"}`)
		if rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "request.invalid" {
			t.Errorf("a %s with a field it does not know answered %d %q, want 422 request.invalid", verb, rec.Code, rec.Body)
		}
	}
	if got := text(t, e.proposalsOf(2)[0], "state"); got != "pending" {
		t.Errorf("the proposal is %s after two refused answers, want it pending", got)
	}
}

func TestAProposalOfAnotherFindingOrNoneIsNotFound(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, other, inFunction("elsewhere"))))
	e.upload(result(t, 2, nil, verdict(t, second), verdict(t, third, inFunction("elsewhere"))))
	const title = "No proposal of this id for this finding."
	id := e.proposalOf(3)

	for _, tc := range []struct {
		name     string
		finding  int
		proposal string
	}{
		{"a proposal that is about two others", 2, id},
		{"an id nothing holds", 3, "6f1c7a2e-0a43-4f6b-9a41-6a5c1e2d3b4f"},
	} {
		for _, verb := range []string{"confirm", "split"} {
			t.Run(tc.name+", "+verb, func(t *testing.T) {
				refused(t, e.answer(e.triager, verb, tc.finding, tc.proposal, "{}"), http.StatusNotFound, "proposal.not-found", title)
			})
		}
	}
	t.Run("a finding the project does not hold", func(t *testing.T) {
		refused(t, e.answer(e.triager, "confirm", 99, id, "{}"), http.StatusNotFound, "finding.not-found", "")
	})
	t.Run("an id that is none", func(t *testing.T) {
		if rec := e.answer(e.triager, "confirm", 3, "not-an-id", "{}"); rec.Code != http.StatusUnprocessableEntity {
			t.Errorf("answered %d %q, want 422", rec.Code, rec.Body)
		}
	})
	if got := e.proposalsOf(3); len(got) != 1 || text(t, got[0], "state") != "pending" {
		t.Errorf("the proposal is %v after the refusals, want it pending", got)
	}
}

func TestAProposalIsListedFromEitherFindingWithWhatAPersonDecidesBy(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)

	for _, finding := range []int{1, 2} {
		list := e.proposalsOf(finding)
		if len(list) != 1 {
			t.Fatalf("finding %d lists %d proposals, want the one", finding, len(list))
		}
		p := list[0].(map[string]any)
		if text(t, p, "state") != "pending" || count(t, p, "run") != 2 || text(t, p, "profile") != "code-review" || text(t, p, "function") != handleUpload || text(t, p, "category") != "logic-error" {
			t.Errorf("finding %d lists %v, want it pending, from run 2, of the profile, category and function the two share", finding, p)
		}
		if p["decidedBy"] != nil || p["decidedAt"] != nil {
			t.Errorf("finding %d lists %v, want nobody to have decided it", finding, p)
		}
		now, old := at(t, p, "finding"), at(t, p, "candidate")
		if count(t, now, "number") != 2 || count(t, old, "number") != 1 || count(t, now, "lastRun") != 2 || count(t, old, "lastRun") != 1 {
			t.Errorf("finding %d lists %v, want the new finding #2 (run 2) and the candidate #1 (run 1)", finding, p)
		}
		for _, side := range []any{now, old} {
			if text(t, side, "file") != "src/handler.ts" || count(t, side, "line") != 42 || text(t, side, "summary") == "" || text(t, side, "evidence") == "" {
				t.Errorf("a side of the proposal is %v, want the file, line, summary and evidence of its last occurrence", side)
			}
		}
	}

	t.Run("each page names the proposal and the role of its finding", func(t *testing.T) {
		id := e.proposalOf(2)
		for finding, want := range map[int]struct {
			role  string
			other int
		}{2: {"new", 1}, 1: {"candidate", 2}} {
			ref := at(t, e.page(finding), "proposal")
			if text(t, ref, "id") != id || text(t, ref, "role") != want.role || count(t, ref, "other") != want.other {
				t.Errorf("#%d's page names the proposal %v, want %s as the %s, the other finding #%d", finding, ref, id, want.role, want.other)
			}
		}
	})

	t.Run("a finding with no proposal lists none", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{})
		e.upload(result(t, 1, nil, verdict(t, first)))
		if got := e.proposalsOf(1); len(got) != 0 {
			t.Errorf("a finding nobody proposed lists %v, want none", got)
		}
		if ref := e.page(1)["proposal"]; ref != nil {
			t.Errorf("its page names the proposal %v, want none", ref)
		}
	})
}

// queryText is the text of a named query of internal/store/queries, as the database takes it from sqlc: the comments and the final
// semicolon dropped, and the named arguments the positional ones of the order they are given.
func queryText(t *testing.T, file, name string, args ...string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "store", "queries", file))
	if err != nil {
		t.Fatal(err)
	}
	_, block, found := strings.Cut(string(data), "-- name: "+name+" ")
	if !found {
		t.Fatalf("%s holds no query %s", file, name)
	}
	block, _, _ = strings.Cut(block, "\n-- name: ")
	_, block, _ = strings.Cut(block, "\n")
	var lines []string
	for line := range strings.Lines(block) {
		if !strings.HasPrefix(line, "--") {
			lines = append(lines, line)
		}
	}
	text := strings.TrimSpace(strings.Join(lines, ""))
	text = strings.TrimSuffix(text, ";")
	for i, arg := range args {
		text = strings.NewReplacer("sqlc.arg("+arg+")", fmt.Sprintf("$%d", i+1), "sqlc.narg("+arg+")", fmt.Sprintf("$%d", i+1)).Replace(text)
	}
	return text
}

// rowsRead is how many rows a plan's scans of the tables read, as it ran: the rows each node returned and the rows its filters
// dropped, for each time it ran.
func rowsRead(plan map[string]any, tables ...string) (n int) {
	number := func(key string) int {
		v, _ := plan[key].(float64)
		return int(v)
	}
	if name, _ := plan["Relation Name"].(string); slices.Contains(tables, name) {
		n += (number("Actual Rows") + number("Rows Removed by Filter") + number("Rows Removed by Index Recheck")) * number("Actual Loops")
	}
	children, _ := plan["Plans"].([]any)
	for _, child := range children {
		n += rowsRead(child.(map[string]any), tables...)
	}
	return n
}

// The card on a finding's page, and each answer twice, read the proposals of one finding: the two findings of each, and what each
// last said. A read that went by finding_state, which is every finding of the organization, grew with them (the card's is on every
// page of a finding with a proposal, and an answer's is held against the project's uploads): over a project of thousands of findings
// the plan of the read reads a handful of rows of findings and occurrences, those of the two it names, and not the project's.
func TestTheProposalsOfAFindingAreReadWithoutReadingTheOrganization(t *testing.T) {
	const others, most = 3000, 40
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at, occurrences)
			select app_org(), p.id, 100 + i, 'filler:' || i::text, 'security', 'src/filler' || (i % 50)::text || '.ts', 'other', 'fn' || i::text, 2, 2, now(), now(), 1
			from projects p cross join generate_series(1, $1::int) i where p.slug = 'alpha'`, others)
		o.Exec(`insert into occurrences (org_id, run_id, finding_id, list, position, line, category, rule, summary, kept_votes, total_votes, confidence, function)
			select app_org(), r.id, f.id, 'kept', f.number, 10, f.category, 'rule', 'Filler ' || f.number::text, 3, 3, 'high', f.function
			from findings f join runs r on r.project_id = f.project_id and r.number = 2 where f.fingerprint like 'filler:%'`)
		o.Exec("analyze findings")
		o.Exec("analyze occurrences")
	})
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
		t.Fatal(err)
	}
	var project, finding string
	if err := tx.QueryRow(ctx, "select p.id::text, f.id::text from projects p join findings f on f.project_id = p.id where p.slug = 'alpha' and f.number = 2").Scan(&project, &finding); err != nil {
		t.Fatal(err)
	}

	var plan []byte
	query := "explain (analyze, format json) " + queryText(t, "proposals.sql", "FindingProposals", "project_id", "finding", "proposal")
	if err := tx.QueryRow(ctx, query, project, finding, nil).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	var plans []struct{ Plan map[string]any }
	if err := json.Unmarshal(plan, &plans); err != nil || len(plans) != 1 {
		t.Fatalf("the plan is %s: %v", plan, err)
	}

	read := rowsRead(plans[0].Plan, "findings", "occurrences")
	t.Logf("the plan of the proposals of #2 reads %d rows of findings and occurrences, of a project of %d findings", read, others+2)
	if read > most {
		t.Errorf("the plan of the proposals of #2 reads %d rows of findings and occurrences, want at most %d, of a project of %d findings", read, most, others+2)
	}
}

// A candidate that its alias stood in for in its last run is shown as that run's occurrence of the alias, as finding_state reads it: the
// card says what the finding was last found to say, whichever of its fingerprints that was.
func TestAProposalShowsTheOccurrenceOfTheAliasThatIsTheCandidatesLast(t *testing.T) {
	const said = "The row was edited again, and the handler still returns early."
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.confirm(2)
	e.upload(result(t, 3, nil, verdict(t, second, func(v map[string]any) { v["summary"] = said })))
	e.upload(result(t, 4, nil, verdict(t, third)))

	list := e.proposalsOf(3)

	if len(list) != 1 {
		t.Fatalf("#3 lists %d proposals, want the one", len(list))
	}
	candidate := at(t, list[0], "candidate")
	if count(t, candidate, "number") != 1 || count(t, candidate, "lastRun") != 3 || text(t, candidate, "summary") != said {
		t.Errorf("the candidate of #3 is %v, want #1, last found in run 3, saying what its alias #2 said there", candidate)
	}
}

func TestSplitKeepsBothAndIsFinal(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)

	split := e.split(2)

	if text(t, split, "decidedBy", "name") != e.deciderName() || text(t, split, "decidedAt") == "" {
		t.Errorf("the split proposal says %v, want the person who split it and when", split)
	}
	if got := e.queued(everything); !slices.Equal(got, []int{1, 2}) {
		t.Errorf("the queue lists %v, want both findings", got)
	}
	if e.page(2)["mergedInto"] != nil || e.page(1)["aliases"] != nil && len(e.page(1)["aliases"].([]any)) != 0 {
		t.Error("a split merged what it kept apart")
	}
	if ref := e.page(2)["proposal"]; ref != nil {
		t.Errorf("#2's page names the proposal %v, want none: a split proposal is answered", ref)
	}
	for _, verb := range []string{"confirm", "split"} {
		refused(t, e.answer(e.triager, verb, 2, id, "{}"), http.StatusConflict, "proposal.decided", "The proposal was confirmed or split already.")
	}
	if got := e.proposalsOf(2); len(got) != 1 || text(t, got[0], "state") != "split" {
		t.Errorf("the proposal is %v after the refused answers, want it split", got)
	}
	e.upload(result(t, 3, nil, verdict(t, third)))
	e.requireProposals(
		proposal{Finding: 2, Candidate: 1, State: "split", Run: 2},
		proposal{Finding: 3, Candidate: 2, State: "pending", Run: 3},
	)
}

func TestAConfirmedProposalCannotBeDecidedAgain(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)
	e.confirm(2)

	for _, finding := range []int{1, 2} {
		for _, verb := range []string{"confirm", "split"} {
			refused(t, e.answer(e.triager, verb, finding, id, "{}"), http.StatusConflict, "proposal.decided", "The proposal was confirmed or split already.")
		}
	}
}

// A candidate that a confirm made an alias stands for the canonical finding from then on: a new finding that was proposed as the alias
// is proposed as the canonical finding, as a person who confirms that #2 is #1 expects #3 to be #1 where it was #2, whichever of the two
// proposals they answer first. The proposals that cannot be pointed at it are superseded: those whose new finding is the canonical
// finding itself, and those whose pair a person answered already.
func TestAConfirmPointsTheProposalsThatNameTheAliasAtTheCanonicalAndSupersedesTheRest(t *testing.T) {
	t.Run("the older proposal answered first ends with the newer proposed as the canonical", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{})
		e.edited(t)
		e.upload(result(t, 3, nil, verdict(t, third)))
		// #3 is proposed as #2, the candidate seen most recently: the older proposal, #2 as #1, is answered first.
		e.requireProposals(
			proposal{Finding: 2, Candidate: 1, State: "pending", Run: 2},
			proposal{Finding: 3, Candidate: 2, State: "pending", Run: 3},
		)

		e.confirm(2)

		e.requireProposals(
			proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2},
			proposal{Finding: 3, Candidate: 1, State: "pending", Run: 3},
		)
		ref := at(t, e.page(3), "proposal")
		if count(t, ref, "other") != 1 || text(t, ref, "role") != "new" {
			t.Errorf("#3's page names the proposal %v, want it as the new finding, of #1", ref)
		}
		if got := count(t, at(t, e.proposalsOf(1)[1], "candidate"), "number"); got != 1 {
			t.Errorf("#3's proposal names the candidate #%d, want #1", got)
		}
		e.confirm(3)
		if got := numbersAt(t, e.page(1), "aliases"); !slices.Equal(got, []int{2, 3}) {
			t.Errorf("#1's aliases are %v, want [2 3]: the proposal that was pointed at #1 merged #3 into it", got)
		}
		if got := e.queued(everything); !slices.Equal(got, []int{1}) {
			t.Errorf("the queue lists %v, want #1 alone", got)
		}
	})

	t.Run("a pair a person answered before is superseded", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{})
		e.edited(t)
		e.upload(result(t, 3, nil, verdict(t, third)))
		later := e.proposalOf(3)
		// #1 was proposed as #3 in a run read late, and a person said the two are two findings.
		e.decide("split", 1, 3)

		e.confirm(2)

		e.requireProposals(
			proposal{Finding: 1, Candidate: 3, State: "split", Run: 1},
			proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2},
			proposal{Finding: 3, Candidate: 2, State: "superseded", Run: 3},
		)
		for _, verb := range []string{"confirm", "split"} {
			refused(t, e.answer(e.triager, verb, 3, later, "{}"), http.StatusConflict, "proposal.merged", "One of the two findings was merged into another since.")
		}
		if ref := e.page(3)["proposal"]; ref != nil {
			t.Errorf("#3's page names the proposal %v, want none: it was superseded", ref)
		}
	})

	t.Run("a proposal of the canonical finding itself is superseded", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{})
		e.edited(t)
		// #1, which a run read late made, may be #2, which the confirm makes its alias: #1 cannot be proposed as itself.
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id)
				select app_org(), f.project_id, f.id, c.id, r.id from findings f, findings c, runs r
				where f.number = 1 and c.number = 2 and r.project_id = f.project_id and r.number = 1`)
		})

		e.confirm(2)

		e.requireProposals(
			proposal{Finding: 1, Candidate: 2, State: "superseded", Run: 1},
			proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2},
		)
	})
}

// A confirm reads the proposal before it holds the findings, and a confirm of the proposal that names its candidate may commit between
// the two: the proposal then names the canonical finding, and the first confirm would merge into a finding that is an alias now. It is
// refused as one of the findings merged since, and merges nothing, and the other confirm's pointing of the proposal holds.
func TestAConfirmThatReadTheProposalBeforeItWasPointedAtTheCanonicalIsRefused(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.upload(result(t, 3, nil, verdict(t, third)))
	older, newer := e.proposalOf(2), e.proposalOf(3)
	// Both confirms read their proposals, and wait for #2, in the order they were sent: the confirm of #2 as #1 holds it first and
	// commits, and the confirm of #3 as #2 holds it after, having read that #2 is its candidate.
	release := e.holdFinding(2)

	answers := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	wg.Go(func() { answers[0] = e.answer(e.triager, "confirm", 2, older, "{}") })
	waitForBlocked(t, e.Platform, 1)
	wg.Go(func() { answers[1] = e.answer(e.triager, "confirm", 3, newer, "{}") })
	waitForBlocked(t, e.Platform, 2)
	release()
	wg.Wait()

	if answers[0].Code != http.StatusOK {
		t.Fatalf("the confirm of #2 answered %d %q, want 200", answers[0].Code, answers[0].Body)
	}
	refused(t, answers[1], http.StatusConflict, "proposal.merged", "One of the two findings was merged into another since.")
	e.requireProposals(
		proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2},
		proposal{Finding: 3, Candidate: 1, State: "pending", Run: 3},
	)
	if got := e.page(3)["mergedInto"]; got != nil {
		t.Errorf("#3 says it was merged into %v, want it left as it was: the refused confirm merged nothing", got)
	}
	if got := e.queued(everything); !slices.Equal(got, []int{1, 3}) {
		t.Errorf("the queue lists %v, want #1 and #3", got)
	}
}

// An answer reads the proposal from the page of the finding the person is on, and a confirm of another proposal may point it at
// another finding between that read and the update: #3 proposed as #2, read from #2's page, is #3 proposed as #1 when #2 is merged
// into #1, and #2 is on neither side of it. A split that read it before is refused as one of the findings merged since, with nothing
// written, and the confirm's pointing of the proposal holds.
func TestASplitThatReadTheProposalBeforeItWasPointedAtTheCanonicalIsRefused(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.upload(result(t, 3, nil, verdict(t, third)))
	older, newer := e.proposalOf(2), e.proposalOf(3)
	// The confirm of #2 as #1 waits to point #3's proposal at #1, which another transaction holds, and the split of that proposal from
	// #2's page, sent after, has read it and waits to update it behind the confirm: when the proposal is let go, the confirm points it first.
	release := e.holdProposal(newer)

	answers := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	wg.Go(func() { answers[0] = e.answer(e.triager, "confirm", 2, older, "{}") })
	waitForBlocked(t, e.Platform, 1)
	wg.Go(func() { answers[1] = e.answer(e.triager, "split", 2, newer, "{}") })
	waitForBlocked(t, e.Platform, 2)
	release()
	wg.Wait()

	if answers[0].Code != http.StatusOK {
		t.Fatalf("the confirm of #2 answered %d %q, want 200", answers[0].Code, answers[0].Body)
	}
	refused(t, answers[1], http.StatusConflict, "proposal.merged", "One of the two findings was merged into another since.")
	e.requireProposals(
		proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2},
		proposal{Finding: 3, Candidate: 1, State: "pending", Run: 3},
	)
}

// The alias of an alias follows it: where #3 was merged into #2 and #2 is merged into #1, #3 is #1's.
func TestAnAliasOfAnAliasFollowsItWhenItIsMergedInTurn(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.upload(result(t, 3, nil, verdict(t, third)))

	e.confirm(3)
	e.confirm(2)

	if got := numbersAt(t, e.page(1), "aliases"); !slices.Equal(got, []int{2, 3}) {
		t.Errorf("#1's aliases are %v, want [2 3]", got)
	}
	if got := count(t, e.page(3), "mergedInto", "number"); got != 1 {
		t.Errorf("#3 says it was merged into #%d, want #1: no alias is merged into another alias", got)
	}
	if got := e.queued(everything); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue lists %v, want #1 alone", got)
	}
	if got, want := historyStates(t, e.page(1)), []string{"1:found", "2:found", "3:found"}; !slices.Equal(got, want) {
		t.Errorf("#1's history reads %v, want %v: the runs of both aliases", got, want)
	}
	if got := count(t, e.page(1), "runs"); got != 3 {
		t.Errorf("#1 was found by %d runs, want 3", got)
	}
}

// A run that holds the alias's fingerprint found the canonical finding: a finding that run makes is no reason to ask whether
// it is the one the run found, and the alias is no finding to be the same as.
func TestAFindingMadeBesideAnAliasIsNotProposedAsItsCanonical(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.confirm(2)

	e.upload(result(t, 3, nil, verdict(t, second), verdict(t, third)))

	e.requireProposals(proposal{Finding: 2, Candidate: 1, State: "confirmed", Run: 2})
	if got := e.proposalsOf(3); len(got) != 0 {
		t.Errorf("#3 has the proposals %v, want none: run 3 found #1 by its alias's fingerprint, and #2 is merged", got)
	}
}

func TestALaterOccurrenceOfTheAliasesFingerprintTouchesTheCanonical(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.confirm(2)

	e.upload(result(t, 3, nil, verdict(t, second)))

	type row struct {
		number, lastRun, occurrences int
		seenLast                     bool
	}
	var rows []row
	e.AsOwner(func(o platformtest.Owner) {
		var raw string
		o.Scan([]any{&raw}, `select json_agg(json_build_array(f.number, f.last_run, f.occurrences,
				f.last_seen_at = (select received_at from runs where number = 3)) order by f.number)::text from findings f`)
		var found [][]any
		if err := json.Unmarshal([]byte(raw), &found); err != nil {
			t.Fatal(err)
		}
		for _, r := range found {
			rows = append(rows, row{int(r[0].(float64)), int(r[1].(float64)), int(r[2].(float64)), r[3].(bool)})
		}
	})
	if want := []row{{1, 3, 3, true}, {2, 3, 2, true}}; !slices.Equal(rows, want) {
		t.Errorf("the findings read %+v, want %+v: run 3 touches #2, whose fingerprint it found, and #1, which it counts for", rows, want)
	}
	var owner []int
	e.AsOwner(func(o platformtest.Owner) {
		var raw string
		o.Scan([]any{&raw}, `select json_agg(f.number)::text from occurrences o join findings f on f.id = o.finding_id
			join runs r on r.id = o.run_id where r.number = 3`)
		if err := json.Unmarshal([]byte(raw), &owner); err != nil {
			t.Fatal(err)
		}
	})
	if !slices.Equal(owner, []int{2}) {
		t.Errorf("run 3's occurrences are of %v, want #2's alone: no occurrence moves", owner)
	}

	page := e.page(1)
	if count(t, page, "lastRun") != 3 || count(t, page, "occurrence", "run", "number") != 3 || count(t, page, "runs") != 3 {
		t.Errorf("#1's page reads run %d, occurrence of run %d, %d runs, want 3, 3 and 3", count(t, page, "lastRun"), count(t, page, "occurrence", "run", "number"), count(t, page, "runs"))
	}
	if got, want := historyStates(t, page), []string{"1:found", "2:found", "3:found"}; !slices.Equal(got, want) {
		t.Errorf("#1's history reads %v, want %v", got, want)
	}
	if got := e.queued(everything); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue lists %v, want #1 alone", got)
	}
	if got := e.queued("status:all judgement:all run:3"); !slices.Equal(got, []int{1}) {
		t.Errorf("the queue of the findings run 3 holds lists %v, want #1, which run 3 found as #2", got)
	}

	t.Run("a decision names the run its person was shown, which holds the alias's occurrence", func(t *testing.T) {
		rec := e.Do(http.MethodPost, "/v1/projects/alpha/findings/1/decisions", e.triager, `{"axis":"judgement","value":"true","run":3}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("the decision answered %d %q, want 201", rec.Code, rec.Body)
		}
		var kept int
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&kept}, "select (evidence ->> 'run')::int from decisions")
		})
		if kept != 3 {
			t.Errorf("the decision kept the occurrence of run %d, want 3", kept)
		}
	})
}

// A run that found the alias found the finding: where it holds no occurrence of the canonical's own fingerprint, the finding is
// not one it did not see, and the alias is none to be missed from the runs that found the canonical's.
func TestARunThatFoundTheAliasDoesNotReadTheCanonicalAsNotSeen(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	e.markAsCI(2, 7)
	before := e.runStats()
	if run := before[1]; run.notSeen != 1 || run.fresh != 1 || e.change().notSeen != 1 || e.change().fresh != 1 {
		t.Fatalf("before the answer run 2 reads %+v and its change line %+v, want #1 not seen and #2 new", run, e.change())
	}

	e.confirm(2)
	e.upload(result(t, 3, nil, verdict(t, first)))

	stats := e.runStats()
	if got := stats[1]; got.notSeen != 0 || got.fresh != 0 || got.kept != 1 {
		t.Errorf("run 2 reads %+v, want #1 seen (as #2), no finding new, and its 1 kept finding", got)
	}
	if got := stats[2]; got.notSeen != 0 || got.kept != 1 {
		t.Errorf("run 3 reads %+v, want nothing not seen: it found #1, and #2 is no finding of its own", got)
	}
	if got := e.change(); got.notSeen != 0 || got.fresh != 0 || got.run != 2 {
		t.Errorf("the change line of run 2 reads %+v, want no finding new and none not seen", got)
	}
	if got, want := historyStates(t, e.page(1)), []string{"1:found", "2:found", "3:found"}; !slices.Equal(got, want) {
		t.Errorf("#1's history reads %v, want %v", got, want)
	}
}

type runStat struct{ run, kept, fresh, notSeen int }

// runStats are the numbers of the runs' graphs that a confirm moves.
func (e *env) runStats() []runStat {
	e.T.Helper()
	runs, _ := e.get("/v1/stats/runs?project=alpha")["runs"].([]any)
	out := make([]runStat, len(runs))
	for i, r := range runs {
		out[i] = runStat{count(e.T, r, "number"), count(e.T, r, "kept"), count(e.T, r, "new"), count(e.T, r, "notSeenReviewedWhole")}
	}
	return out
}

type changeLine struct{ run, fresh, notSeen int }

func (e *env) change() changeLine {
	e.T.Helper()
	change := at(e.T, e.get("/v1/projects/alpha"), "summary", "change")
	return changeLine{count(e.T, change, "run"), count(e.T, change, "new"), count(e.T, change, "notSeen")}
}

// markAsCI makes a run a pull request's, as a CI job's submission leaves it.
func (e *env) markAsCI(run, pullRequest int) {
	e.T.Helper()
	claims := fmt.Sprintf(`{"forge":"github","host":"github.com","repository":"example/project","repositoryId":74,
		"workflow":".github/workflows/quorum.yml","ref":"refs/pull/%d/merge","event":"pull_request","pullRequest":%d,
		"commit":"3333333333333333333333333333333333333333","runId":1234,"runAttempt":1}`, pullRequest, pullRequest)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec("update runs set provenance = 'ci', uploaded_by = null, claims = $1::jsonb where number = $2", claims, run)
	})
}

// counts are the numbers of every route that counts findings, by what they count.
func counts(t *testing.T, e *env) map[string]int {
	n := map[string]int{}
	queue := e.get("/v1/projects/alpha/findings?" + queueQuery(everything))
	n["the project's queue shows"], n["the project's queue holds"] = count(t, queue, "shown"), count(t, queue, "total")
	across := e.get("/v1/findings?" + queueQuery(everything))
	n["the queue across projects shows"], n["the queue across projects holds"] = count(t, across, "shown"), count(t, across, "total")
	summary := at(t, e.get("/v1/projects/alpha"), "summary")
	n["the project's open"], n["the project's undecided"] = count(t, summary, "open", "total"), count(t, summary, "triage", "undecided")
	n["the project's undecided tile"], n["the project's stale"] = count(t, summary, "undecided", "count"), count(t, summary, "noDecisionAfter14Days", "count")
	n["the project's judged"] = count(t, summary, "judgedLast7Days")
	n["the project's suppressed"] = count(t, summary, "suppressed")
	overview := e.get("/v1/stats/summary")
	n["the overview's open"], n["the overview's undecided"] = count(t, overview, "open", "count"), count(t, overview, "undecided", "count")
	n["the overview's stale"], n["the overview's shown for 14 days"] = count(t, overview, "noDecisionAfter14Days", "count"), count(t, overview, "noDecisionAfter14Days", "of")
	n["the overview's judged"] = count(t, overview, "judgedLast7Days")
	n["the overview's suppressed"] = count(t, overview, "suppressed")
	n["the open findings of the projects"] = count(t, e.get("/v1/stats/open?by=project"), "groups", 0, "open", "count")
	n["the open findings of the profiles"] = count(t, e.get("/v1/stats/open?by=profile&project=alpha"), "groups", 0, "open", "count")
	n["the findings of the oldest age"] = count(t, e.get("/v1/stats/age"), "bins", 2, "undecided", "count")
	var list []any
	if rec := e.Do(http.MethodGet, "/v1/projects", e.triager, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list) != 1 {
		t.Fatalf("the project list answered %d %q, want the one project", rec.Code, rec.Body)
	}
	n["the project list's open"], n["the project list's undecided"] = count(t, list[0], "counts", "open", "count"), count(t, list[0], "counts", "undecided", "count")
	for _, item := range e.get("/v1/attention")["items"].([]any) {
		n["the attention card's "+text(t, item, "kind")] = count(t, item, "count")
	}
	for _, week := range e.get("/v1/stats/judgement-time")["weeks"].([]any) {
		n["the judged findings of the weeks"] += count(t, week, "judged")
	}
	for _, group := range e.get("/v1/stats/held?by=level&project=alpha")["groups"].([]any) {
		n["the judged findings held to the panel"] += count(t, group, "judged")
	}
	runs := e.runStats()
	n["run 2's kept findings"], n["run 2's new findings"] = runs[1].kept, runs[1].fresh
	n["the queue hides"] = count(t, queue, "hidden", "suppressed")
	return n
}

// Review Focus 5: every number the queue and the dashboards give counts the canonical finding once, and an alias's decisions
// are no one's judgement.
func TestAMergedFindingIsCountedOnce(t *testing.T) {
	// Two months on, so that both findings are old enough to count as stale and as old.
	ahead := func() time.Time { return time.Now().Add(60 * 24 * time.Hour) }

	t.Run("findings nobody judged", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{Clock: ahead})
		e.edited(t)
		before := counts(t, e)
		for name, want := range map[string]int{
			"the project's queue shows": 2, "the project's queue holds": 2, "the queue across projects shows": 2, "the queue across projects holds": 2,
			"the project's open": 2, "the project's undecided": 2, "the project's undecided tile": 2, "the project's stale": 2,
			"the overview's open": 2, "the overview's undecided": 2, "the overview's stale": 2, "the overview's shown for 14 days": 2,
			"the open findings of the projects": 2, "the open findings of the profiles": 2, "the findings of the oldest age": 2,
			"the project list's open": 2, "the project list's undecided": 2,
			"the attention card's new-not-judged": 1, "the attention card's undecided-old": 2,
			"run 2's kept findings": 1, "run 2's new findings": 1,
		} {
			if before[name] != want {
				t.Errorf("before the answer %s %d, want %d", name, before[name], want)
			}
		}

		e.confirm(2)

		after := counts(t, e)
		for name, want := range map[string]int{
			"the project's queue shows": 1, "the project's queue holds": 1, "the queue across projects shows": 1, "the queue across projects holds": 1,
			"the project's open": 1, "the project's undecided": 1, "the project's undecided tile": 1, "the project's stale": 1,
			"the overview's open": 1, "the overview's undecided": 1, "the overview's stale": 1, "the overview's shown for 14 days": 1,
			"the open findings of the projects": 1, "the open findings of the profiles": 1, "the findings of the oldest age": 1,
			"the project list's open": 1, "the project list's undecided": 1,
			"the attention card's new-not-judged": 0, "the attention card's undecided-old": 1,
			"run 2's kept findings": 1, "run 2's new findings": 0,
		} {
			if after[name] != want {
				t.Errorf("after the answer %s %d, want %d", name, after[name], want)
			}
		}
	})

	t.Run("findings a person judged", func(t *testing.T) {
		e := newEnv(t, platformtest.Options{Clock: ahead})
		e.edited(t)
		e.judge(1, "true")
		e.judge(2, "true")
		before := counts(t, e)
		for name, want := range map[string]int{
			"the project's judged": 2, "the overview's judged": 2, "the judged findings of the weeks": 2, "the judged findings held to the panel": 2,
		} {
			if before[name] != want {
				t.Errorf("before the answer %s %d, want %d", name, before[name], want)
			}
		}

		e.confirm(2)

		after := counts(t, e)
		for name, want := range map[string]int{
			"the project's judged": 1, "the overview's judged": 1, "the judged findings of the weeks": 1, "the judged findings held to the panel": 1,
		} {
			if after[name] != want {
				t.Errorf("after the answer %s %d, want %d: a decision of an alias stays in its record, unread", name, after[name], want)
			}
		}
		if got := e.queued(everything); !slices.Equal(got, []int{1}) {
			t.Errorf("the queue lists %v, want #1 alone", got)
		}
	})
}

// RC33: a suppressed finding is work no one has to do, so no count of work to do holds it, and the open counts do, with the findings
// that are suppressed among them said apart.
func TestASuppressedFindingIsLeftOutOfEveryCountOfWork(t *testing.T) {
	// Two months on, so that both findings are old enough to count as stale and as old.
	ahead := func() time.Time { return time.Now().Add(60 * 24 * time.Hour) }

	for _, tc := range []struct {
		name       string
		suppressed int
		want       map[string]int
	}{
		{"the new finding of a proposal is suppressed", 2, map[string]int{
			// Finding 2 is what a pending proposal is about, and what run 2 made.
			"the project's queue shows": 1, "the project's queue holds": 2, "the queue across projects shows": 1, "the queue across projects holds": 2,
			"the queue hides": 1, "the project's open": 2, "the project's undecided": 1, "the project's undecided tile": 1, "the project's stale": 1,
			"the project's suppressed": 1, "the overview's open": 2, "the overview's undecided": 1, "the overview's stale": 1,
			"the overview's shown for 14 days": 1, "the overview's suppressed": 1,
			"the open findings of the projects": 2, "the open findings of the profiles": 2, "the findings of the oldest age": 1,
			"the project list's open": 2, "the project list's undecided": 1,
			"the attention card's new-not-judged": 0, "the attention card's undecided-old": 1, "the attention card's proposals": 0,
		}},
		{"the finding of a proposal that it may be the same as is suppressed", 1, map[string]int{
			"the project's queue shows": 1, "the project's queue holds": 2, "the queue across projects shows": 1, "the queue across projects holds": 2,
			"the queue hides": 1, "the project's open": 2, "the project's undecided": 1, "the project's undecided tile": 1, "the project's stale": 1,
			"the project's suppressed": 1, "the overview's open": 2, "the overview's undecided": 1, "the overview's stale": 1,
			"the overview's shown for 14 days": 1, "the overview's suppressed": 1,
			"the open findings of the projects": 2, "the open findings of the profiles": 2, "the findings of the oldest age": 1,
			"the project list's open": 2, "the project list's undecided": 1,
			// The proposal still waits for a person's answer, and finding 2 is new and not judged.
			"the attention card's new-not-judged": 1, "the attention card's undecided-old": 1, "the attention card's proposals": 1,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, platformtest.Options{Clock: ahead})
			e.edited(t)
			before := counts(t, e)
			if before["the attention card's proposals"] != 1 || before["the project's suppressed"] != 0 || before["the queue hides"] != 0 {
				t.Fatalf("before the suppression the numbers are %v, want one proposal and no finding suppressed", before)
			}

			e.suppress(tc.suppressed)

			after := counts(t, e)
			for name, want := range tc.want {
				if after[name] != want {
					t.Errorf("after the suppression of finding %d, %s %d, want %d", tc.suppressed, name, after[name], want)
				}
			}
			if got := e.queued(everything + " suppression:suppressed"); !slices.Equal(got, []int{tc.suppressed}) {
				t.Errorf("suppression:suppressed lists %v, want finding %d alone", got, tc.suppressed)
			}
		})
	}
}

func TestTheQueueFiltersProposed(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// #1 and #3 are the one finding an edit moved; #2 is another finding of the file, and nobody's proposal.
	e.upload(result(t, 1, nil, verdict(t, first), verdict(t, other, inFunction("elsewhere"))))
	e.upload(result(t, 2, nil, verdict(t, second), verdict(t, other, inFunction("elsewhere"))))
	if got := e.queued(everything); !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatalf("the queue lists %v, want the three findings", got)
	}

	if got := e.queued(everything + " identity:proposed"); !slices.Equal(got, []int{1, 3}) {
		t.Errorf("identity:proposed lists %v, want the findings with a pending proposal, on either side", got)
	}
	queue := e.get("/v1/projects/alpha/findings?" + queueQuery(everything+" identity:proposed"))
	if count(t, queue, "shown") != 2 || count(t, queue, "total") != 3 {
		t.Errorf("the queue says %d of %d, want 2 of 3", count(t, queue, "shown"), count(t, queue, "total"))
	}
	across := e.get("/v1/findings?" + queueQuery(everything+" identity:proposed"))
	if count(t, across, "shown") != 2 {
		t.Errorf("the queue across projects shows %d findings, want 2", count(t, across, "shown"))
	}

	e.split(3)

	if got := e.queued(everything + " identity:proposed"); len(got) != 0 {
		t.Errorf("identity:proposed lists %v once the proposal was split, want none: only a pending proposal is one", got)
	}

	for line, want := range map[string]string{
		"identity:":      "filter.invalid: Filter identity takes proposed.",
		"identity:other": "filter.invalid: Filter identity takes proposed.",
	} {
		rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?q="+url.QueryEscape(line), e.triager, "")
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || fmt.Sprint(problem["code"])+": "+fmt.Sprint(problem["title"]) != want {
			t.Errorf("%q answered %d %v, want 422 %s", line, rec.Code, problem, want)
		}
	}
}

func TestAViewerCannotConfirm(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)
	viewer, _ := e.SignIn("vi", authz.Viewer)

	for _, verb := range []string{"confirm", "split"} {
		rec := e.answer(viewer, verb, 2, id, "{}")
		refused(t, rec, http.StatusForbidden, "authz.denied", "Your role cannot do this.")
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings/2/proposals", viewer, ""); rec.Code != http.StatusOK {
		t.Errorf("a viewer listing the proposals was answered %d %q, want 200: they read findings", rec.Code, rec.Body)
	}
	if rec := e.answer(nil, "confirm", 2, id, "{}"); rec.Code != http.StatusUnauthorized {
		t.Errorf("a request with no session was answered %d, want 401", rec.Code)
	}
	if got := text(t, e.proposalsOf(2)[0], "state"); got != "pending" {
		t.Errorf("the proposal is %s after the refusals, want it pending", got)
	}
}

func TestAnArchivedProjectsProposalsCannotBeDecided(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)
	admin, _ := e.SignIn("ada", authz.Admin)
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/archive", admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
	}

	for _, verb := range []string{"confirm", "split"} {
		refused(t, e.answer(e.triager, verb, 2, id, "{}"), http.StatusConflict, "project.archived", "")
	}
	if got := e.proposalsOf(2); len(got) != 1 || text(t, got[0], "state") != "pending" {
		t.Errorf("the archived project lists %v, want the proposal as it was", got)
	}

	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/restore", admin, ""); rec.Code != http.StatusOK {
		t.Fatalf("restoring answered %d %q", rec.Code, rec.Body)
	}
	e.confirm(2)
}

// waitForBlocked waits until n backends of the test's database wait for a lock, which is the moment the requests the test sent
// are each where it put them.
func waitForBlocked(t *testing.T, p *platformtest.Platform, n int) {
	t.Helper()
	conn := p.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(context.Background(),
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", p.DB.Name).Scan(&waiting)
		return err == nil && waiting >= n
	})
}

// holdFinding holds the row of a finding as another transaction of the app's does, and leaves it uncommitted: what takes the
// finding's row for an update waits. It returns what ends the transaction, which the test's end calls too.
func (e *env) holdFinding(number int) (release func()) {
	e.T.Helper()
	return e.hold("select id from findings where number = $1 for update", number)
}

// holdProposal holds the row of a proposal as holdFinding does a finding's.
func (e *env) holdProposal(id string) (release func()) {
	e.T.Helper()
	return e.hold("select id from match_proposals where id = $1 for update", id)
}

func (e *env) hold(lock string, arg any) (release func()) {
	e.T.Helper()
	ctx := context.Background()
	tx, err := e.DB.Connect(e.T, e.DB.AppConfig).Begin(ctx)
	if err != nil {
		e.T.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = tx.Rollback(ctx) }) }
	e.T.Cleanup(release)
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"select set_config('app.org', $1, true)", []any{e.Store.Org().String()}},
		{lock, []any{arg}},
	} {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			e.T.Fatal(err)
		}
	}
	return release
}

// Two people confirm one proposal at once: both are stopped on the findings' rows, which another transaction holds, and when it
// lets them go one is first and the other is told it was decided.
func TestTwoConfirmsAtOnceOneWins(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)
	release := e.holdFinding(1)

	answers := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() { answers[i] = e.answer(e.triager, "confirm", 2, id, "{}") })
	}
	waitForBlocked(t, e.Platform, 2)
	release()
	wg.Wait()

	var codes []int
	for _, rec := range answers {
		codes = append(codes, rec.Code)
		if rec.Code == http.StatusConflict {
			refused(t, rec, http.StatusConflict, "proposal.decided", "")
		}
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("the two confirms answered %v, want one 200 and one 409", codes)
	}
	var merged, occurrences int
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&merged}, "select count(*) from findings where merged_into is not null")
		o.Scan([]any{&occurrences}, "select occurrences from findings where number = 1")
	})
	if merged != 1 || occurrences != 2 {
		t.Errorf("%d findings are merged and #1 was found by %d runs, want 1 and 2: the second confirm took nothing", merged, occurrences)
	}
}

// A confirm and a split of one proposal at once are as two confirms: the one that commits first decides it.
func TestAConfirmAndASplitAtOnceLeaveOneAnswer(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	e.edited(t)
	id := e.proposalOf(2)
	release := e.holdFinding(1)

	verbs := []string{"confirm", "split"}
	answers := make([]*httptest.ResponseRecorder, 2)
	var wg sync.WaitGroup
	for i, verb := range verbs {
		wg.Go(func() { answers[i] = e.answer(e.triager, verb, 2, id, "{}") })
	}
	waitForBlocked(t, e.Platform, 1)
	release()
	wg.Wait()

	var states []string
	for i, rec := range answers {
		switch rec.Code {
		case http.StatusOK:
			states = append(states, verbs[i])
		case http.StatusConflict:
			refused(t, rec, http.StatusConflict, "proposal.decided", "")
		default:
			t.Errorf("the %s answered %d %q, want 200 or 409", verbs[i], rec.Code, rec.Body)
		}
	}
	if len(states) != 1 {
		t.Fatalf("the answers %v won, want one of them", states)
	}
	want := map[string]string{"confirm": "confirmed", "split": "split"}[states[0]]
	if got := e.proposalsOf(2); len(got) != 1 || text(t, got[0], "state") != want {
		t.Errorf("the proposal is %v, want it %s, as the answer that won", got, want)
	}
	if merged := e.page(2)["mergedInto"] != nil; merged != (want == "confirmed") {
		t.Errorf("#2 is merged: %v after the proposal was %s, want %v", merged, want, want == "confirmed")
	}
}

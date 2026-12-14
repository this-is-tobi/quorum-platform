package ingest_test

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// fingerprintOfMinimal is the fingerprint of minimal.json's one verdict.
const fingerprintOfMinimal = "0123456789abcdef:1"

// keptVerdict is minimal.json's kept verdict with another fingerprint, and the edits applied.
func keptVerdict(t *testing.T, fingerprint string, edits ...func(v map[string]any)) map[string]any {
	t.Helper()
	v, _ := clone(t, at(fixture(t, "minimal.json"), "kept", 0)).(map[string]any)
	v["fingerprint"] = fingerprint
	for _, edit := range edits {
		edit(v)
	}
	return v
}

// rejected makes a kept verdict one the panel discarded: no confidence, and its votes reject.
func rejected(v map[string]any) {
	delete(v, "confidence")
	put(v, 0.0, "keptVotes")
	for i := range 3 {
		put(v, false, "votes", i, "vote", "keep")
	}
}

// resultOf is minimal.json with its kept verdicts, and the lists the edit sets, as the bytes of the
// n-th result of a project: another bytes each n, so that none is the duplicate of another.
func resultOf(t *testing.T, n int, kept []any, edit ...func(d map[string]any)) []byte {
	t.Helper()
	return variant(t, "minimal.json", func(d map[string]any) {
		put(d, kept, "kept")
		put(d, float64(n), "meta", "durationMs")
		for _, e := range edit {
			e(d)
		}
	})
}

// findingRow is a finding as the owner reads it.
type findingRow struct {
	ID                      string
	Number                  int
	Fingerprint             string
	Profile, File, Category string
	Function                *string
	FirstRun, LastRun       int
	Occurrences             int
	FirstSeenAt, LastSeenAt time.Time
}

const findingColumns = `json_build_object('ID', f.id, 'Number', f.number, 'Fingerprint', f.fingerprint, 'Profile', f.profile, 'File', f.file,
	'Category', f.category, 'Function', f.function, 'FirstRun', f.first_run, 'LastRun', f.last_run, 'Occurrences', f.occurrences,
	'FirstSeenAt', f.first_seen_at, 'LastSeenAt', f.last_seen_at)`

// findings are a project's findings, by number.
func (e *env) findings(project string) []findingRow {
	e.T.Helper()
	var raw string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&raw}, `select coalesce(json_agg(`+findingColumns+` order by f.number)::text, '[]')
			from findings f join projects p on p.id = f.project_id where p.slug = $1`, project)
	})
	var rows []findingRow
	if err := json.Unmarshal([]byte(raw), &rows); err != nil {
		e.T.Fatal(err)
	}
	return rows
}

// finding is the project's finding of the fingerprint.
func (e *env) finding(project, fingerprint string) findingRow {
	e.T.Helper()
	for _, f := range e.findings(project) {
		if f.Fingerprint == fingerprint {
			return f
		}
	}
	e.T.Fatalf("the project %s has no finding of the fingerprint %s", project, fingerprint)
	return findingRow{}
}

// occurrence is what the platform keeps of a verdict in a run: the list and the position it has,
// the fields of the verdict as the result's own keys name them, and the votes behind it.
type occurrence struct {
	List     string
	Position int
	Fields   map[string]any
	Votes    []any
}

// occurrence reads the verdict of a fingerprint in a run, nil when the run holds none.
func (e *env) occurrence(project string, run int, fingerprint string) *occurrence {
	e.T.Helper()
	const from = `from occurrences o join runs r on r.id = o.run_id join projects p on p.id = r.project_id
		join findings f on f.id = o.finding_id where p.slug = $1 and r.number = $2 and f.fingerprint = $3`
	var found *occurrence
	e.AsOwner(func(o platformtest.Owner) {
		var n int
		o.Scan([]any{&n}, "select count(*) "+from, project, run, fingerprint)
		if n == 0 {
			return
		}
		var list, fields, votes string
		var position int
		o.Scan([]any{&list, &position, &fields, &votes}, `
			select o.list, o.position,
			       jsonb_strip_nulls(jsonb_build_object(
			           'id', o.verdict_id, 'line', o.line, 'citedLine', o.cited_line, 'category', o.category, 'rule', o.rule,
			           'summary', o.summary, 'evidence', o.evidence, 'evidenceRow', o.evidence_row, 'quoteMatched', o.quote_matched,
			           'foundBy', o.found_by, 'testCoverage', o.test_coverage, 'function', o.function, 'keptVotes', o.kept_votes,
			           'totalVotes', o.total_votes, 'confidence', o.confidence, 'relatedCode', o.related_code))::text,
			       (select coalesce(jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
			           'angle', v.lens, 'keep', v.keep, 'reasoning', v.reasoning, 'error', v.error, 'failure', v.failure,
			           'relatedCode', v.related_code, 'quotesRelatedCode', v.quotes_related_code)) order by v.position), '[]'::jsonb)::text
			        from votes v where v.occurrence_id = o.id) `+from, project, run, fingerprint)
		found = &occurrence{List: list, Position: position}
		if err := json.Unmarshal([]byte(fields), &found.Fields); err != nil {
			e.T.Fatal(err)
		}
		if err := json.Unmarshal([]byte(votes), &found.Votes); err != nil {
			e.T.Fatal(err)
		}
	})
	return found
}

// expectedFields are a verdict's fields as an occurrence keeps them: all but the three the
// finding holds and the votes, which a table of their own holds.
func expectedFields(t *testing.T, verdict map[string]any) map[string]any {
	t.Helper()
	fields, _ := clone(t, verdict).(map[string]any)
	for _, key := range []string{"fingerprint", "profile", "file", "votes"} {
		delete(fields, key)
	}
	return fields
}

// expectedVotes are a verdict's votes as the table keeps them: a full result's vote has its reasoning, a
// public view's has none, and a vote that gave no answer rejects.
func expectedVotes(votes []any) []any {
	out := []any{}
	for _, raw := range votes {
		v, _ := raw.(map[string]any)
		row := map[string]any{"angle": v["angle"], "keep": false}
		if vote, ok := v["vote"].(map[string]any); ok {
			row["keep"], row["reasoning"] = vote["keep"], vote["reasoning"]
		}
		if keep, ok := v["keep"].(bool); ok {
			row["keep"] = keep
		}
		for _, key := range []string{"error", "failure", "relatedCode", "quotesRelatedCode"} {
			if v[key] != nil {
				row[key] = v[key]
			}
		}
		out = append(out, row)
	}
	return out
}

// requireOccurrence fails the test unless the run keeps the verdict whole, in the list and at the
// position, with its votes.
func (e *env) requireOccurrence(t *testing.T, project string, run int, verdict map[string]any, list string, position int) {
	t.Helper()
	fingerprint, _ := verdict["fingerprint"].(string)
	got := e.occurrence(project, run, fingerprint)
	if got == nil {
		t.Errorf("run #%d keeps no occurrence of %s", run, fingerprint)
		return
	}
	if got.List != list || got.Position != position {
		t.Errorf("run #%d keeps %s in %s at %d, want %s at %d", run, fingerprint, got.List, got.Position, list, position)
	}
	if want := expectedFields(t, verdict); !reflect.DeepEqual(got.Fields, want) {
		t.Errorf("run #%d keeps %s as\n%v\nwant what the result wrote\n%v", run, fingerprint, got.Fields, want)
	}
	if want := expectedVotes(listAt(verdict["votes"])); !reflect.DeepEqual(got.Votes, want) {
		t.Errorf("run #%d keeps the votes on %s as\n%v\nwant\n%v", run, fingerprint, got.Votes, want)
	}
}

func listAt(v any) []any { l, _ := v.([]any); return l }

// number is a JSON number, -1 when the value is none.
func number(v any) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return -1
}

func TestEveryVerdictBecomesAnOccurrenceOfItsFingerprintsFinding(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	kept := keptVerdict(t, "1111111111111111:1")
	discarded := keptVerdict(t, "2222222222222222:1", rejected)
	unreviewed := keptVerdict(t, "3333333333333333:1", rejected, func(v map[string]any) {
		put(v, nil, "votes", 0, "vote")
		put(v, "the provider did not answer", "votes", 0, "error")
		put(v, map[string]any{"kind": "timeout"}, "votes", 0, "failure")
	})
	body := variant(t, "minimal.json", func(d map[string]any) {
		put(d, []any{kept}, "kept")
		put(d, []any{discarded}, "discarded")
		put(d, []any{unreviewed}, "unreviewed")
	})

	rec := e.upload("alpha", body)

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	found := e.findings("alpha")
	if len(found) != 3 {
		t.Fatalf("the project has %d findings, want one for each verdict: %+v", len(found), found)
	}
	for i, want := range []struct {
		fingerprint, list string
		verdict           map[string]any
	}{
		{"1111111111111111:1", "kept", kept}, {"2222222222222222:1", "discarded", discarded}, {"3333333333333333:1", "unreviewed", unreviewed},
	} {
		f := found[i]
		if f.Number != i+1 || f.Fingerprint != want.fingerprint || f.FirstRun != 1 || f.LastRun != 1 || f.Occurrences != 1 ||
			f.Profile != "code-review" || f.File != "src/handler.ts" || f.Category != "logic-error" {
			t.Errorf("the finding #%d is %+v, want %s found in run 1 alone, numbered by the order of the verdicts", i+1, f, want.fingerprint)
		}
		e.requireOccurrence(t, "alpha", 1, want.verdict, want.list, 0)
	}
}

func TestAMovedFindingKeepsItsIdentityAndAnEditedOneIsNew(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const edited = "9999999999999999:1"
	// Run 1 holds F at line 42. A push moves it to line 50 in run 2. Run 3 holds the row that was
	// edited, which is a fingerprint of its own, and the file is reviewed whole.
	run1 := resultOf(t, 1, []any{keptVerdict(t, fingerprintOfMinimal)})
	run2 := resultOf(t, 2, []any{keptVerdict(t, fingerprintOfMinimal, func(v map[string]any) { put(v, 50.0, "line") })})
	run3 := resultOf(t, 3, []any{keptVerdict(t, edited, func(v map[string]any) { put(v, 50.0, "line") })})
	for n, body := range [][]byte{run1, run2, run3} {
		if rec := e.upload("alpha", body); rec.Code != http.StatusCreated {
			t.Fatalf("run %d answered %d %q", n+1, rec.Code, rec.Body)
		}
	}

	found := e.findings("alpha")

	if len(found) != 2 {
		t.Fatalf("the project has %d findings, want the moved one and the edited one: %+v", len(found), found)
	}
	moved, other := found[0], found[1]
	if moved.Number != 1 || moved.Fingerprint != fingerprintOfMinimal || moved.FirstRun != 1 || moved.LastRun != 2 || moved.Occurrences != 2 {
		t.Errorf("finding #1 is %+v, want the moved one, found in runs 1 and 2", moved)
	}
	if other.Number != 2 || other.Fingerprint != edited || other.FirstRun != 3 || other.LastRun != 3 || other.Occurrences != 1 {
		t.Errorf("finding #2 is %+v, want the edited one, new in run 3", other)
	}
	for run, line := range map[int]float64{1: 42, 2: 50} {
		if got := e.occurrence("alpha", run, fingerprintOfMinimal); got == nil || got.Fields["line"] != line {
			t.Errorf("run %d keeps the moved finding at %v, want line %v as that run wrote it", run, got, line)
		}
	}

	t.Run("the history of the moved one goes on, by its coverage", func(t *testing.T) {
		items := e.history(t, moved.ID)

		want := []ingest.HistoryItem{
			{Run: 1, State: "found", List: "kept", File: "src/handler.ts"},
			{Run: 2, State: "found", List: "kept", File: "src/handler.ts"},
			{Run: 3, State: "not-seen", File: "src/handler.ts"},
		}
		if !reflect.DeepEqual(items, want) {
			t.Errorf("the history is %+v, want %+v: run 3 reviewed the file whole and did not find it", items, want)
		}
	})
}

func TestFirstAndLastSeenFollowRunNumbersWhateverTheReadingOrder(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	const onlyEarlier = "5555555555555555:1"
	// Run 1 is of a release the platform does not hold yet, so it is kept unread; run 2 is read at once.
	// Run 1 holds F and a finding of its own; run 2 holds F.
	early := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "9.0.0", "meta", "version")
		put(d, []any{keptVerdict(t, fingerprintOfMinimal), keptVerdict(t, onlyEarlier)}, "kept")
	})
	if rec := e.upload("alpha", early); rec.Code != http.StatusAccepted {
		t.Fatalf("run 1 answered %d %q, want 202", rec.Code, rec.Body)
	}
	if rec := e.upload("alpha", resultOf(t, 2, []any{keptVerdict(t, fingerprintOfMinimal)})); rec.Code != http.StatusCreated {
		t.Fatalf("run 2 answered %d %q", rec.Code, rec.Body)
	}
	if n := e.count("select count(*) from findings"); n != 1 {
		t.Fatalf("%d findings before run 1 is read, want the one run 2 found", n)
	}
	var first, second time.Time
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&first}, "select received_at from runs where number = 1")
		o.Scan([]any{&second}, "select received_at from runs where number = 2")
	})

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	f := e.finding("alpha", fingerprintOfMinimal)
	if f.Number != 1 || f.FirstRun != 1 || f.LastRun != 2 || f.Occurrences != 2 {
		t.Errorf("F is %+v, want first seen in run 1 and last seen in run 2, found twice: a run read later moves neither wrongly", f)
	}
	if !f.FirstSeenAt.Equal(first) || !f.LastSeenAt.Equal(second) {
		t.Errorf("F was first seen at %v and last at %v, want when the platform received runs 1 and 2, %v and %v", f.FirstSeenAt, f.LastSeenAt, first, second)
	}
	if only := e.finding("alpha", onlyEarlier); only.Number != 2 || only.FirstRun != 1 || only.LastRun != 1 {
		t.Errorf("run 1's own finding is %+v, want number 2 (numbered when it was read), seen in run 1 alone", only)
	}

	t.Run("the counts of the run read later say what existed when it was read", func(t *testing.T) {
		var counts string
		e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&counts}, "select counts::text from runs where number = 1") })
		var got map[string]map[string]any
		if err := json.Unmarshal([]byte(counts), &got); err != nil {
			t.Fatal(err)
		}
		if number(got["code-review"]["kept"]) != 2 || number(got["code-review"]["new"]) != 1 || number(got["code-review"]["seen"]) != 1 {
			t.Errorf("run 1's counts are %v, want 2 kept, of which 1 new and 1 seen before: F was found by run 2, read first", got)
		}
	})
}

func TestTheSameFingerprintInTwoProjectsIsTwoFindings(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	body := fixtureBytes(t, "minimal.json")

	for _, project := range []string{"alpha", "beta"} {
		if rec := e.upload(project, body); rec.Code != http.StatusCreated {
			t.Fatalf("%s answered %d %q", project, rec.Code, rec.Body)
		}
	}

	for _, project := range []string{"alpha", "beta"} {
		found := e.findings(project)
		if len(found) != 1 || found[0].Number != 1 || found[0].Fingerprint != fingerprintOfMinimal || found[0].Occurrences != 1 {
			t.Errorf("%s holds %+v, want the one finding #1 of its own", project, found)
		}
	}
	if n := e.count("select count(distinct id) from findings"); n != 2 {
		t.Errorf("the two projects hold %d findings, want 2: one fingerprint is a finding of each project", n)
	}
	if n := e.count("select count(*) from projects where next_finding <> 2"); n != 0 {
		t.Errorf("%d projects did not move their next finding number to 2", n)
	}
}

func TestVotesAreKeptInLensOrderWithReasoningFromAFullResultAlone(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// The lenses are written in an order of the review's own, which is not the alphabet's, and one of them
	// failed with a status: a vote that gave no answer is a rejection that says why.
	full := keptVerdict(t, "6666666666666666:1", func(v map[string]any) {
		put(v, []any{
			map[string]any{"angle": "impact", "vote": map[string]any{"keep": true, "reasoning": "The effect is real."}, "error": nil, "failure": nil, "relatedCode": 1.0, "quotesRelatedCode": true},
			map[string]any{"angle": "reachability", "vote": map[string]any{"keep": false, "reasoning": "Nothing calls it."}, "error": nil, "failure": nil},
			map[string]any{"angle": "defenses", "vote": nil, "error": "the provider answered 503", "failure": map[string]any{"kind": "http", "status": 503.0}},
		}, "votes")
		put(v, 1.0, "keptVotes")
		put(v, "medium", "confidence")
	})
	if rec := e.upload("alpha", resultOf(t, 1, []any{full})); rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q", rec.Code, rec.Body)
	}

	e.requireOccurrence(t, "alpha", 1, full, "kept", 0)

	var lenses []string
	var reasoned, failed int
	e.AsOwner(func(o platformtest.Owner) {
		var raw string
		o.Scan([]any{&raw}, "select json_agg(lens order by position)::text from votes")
		if err := json.Unmarshal([]byte(raw), &lenses); err != nil {
			t.Fatal(err)
		}
		o.Scan([]any{&reasoned}, "select count(*) from votes where reasoning is not null")
		o.Scan([]any{&failed}, "select count(*) from votes where failure is not null and error is not null and not keep and reasoning is null")
	})
	if !reflect.DeepEqual(lenses, []string{"impact", "reachability", "defenses"}) || reasoned != 2 || failed != 1 {
		t.Errorf("the votes are kept in the order %v with %d reasoned and %d failed, want the result's order, 2 reasoned and 1 failed", lenses, reasoned, failed)
	}

	t.Run("a public view's votes have no reasoning to keep", func(t *testing.T) {
		pe := newEnv(t, platformtest.Options{})
		view := fixture(t, "public-view.json")
		put(view, []any{
			map[string]any{"angle": "real", "keep": true, "failure": nil},
			map[string]any{"angle": "introduced", "keep": false, "failure": nil},
			map[string]any{"angle": "consequential", "keep": nil, "failure": map[string]any{"kind": "timeout"}, "relatedCode": 2.0},
		}, "kept", 0, "votes")
		put(view, 1.0, "kept", 0, "keptVotes")
		put(view, "medium", "kept", 0, "confidence")

		if rec := pe.upload("alpha", encode(t, view)); rec.Code != http.StatusCreated {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}

		pe.requireOccurrence(t, "alpha", 1, at(view, "kept", 0).(map[string]any), "kept", 0)
		if n := pe.count("select count(*) from votes where reasoning is not null"); n != 0 {
			t.Errorf("%d votes of a public view keep a reasoning, want none: the view holds none", n)
		}
		if n := pe.count("select count(*) from votes where keep"); n != 1 {
			t.Errorf("%d votes keep, want 1: a vote whose keep is null rejects", n)
		}
	})
}

func TestTheFunctionAndRelatedCodeAreKeptAsTheResultWritesThem(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	related := func(file string) func(v map[string]any) {
		return func(v map[string]any) {
			put(v, map[string]any{
				"excerpts": []any{map[string]any{"file": file, "start": 3.0, "end": 9.0, "kind": "definition", "name": "respond", "bytes": 120.0, "cut": true}},
				"dropped":  map[string]any{"leftToDiff": 0.0, "tooCommon": 0.0, "member": 0.0, "moreNames": 0.0, "pastCap": 0.0, "notSource": 0.0, "held": 0.0, "overRoom": 0.0, "unreadable": 0.0},
			}, "relatedCode")
		}
	}
	// Run 1 is unread, of a release the platform does not hold yet, and names an earlier function.
	run1 := variant(t, "minimal.json", func(d map[string]any) {
		put(d, "9.0.0", "meta", "version")
		put(d, []any{keptVerdict(t, fingerprintOfMinimal, func(v map[string]any) { put(v, "early", "function") })}, "kept")
	})
	if rec := e.upload("alpha", run1); rec.Code != http.StatusAccepted {
		t.Fatalf("run 1 answered %d %q", rec.Code, rec.Body)
	}
	steps := []struct {
		name string
		edit func(v map[string]any)
		// function is what the finding holds after the run.
		function string
	}{
		{"run 2 names a function and has related code", related("src/respond.ts"), "handle"},
		{"run 3 names none and has none: the finding keeps the known one", func(v map[string]any) {
			delete(v, "function")
			delete(v, "relatedCode")
		}, "handle"},
		{"run 4 names another", func(v map[string]any) { put(v, "handleAll", "function") }, "handleAll"},
	}
	verdicts := map[int]map[string]any{}
	for i, step := range steps {
		run := i + 2
		verdicts[run] = keptVerdict(t, fingerprintOfMinimal, step.edit)
		if rec := e.upload("alpha", resultOf(t, run, []any{verdicts[run]})); rec.Code != http.StatusCreated {
			t.Fatalf("run %d answered %d %q", run, rec.Code, rec.Body)
		}
		if got := e.finding("alpha", fingerprintOfMinimal).Function; got == nil || *got != step.function {
			t.Errorf("%s: the finding names %v, want %q", step.name, got, step.function)
		}
		e.requireOccurrence(t, "alpha", run, verdicts[run], "kept", 0)
	}

	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatalf("ReadPending: %v", err)
	}

	f := e.finding("alpha", fingerprintOfMinimal)
	if f.Function == nil || *f.Function != "handleAll" || f.FirstRun != 1 || f.LastRun != 4 {
		t.Errorf("after run 1 is read the finding is %+v, want it to keep handleAll: a run read later never replaces what a later run knows", f)
	}
	if got := e.occurrence("alpha", 1, fingerprintOfMinimal); got == nil || got.Fields["function"] != "early" {
		t.Errorf("run 1 keeps %v, want the function it wrote, early", got)
	}
	if got := e.occurrence("alpha", 3, fingerprintOfMinimal); got == nil || got.Fields["function"] != nil || got.Fields["relatedCode"] != nil {
		t.Errorf("run 3 keeps %v, want no function and no related code, as it wrote none", got)
	}
}

func TestEveryProfileOfAllProfilesIsReadWhole(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	doc := fixture(t, "all-profiles.json")

	rec := e.upload("alpha", fixtureBytes(t, "all-profiles.json"))

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
	}
	counts := map[string][5]float64{}
	for _, raw := range at(decodeBody(t, rec), "profiles").([]any) {
		p := raw.(map[string]any)
		name, _ := p["profile"].(string)
		counts[name] = [5]float64{number(p["kept"]), number(p["new"]), number(p["seen"]), number(p["unreviewed"]), number(p["discarded"])}
	}
	wantCounts := map[string][5]float64{
		"security": {1, 1, 0, 1, 1}, "code-review": {1, 1, 0, 0, 1}, "best-practices": {1, 1, 0, 0, 0},
		"performance": {1, 1, 0, 0, 0}, "team-style": {1, 1, 0, 0, 0}, "security-strict": {1, 1, 0, 0, 0},
	}
	if !reflect.DeepEqual(counts, wantCounts) {
		t.Errorf("the upload says %v, want %v (kept, new, seen, unreviewed, discarded)", counts, wantCounts)
	}

	number := 0
	seenProfiles := map[string]bool{}
	for _, list := range []string{"kept", "discarded", "unreviewed"} {
		for position, raw := range at(doc, list).([]any) {
			verdict := raw.(map[string]any)
			number++
			fingerprint := verdict["fingerprint"].(string)
			seenProfiles[verdict["profile"].(string)] = true
			f := e.finding("alpha", fingerprint)
			if f.Number != number || f.Profile != verdict["profile"] || f.File != verdict["file"] || f.Category != verdict["category"] ||
				f.FirstRun != 1 || f.LastRun != 1 || f.Occurrences != 1 {
				t.Errorf("the finding of %s is %+v, want #%d of the profile %v, in %v", fingerprint, f, number, verdict["profile"], verdict["file"])
			}
			if fn, _ := verdict["function"].(string); fn != "" && (f.Function == nil || *f.Function != fn) {
				t.Errorf("the finding of %s names %v, want %s", fingerprint, f.Function, fn)
			}
			e.requireOccurrence(t, "alpha", 1, verdict, list, position)
		}
	}
	if number != 9 || len(seenProfiles) != 6 {
		t.Errorf("the fixture holds %d verdicts of %d profiles, want 9 of 6: the test reads less than every profile", number, len(seenProfiles))
	}
	if n := e.count("select count(*) from findings"); n != 9 {
		t.Errorf("the project has %d findings, want 9", n)
	}

	t.Run("a scanner's candidate keeps what marks it", func(t *testing.T) {
		got := e.occurrence("alpha", 1, "7081920314253647:1")
		if got == nil || at(got.Fields, "foundBy", "fileLevel") != true || at(got.Fields, "foundBy", "suppressed") != true ||
			at(got.Fields, "foundBy", "report") != 0.0 || at(got.Fields, "foundBy", "ruleId") != "EX-1001" {
			t.Errorf("the scanner's candidate keeps %v, want its file-level and suppressed marks and the report it cites", got)
		}
	})
}

// TestTheFixturesOfWhatTheFindingPageSaysAreReadWhole holds the two results the finding page's
// tests upload: a verdict whose quote did not match its cited line, and a best-practices verdict
// whose absent lens sits beside the coverage of its line. Each is kept as the result wrote it.
func TestTheFixturesOfWhatTheFindingPageSaysAreReadWhole(t *testing.T) {
	for _, row := range []struct {
		name, file, field string
		want              any
	}{
		{"a quote that did not match its cited line", "quote-moved.json", "quoteMatched", false},
		{"a best-practices verdict with the coverage of its line", "best-practices-coverage.json", "testCoverage", "zero"},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := newEnv(t, platformtest.Options{})
			doc := fixture(t, row.file)
			verdict, _ := at(doc, "kept", 0).(map[string]any)

			rec := e.upload("alpha", fixtureBytes(t, row.file))

			if rec.Code != http.StatusCreated {
				t.Fatalf("answered %d %q, want 201", rec.Code, rec.Body)
			}
			if verdict[row.field] != row.want {
				t.Fatalf("the fixture's verdict says %v of %s, want %v: the test reads another result than it names", verdict[row.field], row.field, row.want)
			}
			e.requireOccurrence(t, "alpha", 1, verdict, "kept", 0)
			if got := e.occurrence("alpha", 1, verdict["fingerprint"].(string)); got == nil || got.Fields[row.field] != row.want {
				t.Errorf("the occurrence keeps %v, want %s to be %v", got, row.field, row.want)
			}
		})
	}
}

// profileCounts reads the one profile an upload's answer counts.
func profileCounts(t *testing.T, rec interface{ Bytes() []byte }) (kept, fresh, seen, discarded float64) {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	profiles := listAt(body["profiles"])
	if len(profiles) != 1 {
		t.Fatalf("the answer counts %d profiles, want 1: %v", len(profiles), body)
	}
	p, _ := profiles[0].(map[string]any)
	kept, _ = p["kept"].(float64)
	fresh, _ = p["new"].(float64)
	seen, _ = p["seen"].(float64)
	discarded, _ = p["discarded"].(float64)
	return kept, fresh, seen, discarded
}

func TestTheUploadSaysHowManyKeptFindingsAreNewAndHowManyWereSeenBefore(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	a, b, c, d := "aaaaaaaaaaaaaaaa:1", "bbbbbbbbbbbbbbbb:1", "cccccccccccccccc:1", "dddddddddddddddd:1"
	steps := []struct {
		name                        string
		kept, discarded             []any
		wantKept, wantNew, wantSeen float64
	}{
		{"run 1 finds two", []any{keptVerdict(t, a), keptVerdict(t, b)}, nil, 2, 2, 0},
		{
			"run 2 finds both again and a third; a discarded one is no kept one",
			[]any{keptVerdict(t, a), keptVerdict(t, b), keptVerdict(t, c)}, []any{keptVerdict(t, d, rejected)}, 3, 1, 2,
		},
		{"run 3 keeps the one run 2 discarded: it existed", []any{keptVerdict(t, d)}, nil, 1, 0, 1},
	}
	var last []byte
	for i, step := range steps {
		body := resultOf(t, i+1, step.kept, func(doc map[string]any) {
			if step.discarded != nil {
				put(doc, step.discarded, "discarded")
			}
		})

		rec := e.upload("alpha", body)

		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: answered %d %q", step.name, rec.Code, rec.Body)
		}
		if kept, fresh, seen, _ := profileCounts(t, rec.Body); kept != step.wantKept || fresh != step.wantNew || seen != step.wantSeen {
			t.Errorf("%s: %v kept (%v new, %v seen before), want %v kept (%v new, %v seen before)", step.name, kept, fresh, seen, step.wantKept, step.wantNew, step.wantSeen)
		}
		last = body
	}

	t.Run("the same bytes again answer what the run was read as", func(t *testing.T) {
		rec := e.upload("alpha", last)

		if kept, fresh, seen, _ := profileCounts(t, rec.Body); rec.Code != http.StatusOK || kept != 1 || fresh != 0 || seen != 1 {
			t.Errorf("answered %d with %v kept (%v new, %v seen before), want 200 and what run 3 was read as, 1 kept, 0 new, 1 seen before", rec.Code, kept, fresh, seen)
		}
	})

	t.Run("a public view's discarded count stays the number the view states", func(t *testing.T) {
		rec := e.upload("beta", fixtureBytes(t, "public-view.json"))

		kept, fresh, seen, discarded := profileCounts(t, rec.Body)
		if kept != 1 || fresh != 1 || seen != 0 || discarded != 4 {
			t.Errorf("the view counts %v kept (%v new, %v seen) and %v discarded, want 1 kept, 1 new, and the 4 it states", kept, fresh, seen, discarded)
		}
	})
}

func TestAFingerprintTwiceInOneRunIsOneOccurrenceAndNeverAFailure(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// A result the schema holds and quorum would not write: the same fingerprint in three verdicts,
	// the kept one first. An occurrence is a finding's in a run once, so the first holds.
	first := keptVerdict(t, fingerprintOfMinimal, func(v map[string]any) { put(v, 10.0, "line") })
	again := keptVerdict(t, fingerprintOfMinimal, func(v map[string]any) { put(v, 20.0, "line") })
	rejectedAgain := keptVerdict(t, fingerprintOfMinimal, rejected, func(v map[string]any) { put(v, 30.0, "line") })

	rec := e.upload("alpha", resultOf(t, 1, []any{first, again}, func(d map[string]any) { put(d, []any{rejectedAgain}, "discarded") }))

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201: a result the schema holds is never a failure", rec.Code, rec.Body)
	}
	found := e.findings("alpha")
	if len(found) != 1 || found[0].Occurrences != 1 || found[0].FirstRun != 1 || found[0].LastRun != 1 {
		t.Errorf("the project holds %+v, want one finding, found once in run 1", found)
	}
	e.requireOccurrence(t, "alpha", 1, first, "kept", 0)
	if n := e.count("select count(*) from occurrences"); n != 1 {
		t.Errorf("%d occurrences, want the first verdict's alone", n)
	}
	if kept, fresh, seen, _ := profileCounts(t, rec.Body); kept != 2 || fresh != 2 || seen != 0 {
		t.Errorf("the upload counts %v kept (%v new, %v seen), want the 2 verdicts that were kept, both of a finding this run made", kept, fresh, seen)
	}
}

func TestANumberAColumnCannotHoldIsKeptAtItsLargest(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// 9007199254740991 is the largest integer a result may hold, and a column of four bytes holds
	// 2147483647: the exact bytes stay in the run.
	const widest = 9007199254740991.0
	big := keptVerdict(t, fingerprintOfMinimal, func(v map[string]any) {
		put(v, widest, "line")
		put(v, widest, "citedLine")
		put(v, widest, "keptVotes")
		put(v, widest, "totalVotes")
		put(v, widest, "votes", 0, "relatedCode")
	})

	rec := e.upload("alpha", resultOf(t, 1, []any{big}))

	if rec.Code != http.StatusCreated {
		t.Fatalf("answered %d %q, want 201: a result the schema holds is never a failure", rec.Code, rec.Body)
	}
	got := e.occurrence("alpha", 1, fingerprintOfMinimal)
	for _, key := range []string{"line", "citedLine", "keptVotes", "totalVotes"} {
		if got == nil || got.Fields[key] != 2147483647.0 {
			t.Errorf("%s is kept as %v, want 2147483647", key, got)
		}
	}
	if got == nil || at(got.Votes, 0, "relatedCode") != 2147483647.0 {
		t.Errorf("the vote's related code is kept as %v, want 2147483647", got)
	}
	if served := e.get("/v1/projects/alpha/runs/1/result"); !strings.Contains(served.Body.String(), "9007199254740991") {
		t.Error("the exact bytes of the run no longer hold the number")
	}
}

// history is the history of a finding, as Task 11's page asks for it.
func (e *env) history(t *testing.T, finding string) []ingest.HistoryItem {
	t.Helper()
	var items []ingest.HistoryItem
	err := e.Store.WithOrgRead(background, func(q *db.Queries) error {
		id, err := uuid.Parse(finding)
		if err != nil {
			return err
		}
		items, err = ingest.History(background, q, id)
		return err
	})
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	return items
}

func TestTheGeneratedRunCSizeFixtureIsValidAndHolds133Verdicts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "run-c-size.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	held := holding(t)

	t.Run("it is a result the vendored schema and the cross-checks accept", func(t *testing.T) {
		for name, check := range map[string]func(string, string, any) error{"the schema": held.Validate, "the cross-checks": held.Check} {
			if err := check("0.18.0", "full", doc); err != nil {
				t.Errorf("%s refuse it: %v", name, err)
			}
		}
	})

	t.Run("it holds 133 voted verdicts of security: 61 kept, 66 discarded, 6 unreviewed", func(t *testing.T) {
		want := map[string]int{"kept": 61, "discarded": 66, "unreviewed": 6}
		total := 0
		fingerprints := map[string]bool{}
		for list, n := range want {
			verdicts := listAt(doc[list])
			if len(verdicts) != n {
				t.Errorf("%s holds %d verdicts, want %d", list, len(verdicts), n)
			}
			for _, raw := range verdicts {
				v, _ := raw.(map[string]any)
				total++
				fingerprints[v["fingerprint"].(string)] = true
				if v["profile"] != "security" || len(listAt(v["votes"])) != 3 {
					t.Errorf("a verdict of %s is %v of profile %v with %d votes, want security with 3", list, v["id"], v["profile"], len(listAt(v["votes"])))
				}
			}
		}
		if total != 133 || len(fingerprints) != 133 {
			t.Errorf("the fixture holds %d verdicts of %d fingerprints, want 133 of 133", total, len(fingerprints))
		}
	})

	t.Run("the generator writes these bytes again", func(t *testing.T) {
		again := filepath.Join(t.TempDir(), "run-c-size.json")
		cmd := exec.CommandContext(background, "go", "run", "./testdata/gen", "-o", again)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("go run ./testdata/gen: %v\n%s", err, out)
		}
		written, err := os.ReadFile(again)
		if err != nil {
			t.Fatal(err)
		}
		if string(written) != string(raw) {
			t.Error("the generator writes other bytes than the committed fixture: run go run ./internal/ingest/testdata/gen and commit its output")
		}
	})
}

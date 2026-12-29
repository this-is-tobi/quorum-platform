package findings_test

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// TestQueueRowsCountsAndNeighboursReadOneFilter walks next from the first finding of a filter, for every sort, and
// holds that it visits the rows of the pages in their order, that the page of each says its place, and that the rows
// are as many as the filter shows: the three queries keep the same findings.
func TestQueueRowsCountsAndNeighboursReadOneFilter(t *testing.T) {
	e, _ := withKnownTimes(t)
	e.decide(e.queue(everything).Rows[0].Number, map[string]any{"axis": "judgement", "value": "true"})
	e.decide(e.queue(everything).Rows[3].Number, map[string]any{"axis": "lifecycle", "value": "resolved"})
	for _, q := range []string{
		"", everything, "status:all judgement:all", "status:all judgement:all level:high", "status:all judgement:all list:kept profile:security",
		"status:all judgement:true", "status:resolved judgement:all list:all", "status:all judgement:all file:src/", "status:all judgement:all folder:src", "judgement:all age:0-36500",
	} {
		for _, sort := range sorts {
			t.Run(fmt.Sprintf("%s by %s", q, sort), func(t *testing.T) {
				whole := e.queueSorted(q, sort)
				var paged []int
				cursor := ""
				for page := 0; page < 20; page++ {
					params := url.Values{"q": {q}, "sort": {sort}, "limit": {"2"}}
					if cursor != "" {
						params.Set("cursor", cursor)
					}
					_, queue := e.queueAt(params)
					paged = append(paged, numbersOf(queue)...)
					if queue.Shown != whole.Shown || queue.Total != whole.Total {
						t.Errorf("a page says %d of %d, the whole %d of %d", queue.Shown, queue.Total, whole.Shown, whole.Total)
					}
					if cursor = queue.Next; cursor == "" {
						break
					}
				}
				if want := numbersOf(whole); !slices.Equal(paged, want) {
					t.Fatalf("the pages run %v, want the whole page's %v", paged, want)
				}
				if len(whole.Rows) != whole.Shown {
					t.Fatalf("the filter lists %d rows and says it shows %d", len(whole.Rows), whole.Shown)
				}
				if len(whole.Rows) == 0 {
					return
				}

				visited := []int{}
				for at := &whole.Rows[0].Number; at != nil && len(visited) <= len(whole.Rows); {
					page := e.pageIn(*at, q, sort)
					n := page.Neighbours
					visited = append(visited, *at)
					if n.Total != whole.Shown || n.Position == nil || *n.Position != len(visited) {
						t.Fatalf("finding %d says it is %v of %d, want %d of %d", *at, n.Position, n.Total, len(visited), whole.Shown)
					}
					if (len(visited) == 1) != (n.Previous == nil) {
						t.Fatalf("finding %d at place %d has the previous %v", *at, len(visited), n.Previous)
					}
					if n.Previous != nil && *n.Previous != visited[len(visited)-2] {
						t.Fatalf("finding %d has the previous %d, want the one walked from, %d", *at, *n.Previous, visited[len(visited)-2])
					}
					at = n.Next
				}
				if !slices.Equal(visited, numbersOf(whole)) {
					t.Errorf("walking next visits %v, want the rows' %v", visited, numbersOf(whole))
				}
			})
		}
	}
}

// sixtyFindings is a project of 60 kept findings, each in a file of its own, whose names, times and numbers do not agree
// on an order: by file, by first seen, by last seen and by number the findings run in four different orders.
func sixtyFindings(t *testing.T) *env {
	t.Helper()
	e := newEnv(t)
	doc := fixture(t, "minimal.json")
	first := doc["kept"].([]any)[0].(map[string]any)
	kept := make([]any, 60)
	for i := range kept {
		verdict := map[string]any{}
		for k, v := range first {
			verdict[k] = v
		}
		verdict["id"], verdict["fingerprint"] = fmt.Sprintf("%012x", i+1), fmt.Sprintf("%016x:1", i+1)
		verdict["file"], verdict["line"] = fmt.Sprintf("src/m%02d.ts", (i*7)%60), 1+(i*3)%11
		if i%3 == 0 {
			// A medium finding: two of the three votes kept it.
			verdict["confidence"], verdict["keptVotes"] = "medium", 2
			votes := slices.Clone(first["votes"].([]any))
			votes[2] = map[string]any{"angle": votes[2].(map[string]any)["angle"], "vote": map[string]any{"keep": false, "reasoning": "The guard may hold."}, "error": nil, "failure": nil}
			verdict["votes"] = votes
		}
		kept[i] = verdict
	}
	doc["kept"] = kept
	e.upload("alpha", encode(t, doc))
	january := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set first_seen_at = $1::timestamptz + make_interval(mins => (number * 7) % 60),
			last_seen_at = $1::timestamptz + make_interval(days => 40, mins => (number * 11) % 60)`, january)
	})
	return e
}

func TestNeighboursReachPastTheFirstPage(t *testing.T) {
	e := sixtyFindings(t)
	const q = "status:all judgement:all"
	for _, sort := range sorts {
		t.Run(sort, func(t *testing.T) {
			// The queue's first page holds 50 rows: the 55th finding is on the second, and its neighbours are read
			// from the whole list all the same.
			_, first := e.queueAt(url.Values{"q": {q}, "sort": {sort}, "limit": {"50"}})
			if len(first.Rows) != 50 || first.Next == "" || first.Shown != 60 {
				t.Fatalf("the first page holds %d rows of %d, with the next %q", len(first.Rows), first.Shown, first.Next)
			}
			all := numbersOf(e.queueSorted(q, sort))
			if len(all) != 60 {
				t.Fatalf("the list holds %d findings, want 60", len(all))
			}
			n := e.pageIn(all[54], q, sort).Neighbours
			if n.Previous == nil || *n.Previous != all[53] || n.Next == nil || *n.Next != all[55] || n.Position == nil || *n.Position != 55 || n.Total != 60 {
				t.Errorf("the 55th finding, %d, has the neighbours %+v, want %d before it and %d after, at 55 of 60", all[54], n, all[53], all[55])
			}
			if n := e.pageIn(all[0], q, sort).Neighbours; n.Previous != nil || n.Next == nil || *n.Next != all[1] || *n.Position != 1 {
				t.Errorf("the first finding has the neighbours %+v, want none before it", n)
			}
			if n := e.pageIn(all[59], q, sort).Neighbours; n.Next != nil || n.Previous == nil || *n.Previous != all[58] || *n.Position != 60 {
				t.Errorf("the last finding has the neighbours %+v, want none after it", n)
			}
		})
	}
	// The four orders are four: the test would prove nothing if the sorts agreed.
	orders := map[string]bool{}
	for _, sort := range sorts {
		orders[fmt.Sprint(numbersOf(e.queueSorted(q, sort)))] = true
	}
	if len(orders) != 4 {
		t.Errorf("the sorts give %d orders of the 60 findings, want 4", len(orders))
	}
}

func TestAFindingOutsideItsFilterHasNeighboursAndNoPosition(t *testing.T) {
	e, n := withEveryProfile(t)
	const undecided = "status:open judgement:undecided"
	before := numbersOf(e.queueSorted(undecided, "level"))
	if len(before) != 7 {
		t.Fatalf("the undecided queue holds %d findings, want the fixture's 7", len(before))
	}

	// The queue's third finding is judged true, and so is no longer in the list it was read in.
	judged := before[2]
	e.decide(judged, map[string]any{"axis": "judgement", "value": "true"})
	after := numbersOf(e.queueSorted(undecided, "level"))
	if want := slices.DeleteFunc(slices.Clone(before), func(number int) bool { return number == judged }); !slices.Equal(after, want) {
		t.Fatalf("the undecided queue runs %v, want %v", after, want)
	}

	page := e.pageIn(judged, undecided, "level")
	if page.Neighbours.Position != nil || page.Neighbours.Total != 6 {
		t.Errorf("the finding just judged says it is %v of %d, want no place, in a list of 6", page.Neighbours.Position, page.Neighbours.Total)
	}
	if got := page.Neighbours; got.Previous == nil || *got.Previous != before[1] || got.Next == nil || *got.Next != before[3] {
		t.Errorf("the finding just judged has the neighbours %+v, want the undecided findings around its place, %d and %d", got, before[1], before[3])
	}
	// What a finding stands between is the list's, not its own judgement: the same finding in the list that holds it has a place.
	if got := e.pageIn(judged, "status:all judgement:all", "level").Neighbours; got.Position == nil {
		t.Errorf("the finding has no place in the list that holds it: %+v", got)
	}
	// With no q the queue's own default is read: open and undecided.
	if got := e.pageIn(n[query], "", "level").Neighbours; got.Total != 6 {
		t.Errorf("the default list holds %d findings, want 6 of the undecided", got.Total)
	}
}

func TestGetFindingGainsItsFile(t *testing.T) {
	e, n := withEveryProfile(t)
	for key, want := range map[string]string{query: "src/db/query.ts", handler: "src/handler.ts", loader: "src/config/loader.ts", fetch: "src/net/fetch.ts"} {
		if got := e.pageOf(n[key]).File; got != want {
			t.Errorf("the page of %s says the file %q, want %q", key, got, want)
		}
	}
	if rec, _ := e.queueAt(url.Values{"q": {"colour:red"}}); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("a queue with an unknown word answered %d", rec.Code)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings/1?q=colour:red", e.viewer, ""); rec.Code != http.StatusUnprocessableEntity || platformtest.ProblemOf(t, rec)["code"] != "filter.unknown" {
		t.Errorf("a page opened from an unknown word answered %d %q, want 422 filter.unknown", rec.Code, rec.Body)
	}
}

func TestFindingRowsCarryFirstSeenFirstRunAndRuns(t *testing.T) {
	e, n := withEveryProfile(t)
	// The second run finds two of the findings again and one more.
	second := fixture(t, "all-profiles.json")
	second["meta"].(map[string]any)["durationMs"] = 2000.0
	kept := second["kept"].([]any)
	added := map[string]any{}
	for k, v := range kept[0].(map[string]any) {
		added[k] = v
	}
	added["id"], added["fingerprint"], added["file"] = "a10000000099", "aa00000000000099:1", "src/new.ts"
	var again []any
	for _, v := range kept {
		if file := v.(map[string]any)["file"]; file == "src/auth/token.ts" || file == "src/names.ts" {
			again = append(again, v)
		}
	}
	second["kept"], second["discarded"], second["unreviewed"] = append(again, added), []any{}, []any{}
	e.upload("alpha", encode(t, second))
	when := time.Date(2026, time.March, 3, 4, 5, 6, 0, time.UTC)
	e.seenAt(n[token], when, when.AddDate(0, 1, 0))

	rows := map[string]findings.FindingRow{}
	for _, r := range e.queue(everything).Rows {
		rows[keyOf(r)] = r
	}
	for key, want := range map[string][3]int{token: {1, 2, 2}, names: {1, 2, 2}, query: {1, 1, 1}, fetch: {1, 1, 1}, "security|kept|src/new.ts": {2, 2, 1}} {
		if r := rows[key]; r.FirstRun != want[0] || r.Run != want[1] || r.Runs != want[2] {
			t.Errorf("%s: first run %d, last run %d, %d runs, want %d, %d and %d", key, r.FirstRun, r.Run, r.Runs, want[0], want[1], want[2])
		}
	}
	// token and names were found by run 1 and again by run 2, so their last run is 2, which the row calls its run.
	for _, key := range []string{token, names} {
		if r := rows[key]; r.Run != 2 {
			t.Errorf("%s: the row shows run %d, want 2", key, r.Run)
		}
	}
	if got := rows[token].FirstSeen; !got.Equal(when) {
		t.Errorf("the token's finding was first seen %v, want %v", got, when)
	}
	if !rows[query].FirstSeen.Before(time.Now().Add(time.Minute)) || rows[query].FirstSeen.IsZero() {
		t.Errorf("the query's finding was first seen %v, want the time its run was received", rows[query].FirstSeen)
	}
	if rows[token].Project != nil {
		t.Errorf("a project's own queue names the project %+v of each row, want none", rows[token].Project)
	}
}

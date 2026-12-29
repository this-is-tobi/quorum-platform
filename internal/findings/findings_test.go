package findings_test

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// env is a platform with a project, and a person for each role that reads, uploads or decides.
type env struct {
	*platformtest.Platform
	admin, triager, viewer *http.Cookie
}

func newEnv(t *testing.T) *env {
	t.Helper()
	p := platformtest.New(t, platformtest.Options{})
	p.AddProject("alpha")
	e := &env{Platform: p}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, _ = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

func fixtureBytes(t testing.TB, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func fixture(t testing.TB, name string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(fixtureBytes(t, name), &doc); err != nil {
		t.Fatalf("%s: %v", name, err)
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

// upload sends a result to a project as a triager does, and fails the test unless it is read.
func (e *env) upload(project string, body []byte) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+project+"/runs", e.triager, string(body)); rec.Code != http.StatusCreated {
		e.T.Fatalf("the upload answered %d %q", rec.Code, rec.Body)
	}
}

func decoded[T any](t testing.TB, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return out
}

// queueAt reads a page of the queue as a viewer does, with the parameters given.
func (e *env) queueAt(params url.Values) (*httptest.ResponseRecorder, findings.Queue) {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?"+params.Encode(), e.viewer, "")
	if rec.Code != http.StatusOK {
		return rec, findings.Queue{}
	}
	return rec, decoded[findings.Queue](e.T, rec)
}

// queue reads the queue as the filter line keeps it, all of it on one page.
func (e *env) queue(q string) findings.Queue {
	e.T.Helper()
	rec, queue := e.queueAt(url.Values{"q": {q}, "limit": {"200"}})
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the queue for %q answered %d %q", q, rec.Code, rec.Body)
	}
	return queue
}

// everything is the filter that keeps every finding of a project, whatever its list, decision or lifecycle.
const everything = "status:all judgement:all list:all"

// keyOf names a row by what it is in the fixture of every profile: its profile, its list and its file.
func keyOf(r findings.FindingRow) string { return r.Profile + "|" + r.List + "|" + r.File }

func keysOf(queue findings.Queue) []string {
	keys := make([]string, len(queue.Rows))
	for i, r := range queue.Rows {
		keys[i] = keyOf(r)
	}
	return keys
}

// What the fixture of every profile holds, as keyOf names each finding.
const (
	query       = "security|kept|src/db/query.ts"
	handler     = "code-review|kept|src/handler.ts"
	save        = "best-practices|kept|src/files/save.ts"
	build       = "performance|kept|src/report/build.ts"
	names       = "team-style|kept|src/names.ts"
	token       = "security-strict|kept|src/auth/token.ts"
	loader      = "security|discarded|src/config/loader.ts"
	handlerLate = "code-review|discarded|src/handler.ts"
	fetch       = "security|unreviewed|src/net/fetch.ts"
)

// withEveryProfile is an environment that holds the result of every profile, and the number of each finding by its key.
func withEveryProfile(t *testing.T) (*env, map[string]int) {
	t.Helper()
	e := newEnv(t)
	e.upload("alpha", fixtureBytes(t, "all-profiles.json"))
	numbers := map[string]int{}
	for _, r := range e.queue(everything).Rows {
		numbers[keyOf(r)] = r.Number
	}
	if len(numbers) != 9 {
		t.Fatalf("the project holds %d findings, want the fixture's 9: %v", len(numbers), numbers)
	}
	return e, numbers
}

// decide records a decision on a finding as a triager does, and fails the test unless it is recorded.
func (e *env) decide(finding int, body map[string]any) triage.Decision {
	e.T.Helper()
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager, string(encode(e.T, body)))
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision %v answered %d %q", body, rec.Code, rec.Body)
	}
	return decoded[triage.Decision](e.T, rec)
}

// decided is the fixture of every profile with a judgement on three findings and one resolved: the finding of the
// injection judged true, the handler's judged false, the write's not exploitable, and the report's resolved.
func decided(t *testing.T) (*env, map[string]int) {
	t.Helper()
	e, n := withEveryProfile(t)
	e.decide(n[query], map[string]any{"axis": "judgement", "value": "true"})
	e.decide(n[handler], map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim"})
	e.decide(n[save], map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated"})
	e.decide(n[build], map[string]any{"axis": "lifecycle", "value": "resolved"})
	return e, n
}

func TestTheQueueFiltersByStatusJudgementProfileListFileAndText(t *testing.T) {
	e, _ := decided(t)
	rows := []struct {
		name, q string
		want    []string
	}{
		{"the defaults: open, undecided, kept or unreviewed", "", []string{names, token, fetch}},
		{"the defaults, as the page writes them", "status:open  judgement:undecided  profile:all", []string{names, token, fetch}},
		{"resolved", "status:resolved judgement:all", []string{build}},
		{"every status and judgement", "status:all judgement:all", []string{query, handler, save, build, names, token, fetch}},
		{"true", "status:all judgement:true", []string{query}},
		{"false", "judgement:false", []string{handler}},
		{"not exploitable", "judgement:not-exploitable", []string{save}},
		{"undecided, whatever the status", "status:all judgement:undecided", []string{build, names, token, fetch}},
		{"a profile", "status:all judgement:all profile:security", []string{query, fetch}},
		{"a profile, whose discarded findings are asked for", "status:all judgement:all profile:security list:all", []string{query, loader, fetch}},
		{"every profile", "status:all judgement:all profile:all", []string{query, handler, save, build, names, token, fetch}},
		{"a profile no result has", "status:all judgement:all profile:nothing", nil},
		{"the discarded list", "status:all judgement:all list:discarded", []string{loader, handlerLate}},
		{"the unreviewed list", "status:all judgement:all list:unreviewed", []string{fetch}},
		{"the kept list", "status:all judgement:all list:kept", []string{query, handler, save, build, names, token}},
		{"every list", everything, []string{query, handler, save, build, names, token, loader, handlerLate, fetch}},
		{"a folder, and nothing under it", "status:all judgement:all folder:src", []string{handler, names}},
		{"a folder, over every list", "status:all judgement:all list:all folder:src", []string{handler, handlerLate, names}},
		{"a folder is written as the path is, in its case", "status:all judgement:all folder:SRC", nil},
		{"a part of a folder's name is no folder", "status:all judgement:all folder:src/d", nil},
		{"the root, where the fixture has no file", "status:all judgement:all folder:.", nil},
		{"part of a file's path", "status:all judgement:all file:src/net", []string{fetch}},
		{"part of a file's path, in any case", "status:all judgement:all file:HANDLER", []string{handler}},
		{"part of a file's path, over every list", "status:all judgement:all list:all file:handler", []string{handler, handlerLate}},
		{"free text in a category", "status:all judgement:all injection", []string{query}},
		{"free text in a rule", "status:all judgement:all cwe-208", []string{token}},
		{"free text in a summary, in any case", "status:all judgement:all TOKEN equality", []string{token}},
		{"free text in a file", "status:all judgement:all names.ts", []string{names}},
		{"free text that no finding holds", "status:all judgement:all nothing-holds-this", nil},
		{"free text and a profile", "status:all judgement:all list:all profile:code-review returns", []string{handler}},
		{"a filter said twice is the last said", "status:resolved status:all judgement:true", []string{query}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			queue := e.queue(row.q)
			got := keysOf(queue)
			want := slices.Clone(row.want)
			sort.Strings(got)
			sort.Strings(want)
			if !slices.Equal(got, want) {
				t.Fatalf("q=%q keeps %v, want %v", row.q, got, want)
			}
			if queue.Shown != len(want) || queue.Total != 9 {
				t.Errorf("q=%q says %d of %d, want %d of 9", row.q, queue.Shown, queue.Total, len(want))
			}
		})
	}
}

// TestTheQueueListsWhatEachNewWordSays walks level, run, new and age over two runs: the second drops the write's
// finding and finds one more, and the findings were first seen on days of their own.
func TestTheQueueListsWhatEachNewWordSays(t *testing.T) {
	e, n := withEveryProfile(t)
	const found = "security|kept|src/new.ts"
	second := fixture(t, "all-profiles.json")
	second["meta"].(map[string]any)["durationMs"] = 2000.0
	kept := second["kept"].([]any)
	added := map[string]any{}
	for k, v := range kept[0].(map[string]any) {
		added[k] = v
	}
	added["id"], added["fingerprint"], added["file"] = "a10000000099", "aa00000000000099:1", "src/new.ts"
	second["kept"] = append(slices.Delete(slices.Clone(kept), 2, 3), added)
	e.upload("alpha", encode(t, second))
	for key, days := range map[string]int{query: 3, handler: 10, save: 10, build: 45, names: 45, token: 100, fetch: 3, loader: 60, handlerLate: 60} {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`update findings set first_seen_at = now() - make_interval(days => $1) - interval '1 hour' where number = $2`, days, n[key])
		})
	}
	rows := []struct {
		name, q string
		want    []string
	}{
		{"a high level", everything + " level:high", []string{query, handler, build, token, found}},
		{"a medium level", everything + " level:medium", []string{save, names}},
		{"a low level, which no finding holds", everything + " level:low", nil},
		{"the unreviewed level", everything + " level:unreviewed", []string{fetch}},
		{"a level said twice is the last said", everything + " level:low level:medium", []string{save, names}},
		{"a level over the default list", "status:all judgement:all level:high", []string{query, handler, build, token, found}},
		{"the first run holds every finding of it", everything + " run:1", []string{query, handler, save, build, names, token, loader, handlerLate, fetch}},
		{"the second run drops the write's", everything + " run:2", []string{query, handler, build, names, token, loader, handlerLate, fetch, found}},
		{"a run no one holds", everything + " run:3", nil},
		{"new in the first run", everything + " new:1", []string{query, handler, save, build, names, token, loader, handlerLate, fetch}},
		{"new in the second run", everything + " new:2", []string{found}},
		{"new in a run that found nothing", everything + " new:3", nil},
		{"an age from and to", everything + " age:0-7", []string{query, fetch, found}},
		{"an age from and to, ends included", everything + " age:10-45", []string{handler, save, build, names}},
		{"an age of one day count", everything + " age:10-10", []string{handler, save}},
		{"an age with no end", everything + " age:45-", []string{build, names, token, loader, handlerLate}},
		{"an age no finding has", everything + " age:200-", nil},
		{"every word at once", "status:all judgement:all list:all level:high run:2 new:1 age:0-10", []string{query, handler}},
		{"a word said with its default", everything + " level:unreviewed age:0-", []string{fetch}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			queue := e.queue(row.q)
			got, want := keysOf(queue), slices.Clone(row.want)
			sort.Strings(got)
			sort.Strings(want)
			if !slices.Equal(got, want) {
				t.Fatalf("q=%q keeps %v, want %v", row.q, got, want)
			}
			if queue.Shown != len(want) || queue.Total != 10 {
				t.Errorf("q=%q says %d of %d, want %d of 10: the count under the table is the rows' own", row.q, queue.Shown, queue.Total, len(want))
			}
		})
	}
}

func TestTheQueueHidesDiscardedUnlessAskedAndCountsThem(t *testing.T) {
	e, _ := withEveryProfile(t)
	rows := []struct {
		name, q                string
		rows, shown, discarded int
	}{
		{"by default the discarded are hidden, and counted", "status:all judgement:all", 7, 7, 2},
		{"the unreviewed are never hidden", "status:all judgement:all list:unreviewed", 1, 1, 2},
		{"every list shows them, so none is hidden", everything, 9, 9, 0},
		{"the discarded list shows them", "status:all judgement:all list:discarded", 2, 2, 0},
		{"the kept list hides them, and counts them", "status:all judgement:all list:kept", 6, 6, 2},
		{"a profile counts its own", "status:all judgement:all profile:security", 2, 2, 1},
		{"a file counts its own", "status:all judgement:all file:handler", 1, 1, 1},
		{"what the rest of the filter keeps: none discarded in the unreviewed's file", "status:all judgement:all file:src/net", 1, 1, 0},
		{"a filter that keeps nothing still counts what it hides", "status:all judgement:all profile:code-review file:status", 0, 0, 0},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			queue := e.queue(row.q)
			if len(queue.Rows) != row.rows || queue.Shown != row.shown || queue.DiscardedHidden != row.discarded || queue.Total != 9 {
				t.Errorf("q=%q: %d rows, %d shown of %d, %d discarded hidden; want %d rows, %d shown of 9, %d hidden",
					row.q, len(queue.Rows), queue.Shown, queue.Total, queue.DiscardedHidden, row.rows, row.shown, row.discarded)
			}
		})
	}
	for _, r := range e.queue("status:all judgement:all").Rows {
		if r.List == "discarded" {
			t.Errorf("the queue shows %s by default, want the discarded findings hidden", keyOf(r))
		}
	}
}

// suppress suppresses a finding as a triager does, until its file changes, and returns the decision.
func (e *env) suppress(finding int) triage.Decision {
	e.T.Helper()
	return e.decide(finding, map[string]any{"axis": "suppression", "value": "suppressed", "recheck": "file"})
}

// suppressedOnes is the fixture of every profile with a judgement on four findings, as decided has, and three of them suppressed:
// the injection judged true, the names, which no one judged, and the report, which is resolved.
func suppressedOnes(t *testing.T) (*env, map[string]int) {
	t.Helper()
	e, n := decided(t)
	for _, key := range []string{query, names, build} {
		e.suppress(n[key])
	}
	return e, n
}

func TestTheSuppressionFilterWords(t *testing.T) {
	e, _ := suppressedOnes(t)
	rows := []struct {
		name, q string
		want    []string
	}{
		{"by default a suppressed finding is not listed", "", []string{token, fetch}},
		{"none says the default", "suppression:none", []string{token, fetch}},
		{"the suppressed findings that the rest of the filter keeps", "suppression:suppressed", []string{names}},
		{"the suppressed findings of every status and judgement", "status:all judgement:all suppression:suppressed", []string{query, names, build}},
		{"the suppressed findings that are judged true", "judgement:true suppression:suppressed", []string{query}},
		{"every finding, suppressed or not", "suppression:all", []string{names, token, fetch}},
		{"every finding of every status and judgement", "status:all judgement:all suppression:all", []string{query, handler, save, build, names, token, fetch}},
		{"the unsuppressed findings of every status and judgement", "status:all judgement:all suppression:none", []string{handler, save, token, fetch}},
		{"a word said twice is the last said", "status:all judgement:all suppression:suppressed suppression:none", []string{handler, save, token, fetch}},
		{"a profile", "status:all judgement:all suppression:suppressed profile:security", []string{query}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			got, want := keysOf(e.queue(row.q)), slices.Clone(row.want)
			sort.Strings(got)
			sort.Strings(want)
			if !slices.Equal(got, want) {
				t.Errorf("q=%q keeps %v, want %v", row.q, got, want)
			}
		})
	}

	t.Run("a suppression that expired is no suppression", func(t *testing.T) {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`update decisions set expires_at = now() - interval '1 hour'
				where axis = 'suppression' and finding_id = (select id from findings where file = 'src/names.ts')`)
		})
		if got, want := keysOf(e.queue("")), []string{names, token, fetch}; !slices.Equal(sortedCopy(got), sortedCopy(want)) {
			t.Errorf("the queue lists %v, want %v: the finding whose suppression expired is back", got, want)
		}
		if got := keysOf(e.queue("suppression:suppressed")); len(got) != 0 {
			t.Errorf("suppression:suppressed lists %v, want none: an expired suppression is none", got)
		}
	})
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	sort.Strings(out)
	return out
}

func TestTheQueueSaysHowManySuppressedAreNotListed(t *testing.T) {
	e, _ := suppressedOnes(t)
	rows := []struct {
		name, q       string
		shown, hidden int
	}{
		{"by default the findings the queue holds back are counted", "", 2, 1},
		{"every judgement and status counts its own", "status:all judgement:all", 4, 3},
		{"a profile counts its own", "status:all judgement:all profile:security", 1, 1},
		{"a profile that holds none", "status:all judgement:all profile:code-review", 1, 0},
		{"asking for them, none is held back", "status:all judgement:all suppression:suppressed", 3, 0},
		{"asking for everything, none is held back", "status:all judgement:all suppression:all", 7, 0},
		{"the findings the rest of the filter keeps: a file", "status:all judgement:all file:src/names", 0, 1},
		{"a filter that keeps nothing still counts what it holds back", "status:all judgement:all file:nothing-holds-this", 0, 0},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			queue := e.queue(row.q)
			if queue.Shown != row.shown || queue.Hidden.Suppressed != row.hidden || queue.Total != 9 {
				t.Errorf("q=%q: %d shown of %d, %d suppressed not listed; want %d shown of 9, %d not listed",
					row.q, queue.Shown, queue.Total, queue.Hidden.Suppressed, row.shown, row.hidden)
			}
		})
	}

	t.Run("the count is the queue's own, as the JSON says it", func(t *testing.T) {
		rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?limit=200", e.viewer, "")
		var doc struct {
			Hidden map[string]int `json:"hidden"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Hidden["suppressed"] != 1 {
			t.Errorf("the queue says %q, want hidden.suppressed 1 (%v)", rec.Body, err)
		}
	})

	t.Run("the queue across projects counts them too", func(t *testing.T) {
		rec := e.Do(http.MethodGet, "/v1/findings?limit=200", e.viewer, "")
		var doc findings.Queue
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || doc.Hidden.Suppressed != 1 || doc.Shown != 2 {
			t.Errorf("the queue across projects says %q, want 2 shown and 1 suppressed not listed (%v)", rec.Body, err)
		}
	})

	t.Run("a suppressed finding's page says it is suppressed, listed or not", func(t *testing.T) {
		page := e.pageOf(e.queue("suppression:suppressed").Rows[0].Number)
		if page.Suppression.Value != "suppressed" {
			t.Errorf("the page of a suppressed finding says %q, want suppressed", page.Suppression.Value)
		}
	})
}

func TestTheQueueOrdersByLevelThenLastSeen(t *testing.T) {
	e, n := withEveryProfile(t)
	// A second run sees two of the findings again, one high and one medium: they are the latest seen of their levels.
	doc := fixture(t, "all-profiles.json")
	var seen []any
	for _, v := range doc["kept"].([]any) {
		if file := v.(map[string]any)["file"]; file == "src/auth/token.ts" || file == "src/names.ts" {
			seen = append(seen, v)
		}
	}
	doc["kept"], doc["discarded"], doc["unreviewed"] = seen, []any{}, []any{}
	doc["meta"].(map[string]any)["durationMs"] = 4300
	e.upload("alpha", encode(t, doc))

	queue := e.queue(everything)

	// By level, the high first, then the medium, then the unreviewed, then the discarded; within a level, the
	// finding seen by the latest run first, and the lower number first among those a run saw together.
	byNumber := func(keys ...string) []string {
		sort.Slice(keys, func(i, j int) bool { return n[keys[i]] < n[keys[j]] })
		return keys
	}
	want := slices.Concat([]string{token}, byNumber(query, handler, build), []string{names, save, fetch}, byNumber(loader, handlerLate))
	if got := keysOf(queue); !slices.Equal(got, want) {
		t.Fatalf("the queue runs\n%v\nwant\n%v", got, want)
	}
	levels := map[string]string{token: "high", query: "high", handler: "high", build: "high", names: "medium", save: "medium"}
	for _, r := range queue.Rows {
		if r.Level != levels[keyOf(r)] {
			t.Errorf("%s has the level %q, want %q: only a kept finding has one", keyOf(r), r.Level, levels[keyOf(r)])
		}
	}
	if queue.LastRun == nil || queue.LastRun.Number != 2 {
		t.Errorf("the queue's last run is %+v, want run 2", queue.LastRun)
	}
}

func TestTheQueuePagesByCursor(t *testing.T) {
	e, _ := withEveryProfile(t)
	whole := keysOf(e.queue(everything))

	var paged []string
	var sizes []int
	cursor := ""
	for page := 0; page < 10; page++ {
		params := url.Values{"q": {everything}, "limit": {"2"}}
		if cursor != "" {
			params.Set("cursor", cursor)
		}
		rec, queue := e.queueAt(params)
		if rec.Code != http.StatusOK {
			t.Fatalf("page %d answered %d %q", page, rec.Code, rec.Body)
		}
		if queue.Shown != 9 || queue.Total != 9 {
			t.Errorf("page %d says %d of %d, want 9 of 9 on every page", page, queue.Shown, queue.Total)
		}
		paged = append(paged, keysOf(queue)...)
		sizes = append(sizes, len(queue.Rows))
		if cursor = queue.Next; cursor == "" {
			break
		}
	}
	if !slices.Equal(paged, whole) {
		t.Errorf("the pages run\n%v\nwant the queue's own order\n%v", paged, whole)
	}
	if !slices.Equal(sizes, []int{2, 2, 2, 2, 1}) {
		t.Errorf("the pages hold %v rows, want 2, 2, 2, 2 and 1, the last with no next", sizes)
	}

	// A decision made between two pages moves nothing that was not read yet: the cursor is a place in the order,
	// never a count of the rows before it.
	first, queue := e.queueAt(url.Values{"limit": {"1"}})
	if first.Code != http.StatusOK || len(queue.Rows) != 1 || queue.Next == "" {
		t.Fatalf("the first page answered %d %q", first.Code, first.Body)
	}
	e.decide(queue.Rows[0].Number, map[string]any{"axis": "lifecycle", "value": "resolved"})
	_, second := e.queueAt(url.Values{"limit": {"1"}, "cursor": {queue.Next}})
	defaults := e.queue("")
	if len(second.Rows) != 1 || len(defaults.Rows) < 1 || second.Rows[0].Number != defaults.Rows[0].Number {
		t.Errorf("the second page holds %v, want the first row left of the queue once the first was resolved", keysOf(second))
	}

	for _, row := range []struct {
		name   string
		params url.Values
		code   string
	}{
		{"a cursor that is no cursor", url.Values{"cursor": {"not-a-cursor"}}, "request.invalid"},
		{"a cursor of another shape", url.Values{"cursor": {base64.RawURLEncoding.EncodeToString([]byte("1:2"))}}, "request.invalid"},
		{"a cursor with a rank no row has", url.Values{"cursor": {base64.RawURLEncoding.EncodeToString([]byte("level:9:0::0:1"))}}, "request.invalid"},
		{"a limit of none", url.Values{"limit": {"0"}}, "request.invalid"},
		{"a limit over 200", url.Values{"limit": {"201"}}, "request.invalid"},
	} {
		rec, _ := e.queueAt(row.params)
		if problem := platformtest.ProblemOf(t, rec); rec.Code != http.StatusUnprocessableEntity || problem["code"] != row.code {
			t.Errorf("%s: answered %d %v, want 422 %s", row.name, rec.Code, problem, row.code)
		}
	}
}

func TestAQueueRowNamesTheDecisionsThatHoldItsAxesAndTheRunItShows(t *testing.T) {
	e, n := withEveryProfile(t)
	rowOf := func(key string) findings.FindingRow {
		t.Helper()
		for _, r := range e.queue(everything).Rows {
			if keyOf(r) == key {
				return r
			}
		}
		t.Fatalf("the queue holds no row of %s", key)
		return findings.FindingRow{}
	}
	idOf := func(id *uuid.UUID) string {
		if id == nil {
			return "none"
		}
		return id.String()
	}
	holds := func(step string, row findings.FindingRow, judgement, lifecycle *uuid.UUID) {
		t.Helper()
		if !reflect.DeepEqual(row.JudgementDecision, judgement) || !reflect.DeepEqual(row.LifecycleDecision, lifecycle) {
			t.Errorf("%s: the row names the judgement's decision %s and the lifecycle's %s, want %s and %s",
				step, idOf(row.JudgementDecision), idOf(row.LifecycleDecision), idOf(judgement), idOf(lifecycle))
		}
	}

	// No decision yet: no id, and the run the row shows is the one that found the finding.
	row := rowOf(query)
	holds("before any decision", row, nil, nil)
	if row.Run != 1 {
		t.Errorf("the row shows run %d, want 1", row.Run)
	}
	first := e.decide(n[query], map[string]any{"axis": "judgement", "value": "true"})
	holds("after a judgement", rowOf(query), &first.ID, nil)
	resolved := e.decide(n[query], map[string]any{"axis": "lifecycle", "value": "resolved"})
	holds("after the lifecycle's", rowOf(query), &first.ID, &resolved.ID)
	// The next decision of an axis replaces the one the row names, and the other axis keeps its own.
	second := e.decide(n[query], map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "follows": first.ID})
	holds("after a judgement that follows", rowOf(query), &second.ID, &resolved.ID)
	holds("a finding nobody decided", rowOf(token), nil, nil)

	// What the row names is what the queue's keys send as follows: a decision made from a row follows the decision
	// that holds its axis, and is not told it lost.
	third := e.decide(n[query], map[string]any{"axis": "judgement", "value": "undecided", "follows": *rowOf(query).JudgementDecision})
	reopened := e.decide(n[query], map[string]any{"axis": "lifecycle", "value": "open", "follows": *rowOf(query).LifecycleDecision})
	holds("after both axes were decided again from the row", rowOf(query), &third.ID, &reopened.ID)
	// The page's newest decision of each axis is what the row names.
	page := e.pageOf(n[query])
	newest := map[string]uuid.UUID{}
	for _, d := range slices.Backward(page.Decisions) {
		newest[d.Axis] = d.ID
	}
	if newest["judgement"] != third.ID || newest["lifecycle"] != reopened.ID {
		t.Errorf("the page's newest decisions are %v, want the ones the row names", newest)
	}

	// A second run that finds two of the findings again: their rows show it, and the others keep the run that last found them.
	doc := fixture(t, "all-profiles.json")
	var seen []any
	for _, v := range doc["kept"].([]any) {
		if file := v.(map[string]any)["file"]; file == "src/auth/token.ts" || file == "src/names.ts" {
			seen = append(seen, v)
		}
	}
	doc["kept"], doc["discarded"], doc["unreviewed"] = seen, []any{}, []any{}
	doc["meta"].(map[string]any)["durationMs"] = 4300
	e.upload("alpha", encode(t, doc))
	for key, want := range map[string]int{token: 2, names: 2, query: 1, handler: 1, fetch: 1, loader: 1} {
		if got := rowOf(key).Run; got != want {
			t.Errorf("%s: the row shows run %d, want %d, the last run that found it", key, got, want)
		}
	}
}

func TestParseFilterRefusesAnUnknownWord(t *testing.T) {
	const title = "Unknown filter colour: use status, judgement, profile, list, file, folder, level, run, new, age, identity or suppression."
	e := newEnv(t)
	for _, q := range []string{"colour:red", "status:open colour:red", "colour:red  status:open", "status:open  profile:all colour:"} {
		rec, _ := e.queueAt(url.Values{"q": {q}})
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "filter.unknown" || problem["title"] != title {
			t.Errorf("q=%q answered %d %v, want 422 filter.unknown %q", q, rec.Code, problem, title)
		}
	}
	if _, err := findings.ParseFilter("colour:red"); err == nil || err.Error() != "filter.unknown: "+title {
		t.Errorf("ParseFilter refused with %v, want filter.unknown %q", err, title)
	}

	// A word that names a filter the platform has, with a value it does not take, is refused in its own words.
	for q, title := range map[string]string{
		"status:closed":     "Filter status takes open, resolved or all.",
		"judgement:maybe":   "Filter judgement takes undecided, true, false, not-exploitable or all.",
		"list:everything":   "Filter list takes kept, discarded, unreviewed or all.",
		"profile:":          "Filter profile takes a profile's id or all.",
		"file:":             "Filter file takes part of a file's path.",
		"status:open list:": "Filter list takes kept, discarded, unreviewed or all.",
	} {
		rec, _ := e.queueAt(url.Values{"q": {q}})
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != http.StatusUnprocessableEntity || problem["code"] != "filter.invalid" || problem["title"] != title {
			t.Errorf("q=%q answered %d %v, want 422 filter.invalid %q", q, rec.Code, problem, title)
		}
	}
	if rec, _ := e.queueAt(url.Values{"q": {strings.Repeat("a", 501)}}); rec.Code != http.StatusUnprocessableEntity ||
		platformtest.ProblemOf(t, rec)["code"] != "request.invalid" {
		t.Errorf("a filter line of 501 characters answered %d %q, want 422 request.invalid", rec.Code, rec.Body)
	}
}

func TestAFilterOrACursorThatTheDatabaseCannotKeepIsRefused(t *testing.T) {
	e := newEnv(t)
	e.upload("alpha", fixtureBytes(t, "minimal.json"))
	const badLine = "The filter line may not hold U+0000 or bytes that are no text."
	const badCursor = "The request is not valid: cursor: it is not one this platform gave."
	cursorOf := func(text string) url.Values {
		return url.Values{"cursor": {base64.RawURLEncoding.EncodeToString([]byte(text))}}
	}
	rows := []struct {
		name   string
		params url.Values
		code   string
		title  string
	}{
		{"a filter line that is U+0000", url.Values{"q": {string(rune(0))}}, "filter.invalid", badLine},
		{"U+0000 in free text", url.Values{"q": {"status:open sql" + string(rune(0)) + "injection"}}, "filter.invalid", badLine},
		{"U+0000 in a value", url.Values{"q": {"file:src/a" + string(rune(0)) + ".ts"}}, "filter.invalid", badLine},
		{"a byte that is no UTF-8", url.Values{"q": {"\xff"}}, "filter.invalid", badLine},
		{"bytes that are no UTF-8 in a value", url.Values{"q": {"profile:\xc3\x28"}}, "filter.invalid", badLine},
		{"a cursor of a time before the database's", cursorOf("level:0:999999999999999999::0:1"), "request.invalid", badCursor},
		{"a cursor of a time just before 1970", cursorOf("level:0:1::0:1"), "request.invalid", badCursor},
		{"a cursor of the largest time a number holds", cursorOf("level:0:-9223372036854775807::0:1"), "request.invalid", badCursor},
		{"a cursor of the year 10000", cursorOf("level:0:-253402300800000000::0:1"), "request.invalid", badCursor},
		{"a cursor of a number no finding has", cursorOf("level:0:0::0:0"), "request.invalid", badCursor},
		{"a cursor of a rank no row has", cursorOf("level:5:0::0:1"), "request.invalid", badCursor},
		{"a cursor of the old shape", cursorOf("0:0:1"), "request.invalid", badCursor},
		{"a file cursor whose path is no text", cursorOf("file:0:0:" + base64.RawURLEncoding.EncodeToString([]byte("a\xff")) + ":0:1"), "request.invalid", badCursor},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			rec, _ := e.queueAt(row.params)
			problem := platformtest.ProblemOf(t, rec)
			if rec.Code != http.StatusUnprocessableEntity || problem["code"] != row.code || problem["title"] != row.title {
				t.Errorf("answered %d %v, want 422 %s %q", rec.Code, problem, row.code, row.title)
			}
		})
	}
	// The earliest and the latest times the database keeps are cursors all the same, and read as any other.
	for _, text := range []string{"level:0:0::0:1", "level:4:-253402300799000000::0:2147483647"} {
		if rec, _ := e.queueAt(cursorOf(text)); rec.Code != http.StatusOK {
			t.Errorf("the cursor %q answered %d %q, want 200", text, rec.Code, rec.Body)
		}
	}
	if _, err := findings.ParseFilter("sql" + string(rune(0))); err == nil || err.Error() != "filter.invalid: "+badLine {
		t.Errorf("ParseFilter refused with %v, want filter.invalid %q", err, badLine)
	}
}

func TestParseFilterReadsTheLineAsTyped(t *testing.T) {
	rows := []struct {
		name, line string
		want       findings.Filter
	}{
		{"nothing said", "", findings.Filter{Status: "open", Judgement: "undecided"}},
		{"white space only", "  \t ", findings.Filter{Status: "open", Judgement: "undecided"}},
		{
			"every word", "status:resolved judgement:not-exploitable profile:security list:all file:src/a.ts",
			findings.Filter{Status: "resolved", Judgement: "not-exploitable", Profile: "security", List: "all", File: "src/a.ts"},
		},
		{"the page's line", "status:open  judgement:undecided  profile:all", findings.Filter{Status: "open", Judgement: "undecided"}},
		{"free text", "sql injection", findings.Filter{Status: "open", Judgement: "undecided", Text: []string{"sql", "injection"}}},
		{
			"a path and a line are free text", "src/a.ts:12 status:all",
			findings.Filter{Status: "all", Judgement: "undecided", Text: []string{"src/a.ts:12"}},
		},
		{"the last of a word said twice", "list:kept list:discarded", findings.Filter{Status: "open", Judgement: "undecided", List: "discarded"}},
		{"suppressed", "suppression:suppressed", findings.Filter{Status: "open", Judgement: "undecided", Suppression: "suppressed"}},
		{"every suppression", "suppression:all", findings.Filter{Status: "open", Judgement: "undecided", Suppression: "all"}},
		{"none is the default", "suppression:none", findings.Filter{Status: "open", Judgement: "undecided"}},
		{"the last of a suppression said twice", "suppression:all suppression:none", findings.Filter{Status: "open", Judgement: "undecided"}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			got, err := findings.ParseFilter(row.line)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Errorf("ParseFilter(%q) = %+v, %v, want %+v", row.line, got, err, row.want)
			}
		})
	}
}

// pageOf reads a finding's page as a viewer does.
func (e *env) pageOf(finding int) findings.FindingPage {
	e.T.Helper()
	rec := e.Do(http.MethodGet, fmt.Sprintf("/v1/projects/alpha/findings/%d", finding), e.viewer, "")
	if rec.Code != http.StatusOK {
		e.T.Fatalf("the page of finding %d answered %d %q", finding, rec.Code, rec.Body)
	}
	return decoded[findings.FindingPage](e.T, rec)
}

func TestTheFindingPageHoldsTheLastOccurrenceItsDecisionsAndItsHistory(t *testing.T) {
	e := newEnv(t)
	const head = "3333333333333333333333333333333333333333"
	e.upload("alpha", encode(t, fixture(t, "minimal.json")))

	// Run 2 finds it again, moved, with the related code off. Run 3 reviews its file whole and finds nothing, and
	// run 4 leaves the file out.
	moved := fixture(t, "minimal.json")
	verdict := moved["kept"].([]any)[0].(map[string]any)
	verdict["line"], verdict["citedLine"], verdict["function"] = 50, 42, "handle"
	meta := moved["meta"].(map[string]any)
	meta["durationMs"], meta["relatedCode"] = 4300, map[string]any{"status": "off", "reason": "diff"}
	e.upload("alpha", encode(t, moved))
	for _, n := range []int{3, 4} {
		silent := fixture(t, "minimal.json")
		silent["kept"] = []any{}
		silent["meta"].(map[string]any)["durationMs"] = 4300 + n
		if n == 4 {
			coverage := silent["meta"].(map[string]any)["profiles"].(map[string]any)["code-review"].(map[string]any)["coverage"].([]any)
			coverage[0].(map[string]any)["status"] = "excluded"
		}
		e.upload("alpha", encode(t, silent))
	}
	first := e.decide(1, map[string]any{"axis": "judgement", "value": "true"})
	e.decide(1, map[string]any{"axis": "judgement", "value": "false", "reason": "checked-elsewhere", "locations": []string{"src/guard.ts:3-9"}, "follows": first.ID, "note": "The guard rejects it."})
	e.decide(1, map[string]any{"axis": "lifecycle", "value": "resolved"})

	page := e.pageOf(1)

	if page.Number != 1 || page.Profile != "code-review" || page.Category != "logic-error" || page.Fingerprint != "0123456789abcdef:1" ||
		page.Function != "handle" || page.FirstRun != 1 || page.LastRun != 2 || page.Runs != 2 {
		t.Errorf("the page names the finding %+v", page)
	}
	o := page.Occurrence
	if o.Run.Number != 2 || o.Run.Head != head || o.Run.View != "full" || o.Run.FailOn != "none" ||
		!reflect.DeepEqual(o.Run.RelatedCode, map[string]any{"status": "off", "reason": "diff"}) {
		t.Errorf("the occurrence is of %+v, want run 2, its head, its view, its failOn and the run's related code", o.Run)
	}
	if o.List != "kept" || o.ID != "a1b2c3d4e5f6" || o.Line == nil || *o.Line != 50 || o.CitedLine == nil || *o.CitedLine != 42 ||
		o.Summary != "The handler returns before the response is written." || o.Confidence != "high" || o.Function != "handle" ||
		o.QuoteMatched == nil || !*o.QuoteMatched || o.EvidenceRow == nil || *o.EvidenceRow != 1 || o.Category != "logic-error" ||
		!reflect.DeepEqual(o.FoundBy, map[string]any{"kind": "model"}) {
		t.Errorf("the occurrence is %+v, want the last run's, as stored", o)
	}
	if len(o.Votes) != 3 || o.Votes[0].Lens != "real" || !o.Votes[0].Keep || o.Votes[0].Reasoning != "The early return skips the call." || o.Votes[2].Lens != "consequential" {
		t.Errorf("the occurrence's votes are %+v, want the three lenses with their reasoning", o.Votes)
	}
	if page.Judgement.Value != "false" || page.Judgement.Reason != "checked-elsewhere" || !slices.Equal(page.Judgement.Locations, []string{"src/guard.ts:3-9"}) ||
		page.Judgement.Expired != nil || page.Lifecycle != "resolved" {
		t.Errorf("the page's judgement is %+v and its lifecycle %q", page.Judgement, page.Lifecycle)
	}
	if len(page.Decisions) != 3 || page.Decisions[0].Axis != "lifecycle" || page.Decisions[1].Value != "false" || page.Decisions[1].Note != "The guard rejects it." ||
		page.Decisions[2].ID != first.ID || page.Decisions[1].Decider.Name != "Tia" {
		t.Errorf("the page's decisions are %+v, want the newest first", page.Decisions)
	}
	wantHistory := []struct {
		run                    int
		state, list, why, file string
	}{
		{1, "found", "kept", "", "src/handler.ts"},
		{2, "found", "kept", "", "src/handler.ts"},
		{3, "not-seen", "", "", "src/handler.ts"},
		{4, "no-evidence", "", "excluded", "src/handler.ts"},
	}
	if len(page.History) != len(wantHistory) {
		t.Fatalf("the history has %d items, want %d: %+v", len(page.History), len(wantHistory), page.History)
	}
	for i, want := range wantHistory {
		if h := page.History[i]; h.Run != want.run || h.State != want.state || h.List != want.list || h.Why != want.why || h.File != want.file {
			t.Errorf("history item %d is %+v, want %+v", i, h, want)
		}
	}

	// The queue's row is the same finding as the page's last occurrence says.
	row := e.queue("status:all judgement:all").Rows[0]
	if row.Number != 1 || row.Line != 50 || row.Level != "high" || row.Lifecycle != "resolved" || row.Judgement.Value != "false" ||
		row.File != "src/handler.ts" || row.Summary != o.Summary {
		t.Errorf("the queue's row is %+v", row)
	}
}

func TestTheQueueAndThePageAnswerForEveryProfile(t *testing.T) {
	e, n := withEveryProfile(t)
	doc := fixture(t, "all-profiles.json")
	profiles := doc["meta"].(map[string]any)["profiles"].(map[string]any)
	lenses := map[string][]string{
		"security":        {"reachability", "impact", "defenses"},
		"code-review":     {"real", "introduced", "consequential"},
		"best-practices":  {"asked", "absent", "introduced"},
		"performance":     {"visible", "hot", "unmitigated"},
		"team-style":      {"style", "consistent"},
		"security-strict": {"reachability", "impact", "defenses"},
	}
	rows := map[string]findings.FindingRow{}
	for _, r := range e.queue(everything).Rows {
		rows[keyOf(r)] = r
	}
	seen := map[string]bool{}
	for key, number := range n {
		row := rows[key]
		page := e.pageOf(number)
		profile := row.Profile
		if page.Profile != profile {
			t.Errorf("%s: the page is of the profile %s, the row of %s", key, page.Profile, profile)
		}
		var got []string
		for _, v := range page.Occurrence.Votes {
			got = append(got, v.Lens)
		}
		if !slices.Equal(got, lenses[profile]) {
			t.Errorf("%s: the page's votes are of the lenses %v, want its profile's %v", key, got, lenses[profile])
		}
		if want := profiles[profile].(map[string]any)["failOn"]; page.Occurrence.Run.FailOn != want {
			t.Errorf("%s: failOn is %q, want its profile's %q", key, page.Occurrence.Run.FailOn, want)
		}
		if row.List == "kept" {
			seen[profile] = true
			if row.Votes.Total != len(lenses[profile]) {
				t.Errorf("%s: the row counts %d votes, want one for each of its lenses, %d", key, row.Votes.Total, len(lenses[profile]))
			}
		}
	}
	if len(seen) != len(lenses) {
		t.Errorf("the queue shows kept findings of %d profiles, want %d", len(seen), len(lenses))
	}

	// What each row says of its votes: who dissents from a kept finding, and which votes gave no answer.
	if v := rows[save].Votes; v.Kept != 2 || v.Total != 3 || !slices.Equal(v.Dissent, []string{"introduced"}) || len(v.Failed) != 0 {
		t.Errorf("the write's votes are %+v, want 2 of 3 with `introduced` dissenting", v)
	}
	if v := rows[names].Votes; v.Kept != 2 || v.Total != 2 || len(v.Dissent) != 0 || len(v.Failed) != 0 {
		t.Errorf("the naming's votes are %+v, want 2 of 2", v)
	}
	status := 503
	wantFailed := []findings.FailedVote{{Lens: "reachability", Kind: "timeout"}, {Lens: "impact", Status: &status, Kind: "http"}, {Lens: "defenses", Kind: "no-answer"}}
	if v := rows[fetch].Votes; v.Kept != 0 || v.Total != 3 || len(v.Dissent) != 0 || !reflect.DeepEqual(v.Failed, wantFailed) {
		t.Errorf("the unreviewed finding's votes are %+v, want 0 of 3 with the three failures %+v", v, wantFailed)
	}
	// A discarded finding's rejecting lenses are not its dissent: it was not kept.
	if v := rows[handlerLate].Votes; v.Kept != 1 || v.Total != 3 || len(v.Dissent) != 0 {
		t.Errorf("the discarded finding's votes are %+v, want 1 of 3 with no dissent", v)
	}
	if r := rows[loader]; r.Line != 0 || r.Rule != "cwe-798" || r.Level != "" || r.List != "discarded" {
		t.Errorf("the discarded finding's row is %+v", r)
	}
	if page := e.pageOf(n[fetch]); page.Occurrence.Votes[1].Failure == nil || page.Occurrence.Votes[1].Failure.Kind != "http" ||
		page.Occurrence.Votes[1].Failure.Status == nil || *page.Occurrence.Votes[1].Failure.Status != 503 ||
		page.Occurrence.Votes[2].Failure == nil || page.Occurrence.Votes[2].Failure.NoAnswer != "thinking" || page.Occurrence.Votes[1].Keep {
		t.Errorf("the page's votes on the unreviewed finding are %+v, want the failures as the result wrote them", page.Occurrence.Votes)
	}
}

func TestThePublicViewsRunIsTheQueuesLastRun(t *testing.T) {
	e := newEnv(t)
	e.AddProject("beta")
	if rec, queue := e.queueAt(url.Values{}); rec.Code != http.StatusOK || queue.LastRun != nil || len(queue.Rows) != 0 || queue.Shown != 0 || queue.Total != 0 ||
		queue.Next != "" {
		t.Errorf("the queue of a project with no run is %q, want no row and no last run", rec.Body)
	}

	e.upload("alpha", fixtureBytes(t, "minimal.json"))
	if _, queue := e.queueAt(url.Values{}); queue.LastRun == nil || queue.LastRun.Number != 1 || queue.LastRun.View != "full" ||
		queue.LastRun.Head != "3333333333333333333333333333333333333333" {
		t.Errorf("the last run is %+v, want run 1, a full result, with its head", queue.LastRun)
	}
	public := fixture(t, "public-view.json")
	public["meta"].(map[string]any)["durationMs"] = 4300
	e.upload("alpha", encode(t, public))
	_, queue := e.queueAt(url.Values{})
	if queue.LastRun == nil || queue.LastRun.Number != 2 || queue.LastRun.View != "public" {
		t.Errorf("the last run is %+v, want run 2, a public view", queue.LastRun)
	}
	// A public view holds no reasoning: the page shows the votes without it.
	page := e.pageOf(1)
	if page.Occurrence.Run.View != "public" || len(page.Occurrence.Votes) != 3 || page.Occurrence.Votes[0].Reasoning != "" {
		t.Errorf("the page's occurrence is %+v, want a public view's votes, with no reasoning", page.Occurrence)
	}

	// Another project's queue is its own.
	rec := e.Do(http.MethodGet, "/v1/projects/beta/findings", e.viewer, "")
	if other := decoded[findings.Queue](t, rec); other.Total != 0 || other.LastRun != nil {
		t.Errorf("another project's queue is %+v, want nothing of alpha's", other)
	}
}

func TestTheQueueAndThePageAreRead(t *testing.T) {
	e := newEnv(t)
	e.upload("alpha", fixtureBytes(t, "minimal.json"))
	none, _ := e.SignIn("nora", "")

	for _, row := range []struct {
		name, target string
		cookie       *http.Cookie
		status       int
		code, title  string
	}{
		{"a project no one added", "/v1/projects/nowhere/findings", e.viewer, http.StatusNotFound, "project.not-found", "No such project."},
		{"a finding of a project no one added", "/v1/projects/nowhere/findings/1", e.viewer, http.StatusNotFound, "project.not-found", "No such project."},
		{"a finding the project does not hold", "/v1/projects/alpha/findings/2", e.viewer, http.StatusNotFound, "finding.not-found", "No such finding."},
		{"the queue, with no role", "/v1/projects/alpha/findings", none, http.StatusNotFound, "project.not-found", "No such project."},
		{"the page, with no role", "/v1/projects/alpha/findings/1", none, http.StatusNotFound, "project.not-found", "No such project."},
		{"the queue, with no session", "/v1/projects/alpha/findings", nil, http.StatusUnauthorized, "auth.required", "Sign in first."},
	} {
		rec := e.Do(http.MethodGet, row.target, row.cookie, "")
		problem := platformtest.ProblemOf(t, rec)
		if rec.Code != row.status || problem["code"] != row.code || problem["title"] != row.title {
			t.Errorf("%s: answered %d %v, want %d %s %q", row.name, rec.Code, problem, row.status, row.code, row.title)
		}
	}
	for _, cookie := range []*http.Cookie{e.viewer, e.triager, e.admin} {
		if rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings/1", cookie, ""); rec.Code != http.StatusOK {
			t.Errorf("a role that reads answered %d %q, want 200", rec.Code, rec.Body)
		}
	}
}

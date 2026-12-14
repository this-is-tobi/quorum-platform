package ingest_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strconv"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

// runPage reads the list of a project's runs as a viewer does.
func (e *env) runPage(target string) ingest.RunPage {
	e.T.Helper()
	rec := e.get(target)
	if rec.Code != http.StatusOK {
		e.T.Fatalf("GET %s answered %d %q", target, rec.Code, rec.Body)
	}
	var page ingest.RunPage
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		e.T.Fatalf("GET %s: %v", target, err)
	}
	return page
}

func TestListRunsCarriesNewGapsTimeAndTokens(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	usage := map[string]any{"inputTokens": 1200.0, "outputTokens": 340.0, "costUsd": 0.25}
	// The first run finds one finding. The second keeps that finding, under the fingerprint it had, and five more, and lists a gap.
	if rec := e.upload("alpha", variant(t, "minimal.json", func(d map[string]any) {
		put(d, usage, "meta", "usage")
	})); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	if rec := e.upload("alpha", variant(t, "all-profiles.json", func(d map[string]any) {
		put(d, "0123456789abcdef:1", "kept", 1, "fingerprint")
		put(d, 2000.0, "meta", "durationMs")
	})); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	// A public view's schema holds no usage: put one into the stored run, as a later release's reading might, and see it withheld.
	if rec := e.upload("alpha", fixtureBytes(t, "public-view.json")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update runs set meta = meta || '{"usage":{"inputTokens":7,"outputTokens":8}}'::jsonb where number = 3`)
	})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}

	rows := e.runPage("/v1/projects/alpha/runs").Rows

	if len(rows) != 4 {
		t.Fatalf("the list holds %d runs, want 4", len(rows))
	}
	unread, public, second, first := rows[0], rows[1], rows[2], rows[3]
	if first.Kept != 1 || first.New != 1 || first.Gaps == nil || *first.Gaps != 0 || first.DurationMs == nil || *first.DurationMs != 4200 ||
		first.TokensIn == nil || *first.TokensIn != 1200 || first.TokensOut == nil || *first.TokensOut != 340 {
		t.Errorf("run 1 is %+v, want 1 kept, all of it new, no gap, the 4200 ms and the tokens its result states", first)
	}
	if second.Kept != 6 || second.New != 5 || second.Gaps == nil || *second.Gaps != 1 || second.DurationMs == nil || *second.DurationMs != 2000 ||
		second.TokensIn != nil || second.TokensOut != nil {
		t.Errorf("run 2 is %+v, want 6 kept of which 5 new, a gap, 2000 ms, and no token: its result states no usage", second)
	}
	if public.View != "public" || public.DurationMs == nil || public.TokensIn != nil || public.TokensOut != nil {
		t.Errorf("run 3 is %+v, want a public view that took its time and withholds its tokens", public)
	}
	if unread.Status != "stored-unread" || unread.New != 0 || unread.Gaps != nil || unread.DurationMs != nil || unread.TokensIn != nil || unread.TokensOut != nil {
		t.Errorf("run 4 is %+v, want a run stored unread with no gap, time or token: nothing was read of it", unread)
	}
}

func TestListRunsCountsEveryStatusOverEveryPage(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	// Run 1 is refused when it is read; 56 are read; the last 3 wait for a release the platform does not hold.
	if rec := e.upload("alpha", variant(t, "newer.json", func(d map[string]any) { remove(d, "kept", 0, "confidence") })); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 56; i++ {
		if rec := e.upload("alpha", distinct(t, "minimal.json", i)); rec.Code != http.StatusCreated {
			t.Fatalf("run %d answered %d %q", i, rec.Code, rec.Body)
		}
	}
	for i := 1; i <= 3; i++ {
		if rec := e.upload("alpha", variant(t, "newer.json", func(d map[string]any) { put(d, float64(i), "meta", "durationMs") })); rec.Code != http.StatusAccepted {
			t.Fatal(rec.Body)
		}
	}
	want := ingest.RunCounts{Total: 60, StoredUnread: 3, Refused: 1}

	first := e.runPage("/v1/projects/alpha/runs")
	second := e.runPage("/v1/projects/alpha/runs?cursor=" + first.Next)

	if len(first.Rows) != 50 || first.Next == "" || len(second.Rows) != 10 || second.Next != "" {
		t.Fatalf("the pages hold %d runs (next %q) and %d (next %q), want 50 with a next page and 10 with none", len(first.Rows), first.Next, len(second.Rows), second.Next)
	}
	if first.Counts != want || second.Counts != want {
		t.Errorf("the counts are %+v and %+v, want %+v on each page: the project's runs, not the page's", first.Counts, second.Counts, want)
	}
	if small := e.runPage("/v1/projects/alpha/runs?limit=" + strconv.Itoa(1)); small.Counts != want {
		t.Errorf("the counts of a page of one run are %+v, want %+v", small.Counts, want)
	}
}

// A finding is new in the run whose number is its first, however late that run is read: the list of runs says what the
// graphs of /v1/stats/runs say of each run, also when a run stored for a release the platform did not hold is read after
// a later one that created a finding the earlier run touches.
func TestListRunsCountsTheFindingsEachRunFoundFirstWhateverTheOrderTheyWereRead(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	other := func(fingerprint string) []byte {
		return variant(t, "minimal.json", func(d map[string]any) { put(d, fingerprint, "kept", 0, "fingerprint") })
	}
	for _, fingerprint := range []string{"aaaaaaaaaaaaaaaa:1", "bbbbbbbbbbbbbbbb:1"} {
		if rec := e.upload("alpha", other(fingerprint)); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}
	// Run 3 is stored for a release the platform does not hold yet. Run 4 is read, and creates the finding F that run 3 holds too.
	if rec := e.upload("alpha", withVersion(t, "minimal.json", "9.0.0")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}
	if rec := e.upload("alpha", fixtureBytes(t, "minimal.json")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	// The platform is updated: run 3 is read, after run 4, and its verdict touches F, whose first run is now 3.
	if err := ingest.ReadPending(background, ingest.Deps{Store: e.Store, Contracts: holding(t, "9.0.0"), Limit: 1 << 20}); err != nil {
		t.Fatal(err)
	}

	listed := map[int]int{}
	for _, row := range e.runPage("/v1/projects/alpha/runs").Rows {
		listed[row.Number] = row.New
	}
	graphed := map[int]int{}
	runs, _ := decodeBody(t, e.get("/v1/stats/runs?project=alpha"))["runs"].([]any)
	for _, run := range runs {
		graphed[int(at(run, "number").(float64))] = int(at(run, "new").(float64))
	}

	want := map[int]int{1: 1, 2: 1, 3: 1, 4: 0}
	if !reflect.DeepEqual(graphed, want) {
		t.Fatalf("the graphs count %v findings found first, want %v: run 3 found F, and run 4, which created it, did not keep it first", graphed, want)
	}
	if !reflect.DeepEqual(listed, graphed) {
		t.Errorf("the list counts %v findings found first, the graphs %v: they are one count", listed, graphed)
	}
}

func TestRunViewSaysWhetherAnUnreadReleaseIsNewer(t *testing.T) {
	e := newEnv(t, platformtest.Options{Contracts: holding(t, "0.21.0")})
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}
	if rec := e.upload("alpha", withVersion(t, "minimal.json", "0.19.5")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}
	if rec := e.upload("alpha", fixtureBytes(t, "minimal.json")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}

	newer := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	between := decodeBody(t, e.get("/v1/projects/alpha/runs/2"))
	read := decodeBody(t, e.get("/v1/projects/alpha/runs/3"))

	if at(newer, "unread", "version") != "9.0.0" || at(newer, "unread", "newer") != true {
		t.Errorf("run 1 holds %v, want its release 9.0.0 newer than the platform's newest", newer["unread"])
	}
	if at(between, "unread", "version") != "0.19.5" || at(between, "unread", "newer") != false {
		t.Errorf("run 2 holds %v, want its release 0.19.5 not newer: between two the platform holds", between["unread"])
	}
	if _, has := read["unread"]; has {
		t.Errorf("run 3 holds %v, want nothing unread of a run that was read", read["unread"])
	}
}

func TestRunViewCountsItsFilesAsTheGraphOfEachRunDoes(t *testing.T) {
	e := newEnv(t, platformtest.Options{})
	file := func(name, status string, extra map[string]any) map[string]any {
		return map[string]any{"file": name, "status": status, "left": extra["left"], "reason": extra["reason"]}
	}
	coverage := []any{
		file("src/handler.ts", "reviewed", nil),
		file("src/a.ts", "reviewed", nil),
		file("src/b.ts", "reviewed", map[string]any{"left": []any{map[string]any{"start": 1, "end": 4, "reason": "token-cap"}}}),
		file("src/c.ts", "partial", map[string]any{"reason": "token-cap"}),
		file("src/d.ts", "excluded", map[string]any{"reason": "binary"}),
		file("src/e.ts", "unreviewed", map[string]any{"reason": "token-cap"}),
		file("src/f.ts", "reviewed", nil),
		file("src/g.ts", "reviewed", nil),
	}
	for _, entry := range coverage {
		for key, value := range entry.(map[string]any) {
			if value == nil {
				delete(entry.(map[string]any), key)
			}
		}
	}
	if rec := e.upload("alpha", variant(t, "minimal.json", func(d map[string]any) {
		put(d, coverage, "meta", "profiles", "code-review", "coverage")
		put(d, []any{map[string]any{"profile": "code-review", "reason": "vote-failed", "file": "src/f.ts", "detail": "a vote on src/f.ts failed"}}, "meta", "incomplete")
	})); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	if rec := e.upload("alpha", fixtureBytes(t, "newer.json")); rec.Code != http.StatusAccepted {
		t.Fatal(rec.Body)
	}

	read := decodeBody(t, e.get("/v1/projects/alpha/runs/1"))
	unread := decodeBody(t, e.get("/v1/projects/alpha/runs/2"))

	want := map[string]any{"whole": 3.0, "part": 2.0, "excluded": 1.0, "unreviewed": 1.0, "gap": 1.0}
	got, _ := read["files"].(map[string]any)
	if len(got) != len(want) {
		t.Fatalf("the files are %v, want %v: three reviewed whole, a range left and a partial in part, one excluded, one unreviewed, one whose gap names it", got, want)
	}
	for key, value := range want {
		if got[key] != value {
			t.Errorf("the files are %v, want %v", got, want)
			break
		}
	}
	if _, has := unread["files"]; has {
		t.Errorf("a run stored unread holds the files %v, want none: nothing was read of it", unread["files"])
	}
}

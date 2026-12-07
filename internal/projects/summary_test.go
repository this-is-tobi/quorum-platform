package projects_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/projects"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// summaryEnv is a platform with a project, whose clock a test moves, and a person for each role.
type summaryEnv struct {
	*platformtest.Platform
	clock                  *platformtest.Clock
	admin, triager, viewer *http.Cookie
}

// newSummaryEnv is a platform whose clock reads the real time with a part under a microsecond, which Linux's does
// and macOS's does not: what the summary compares of stored times is compared as Linux would.
func newSummaryEnv(t *testing.T) *summaryEnv {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	p.AddProject("alpha")
	e := &summaryEnv{Platform: p, clock: clock}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, _ = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

func resultBytes(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "ingest", "testdata", "results", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// distinct is a result whose bytes differ from every other's by its duration, so that it is a run of its own.
func distinct(t *testing.T, name string, n int) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(resultBytes(t, name), &doc); err != nil {
		t.Fatal(err)
	}
	doc["meta"].(map[string]any)["durationMs"] = float64(n)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (e *summaryEnv) upload(body []byte, want int) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/alpha/runs", e.triager, string(body)); rec.Code != want {
		e.T.Fatalf("the upload answered %d %q, want %d", rec.Code, rec.Body, want)
	}
}

// numbers are the findings of the fixture of every profile, by file: the queue's rows tell their numbers.
func (e *summaryEnv) numbers() map[string]int {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha/findings?limit=200&q=status:all+judgement:all+list:all", e.viewer, "")
	var queue findings.Queue
	if err := json.Unmarshal(rec.Body.Bytes(), &queue); err != nil || rec.Code != http.StatusOK {
		e.T.Fatalf("the queue answered %d %q (%v)", rec.Code, rec.Body, err)
	}
	byKey := map[string]int{}
	for _, row := range queue.Rows {
		byKey[row.Profile+"|"+row.List+"|"+row.File] = row.Number
	}
	return byKey
}

// decide records a decision as a triager does and returns its id, which the next of its axis may follow.
func (e *summaryEnv) decide(finding int, body map[string]any) string {
	e.T.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.T.Fatal(err)
	}
	rec := e.Do(http.MethodPost, fmt.Sprintf("/v1/projects/alpha/findings/%d/decisions", finding), e.triager, string(data))
	if rec.Code != http.StatusCreated {
		e.T.Fatalf("the decision %v answered %d %q", body, rec.Code, rec.Body)
	}
	var made triage.Decision
	if err := json.Unmarshal(rec.Body.Bytes(), &made); err != nil {
		e.T.Fatal(err)
	}
	return made.ID.String()
}

func (e *summaryEnv) summary() projects.Summary {
	e.T.Helper()
	rec := e.Do(http.MethodGet, "/v1/projects/alpha", e.viewer, "")
	var project projects.Project
	if err := json.Unmarshal(rec.Body.Bytes(), &project); err != nil || rec.Code != http.StatusOK || project.Summary == nil {
		e.T.Fatalf("the project answered %d %q (%v), want its summary", rec.Code, rec.Body, err)
	}
	return *project.Summary
}

// What the fixture of every profile holds, as the queue keys each finding.
const (
	query   = "security|kept|src/db/query.ts"
	handler = "code-review|kept|src/handler.ts"
	save    = "best-practices|kept|src/files/save.ts"
	build   = "performance|kept|src/report/build.ts"
	names   = "team-style|kept|src/names.ts"
	token   = "security-strict|kept|src/auth/token.ts"
	loader  = "security|discarded|src/config/loader.ts"
	fetch   = "security|unreviewed|src/net/fetch.ts"
)

func TestTheSummaryCountsOpenFindingsByProfileAndTheTriage(t *testing.T) {
	e := newSummaryEnv(t)
	e.upload(resultBytes(t, "all-profiles.json"), http.StatusCreated)
	n := e.numbers()
	// Each judgement says how long its finding was shown before it: the median is worked out from these.
	const trueMs, falseMs, notExploitableMs = 4000, 1000, 2500
	e.decide(n[query], map[string]any{"axis": "judgement", "value": "true", "elapsedMs": trueMs})
	e.decide(n[handler], map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "elapsedMs": falseMs})
	e.decide(n[save], map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "elapsedMs": notExploitableMs})
	e.decide(n[build], map[string]any{"axis": "lifecycle", "value": "resolved"})

	got := e.summary()

	// Open: the kept and the unreviewed findings of the last run, but the resolved report's and the discarded ones.
	if got.Open.Total != 6 {
		t.Errorf("%d open findings, want the 7 kept or unreviewed less the one resolved", got.Open.Total)
	}
	wantProfiles := []projects.ProfileCount{
		{Profile: "security", Count: 2}, {Profile: "best-practices", Count: 1}, {Profile: "code-review", Count: 1},
		{Profile: "security-strict", Count: 1}, {Profile: "team-style", Count: 1},
	}
	byProfile := make([]projects.ProfileCount, len(got.Open.ByProfile))
	for i, p := range got.Open.ByProfile {
		byProfile[i] = projects.ProfileCount{Profile: p.Profile, Count: p.Count}
		if p.Filter == nil || *p.Filter != (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:all profile:" + p.Profile}) {
			t.Errorf("the profile %s carries the filter %+v, want its open findings", p.Profile, p.Filter)
		}
	}
	if !slices.Equal(byProfile, wantProfiles) {
		t.Errorf("the open findings by profile are %v, want %v: the most first, then by name, a profile with none left out", got.Open.ByProfile, wantProfiles)
	}
	sum := 0
	for _, p := range got.Open.ByProfile {
		sum += p.Count
	}
	if sum != got.Open.Total {
		t.Errorf("the profiles add up to %d, the total says %d", sum, got.Open.Total)
	}
	// The triage counts the open findings by their judgement: the three undecided are the team's, the strict one's and the unreviewed.
	if want := (projects.TriageCounts{Undecided: 3, True: 1, False: 1, NotExploitable: 1}); got.Triage.Undecided != want.Undecided ||
		got.Triage.True != want.True || got.Triage.False != want.False || got.Triage.NotExploitable != want.NotExploitable {
		t.Errorf("the triage is %+v, want %+v", got.Triage, want)
	}
	// The median of the three judgements that a time was measured for is the middle one; the resolving has none.
	seeded := []int64{trueMs, falseMs, notExploitableMs}
	slices.Sort(seeded)
	if got.Triage.MedianDecision == nil {
		t.Errorf("no median, want %d ms, the middle of the judgements' times %v", seeded[1], seeded)
	} else if *got.Triage.MedianDecision != seeded[1] {
		t.Errorf("the median is %d ms, want %d ms, the middle of the judgements' times %v", *got.Triage.MedianDecision, seeded[1], seeded)
	}
	if got.Triage.Undecided+got.Triage.True+got.Triage.False+got.Triage.NotExploitable != got.Open.Total {
		t.Errorf("the triage adds up to %d of %d open findings", got.Triage.Undecided+got.Triage.True+got.Triage.False+got.Triage.NotExploitable, got.Open.Total)
	}
	if got.LastRun == nil || got.LastRun.Number != 1 || got.LastRun.View != "full" || got.LastRun.Head != "3333333333333333333333333333333333333333" || got.LastRun.ReceivedAt.IsZero() {
		t.Errorf("the last run is %+v, want run #1, a full result, with its head and the time it was received", got.LastRun)
	}

	t.Run("an expired not exploitable judgement counts as undecided", func(t *testing.T) {
		e.clock.Advance(181 * 24 * time.Hour)
		after := e.summary()
		if after.Triage.NotExploitable != 0 || after.Triage.Undecided != 4 {
			t.Errorf("after 181 days the triage is %+v, want the not exploitable judgement read as undecided", after.Triage)
		}
	})
}

func TestASummaryOfAProjectWithNoRunSaysNoneAndCountsNothing(t *testing.T) {
	e := newSummaryEnv(t)

	got := e.summary()

	if got.LastRun != nil || got.OldestOpen != nil || got.Open.Total != 0 || got.Triage.MedianDecision != nil {
		t.Errorf("the summary is %+v, want none of a last run, an oldest finding or a median", got)
	}
	if got.Open.ByProfile == nil || got.Trend.KeptPerRun == nil || len(got.Open.ByProfile) != 0 || len(got.Trend.KeptPerRun) != 0 {
		t.Errorf("the lists are %v and %v, want empty lists and not none", got.Open.ByProfile, got.Trend.KeptPerRun)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects/nowhere", e.viewer, ""); rec.Code != http.StatusNotFound {
		t.Errorf("a project that does not exist answered %d", rec.Code)
	}
	if rec := e.Do(http.MethodGet, "/v1/projects", e.viewer, ""); rec.Code != http.StatusOK || !jsonLacks(rec.Body.Bytes(), "summary") {
		t.Errorf("the list of projects answered %d %q, want no summary of any", rec.Code, rec.Body)
	}
}

func jsonLacks(body []byte, key string) bool {
	var list []map[string]any
	if err := json.Unmarshal(body, &list); err != nil {
		return false
	}
	for _, item := range list {
		if _, found := item[key]; found {
			return false
		}
	}
	return true
}

func TestTheMedianTimeToDecideIsTheLastSevenDays(t *testing.T) {
	e := newSummaryEnv(t)
	e.upload(resultBytes(t, "all-profiles.json"), http.StatusCreated)
	n := e.numbers()
	now := e.clock.Now()
	decideAt := func(at time.Time, finding int, body map[string]any) string {
		e.T.Helper()
		e.clock.Advance(at.Sub(e.clock.Now()))
		return e.decide(finding, body)
	}
	judge := func(elapsed int, value string) map[string]any {
		return map[string]any{"axis": "judgement", "value": value, "elapsedMs": elapsed}
	}

	// Eight days ago, before the week began: not counted, whatever its time.
	decideAt(now.Add(-8*24*time.Hour), n[query], judge(900_000, "true"))
	// Within the week, three judgements: the median of 1, 3 and 9 seconds is 3.
	decideAt(now.Add(-6*24*time.Hour), n[handler], map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "elapsedMs": 1000})
	decideAt(now.Add(-2*24*time.Hour), n[save], map[string]any{"axis": "judgement", "value": "not-exploitable", "reason": "mitigated", "elapsedMs": 3000})
	counted := decideAt(now.Add(-time.Hour), n[names], judge(9000, "true"))
	// A judgement with no time measured, a judgement set back to undecided and a resolving are not counted.
	decideAt(now.Add(-45*time.Minute), n[names], map[string]any{"axis": "judgement", "value": "undecided", "elapsedMs": 10, "follows": counted})
	decideAt(now.Add(-30*time.Minute), n[token], map[string]any{"axis": "judgement", "value": "true"})
	decideAt(now.Add(-20*time.Minute), n[build], map[string]any{"axis": "lifecycle", "value": "resolved", "elapsedMs": 500_000})
	e.clock.Advance(now.Sub(e.clock.Now()))

	got := e.summary()

	if got.Triage.MedianDecision == nil || *got.Triage.MedianDecision != 3000 {
		t.Fatalf("the median is %v, want 3000 ms: the three judgements of the last seven days that a time was measured for", got.Triage.MedianDecision)
	}

	t.Run("it moves with the week", func(t *testing.T) {
		// A day on: the 6 days old judgement is 7 days old and is left; 3 s and 9 s remain, whose median is 6 s.
		e.clock.Advance(24*time.Hour + time.Second)
		if after := e.summary(); after.Triage.MedianDecision == nil || *after.Triage.MedianDecision != 6000 {
			t.Errorf("a day on the median is %v, want 6000 ms", after.Triage.MedianDecision)
		}
		e.clock.Advance(30 * 24 * time.Hour)
		if after := e.summary(); after.Triage.MedianDecision != nil {
			t.Errorf("a month on the median is %v, want none: no judgement of the last seven days", *after.Triage.MedianDecision)
		}
	})
}

func TestTheTrendIsTheKeptCountOfTheLastEightRuns(t *testing.T) {
	e := newSummaryEnv(t)
	// Ten runs read: two of one kept finding, one of six, six of one, one of six; then one stored unread, which no run read.
	for i := 1; i <= 10; i++ {
		name := "minimal.json"
		if i == 3 || i == 10 {
			name = "all-profiles.json"
		}
		e.upload(distinct(t, name, i), http.StatusCreated)
	}
	e.upload(resultBytes(t, "newer.json"), http.StatusAccepted)

	got := e.summary()

	if want := []int{6, 1, 1, 1, 1, 1, 1, 6}; !slices.Equal(got.Trend.KeptPerRun, want) {
		t.Errorf("the trend is %v, want %v: the last eight runs read, the oldest first, the run stored unread left out", got.Trend.KeptPerRun, want)
	}
	if got.LastRun == nil || got.LastRun.Number != 10 {
		t.Errorf("the last run is %+v, want run #10, the latest read", got.LastRun)
	}
}

func TestTheOldestOpenFindingIsCountedInDays(t *testing.T) {
	e := newSummaryEnv(t)
	e.upload(resultBytes(t, "all-profiles.json"), http.StatusCreated)
	n := e.numbers()
	now := e.clock.Now()
	seen := func(key string, ago time.Duration) {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec("update findings set first_seen_at = $1 where number = $2", now.Add(-ago).Truncate(time.Microsecond), n[key])
		})
	}
	// The discarded one is the oldest of all, and is no open finding; the unreviewed one is next, ten days and a bit.
	seen(loader, 40*24*time.Hour)
	seen(fetch, 10*24*time.Hour+3*time.Hour)
	seen(handler, 3*24*time.Hour+23*time.Hour)
	seen(save, 2*24*time.Hour)
	seen(names, 6*24*time.Hour)
	for _, key := range []string{query, build, token} {
		seen(key, time.Hour)
	}

	got := e.summary()

	if got.OldestOpen == nil || *got.OldestOpen != (projects.OldestOpen{Days: 10, Profile: "security"}) {
		t.Errorf("the oldest open finding is %+v, want the unreviewed one of security, 10 days old, with no level", got.OldestOpen)
	}
	if got.Trend.NewThisWeek != 6 {
		t.Errorf("%d new this week, want the six seen in the last seven days: the ten day old one and the discarded one are not", got.Trend.NewThisWeek)
	}

	t.Run("a resolved finding is no longer the oldest, and counts as resolved this week", func(t *testing.T) {
		e.decide(n[fetch], map[string]any{"axis": "lifecycle", "value": "resolved"})
		after := e.summary()
		if after.OldestOpen == nil || *after.OldestOpen != (projects.OldestOpen{Days: 6, Profile: "team-style", Level: "medium"}) {
			t.Errorf("the oldest open finding is %+v, want the team's, 6 days old, kept at medium", after.OldestOpen)
		}
		if after.Trend.ResolvedThisWeek != 1 {
			t.Errorf("%d resolved this week, want 1", after.Trend.ResolvedThisWeek)
		}
		if after.Open.Total != 6 {
			t.Errorf("%d open, want 6 once the unreviewed one is resolved", after.Open.Total)
		}
	})

	t.Run("a day is whole days", func(t *testing.T) {
		e.clock.Advance(23*time.Hour + 30*time.Minute)
		if after := e.summary(); after.OldestOpen == nil || after.OldestOpen.Days != 6 {
			t.Errorf("after 23h30 the oldest is %+v, want still 6 days", after.OldestOpen)
		}
		e.clock.Advance(time.Hour)
		if after := e.summary(); after.OldestOpen == nil || after.OldestOpen.Days != 7 {
			t.Errorf("a day on the oldest is %+v, want 7 days", after.OldestOpen)
		}
	})
}

func TestTheSummaryNeedsTheProjectsPermission(t *testing.T) {
	e := newSummaryEnv(t)
	if rec := e.Do(http.MethodGet, "/v1/projects/alpha", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("a request with no session read the summary: %d", rec.Code)
	}
}

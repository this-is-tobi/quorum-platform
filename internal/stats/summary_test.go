package stats_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

func TestOrgSummaryCountsWhatTheTilesSay(t *testing.T) {
	e := newEnv(t, "alpha", "beta", "gamma")
	e.read("alpha", "all-profiles.json")
	e.read("beta", "minimal.json")
	e.upload("gamma", fixtureBytes(t, "newer.json"), http.StatusAccepted)
	n, theirs := e.numbers("alpha"), e.numbers("beta")
	now := e.clock.Now()

	// A judgement 8 days back is no judgement of the week; a finding judged twice counts once; a finding whose
	// only decision sets it undecided counts not at all; and the median reads the single decisions of the week.
	e.at(now.Add(-8*24*time.Hour), func() { e.decide("alpha", n[query], judge("true", 900_000)) })
	e.at(now.Add(-2*24*time.Hour), func() {
		first := e.decide("alpha", n[handler], judge("false", 1000))
		follow := judge("true", 3000)
		follow["follows"] = first.ID.String()
		e.at(now.Add(-24*time.Hour), func() { e.decide("alpha", n[handler], follow) })
	})
	e.at(now.Add(-time.Hour), func() {
		e.decide("alpha", n[save], judge("not-exploitable", 5000))
		e.decide("beta", theirs["code-review|kept|src/handler.ts"], judge("false", 7000))
	})
	e.at(now.Add(-30*time.Minute), func() { e.decide("alpha", n[token], judge("undecided", 10)) })

	got := get[stats.OrgSummary](e, "/v1/stats/summary")

	if got.AsOf.IsZero() || got.Projects != 3 {
		t.Errorf("the summary says %d projects as of %v, want 3", got.Projects, got.AsOf)
	}
	// Alpha holds 6 kept and 1 unreviewed finding, beta 1; the 4 judged hold their judgements, so 8 are open
	// and the 4 that nobody judged (build, names, token and fetch) are undecided: the one set back to undecided is.
	if want := (stats.Counted{Count: 8, Filter: &stats.QueueFilter{Q: "status:open judgement:all suppression:all"}}); got.Open.Count != want.Count || *got.Open.Filter != *want.Filter {
		t.Errorf("open is %+v %+v, want %+v %+v", got.Open, *got.Open.Filter, want, *want.Filter)
	}
	if want := (stats.QueueFilter{Q: "status:open judgement:undecided"}); got.Undecided.Count != 4 || *got.Undecided.Filter != want {
		t.Errorf("undecided is %+v, want 4 at %+v", got.Undecided, want)
	}
	if got.JudgedLast7Days != 3 {
		t.Errorf("%d judged in the last 7 days, want 3: the finding judged twice once, the one 8 days back and the undecided one not", got.JudgedLast7Days)
	}
	if got.MedianDecisionMs == nil || *got.MedianDecisionMs != 4000 {
		t.Errorf("the median is %v, want 4000 ms: the middle of 1, 3, 5 and 7 seconds, the single decisions of the week", got.MedianDecisionMs)
	}
	if want := (stats.RunsWeek{Count: 3, WithGap: 1, StoredUnread: 1}); got.RunsLast7Days != want {
		t.Errorf("the runs of the week are %+v, want %+v: the one with a gap is alpha's, the one stored is gamma's", got.RunsLast7Days, want)
	}
	if got.NoDecisionAfter14Days.Count != 0 || got.NoDecisionAfter14Days.Of != 0 {
		t.Errorf("nothing was shown for 14 days yet, the summary says %+v", got.NoDecisionAfter14Days)
	}

	t.Run("a finding shown 14 days is stale when nobody decided it", func(t *testing.T) {
		e.clock.Advance(15 * 24 * time.Hour)
		after := get[stats.OrgSummary](e, "/v1/stats/summary")
		stale := after.NoDecisionAfter14Days
		if stale.Count != 4 || stale.Of != 8 {
			t.Errorf("the summary says %d of %d, want 4 of 8: every finding is 15 days old, the 4 nobody judged undecided", stale.Count, stale.Of)
		}
		if stale.Filter == nil || stale.Filter.Q != "status:open judgement:undecided age:14-" || stale.OfFilter == nil || stale.OfFilter.Q != "status:all judgement:all age:14-" {
			t.Errorf("the stale filters are %+v and %+v, want the undecided and the all of age:14-", stale.Filter, stale.OfFilter)
		}
		if after.RunsLast7Days.Count != 0 {
			t.Errorf("%d runs in the last 7 days a fortnight on, want none", after.RunsLast7Days.Count)
		}
		if after.JudgedLast7Days != 0 || after.MedianDecisionMs != nil {
			t.Errorf("a fortnight on %d judged and a median of %v, want none: the week is empty", after.JudgedLast7Days, after.MedianDecisionMs)
		}
	})
}

func TestStatsCountBatchJudgementsButNotTheirTime(t *testing.T) {
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	e := newEnvOn(t, platformtest.NewClock(now), "alpha")
	e.read("alpha", "all-profiles.json")
	n := e.numbers("alpha")
	e.at(now.Add(-time.Hour), func() { e.decide("alpha", n[query], judge("true", 6000)) })
	e.at(now.Add(-30*time.Minute), func() { e.decide("alpha", n[handler], judge("false", 2000)) })
	before := get[stats.OrgSummary](e, "/v1/stats/summary")
	week := func() int {
		weeks := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time?weeks=1").Weeks
		return weeks[len(weeks)-1].Judged
	}
	weekBefore := week()
	if before.JudgedLast7Days != 2 || weekBefore != 2 || before.MedianDecisionMs == nil || *before.MedianDecisionMs != 4000 {
		t.Fatalf("before the batch %d are judged in 7 days and %d in the week, with a median of %v, want 2, 2 and 4000 ms", before.JudgedLast7Days, weekBefore, before.MedianDecisionMs)
	}

	items := make([]map[string]any, 0, 5)
	for _, key := range []string{save, build, names, token, fetch} {
		items = append(items, map[string]any{"project": "alpha", "finding": n[key]})
	}
	body, err := json.Marshal(map[string]any{"items": items, "axis": "judgement", "value": "true"})
	if err != nil {
		t.Fatal(err)
	}
	e.at(now.Add(-10*time.Minute), func() {
		if rec := e.Do(http.MethodPost, "/v1/decisions", e.triager, string(body)); rec.Code != http.StatusOK {
			t.Fatalf("the batch answered %d %q", rec.Code, rec.Body)
		}
	})

	after := get[stats.OrgSummary](e, "/v1/stats/summary")
	if after.JudgedLast7Days != before.JudgedLast7Days+5 {
		t.Errorf("%d judged in 7 days, want %d: the 5 of the batch count", after.JudgedLast7Days, before.JudgedLast7Days+5)
	}
	if got := week(); got != weekBefore+5 {
		t.Errorf("%d judged in the week, want %d: the 5 of the batch count", got, weekBefore+5)
	}
	if after.MedianDecisionMs == nil || *after.MedianDecisionMs != *before.MedianDecisionMs {
		t.Errorf("the median is %v, want %d as it was: a batch kept no time on the page", after.MedianDecisionMs, *before.MedianDecisionMs)
	}
}

// A median tells as much as a count of the projects it is of: it is of those the person holds.
func TestTheMedianIsOfTheProjectsHeld(t *testing.T) {
	e := newEnv(t, "alpha", "beta")
	e.read("alpha", "minimal.json")
	e.read("beta", "minimal.json")
	e.decide("alpha", 1, judge("true", 1000))
	e.decide("beta", 1, judge("true", 9000))
	one := *e
	one.viewer, _ = e.SignInThroughTeam("one", "first", authz.Viewer, "beta")

	for name, row := range map[string]struct {
		reader *env
		judged int
		median int64
	}{"the organization's viewer": {e, 2, 5000}, "beta's team": {&one, 1, 9000}} {
		got := get[stats.OrgSummary](row.reader, "/v1/stats/summary")
		if got.JudgedLast7Days != row.judged || got.MedianDecisionMs == nil || *got.MedianDecisionMs != row.median {
			t.Errorf("%s reads %d judged with the median %v, want %d and %d ms", name, got.JudgedLast7Days, got.MedianDecisionMs, row.judged, row.median)
		}
	}
}

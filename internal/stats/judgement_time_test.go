package stats_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

func TestJudgementTimeWeeksStartMondayInUTC(t *testing.T) {
	// A Wednesday, noon in UTC: the week began on Monday 7 December.
	now := time.Date(2026, time.December, 9, 12, 0, 0, 0, time.UTC)
	e := newEnvOn(t, platformtest.NewClock(now), "alpha")
	e.read("alpha", "all-profiles.json")
	n := e.numbers("alpha")
	hour := time.Hour
	// Each finding was first seen so long before its first judgement.
	judgedAfter := func(key string, when time.Time, took time.Duration, body map[string]any) string {
		e.firstSeenAt("alpha", n[key], when.Add(-took))
		var id string
		e.at(when, func() { id = e.decide("alpha", n[key], body).ID.String() })
		return id
	}
	sunday := time.Date(2026, time.December, 6, 23, 30, 0, 0, time.UTC)
	first := judgedAfter(query, sunday, 5*hour, judge("true", 100))
	// The second judgement of a finding is not counted, and neither is an undecided one.
	again := judge("false", 100)
	again["follows"] = first
	e.at(time.Date(2026, time.December, 7, 0, 10, 0, 0, time.UTC), func() { e.decide("alpha", n[query], again) })
	judgedAfter(handler, time.Date(2026, time.December, 7, 9, 0, 0, 0, time.UTC), 1*hour, judge("true", 100))
	judgedAfter(save, time.Date(2026, time.December, 8, 9, 0, 0, 0, time.UTC), 2*hour, judge("not-exploitable", 100))
	// A batch decision keeps no time on the page and counts here all the same.
	judgedAfter(build, time.Date(2026, time.December, 9, 8, 0, 0, 0, time.UTC), 3*hour, judge("true", 0))
	judgedAfter(token, time.Date(2026, time.December, 9, 8, 30, 0, 0, time.UTC), 1*hour, judge("undecided", 0))

	got := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time?project=alpha&weeks=12")

	if got.Minimum != 5 || len(got.Weeks) != 12 || got.AsOf.IsZero() {
		t.Fatalf("the answer has %d weeks and a minimum of %d, want 12 and 5", len(got.Weeks), got.Minimum)
	}
	if first, last := got.Weeks[0], got.Weeks[11]; first.WeekStart != "2026-09-21" || last.WeekStart != "2026-12-07" {
		t.Errorf("the weeks begin on %s and end on %s, want 2026-09-21 to 2026-12-07: Mondays, the current one last", first.WeekStart, last.WeekStart)
	}
	for _, week := range got.Weeks[:10] {
		if week.Judged != 0 || week.MedianMs != nil || week.P90Ms != nil || !week.BelowMinimum {
			t.Errorf("the week of %s is %+v, want an empty week: judged 0 and no median", week.WeekStart, week)
		}
	}
	before, current := got.Weeks[10], got.Weeks[11]
	if before.WeekStart != "2026-11-30" || before.Judged != 1 || before.MedianMs == nil || *before.MedianMs != 5*60*60*1000 || !before.BelowMinimum {
		t.Errorf("the week of 30 November is %+v, want the Sunday 23:30 judgement, 5 hours after the finding was seen", before)
	}
	// The three first judgements of the week took 1, 2 and 3 hours: the median is 2 hours, and the 90th percentile
	// lies 0.8 of the way from the second to the third.
	if current.Judged != 3 || !current.BelowMinimum || current.MedianMs == nil || *current.MedianMs != 2*60*60*1000 ||
		current.P90Ms == nil || *current.P90Ms != 10_080_000 {
		t.Errorf("the current week is %+v, want 3 judged, below the minimum, with a median of 2 hours and a 90th percentile of 2.8", current)
	}

	t.Run("a week with the minimum is not below it", func(t *testing.T) {
		for _, key := range []string{names, fetch} {
			judgedAfter(key, time.Date(2026, time.December, 9, 9, 0, 0, 0, time.UTC), hour, judge("true", 0))
		}
		if week := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time?project=alpha&weeks=1").Weeks; len(week) != 1 || week[0].Judged != 5 || week[0].BelowMinimum {
			t.Errorf("the week is %+v, want 5 judged and no longer below the minimum", week)
		}
	})

	t.Run("the weeks asked for are 1 to 52", func(t *testing.T) {
		for _, weeks := range []string{"0", "53", "x"} {
			if status, problem := e.problemOf("/v1/stats/judgement-time?weeks=" + weeks); status != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
				t.Errorf("weeks=%s answered %d %v, want 422 request.invalid", weeks, status, problem)
			}
		}
		if got := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time?weeks=52"); len(got.Weeks) != 52 {
			t.Errorf("weeks=52 gives %d weeks, want 52", len(got.Weeks))
		}
		if got := get[stats.JudgementTimeStats](e, "/v1/stats/judgement-time"); len(got.Weeks) != 12 {
			t.Errorf("the default is %d weeks, want 12", len(got.Weeks))
		}
	})
}

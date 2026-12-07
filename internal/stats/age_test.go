package stats_test

import (
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

func TestAgeBinsCountWholeDaysSinceFirstSeen(t *testing.T) {
	e := newEnv(t, "alpha", "beta")
	e.read("alpha", "all-profiles.json")
	e.read("beta", "minimal.json")
	n := e.numbers("alpha")
	day := 24 * time.Hour
	// Seven of alpha's shown findings, first seen 0, 7, 8, 30, 31, 90 and 91 days before the clock.
	for i, key := range []string{query, handler, save, build, names, token, fetch} {
		e.firstSeen("alpha", n[key], []time.Duration{0, 7 * day, 8 * day, 30 * day, 31 * day, 90 * day, 91 * day}[i])
	}
	e.firstSeen("beta", 1, 100*day)

	counts := func(path string) []int {
		var out []int
		for _, bin := range get[stats.AgeStats](e, path).Bins {
			out = append(out, bin.Undecided.Count)
		}
		return out
	}

	got := get[stats.AgeStats](e, "/v1/stats/age?project=alpha")

	if got.DueDates != "none" || got.AsOf.IsZero() || len(got.Bins) != 4 {
		t.Fatalf("the answer is %+v, want four bins and no due dates", got)
	}
	for i, want := range []struct {
		key   string
		from  int
		to    *int
		count int
		q     string
	}{
		{"0-7", 0, new(7), 2, "age:0-7"}, {"8-30", 8, new(30), 2, "age:8-30"}, {"31-90", 31, new(90), 2, "age:31-90"}, {"91-", 91, nil, 1, "age:91-"},
	} {
		bin := got.Bins[i]
		if bin.Key != want.key || bin.FromDays != want.from || (bin.ToDays == nil) != (want.to == nil) || (want.to != nil && *bin.ToDays != *want.to) || bin.Undecided.Count != want.count {
			t.Errorf("bin %d is %+v, want %s: %d undecided", i, bin, want.key, want.count)
		}
		if f := bin.Undecided.Filter; f == nil || *f != (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided " + want.q}) {
			t.Errorf("bin %d carries %+v, want the queue of %s", i, bin.Undecided.Filter, want.q)
		}
	}

	t.Run("across projects it counts them all, and the filter names none", func(t *testing.T) {
		if got := counts("/v1/stats/age"); got[0] != 2 || got[3] != 2 {
			t.Errorf("the bins are %v, want beta's finding of 100 days in the last bin beside alpha's", got)
		}
		if f := get[stats.AgeStats](e, "/v1/stats/age").Bins[1].Undecided.Filter; f == nil || f.Project != "" || f.Q != "status:open judgement:undecided age:8-30" {
			t.Errorf("the filter is %+v, want the queue across projects", f)
		}
	})

	t.Run("only an open undecided finding counts", func(t *testing.T) {
		e.decide("alpha", n[query], judge("true", 0))
		e.decide("alpha", n[handler], map[string]any{"axis": "lifecycle", "value": "resolved"})
		if got := counts("/v1/stats/age?project=alpha"); got[0] != 0 || got[1] != 2 {
			t.Errorf("the bins are %v, want the first emptied by a judgement and a resolving", got)
		}
	})

	t.Run("a day is whole days", func(t *testing.T) {
		e.firstSeen("alpha", n[names], 31*day-time.Second)
		if got := counts("/v1/stats/age?project=alpha"); got[1] != 3 || got[2] != 1 {
			t.Errorf("the bins are %v, want a finding seen a second short of 31 days among the 8 to 30", got)
		}
	})

	t.Run("a finding first seen after the clock reads as new", func(t *testing.T) {
		e.firstSeen("alpha", n[token], -time.Hour)
		if got := counts("/v1/stats/age?project=alpha"); got[0] != 1 {
			t.Errorf("the bins are %v, want the finding first seen an hour ahead of the clock among the youngest", got)
		}
	})
}

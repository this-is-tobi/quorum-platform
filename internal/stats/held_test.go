package stats_test

import (
	"fmt"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

// heldEnv is a project whose kept findings a person judged, so that every grouping has something to say: the
// seven of the fixture of every profile, and five more of the security profile.
func heldEnv(t *testing.T) (*env, map[string]int) {
	t.Helper()
	e := newEnv(t, "alpha")
	e.upload("alpha", variant(t, "all-profiles.json", 1, func(doc map[string]any) {
		kept := doc["kept"].([]any)
		first := kept[0].(map[string]any)
		for i := 1; i <= 5; i++ {
			extra := map[string]any{}
			for k, v := range first {
				extra[k] = v
			}
			extra["id"] = fmt.Sprintf("a2000000000%d", i)
			extra["fingerprint"] = fmt.Sprintf("a2b3c4d5e6f7%04d:1", i)
			extra["file"] = fmt.Sprintf("src/extra/%d.ts", i)
			kept = append(kept, extra)
		}
		doc["kept"] = kept
	}), 201)
	n := e.numbers("alpha")
	for i := 1; i <= 5; i++ {
		n[fmt.Sprintf("extra%d", i)] = n[fmt.Sprintf("security|kept|src/extra/%d.ts", i)]
	}
	return e, n
}

func TestHeldGroupsCountKeptFindingsAPersonJudged(t *testing.T) {
	e, n := heldEnv(t)
	e.AsOwner(func(o platformtest.Owner) {
		// The security-strict finding's panel had a vote that failed, and the performance one kept 1 of its 3.
		o.Exec(`update votes set error = 'the model did not answer' where occurrence_id =
			(select o.id from occurrences o join findings f on f.id = o.finding_id where f.number = $1 limit 1) and position = 0`, n[token])
		o.Exec(`update occurrences set kept_votes = 1 where finding_id = (select id from findings where number = $1 limit 1)`, n[build])
	})
	e.decide("alpha", n[query], judge("true", 0))
	e.decide("alpha", n[handler], judge("false", 0))
	e.decide("alpha", n[save], judge("not-exploitable", 0))
	e.decide("alpha", n[build], judge("false", 0))
	e.decide("alpha", n[token], judge("true", 0))
	for i := 1; i <= 3; i++ {
		e.decide("alpha", n[fmt.Sprintf("extra%d", i)], judge("true", 0))
	}
	fourth := e.decide("alpha", n["extra4"], judge("false", 0))
	e.decide("alpha", n["extra5"], judge("false", 0))
	// The team-style finding is left undecided, the fifth extra was judged by a rule, and an unreviewed finding was judged true.
	e.decide("alpha", n[fetch], judge("true", 0))
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update decisions set decider_type = 'rule' where value = 'false' and finding_id = (select id from findings where number = $1 limit 1)`, n["extra5"])
	})

	type group struct {
		key              string
		judged, held, no int
		interval         *stats.Interval
		filter           string
	}
	read := func(by string) ([]group, stats.HeldStats) {
		got := get[stats.HeldStats](e, "/v1/stats/held?project=alpha&by="+by)
		var out []group
		for _, g := range got.Groups {
			row := group{g.Key, g.Judged, g.Held, g.DidNotHold.Count, g.Interval, ""}
			if f := g.DidNotHold.Filter; f != nil {
				if f.Project != "alpha" {
					t.Errorf("by %s group %s: the filter is of project %q, want alpha", by, g.Key, f.Project)
				}
				row.filter = f.Q
			}
			out = append(out, row)
		}
		return out, got
	}
	check := func(by string, want []group) stats.HeldStats {
		t.Helper()
		got, all := read(by)
		if len(got) != len(want) {
			t.Fatalf("by %s the groups are %+v, want %+v", by, got, want)
		}
		for i := range want {
			g := got[i]
			if g.key != want[i].key || g.judged != want[i].judged || g.held != want[i].held || g.no != want[i].no ||
				g.filter != want[i].filter || (g.interval == nil) != (want[i].interval == nil) ||
				(g.interval != nil && *g.interval != *want[i].interval) {
				t.Errorf("by %s group %d is %+v, want %+v", by, i, g, want[i])
			}
		}
		return all
	}

	all := check("agreement", []group{
		{"all-kept", 6, 4, 2, &stats.Interval{Low: 0.3, High: 0.9032}, ""},
		{"one-dissent", 1, 1, 0, nil, ""},
		{"two-or-more-dissent", 1, 0, 1, nil, ""},
		{"a-vote-failed", 1, 1, 0, nil, ""},
	})
	if all.NotCounted.Undecided.Count != 1 || all.NotCounted.NotByAPerson != 1 || all.NotCounted.Undecided.Filter == nil ||
		*all.NotCounted.Undecided.Filter != (stats.QueueFilter{Project: "alpha", Q: "status:all judgement:undecided list:kept"}) || all.Minimum != 5 || all.By != "agreement" || all.AsOf.IsZero() {
		t.Errorf("the answer is %+v, want 1 undecided, 1 judged by a rule, a minimum of 5", all)
	}
	const dnh = "status:all judgement:false list:kept suppression:all "
	check("level", []group{
		{"high", 8, 5, 3, &stats.Interval{Low: 0.3057, High: 0.8632}, dnh + "level:high"},
		{"medium", 1, 1, 0, nil, dnh + "level:medium"},
	})
	check("profile", []group{
		{"security", 5, 4, 1, &stats.Interval{Low: 0.3755, High: 0.9638}, dnh + "profile:security"},
		{"best-practices", 1, 1, 0, nil, dnh + "profile:best-practices"},
		{"code-review", 1, 0, 1, nil, dnh + "profile:code-review"},
		{"performance", 1, 0, 1, nil, dnh + "profile:performance"},
		{"security-strict", 1, 1, 0, nil, dnh + "profile:security-strict"},
	})

	t.Run("a group of 4 judged has no interval", func(t *testing.T) {
		e.decide("alpha", n[names], judge("true", 0))
		e.decide("alpha", n["extra4"], map[string]any{"axis": "judgement", "value": "undecided", "follows": fourth.ID.String()})
		got, _ := read("level")
		// high: 8 judged less the fourth extra, which is undecided now, is 7; medium gained the team-style one.
		if got[0].judged != 7 || got[1].judged != 2 || got[0].interval == nil || got[1].interval != nil {
			t.Errorf("the levels are %+v, want 7 judged with an interval and 2 without", got)
		}
	})
}

func TestHeldNeedsAProjectAndAKnownGrouping(t *testing.T) {
	e := newEnv(t, "alpha")
	for path, code := range map[string]string{
		"/v1/stats/held?by=level":                      "request.invalid",
		"/v1/stats/held?project=alpha":                 "request.invalid",
		"/v1/stats/held?project=alpha&by=colour":       "request.invalid",
		"/v1/stats/held?project=nowhere&by=level":      "project.not-found",
		"/v1/stats/held?project=alpha&by=level&extra=": "",
	} {
		if code == "" {
			continue
		}
		if _, problem := e.problemOf(path); problem["code"] != code {
			t.Errorf("GET %s answered %v, want %s", path, problem, code)
		}
	}
	if got := get[stats.HeldStats](e, "/v1/stats/held?project=alpha&by=profile"); got.Groups == nil || len(got.Groups) != 0 {
		t.Errorf("a project nobody judged has groups %v, want an empty list", got.Groups)
	}
}

package stats_test

import (
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

func TestAttentionListsAtMostEightInItsOrder(t *testing.T) {
	e := newEnv(t, "alpha", "beta", "gamma", "delta", "epsilon", "zeta", "eta")
	// alpha: a run with two gaps, seven findings new in it, and two of them first seen 40 days ago.
	e.upload("alpha", variant(t, "all-profiles.json", 1, func(doc map[string]any) {
		gap := func(profile, file string) map[string]any {
			return map[string]any{"profile": profile, "reason": "vote-failed", "file": file, "detail": "the vote did not answer"}
		}
		doc["meta"].(map[string]any)["incomplete"] = []any{gap("security", "src/db/query.ts"), gap("code-review", "src/handler.ts")}
	}), 201)
	n := e.numbers("alpha")
	e.firstSeen("alpha", n[query], 40*24*time.Hour)
	e.firstSeen("alpha", n[handler], 31*24*time.Hour+time.Minute)
	e.firstSeen("alpha", n[save], 30*24*time.Hour)
	// beta: a result of a release the platform does not hold, stored unread, and a later one that was refused.
	e.upload("beta", fixtureBytes(t, "newer.json"), 202)
	e.upload("beta", variant(t, "newer.json", 2, nil), 202)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update runs set status = 'refused', refusal = '{"code":"result.invalid","title":"The result does not match its schema."}'::jsonb
			where number = 2 and project_id = (select id from projects where slug = 'beta')`)
	})
	// gamma judged its one finding, so it has nothing new and undecided; the others did not.
	e.read("gamma", "minimal.json")
	e.decide("gamma", e.numbers("gamma")[handler], judge("true", 0))
	for _, slug := range []string{"delta", "epsilon", "zeta", "eta"} {
		e.read(slug, "minimal.json")
	}

	got := get[stats.Attention](e, "/v1/attention")

	type item struct {
		kind, slug string
		run, count int
	}
	var seen []item
	for _, i := range got.Items {
		seen = append(seen, item{i.Kind, i.Project.Slug, i.Run, i.Count})
	}
	want := []item{
		{"run-refused", "beta", 2, 0}, {"run-stored-unread", "beta", 1, 0}, {"run-gaps", "alpha", 1, 2},
		{"new-not-judged", "alpha", 1, 7}, {"new-not-judged", "delta", 1, 1}, {"new-not-judged", "epsilon", 1, 1},
		{"new-not-judged", "eta", 1, 1}, {"new-not-judged", "zeta", 1, 1},
	}
	if len(seen) != len(want) {
		t.Fatalf("attention lists %v, want %v: the ninth item, alpha's old findings, is cut", seen, want)
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("item %d is %v, want %v", i, seen[i], want[i])
		}
	}
	if got.Items[0].Reason != "The result does not match its schema." || got.Items[0].Project != (findings.ProjectRef{Slug: "beta", Name: "beta"}) {
		t.Errorf("the refused run is %+v, want its problem's title and its project's name", got.Items[0])
	}
	if i := got.Items[1]; i.Version != "9.0.0" || !i.Newer {
		t.Errorf("the stored run is %+v, want release 9.0.0, newer than the platform holds", i)
	}
	if i := got.Items[2]; i.Reason != "vote-failed" || i.Filter != nil {
		t.Errorf("the run with gaps is %+v, want the first gap's reason and no queue: gaps are not findings", i)
	}
	if f := got.Items[3].Filter; f == nil || *f != (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided new:1"}) {
		t.Errorf("the new findings carry %+v, want the queue of status:open judgement:undecided new:1", f)
	}

	t.Run("one project's attention holds the old findings, a day over 30 old", func(t *testing.T) {
		got := get[stats.Attention](e, "/v1/attention?project=alpha")
		var kinds []string
		for _, i := range got.Items {
			kinds = append(kinds, i.Kind)
		}
		if len(got.Items) != 3 || kinds[0] != "run-gaps" || kinds[1] != "new-not-judged" || kinds[2] != "undecided-old" {
			t.Fatalf("alpha's attention is %v, want gaps, new findings, old findings", kinds)
		}
		if old := got.Items[2]; old.Count != 2 || old.Filter == nil || *old.Filter != (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided age:31-"}) {
			t.Errorf("the old findings are %+v, want the two seen 31 days or more, and the queue of age:31-", old)
		}
	})

	t.Run("a platform that holds the release does not call it newer", func(t *testing.T) {
		held := newEnvHolding(t, "9.0.0", "beta")
		held.upload("beta", fixtureBytes(t, "newer.json"), 201)
		if got := get[stats.Attention](held, "/v1/attention"); len(got.Items) != 1 || got.Items[0].Kind != "new-not-judged" {
			t.Errorf("attention is %+v, want the one new finding of a run that was read", got.Items)
		}
	})
}

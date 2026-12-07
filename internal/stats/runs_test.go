package stats_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

// obj and list read a JSON document as the maps and slices a test edits.
func obj(v any) map[string]any { return v.(map[string]any) }
func list(v any) []any         { return v.([]any) }

func setCoverage(doc map[string]any, profile string, files ...map[string]any) {
	c := make([]any, len(files))
	for i, f := range files {
		c[i] = f
	}
	obj(obj(obj(doc["meta"])["profiles"])[profile])["coverage"] = c
}

func TestRunStatsSplitsKeptIntoNewAndSeenBefore(t *testing.T) {
	e := newEnv(t, "alpha")
	e.upload("alpha", fixtureBytes(t, "minimal.json"), http.StatusCreated)
	// The second run keeps the finding the first one found, under the fingerprint it had, and five more.
	e.upload("alpha", variant(t, "all-profiles.json", 2, func(doc map[string]any) {
		obj(list(doc["kept"])[1])["fingerprint"] = "0123456789abcdef:1"
	}), http.StatusCreated)

	got := get[stats.RunStats](e, "/v1/stats/runs?project=alpha")

	if len(got.Runs) != 2 || got.AsOf.IsZero() {
		t.Fatalf("the answer holds %d runs as of %v, want 2", len(got.Runs), got.AsOf)
	}
	first, second := got.Runs[0], got.Runs[1]
	if first.Number != 1 || first.Kept != 1 || first.New != 1 || first.SeenBefore != 0 || first.View != "full" || first.ReceivedAt.IsZero() {
		t.Errorf("run 1 is %+v, want 1 kept finding, all of it new", first)
	}
	if second.Number != 2 || second.Kept != 6 || second.New != 5 || second.SeenBefore != 1 {
		t.Errorf("run 2 is %+v, want 6 kept: 5 new and 1 seen before", second)
	}
	if second.Gaps != 1 || second.FirstGap != "vote-failed" || first.Gaps != 0 || first.FirstGap != "" {
		t.Errorf("the gaps are %d (%q) and %d (%q), want the second run's one, vote-failed, and none", second.Gaps, second.FirstGap, first.Gaps, first.FirstGap)
	}
	if second.DurationMs == nil || *second.DurationMs != 1002 {
		t.Errorf("run 2 took %v, want the 1002 ms its result states", second.DurationMs)
	}
}

func TestRunStatsCountsFilesAsTheRunPageDoes(t *testing.T) {
	e := newEnv(t, "alpha")
	e.upload("alpha", variant(t, "minimal.json", 1, func(doc map[string]any) {
		setCoverage(doc, "code-review",
			map[string]any{"file": "src/handler.ts", "status": "reviewed"},
			map[string]any{"file": "src/a.ts", "status": "reviewed"},
			map[string]any{"file": "src/b.ts", "status": "reviewed", "left": []any{map[string]any{"start": 1, "end": 4, "reason": "token-cap"}}},
			map[string]any{"file": "src/c.ts", "status": "partial", "reason": "token-cap"},
			map[string]any{"file": "src/d.ts", "status": "excluded", "reason": "binary"},
			map[string]any{"file": "src/e.ts", "status": "unreviewed", "reason": "token-cap"},
			map[string]any{"file": "src/f.ts", "status": "reviewed"},
			map[string]any{"file": "src/g.ts", "status": "reviewed"},
		)
		obj(doc["meta"])["incomplete"] = []any{map[string]any{"profile": "code-review", "reason": "vote-failed", "file": "src/f.ts", "detail": "a vote on src/f.ts failed"}}
	}), http.StatusCreated)

	files := get[stats.RunStats](e, "/v1/stats/runs?project=alpha").Runs[0].Files

	if want := (stats.RunFiles{Whole: 3, Part: 2, Excluded: 1, Unreviewed: 1, Gap: 1}); files != want {
		t.Errorf("the files are %+v, want %+v: three reviewed whole, a range left and a partial in part, one excluded, one unreviewed, one whose gap names it", files, want)
	}
}

func TestRunStatsNotSeenAgreesWithEachFindingsHistory(t *testing.T) {
	e := newEnv(t, "alpha")
	e.upload("alpha", fixtureBytes(t, "all-profiles.json"), http.StatusCreated)
	// Run 2 is a review of one profile: the others did not run, and say nothing. Its coverage of the handler is whole.
	e.upload("alpha", variant(t, "minimal.json", 2, func(doc map[string]any) {
		doc["kept"] = []any{}
	}), http.StatusCreated)
	// Run 3 finds none of three findings of the security profile: it reviewed one file whole, left one out and reviewed one in part.
	e.upload("alpha", variant(t, "all-profiles.json", 3, func(doc map[string]any) {
		doc["kept"], doc["discarded"], doc["unreviewed"] = list(doc["kept"])[1:], list(doc["discarded"])[1:], []any{}
		setCoverage(doc, "security",
			map[string]any{"file": "src/db/query.ts", "status": "excluded", "reason": "binary"},
			map[string]any{"file": "src/config/loader.ts", "status": "reviewed"},
			map[string]any{"file": "src/net/fetch.ts", "status": "partial", "reason": "token-cap"},
		)
		obj(doc["meta"])["incomplete"] = []any{}
	}), http.StatusCreated)

	got := get[stats.RunStats](e, "/v1/stats/runs?project=alpha&last=3").Runs

	// What each finding's own history says of each run, summed.
	var whole, noEvidence [4]int
	for _, number := range e.numbers("alpha") {
		page := get[findings.FindingPage](e, fmt.Sprintf("/v1/projects/alpha/findings/%d", number))
		for _, item := range page.History {
			switch item.State {
			case ingest.StateNotSeen:
				whole[item.Run]++
			case ingest.StateNoEvidence:
				noEvidence[item.Run]++
			}
		}
	}
	if len(got) != 3 {
		t.Fatalf("the answer holds %d runs, want 3", len(got))
	}
	for _, run := range got {
		if run.NotSeenReviewedWhole != whole[run.Number] || run.NotSeenNoEvidence != noEvidence[run.Number] {
			t.Errorf("run %d says %d not seen reviewed whole and %d no evidence, the findings' histories say %d and %d",
				run.Number, run.NotSeenReviewedWhole, run.NotSeenNoEvidence, whole[run.Number], noEvidence[run.Number])
		}
	}
	// The test proves something only if the runs say something: the handler's two findings are not seen by run 2,
	// and run 3 holds a finding no evidence of and one reviewed whole.
	if got[1].NotSeenReviewedWhole != 2 || got[1].NotSeenNoEvidence != 0 {
		t.Errorf("run 2 says %d and %d, want the 2 findings of the handler reviewed whole and none else: the other profiles did not run",
			got[1].NotSeenReviewedWhole, got[1].NotSeenNoEvidence)
	}
	if got[2].NotSeenReviewedWhole < 1 || got[2].NotSeenNoEvidence < 2 {
		t.Errorf("run 3 says %d and %d, want at least 1 reviewed whole and 2 no evidence", got[2].NotSeenReviewedWhole, got[2].NotSeenNoEvidence)
	}
	if got[0].NotSeenReviewedWhole != 0 || got[0].NotSeenNoEvidence != 0 {
		t.Errorf("run 1 says %d and %d, want none: it is the first, nothing was found before it", got[0].NotSeenReviewedWhole, got[0].NotSeenNoEvidence)
	}
}

func TestRunStatsWithholdsTokensOfAPublicView(t *testing.T) {
	usage := func(doc map[string]any) {
		obj(doc["meta"])["usage"] = map[string]any{"inputTokens": 1200, "outputTokens": 340, "costUsd": 0.25}
	}
	e := newEnv(t, "alpha")
	e.upload("alpha", variant(t, "minimal.json", 1, usage), http.StatusCreated)
	e.upload("alpha", variant(t, "minimal.json", 2, nil), http.StatusCreated)
	// A public view's schema holds no usage, so the server withholds what a stored run holds only if it is told to:
	// put one into the stored public run, as a later release's reading might, and see it not served.
	e.upload("alpha", variant(t, "public-view.json", 3, nil), http.StatusCreated)
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update runs set meta = coalesce(meta, '{}'::jsonb) || '{"usage":{"inputTokens":7,"outputTokens":8,"costUsd":1}}'::jsonb where number = 3`)
	})

	runs := get[stats.RunStats](e, "/v1/stats/runs?project=alpha").Runs

	if first := runs[0]; first.TokensIn == nil || *first.TokensIn != 1200 || first.TokensOut == nil || *first.TokensOut != 340 || first.CostUsd == nil || *first.CostUsd != 0.25 {
		t.Errorf("run 1 is %+v, want its tokens and the cost its result states", first)
	}
	if second := runs[1]; second.TokensIn != nil || second.TokensOut != nil || second.CostUsd != nil {
		t.Errorf("run 2 holds %v, %v and %v, want none: its result states no usage, and a cost is never estimated", second.TokensIn, second.TokensOut, second.CostUsd)
	}
	if third := runs[2]; third.View != "public" || third.TokensIn != nil || third.TokensOut != nil || third.CostUsd != nil {
		t.Errorf("run 3 is %+v, want a public view with no token and no cost: it withholds them", third)
	}
}

func TestRunStatsTakesTheLastRunsOldestFirst(t *testing.T) {
	e := newEnv(t, "alpha")
	for i := 1; i <= 3; i++ {
		e.upload("alpha", variant(t, "minimal.json", i, nil), http.StatusCreated)
	}
	e.upload("alpha", fixtureBytes(t, "newer.json"), http.StatusAccepted)
	numbers := func(path string) (out []int) {
		for _, run := range get[stats.RunStats](e, path).Runs {
			out = append(out, run.Number)
		}
		return out
	}

	if got := numbers("/v1/stats/runs?project=alpha&last=2"); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Errorf("last=2 gives runs %v, want 2 and 3: the two newest that were read, the oldest first", got)
	}
	if got := numbers("/v1/stats/runs?project=alpha"); len(got) != 3 || got[0] != 1 || got[2] != 3 {
		t.Errorf("the default gives runs %v, want 1 to 3: the run stored unread is no run that was read", got)
	}
	for _, last := range []string{"0", "101", "-1", "x"} {
		if status, problem := e.problemOf("/v1/stats/runs?project=alpha&last=" + last); status != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
			t.Errorf("last=%s answered %d %v, want 422 request.invalid", last, status, problem)
		}
	}
	for _, path := range []string{"/v1/stats/runs", "/v1/stats/runs?project="} {
		if status, problem := e.problemOf(path); status != http.StatusUnprocessableEntity || problem["code"] != "request.invalid" {
			t.Errorf("GET %s answered %d %v, want 422 request.invalid: a project is needed", path, status, problem)
		}
	}
	if status, problem := e.problemOf("/v1/stats/runs?project=nowhere"); status != http.StatusNotFound || problem["title"] != "No such project." {
		t.Errorf("an unknown project answered %d %v, want 404 No such project.", status, problem)
	}
	if got := get[stats.RunStats](e, "/v1/stats/runs?project=alpha&last=100"); len(got.Runs) != 3 {
		t.Errorf("last=100 gives %d runs, want the 3 there are", len(got.Runs))
	}
}

package stats_test

import (
	"fmt"
	"maps"
	"net/http"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
)

// generation is a result's kept findings made from the fixture's verdict, one in each function named, whose fingerprints say which
// generation they are of: a result of generation 2 that follows one of generation 1 makes findings in the same functions, which
// the read proposes as the older ones.
func generation(n int, functions ...string) func(doc map[string]any) {
	return func(doc map[string]any) {
		base := doc["kept"].([]any)[0].(map[string]any)
		kept := make([]any, len(functions))
		for i, function := range functions {
			verdict := maps.Clone(base)
			verdict["function"] = function
			verdict["fingerprint"] = fmt.Sprintf("%016x:1", n*1000+i+1)
			kept[i] = verdict
		}
		doc["kept"] = kept
	}
}

// edited reads a project's findings, in the functions named, and then findings of the same functions that an edit moved: the
// project holds a proposal for each, and the findings of the second read are numbered after those of the first.
func (e *env) edited(project string, functions ...string) {
	e.T.Helper()
	e.upload(project, variant(e.T, "minimal.json", 1, generation(1, functions...)), http.StatusCreated)
	e.upload(project, variant(e.T, "minimal.json", 2, generation(2, functions...)), http.StatusCreated)
}

// answer is a triager's answer to the proposal a finding is the new side of, confirm or split.
func (e *env) answer(project string, finding int, verb string) {
	e.T.Helper()
	page := get[findings.FindingPage](e, fmt.Sprintf("/v1/projects/%s/findings/%d", project, finding))
	if page.Proposal == nil {
		e.T.Fatalf("finding %d of %s has no proposal that waits", finding, project)
	}
	path := fmt.Sprintf("/v1/projects/%s/findings/%d/proposals/%s/%s", project, finding, page.Proposal.ID, verb)
	if rec := e.Do(http.MethodPost, path, e.triager, "{}"); rec.Code != http.StatusOK {
		e.T.Fatalf("POST %s answered %d %q, want 200", path, rec.Code, rec.Body)
	}
}

func TestTheProposalsMeasureCountsEachState(t *testing.T) {
	e := newEnv(t, "alpha", "beta", "delta")
	count := func(path string) stats.ProposalStats { return get[stats.ProposalStats](e, path) }
	want := func(t *testing.T, got stats.ProposalStats, confirmed, split, pending int) {
		t.Helper()
		if got.Confirmed != confirmed || got.Split != split || got.Pending != pending {
			t.Errorf("the measure is %d confirmed, %d split, %d waiting, want %d, %d, %d", got.Confirmed, got.Split, got.Pending, confirmed, split, pending)
		}
	}

	if got := count("/v1/stats/proposals"); got.AsOf.IsZero() {
		t.Errorf("the measure of an organization with no proposal says no time: %+v", got)
	} else {
		want(t, got, 0, 0, 0)
	}

	// Findings 4 to 6 of alpha are new, each proposed as the one of its function that came before it.
	e.edited("alpha", "handleUpload", "handleDownload", "handleDelete")
	want(t, count("/v1/stats/proposals"), 0, 0, 3)

	e.answer("alpha", 4, "confirm")
	e.answer("alpha", 5, "split")
	t.Run("a proposal is counted by the answer a person gave it, and one that waits as waiting", func(t *testing.T) {
		want(t, count("/v1/stats/proposals"), 1, 1, 1)
		want(t, count("/v1/stats/proposals?project=alpha"), 1, 1, 1)
		want(t, count("/v1/stats/proposals?project=beta"), 0, 0, 0)
	})

	t.Run("a proposal a confirm pointed at another finding waits as it did", func(t *testing.T) {
		// Beta's finding 2 is proposed as finding 1, and its finding 3, made by a third read, as finding 2.
		e.edited("beta", "handleUpload")
		e.upload("beta", variant(t, "minimal.json", 3, generation(3, "handleUpload")), http.StatusCreated)
		want(t, count("/v1/stats/proposals?project=beta"), 0, 0, 2)

		e.answer("beta", 2, "confirm")

		want(t, count("/v1/stats/proposals?project=beta"), 1, 0, 1)
		want(t, count("/v1/stats/proposals"), 2, 1, 2)
	})

	t.Run("a proposal a confirm superseded is neither decided nor waiting", func(t *testing.T) {
		e.edited("delta", "handleUpload")
		e.upload("delta", variant(t, "minimal.json", 3, generation(3, "handleUpload")), http.StatusCreated)
		// Finding 1 was proposed as finding 3 in a run read late, and a person split the pair: finding 3, proposed as finding 2,
		// cannot be proposed as finding 1 once finding 2 is merged into it.
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id, state)
				select app_org(), f.project_id, f.id, c.id, r.id, 'split' from findings f, findings c, runs r
				where f.project_id = c.project_id and r.project_id = f.project_id and f.number = 1 and c.number = 3 and r.number = 1
				  and f.project_id = (select id from projects where slug = 'delta')`)
		})
		want(t, count("/v1/stats/proposals?project=delta"), 0, 1, 2)

		e.answer("delta", 2, "confirm")

		want(t, count("/v1/stats/proposals?project=delta"), 1, 1, 0)
		want(t, count("/v1/stats/proposals"), 3, 2, 2)
	})

	t.Run("an archived project is left out of the organization's measure and read as it was in its own", func(t *testing.T) {
		if rec := e.Do(http.MethodPost, "/v1/projects/beta/archive", e.admin, ""); rec.Code != http.StatusOK {
			t.Fatalf("archiving answered %d %q", rec.Code, rec.Body)
		}

		want(t, count("/v1/stats/proposals"), 2, 2, 1)
		want(t, count("/v1/stats/proposals?project=beta"), 1, 0, 1)
	})

	t.Run("a project the organization does not hold is the problem project.not-found", func(t *testing.T) {
		status, problem := e.problemOf("/v1/stats/proposals?project=gamma")
		if status != http.StatusNotFound || problem["code"] != "project.not-found" {
			t.Errorf("an unknown project answered %d %v, want 404 project.not-found", status, problem)
		}
	})
}

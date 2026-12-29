package projects_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/projects"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// counting is a connection that counts the statements sent through it.
type counting struct {
	db.DBTX
	statements int
}

func (c *counting) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	c.statements++
	return c.DBTX.Exec(ctx, sql, args...)
}

func (c *counting) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.statements++
	return c.DBTX.Query(ctx, sql, args...)
}

func (c *counting) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	c.statements++
	return c.DBTX.QueryRow(ctx, sql, args...)
}

func TestProjectListCountsEveryProjectInOneStatement(t *testing.T) {
	e := newSummaryEnv(t)
	e.AddProject("beta")
	e.AddProject("gamma")
	// alpha: seven open findings, one judged, the oldest undecided seen 20 days ago; its one run was read.
	e.upload(resultBytes(t, "all-profiles.json"), http.StatusCreated)
	n := e.numbers()
	e.decide(n[query], map[string]any{"axis": "judgement", "value": "true"})
	e.AsOwner(func(o platformtest.Owner) {
		o.Exec(`update findings set first_seen_at = now() - interval '20 days' - interval '1 hour' where number = $1`, n[token])
	})
	// beta: its only run is of a release the platform does not hold, so it is stored and nothing of it is read.
	if rec := e.Do(http.MethodPost, "/v1/projects/beta/runs", e.triager, string(resultBytes(t, "newer.json"))); rec.Code != http.StatusAccepted {
		t.Fatalf("the upload to beta answered %d %q, want 202", rec.Code, rec.Body)
	}
	// gamma has no run.

	rec := e.Do(http.MethodGet, "/v1/projects", e.viewer, "")

	var list []projects.Project
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil || rec.Code != http.StatusOK || len(list) != 3 {
		t.Fatalf("the list answered %d %q (%v), want three projects", rec.Code, rec.Body, err)
	}
	days := 20
	for i, want := range []struct {
		slug   string
		counts projects.ProjectCounts
		run    projects.ProjectLastRun
		gaps   bool
	}{
		{"alpha", projects.ProjectCounts{Open: stats.Counted{Count: 7}, Undecided: stats.Counted{Count: 6}, OldestUndecidedDays: &days}, projects.ProjectLastRun{Number: 1, Status: "read"}, true},
		{"beta", projects.ProjectCounts{}, projects.ProjectLastRun{Number: 1, Status: "stored-unread"}, false},
		{"gamma", projects.ProjectCounts{}, projects.ProjectLastRun{}, false},
	} {
		got := list[i]
		if got.Slug != want.slug || got.Counts == nil {
			t.Fatalf("project %d is %+v, want %s with its counts", i, got, want.slug)
		}
		c := got.Counts
		if c.Open.Count != want.counts.Open.Count || c.Undecided.Count != want.counts.Undecided.Count || (c.OldestUndecidedDays == nil) != (want.counts.OldestUndecidedDays == nil) ||
			(c.OldestUndecidedDays != nil && *c.OldestUndecidedDays != *want.counts.OldestUndecidedDays) {
			t.Errorf("%s counts %+v, want %+v", want.slug, c, want.counts)
		}
		switch {
		case want.run.Number == 0 && c.LastRun != nil:
			t.Errorf("%s has last run %+v, want none: it has received none", want.slug, c.LastRun)
		case want.run.Number != 0 && (c.LastRun == nil || c.LastRun.Number != want.run.Number || c.LastRun.Status != want.run.Status || c.LastRun.ReceivedAt.IsZero()):
			t.Errorf("%s has last run %+v, want %+v", want.slug, c.LastRun, want.run)
		}
		if want.run.Number != 0 && c.LastRun != nil && (c.LastRun.Gaps != nil) != want.gaps {
			t.Errorf("%s has gaps %v, want them for a read run only", want.slug, c.LastRun.Gaps)
		}
	}
	var single map[string]any
	if rec := e.Do(http.MethodGet, "/v1/projects/alpha", e.viewer, ""); json.Unmarshal(rec.Body.Bytes(), &single) != nil || single["counts"] != nil || single["summary"] == nil {
		t.Errorf("a single project answered %q, want its summary and no counts", rec.Body)
	}

	t.Run("they are read in one statement for the organization", func(t *testing.T) {
		owner := e.DB.Connect(t, e.DB.OwnerConfig)
		ctx := t.Context()
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
			t.Fatal(err)
		}
		sent := &counting{DBTX: tx}

		got, err := projects.CountsOf(ctx, db.New(sent), time.Now())

		if err != nil || len(got) != 3 || got["alpha"].Open.Count != 7 {
			t.Fatalf("the counts are %+v (%v), want those of three projects", got, err)
		}
		if sent.statements != 1 {
			t.Errorf("%d statements were sent for 3 projects, want 1", sent.statements)
		}
	})
}

func TestProjectSummaryGainsTheTilesFields(t *testing.T) {
	e := newSummaryEnv(t)
	e.upload(resultBytes(t, "all-profiles.json"), http.StatusCreated)
	n := e.numbers()
	e.decide(n[query], map[string]any{"axis": "judgement", "value": "true", "elapsedMs": 4000})
	e.decide(n[handler], map[string]any{"axis": "judgement", "value": "false", "reason": "wrong-claim", "elapsedMs": 1000})
	e.decide(n[build], map[string]any{"axis": "lifecycle", "value": "resolved"})
	// The ages of what is left undecided, in whole days: the unreviewed finding is the oldest.
	for key, days := range map[string]int{save: 3, names: 20, token: 14, fetch: 40} {
		e.AsOwner(func(o platformtest.Owner) {
			o.Exec(`update findings set first_seen_at = now() - make_interval(days => $1) - interval '1 hour' where number = $2`, days, n[key])
		})
	}

	got := e.summary()

	same := func(name string, c stats.Counted, count int, line string) {
		t.Helper()
		if c.Count != count || c.Filter == nil || *c.Filter != (stats.QueueFilter{Project: "alpha", Q: line}) {
			t.Errorf("%s is %+v (filter %+v), want %d, listed by %q", name, c, c.Filter, count, line)
		}
	}
	same("the undecided", got.Undecided, 4, "status:open judgement:undecided")
	same("the unreviewed", got.Unreviewed, 1, "status:open judgement:all list:unreviewed")
	same("the open ones", stats.Counted{Count: got.Open.Total, Filter: got.Open.Filter}, 6, "status:open judgement:all suppression:all")
	if got.JudgedLast7Days != 2 {
		t.Errorf("%d judged in the last 7 days, want the two judgements: the resolving is no judgement", got.JudgedLast7Days)
	}
	stale := got.NoDecisionAfter14Days
	// 14 days or more: names (20), token (14) and fetch (40) are undecided; the judged ones and the resolved one were first seen just now.
	same("the stale ones", stats.Counted{Count: stale.Count, Filter: stale.Filter}, 3, "status:open judgement:undecided age:14-")
	if stale.Of != 3 || stale.OfFilter == nil || stale.OfFilter.Q != "status:all judgement:all age:14-" {
		t.Errorf("the stale count is of %d by %+v, want the 3 findings shown 14 days", stale.Of, stale.OfFilter)
	}
	oldest := got.OldestUndecided
	if oldest == nil || oldest.Days != 40 || oldest.Profile != "security" || oldest.Level != "" ||
		oldest.Filter == nil || *oldest.Filter != (stats.QueueFilter{Project: "alpha", Q: "status:open judgement:undecided", Sort: "first-seen"}) {
		t.Errorf("the oldest undecided is %+v, want the unreviewed finding of 40 days: no level, the queue of the undecided by first seen", oldest)
	}
	if got.LastRun == nil || got.LastRun.Kept != 6 || got.LastRun.Gaps != 1 {
		t.Errorf("the last run is %+v, want 6 kept and the one gap the fixture lists", got.LastRun)
	}
	if got.Open.Total != 6 || got.Triage.Undecided != 4 || got.OldestOpen == nil {
		t.Errorf("0.1.0's fields are %+v, want them as they were", got)
	}

	t.Run("the oldest open finding that was kept names its level", func(t *testing.T) {
		e.decide(n[fetch], map[string]any{"axis": "judgement", "value": "true"})
		after := e.summary().OldestUndecided
		if after == nil || after.Days != 20 || after.Level != "medium" {
			t.Errorf("the oldest undecided is %+v, want the team-style finding of 20 days, kept at medium", after)
		}
	})

	t.Run("a project nobody judged and no run holds has none of them", func(t *testing.T) {
		empty := newSummaryEnv(t).summary()
		if empty.Undecided.Count != 0 || empty.OldestUndecided != nil || empty.JudgedLast7Days != 0 || empty.NoDecisionAfter14Days.Count != 0 {
			t.Errorf("the summary is %+v, want no count and no oldest undecided", empty)
		}
	})
}

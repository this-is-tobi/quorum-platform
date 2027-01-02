package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// decidedTwice writes on tx two decisions of each axis for each finding, the second following the first, as a batch does: what
// holds is that the finding is true, open and not suppressed, which only the decisions that are followed say otherwise.
func decidedTwice(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `with first as (
		insert into decisions (org_id, finding_id, axis, value, decider_type, created_at)
		select app_org(), f.id, a.axis, a.was, 'person', now() - interval '1 hour'
		from findings f
		cross join (values ('judgement', 'false'), ('lifecycle', 'resolved'), ('suppression', 'suppressed')) a(axis, was)
		returning id, finding_id, axis
	)
	insert into decisions (org_id, finding_id, axis, value, decider_type, supersedes)
	select app_org(), finding_id, axis, case axis when 'judgement' then 'true' when 'lifecycle' then 'open' else 'none' end, 'person', id
	from first`); err != nil {
		t.Fatalf("deciding each finding twice: %v", err)
	}
}

// The view finding_state is read just after an upload, a batch or a rule wrote thousands of decisions, which no statistics count
// yet, or which statistics gathered before say are few. A read left to the planner then reads the decisions once for each finding:
// the view looks up each finding's decisions by their keys instead, whatever the planner believes.
func TestTheViewReadsTheDecisionsOfEachFindingByItsKeys(t *testing.T) {
	const findings = 1000
	reads := []struct {
		name string
		// read runs one of the queries that read the view for the project, and says what it found that is not what holds.
		read func(t *testing.T, q *db.Queries, project uuid.UUID)
	}{
		{"the rule's open findings", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			open, err := q.RuleOpenFindings(context.Background(), project)
			if err != nil || len(open) != findings {
				t.Errorf("the rule reads %d open findings (%v), want %d", len(open), err, findings)
			}
		}},
		{"the queue's list", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			rows, err := q.QueueRows(context.Background(), db.QueueRowsParams{
				ProjectID: &project, Projects: []uuid.UUID{project}, Now: time.Now(), RowLimit: 50,
				Status: "open", Judgement: "all", Suppression: "none", Sort: "level", Texts: []string{},
			})
			if err != nil || len(rows) != 50 {
				t.Fatalf("the queue lists %d findings (%v), want a page of 50", len(rows), err)
			}
			for _, row := range rows {
				if row.Judgement != "true" || row.Lifecycle != "open" || row.SuppressionValue != "none" {
					t.Errorf("finding %d reads %s, %s and %s, want what its last decisions say: true, open and none",
						row.Number, row.Judgement, row.Lifecycle, row.SuppressionValue)
					break
				}
			}
		}},
		{"the queue's count", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			counts, err := q.QueueCounts(context.Background(), db.QueueCountsParams{
				ProjectID: &project, Projects: []uuid.UUID{project}, Now: time.Now(),
				Status: "open", Judgement: "true", Suppression: "none", Sort: "level", Texts: []string{},
			})
			if err != nil || counts.Total != findings || counts.Shown != findings {
				t.Errorf("the queue counts %d of %d findings (%v), want all %d", counts.Shown, counts.Total, err, findings)
			}
		}},
		{"the export's file", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			// A file is read in parts of this many findings.
			const part = 250
			chosen, err := q.ExportedFindings(context.Background(), db.ExportedFindingsParams{Project: project, Room: part, At: time.Now()})
			if err != nil || chosen.InAll != findings || len(chosen.Findings) != part {
				t.Fatalf("the export chooses %d of %d findings (%v), want %d of all %d", len(chosen.Findings), chosen.InAll, err, part, findings)
			}
			rows, err := q.ExportedResults(context.Background(), db.ExportedResultsParams{Findings: chosen.Findings, At: time.Now()})
			if err != nil || len(rows) != part {
				t.Fatalf("the export reads %d findings (%v), want %d", len(rows), err, part)
			}
			for _, row := range rows {
				if row.Judgement != "true" || row.Suppression != "none" {
					t.Errorf("finding %d is exported as %s and %s, want what its last decisions say: true and none", row.Number, row.Judgement, row.Suppression)
					break
				}
			}
		}},
		{"the summary", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			rows, err := q.SummaryFindings(context.Background(), db.SummaryFindingsParams{ProjectID: project, Now: time.Now(), WeekStart: time.Now()})
			if err != nil || len(rows) != 1 || rows[0].Open != findings || rows[0].IsTrue != findings || rows[0].Suppressed != 0 {
				t.Errorf("the summary reads %+v (%v), want %d findings open and true, none suppressed", rows, err, findings)
			}
		}},
	}

	for _, state := range []struct {
		name     string
		misstate bool
	}{
		{name: "on rows never analyzed"},
		{name: "on statistics that say the decisions are few", misstate: true},
	} {
		for _, read := range reads {
			t.Run(read.name+" "+state.name, func(t *testing.T) {
				d := dbtest.New(t)
				if state.misstate {
					d.Misstate(t, "decisions", 1, 100_000)
				}
				tx := d.Unanalyzed(t)
				project, _ := dbtest.Reviewed(t, tx, dbtest.Findings{Both: findings})
				decidedTwice(t, tx)

				visited := dbtest.Visited(t, tx, func(q *db.Queries) error {
					read.read(t, q, project)
					return nil
				})

				// Six decisions a finding, each looked at once and asked once whether another follows it.
				if rows := visited["decisions"] + visited[dbtest.JoinFilter]; rows > 16*findings {
					t.Errorf("the read visited %d rows of decisions and pairs for %d findings, want at most 16 each", rows, findings)
				}
			})
		}
	}
}

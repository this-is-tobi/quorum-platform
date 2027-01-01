package ingest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// A run is read in the transaction that writes it, whose rows no statistics count, and a statement that touches a chunk of
// findings at once may then read the whole project: that is once for the statement. Statistics gathered when the tables held
// little tempt the planner the same way. What this holds is the plans of the two touches as they are written, at this size: a
// touch that joins the run beside the findings, and so reads it once for each row, fails it. It holds no other way of matching
// the fingerprints, since a join the planner hashes passes.
func TestTheTouchesOfAReadingReadEachRowOnce(t *testing.T) {
	const findings, chunk = 5000, ingest.Chunk
	ctx := context.Background()
	for _, statistics := range []string{"none", "of near empty tables"} {
		t.Run(statistics, func(t *testing.T) {
			d := dbtest.New(t)
			if statistics != "none" {
				d.Misstate(t, "findings", 1, 100_000)
				d.Misstate(t, "runs", 1, 100_000)
			}
			tx := d.Unanalyzed(t)
			_, second := dbtest.Reviewed(t, tx, dbtest.Findings{Both: findings})

			fingerprints := make([]string, chunk)
			for i := range fingerprints {
				fingerprints[i] = fmt.Sprintf("f%d", i*findings/chunk+1)
			}
			var touched []db.TouchFindingsRow
			visited := dbtest.Visited(t, tx, func(q *db.Queries) (err error) {
				touched, err = q.TouchFindings(ctx, db.TouchFindingsParams{RunID: second, Fingerprints: fingerprints, Functions: []byte(`{}`)})
				return err
			})
			if len(touched) != chunk {
				t.Fatalf("%d findings were touched, want the %d named", len(touched), chunk)
			}
			atMostOnce(t, "the touch of a chunk's findings", visited, findings)

			canonicals := make([]uuid.UUID, chunk)
			aliases := map[uuid.UUID]int{}
			for i, f := range touched {
				canonicals[i], aliases[f.ID] = f.ID, 1
			}
			raw, err := json.Marshal(aliases)
			if err != nil {
				t.Fatal(err)
			}
			visited = dbtest.Visited(t, tx, func(q *db.Queries) error {
				return q.TouchCanonicals(ctx, db.TouchCanonicalsParams{RunID: second, Canonicals: canonicals, Aliases: raw})
			})
			atMostOnce(t, "the touch of a chunk's canonical findings", visited, findings)
		})
	}
}

// atMostOnce fails the test when a statement read the project's findings more than once each, or the run more than once, or
// its joins compared more pairs than the project holds findings.
func atMostOnce(t *testing.T, statement string, visited map[string]int, findings int) {
	t.Helper()
	// The rows a statement writes count too, so that a finding read and updated counts twice.
	if visited["findings"] > 2*findings || visited["runs"] > 2 || visited[dbtest.JoinFilter] > findings {
		t.Errorf("%s read %v in a project of %d findings, want each row once", statement, visited, findings)
	}
}

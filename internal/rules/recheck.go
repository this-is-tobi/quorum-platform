package rules

import (
	"context"
	"fmt"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// sourceRange is the kind of source of a review of a range of changes, whose listing of a file says the file changed in them. A
// review of paths lists the files it reviewed whether they changed or not, and a local one lists what is in the working tree.
const sourceRange = "range"

// Recheck lifts the suppressions whose re-check a run fired. It is an ingest.AfterRead, which runs after identity.Propose, so
// that it reads the findings the run made and the aliases a confirmed proposal made of them as they stand.
//
// A suppression of a re-check of the row holds until the row of code its finding cites is another: the run found the finding, and
// the row its occurrence cites, with the white space that ends it removed, is not the row the person was shown. A suppression of a
// re-check of the file holds until a review of a range of changes lists the file, as the profile of the finding reviewed it: the
// finding need not be one the run found, since a file that changed may have fixed it. A suppression that has expired, a suppression
// with no re-check and one that was lifted are none of them read.
//
// A finding is read as the queue reads it, as the canonical finding of its aliases: its own occurrence of the run, or the one the
// lowest numbered of its aliases holds, and a rule never writes a decision of an alias. A finding that a person decides at the same
// time, whose decision the rule's write meets, is left as the person decided it.
func Recheck(ctx context.Context, q *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
	var decided ingest.Decided
	byRow, err := q.RecheckByRow(ctx, db.RecheckByRowParams{RunID: run.ID, Number: run.Number})
	if err != nil {
		return decided, fmt.Errorf("reading the suppressions of a re-check of the row, for run #%d: %w", run.Number, err)
	}
	for _, found := range byRow {
		if triage.RowDigest(found.Evidence, found.EvidenceRow) == found.KeptRow {
			continue
		}
		lifted, err := liftSuppression(ctx, q, found.Decision, triage.RecheckRow, run)
		if err != nil {
			return decided, err
		}
		decided.Unsuppressed += lifted
	}

	if run.Source["kind"] != sourceRange {
		return decided, nil
	}
	byFile, err := q.RecheckByFile(ctx, db.RecheckByFileParams{ProjectID: run.ProjectID, RunID: run.ID, Number: run.Number})
	if err != nil {
		return decided, fmt.Errorf("reading the suppressions of a re-check of the file, for run #%d: %w", run.Number, err)
	}
	for _, listed := range byFile {
		lifted, err := liftSuppression(ctx, q, listed.Decision, triage.RecheckFile, run)
		if err != nil {
			return decided, err
		}
		decided.Unsuppressed += lifted
	}
	return decided, nil
}

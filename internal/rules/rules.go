// Package rules holds the rules the platform applies by itself to what a person decided: a decision whose time or whose cause has
// passed is lifted by a rule, which writes a decision of its own kind (the decider is a rule, no person) after the one it lifts,
// so that the history of a finding says what a rule did and when, and a person's decision is never changed.
//
// A rule is a step that follows the read of a run (ingest.AfterRead), so that it runs in the transaction that reads the run, for
// an upload and for a result stored unread and read later alike, and what it writes is kept with the run or not at all. It reads
// the state of the transaction, which holds the finding it decides on: a person who decides the same finding at the same time
// wins, and the rule leaves that finding be.
package rules

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// liftSuppression is the decision a rule makes after a suppression it ends: none, with the re-check that fired and the run
// whose reading fired it, which is what the finding's page says of it. It follows the suppression it read, so that a person who
// decided the finding at the same time, and followed the same decision, is the one whose decision is written: the rule's write
// then returns no row, and the rule skips the finding for this run. It returns how many suppressions it lifted, one or none.
func liftSuppression(ctx context.Context, q *db.Queries, suppression uuid.UUID, recheck string, run ingest.ReadRun) (int, error) {
	trigger, err := json.Marshal(triage.Trigger{Recheck: recheck, Run: int(run.Number)})
	if err != nil {
		return 0, err
	}
	_, err = q.InsertRuleDecision(ctx, db.InsertRuleDecisionParams{Head: suppression, Value: triage.SuppressionNone, Trigger: trigger})
	if errors.Is(err, store.ErrNoRows) {
		return 0, nil
	} else if err != nil {
		return 0, fmt.Errorf("lifting the suppression %s after its %s changed in run #%d: %w", suppression, recheck, run.Number, err)
	}
	return 1, nil
}

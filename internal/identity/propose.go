package identity

import (
	"context"
	"fmt"

	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Propose writes the proposals of a run that has just been read: for each finding the run made that has a function, that it may
// be the same as the finding of its coarse key that the project saw most recently, among those the run did not find. It is an
// ingest.AfterRead, so that it runs in the transaction that reads the run, for an upload and for a result stored unread and
// read later alike.
//
// A finding with no function has no coarse key: profile, file and category alone match any two findings of a file.
//
// It decides nothing: a person answers a proposal.
func Propose(ctx context.Context, q *db.Queries, run ingest.ReadRun) (ingest.Decided, error) {
	if _, err := q.ProposeMatches(ctx, run.ID); err != nil {
		return ingest.Decided{}, fmt.Errorf("proposing the findings run #%d made as the same as older ones: %w", run.Number, err)
	}
	return ingest.Decided{}, nil
}

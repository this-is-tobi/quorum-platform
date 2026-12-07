package projects

import (
	"context"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// CountsOf is countsOf for the tests, which count the statements it sends.
func CountsOf(ctx context.Context, q *db.Queries, now time.Time) (map[string]ProjectCounts, error) {
	return countsOf(ctx, q, now)
}

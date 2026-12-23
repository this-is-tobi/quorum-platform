package projects

import (
	"context"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// CountsOf is countsOf of every project, for the tests, which count the statements it sends.
func CountsOf(ctx context.Context, q *db.Queries, now time.Time) (map[string]ProjectCounts, error) {
	return countsOf(ctx, q, authz.Reach{All: true}, now)
}

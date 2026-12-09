// Package archive is what every writer answers for a project that is archived: it takes no new result.
// It holds that refusal and the read that tells a project is archived, and nothing else, so that the
// packages that write (ingest, triage, projects) can all import it: none of them may import another, since
// projects reads what the others write.
package archive

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Problem is the one refusal every writer answers for an archived project: 409 project.archived. Its
// title names the project by its slug, which the person who wrote the route knows, and nothing else.
func Problem(slug string) *problem.Problem {
	return problem.New(http.StatusConflict, "project.archived", slug+" is archived: it takes no new result.")
}

// IsArchived reads the project's state in the caller's writing transaction, its row held for share until
// the transaction ends: an archive that committed first is seen, and one that comes later waits for the
// transaction. A writer that updates the project's row itself reads it from that update instead, since two
// transactions that held the row for share would each wait for the other to update it.
func IsArchived(ctx context.Context, q *db.Queries, project uuid.UUID) (bool, error) {
	return q.ProjectArchivedForShare(ctx, project)
}

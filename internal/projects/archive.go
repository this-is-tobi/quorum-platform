package projects

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// changeState archives a project or restores it, which write does while the project's row is held, and answers the project as it
// then stands. The audit trail holds a project that changed, and nothing for one that was archived, or active, already.
func changeState(ctx context.Context, s *store.Store, slug string, archived bool, action audit.Action, at time.Time,
	write func(q *db.Queries, id uuid.UUID, actor authn.Principal) error,
) (*projectOutput, error) {
	actor, err := authn.Require(ctx)
	if err != nil {
		return nil, err
	}
	var out Project
	err = s.WithOrg(ctx, func(q *db.Queries) error {
		held, err := q.LockProjectForChange(ctx, slug)
		if err != nil {
			return err
		}
		if err := write(q, held.ID, actor); err != nil {
			return err
		}
		if out, err = answered(ctx, q, slug); err != nil || held.Archived == archived {
			return err
		}
		return audit.Append(ctx, q, at, act(actor, action, held.ID, slug))
	})
	if errors.Is(err, store.ErrNoRows) {
		return nil, authz.ProjectNotFound()
	}
	if err != nil {
		return nil, err
	}
	return &projectOutput{Body: out}, nil
}

// answered is a project as an archive or a restore answers it, read in the transaction that
// changed it: the row as it stands, so that a project archived already is answered with the archive it has.
func answered(ctx context.Context, q *db.Queries, slug string) (Project, error) {
	row, err := q.GetProject(ctx, slug)
	if err != nil {
		return Project{}, err
	}
	return projectOf(row.Slug, row.Name, row.Repository, row.DefaultBranch, row.CreatedAt).archivedAs(row.ArchivedAt, row.ArchivedBy), nil
}

func registerArchive(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "archive-project",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/archive",
		Summary:     "Archive a project",
		Description: "An archived project takes no new result: an upload or a decision for it is refused with 409 project.archived, and " +
			"the organization's totals leave it out. It is read as it was. Archiving a project that is archived changes nothing: " +
			"it keeps the time and the person of the first archive.",
		Tags: []string{"projects"},
	}, authz.ProjectsManage, func(ctx context.Context, in *getInput) (*projectOutput, error) {
		now := clock()
		return changeState(ctx, s, in.Project, true, audit.ProjectArchived, now, func(q *db.Queries, id uuid.UUID, actor authn.Principal) error {
			return q.ArchiveProject(ctx, db.ArchiveProjectParams{ID: id, At: store.Timestamp(now), By: actor.ID})
		})
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "restore-project",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/restore",
		Summary:     "Restore an archived project",
		Description: "The project takes results again, and the organization's totals count it. Restoring a project that is active changes nothing.",
		Tags:        []string{"projects"},
	}, authz.ProjectsManage, func(ctx context.Context, in *getInput) (*projectOutput, error) {
		return changeState(ctx, s, in.Project, false, audit.ProjectRestored, clock(), func(q *db.Queries, id uuid.UUID, _ authn.Principal) error {
			return q.RestoreProject(ctx, id)
		})
	})
}

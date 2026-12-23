package projects

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ProjectChange is what a change of a project gives: each field it leaves out is kept, and the slug is no
// field of it, so that no change renames the project its routes and its links name. A field is held to what
// the one that adds a project holds it to: the tags below say it to the schema as createInput's say it, and a
// test holds the two to the same words. A field the schema does not list is refused by it.
type ProjectChange struct {
	Name          *string `json:"name,omitempty" minLength:"1" maxLength:"100" pattern:"^[^\\x00-\\x1F\\x7F-\\x9F]*$" patternDescription:"text with no control character" doc:"The name people read, with no control character."`
	Repository    *string `json:"repository,omitempty" doc:"The repository's address, https://<host>/<owner>/<name>, with no credentials, port, query or fragment. A final .git is dropped."`
	DefaultBranch *string `json:"defaultBranch,omitempty" pattern:"^[A-Za-z0-9._/-]{1,100}$" doc:"The branch results are measured against."`
}

type changeInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    ProjectChange
}

// emptyChange is the refusal of a change that gives no field.
func emptyChange() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid",
		"The request is not valid: body: name, repository or defaultBranch, at least one.")
}

// act is the entry of the audit trail for an act on a project.
func act(actor authn.Principal, action audit.Action, id uuid.UUID, slug string) audit.Entry {
	return audit.Entry{
		Actor: actor.Actor(), Action: action, ObjectType: audit.ObjectProject, ObjectID: id.String(), Project: id, Detail: map[string]any{"slug": slug},
	}
}

// fieldsOf is the fields a change gives another value than the project holds, by the names the API gives them.
func fieldsOf(change ProjectChange, held db.LockProjectForChangeRow) []string {
	var fields []string
	for _, field := range []struct {
		name  string
		given *string
		held  string
	}{
		{"name", change.Name, held.Name},
		{"repository", change.Repository, held.Repository},
		{"defaultBranch", change.DefaultBranch, held.DefaultBranch},
	} {
		if field.given != nil && *field.given != field.held {
			fields = append(fields, field.name)
		}
	}
	return fields
}

func registerChange(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "update-project",
		Method:      http.MethodPatch,
		Path:        "/v1/projects/{project}",
		Summary:     "Change a project's name, repository or default branch",
		Description: "Each field left out is kept; at least one is needed. The slug is never changed. The repository is held to what " +
			"adding a project holds it to. A project that is archived is not changed: 409 project.archived.",
		Tags: []string{"projects"},
	}, authz.ProjectsWrite, func(ctx context.Context, in *changeInput) (*projectOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		change := in.Body
		if change.Name == nil && change.Repository == nil && change.DefaultBranch == nil {
			return nil, emptyChange()
		}
		if change.Repository != nil {
			repository, valid := repositoryAddress(*change.Repository)
			if !valid {
				return nil, repositoryInvalid()
			}
			change.Repository = &repository
		}
		var changed db.UpdateProjectRow
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			held, err := q.LockProjectForChange(ctx, in.Project)
			if err != nil {
				return err
			}
			if held.Archived {
				return archive.Problem(in.Project)
			}
			changed, err = q.UpdateProject(ctx, db.UpdateProjectParams{
				ID: held.ID, Name: change.Name, Repository: change.Repository, DefaultBranch: change.DefaultBranch,
			})
			fields := fieldsOf(change, held)
			if err != nil || len(fields) == 0 {
				return err
			}
			entry := act(actor, audit.ProjectChanged, held.ID, in.Project)
			entry.Detail["fields"] = strings.Join(fields, " ")
			return audit.Append(ctx, q, clock(), entry)
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, authz.ProjectNotFound()
		}
		if err != nil {
			return nil, err
		}
		return &projectOutput{Body: projectOf(changed.Slug, changed.Name, changed.Repository, changed.DefaultBranch, changed.CreatedAt)}, nil
	})
}

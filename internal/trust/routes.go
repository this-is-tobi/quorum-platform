package trust

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"strconv"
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

type projectInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

type bindingKey struct {
	Project string `path:"project" doc:"The project's slug."`
	Binding string `path:"binding" doc:"The binding's name: 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit."`
}

type putInput struct {
	Project     string `path:"project" doc:"The project's slug."`
	Binding     string `path:"binding" doc:"The binding's name: 1 to 40 lowercase letters, digits and hyphens, starting with a letter or a digit, else 422 trust-binding.name-invalid."`
	IfNoneMatch string `header:"If-None-Match" doc:"* adds a binding and never replaces one: a name the project holds is 412 trust-binding.name-taken, and nothing is written. No other value is read, since the platform serves no entity tag. Without the header, a name the project holds is replaced."`
	Body        BindingInput
}

type listOutput struct{ Body Bindings }

type bindingOutput struct{ Body Binding }

type putOutput struct {
	Status int
	Body   Binding
}

// BindingOf is a binding as its row says it, which Match holds a token to.
func BindingOf(row db.TrustBinding) Binding {
	return Binding{
		Name: row.Name, Issuer: row.Issuer, Repository: row.Repository, RepositoryID: row.RepositoryID, OwnerID: row.OwnerID,
		Workflow: row.Workflow, Events: row.Events, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

// act is the entry of the audit trail for an act on a binding: its name, and the id of the repository it trusts, which no rename
// of the repository changes.
func act(actor authn.Principal, action audit.Action, of db.TrustBinding) audit.Entry {
	return audit.Entry{
		Actor: actor.Actor(), Action: action, ObjectType: audit.ObjectTrustBinding, ObjectID: of.ID.String(), Project: of.ProjectID,
		Detail: map[string]any{"binding": of.Name, "repositoryId": strconv.FormatInt(of.RepositoryID, 10)},
	}
}

// projectID is the id of the project a path names, for a read.
func projectID(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	id, err := q.ProjectIDBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, authz.ProjectNotFound()
	}
	return id, err
}

// lockProject is the id of the project a path names, for a write: its row is held until the transaction ends, so
// that two bindings added at once are counted one after the other, and an archive, which updates the row, waits
// for the write and a write waits for it. A project that is archived takes no change to what it trusts.
func lockProject(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	held, err := q.LockProjectForChange(ctx, slug)
	switch {
	case errors.Is(err, store.ErrNoRows):
		return uuid.Nil, authz.ProjectNotFound()
	case err != nil:
		return uuid.Nil, err
	case held.Archived:
		return uuid.Nil, archive.Problem(slug)
	}
	return held.ID, nil
}

// Register adds the four routes of a project's trust bindings, all of which need projects.write: what a project
// trusts decides who may submit to it, so a person who only reads results does not read it either. issuers are the
// CI issuers the platform trusts, which a binding names one of, publicURL the address a workflow that submits a
// result is given, and clock the time the audit trail dates a change by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, issuers []string, publicURL string, clock func() time.Time) {
	trusted := append([]string{}, issuers...)
	schemas := a.OpenAPI().Components.Schemas
	failure := &huma.Response{
		Description: "Error",
		Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schemas.Schema(reflect.TypeFor[problem.Problem](), true, "")}},
	}
	replaced := &huma.Response{
		Description: "The project held a binding of this name: it is replaced, and every submit token it issued ends at once.",
		Content:     map[string]*huma.MediaType{"application/json": {Schema: schemas.Schema(reflect.TypeFor[Binding](), true, "")}},
	}

	api.Register(a, reg, huma.Operation{
		OperationID: "list-trust-bindings",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/trust-bindings",
		Summary:     "What a project trusts of CI",
		Description: "The project's bindings by name, with the issuers the platform trusts, the platform's address and the project's slug, " +
			"which a workflow that submits a result names, and the newest run CI submitted. An archived project's are read as they were.",
		Tags: []string{"projects"},
	}, authz.ProjectsWrite, func(ctx context.Context, in *projectInput) (*listOutput, error) {
		var out Bindings
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			id, err := projectID(ctx, q, in.Project)
			if err != nil {
				return err
			}
			rows, err := q.ListTrustBindings(ctx, id)
			if err != nil {
				return err
			}
			out = Bindings{Items: make([]Binding, len(rows)), Issuers: slices.Clone(trusted), SubmitURL: publicURL, Project: in.Project}
			for i, row := range rows {
				out.Items[i] = BindingOf(row)
			}
			switch last, err := q.LastCIRun(ctx, id); {
			case errors.Is(err, store.ErrNoRows):
			case err != nil:
				return err
			default:
				out.LastSubmission = &SubmissionRef{Run: int(last.Number), At: last.ReceivedAt}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &listOutput{Body: out}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-trust-binding",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/trust-bindings/{binding}",
		Summary:     "One trust binding of a project",
		Tags:        []string{"projects"},
	}, authz.ProjectsWrite, func(ctx context.Context, in *bindingKey) (*bindingOutput, error) {
		var row db.TrustBinding
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			id, err := projectID(ctx, q, in.Project)
			if err != nil {
				return err
			}
			row, err = q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: id, Name: in.Binding})
			if errors.Is(err, store.ErrNoRows) {
				return notFound()
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		return &bindingOutput{Body: BindingOf(row)}, nil
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID: "put-trust-binding",
		Method:      http.MethodPut,
		Path:        "/v1/projects/{project}/trust-bindings/{binding}",
		Summary:     "Add a trust binding to a project, or replace the one of that name",
		Description: "A token of the issuer is trusted when its repository id and its owner id are the binding's, its event is one the binding " +
			"lists and its workflow is the repository's own at the binding's path. 201 for a name the project did not hold, and 200 for one " +
			"it did, which is replaced and ends every submit token it issued at once, keeping their records, so that a binding that is narrowed " +
			"narrows at once and a CI token that was exchanged cannot be exchanged again. " +
			"With If-None-Match: * a name the project holds is 412 trust-binding.name-taken and nothing changes: the form that adds a binding " +
			"sends it, so that it never replaces another by accident. A project holds at most 8 bindings, else 409 trust-binding.too-many, " +
			"and one that is archived changes none: 409 project.archived.",
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusCreated,
		Responses:     map[string]*huma.Response{"200": replaced, "default": failure},
	}, authz.ProjectsWrite, func(ctx context.Context, in *putInput) (*putOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		if refused := check(in.Binding, in.Body, trusted); refused != nil {
			return nil, refused
		}
		addOnly := strings.TrimSpace(in.IfNoneMatch) == "*"

		var written db.TrustBinding
		var created bool
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			id, err := lockProject(ctx, q, in.Project)
			if err != nil {
				return err
			}
			_, err = q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: id, Name: in.Binding})
			held := err == nil
			switch {
			case err != nil && !errors.Is(err, store.ErrNoRows):
				return err
			case held && addOnly:
				return nameTaken()
			case !held:
				count, err := q.CountTrustBindings(ctx, id)
				if err != nil {
					return err
				}
				if count >= MaxBindings {
					return tooMany()
				}
			}
			written, err = q.UpsertTrustBinding(ctx, db.UpsertTrustBindingParams{
				ProjectID: id, Name: in.Binding, Issuer: in.Body.Issuer, Repository: in.Body.Repository,
				RepositoryID: in.Body.RepositoryID, OwnerID: in.Body.OwnerID, Workflow: in.Body.Workflow, Events: in.Body.Events,
				CreatedBy: actor.ID,
			})
			if err != nil {
				return err
			}
			created = !held
			if held {
				if err := q.ExpireSubmitTokensOfBinding(ctx, written.ID); err != nil {
					return err
				}
			}
			return audit.Append(ctx, q, clock(), act(actor, audit.TrustBindingSaved, written))
		})
		if err != nil {
			return nil, err
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		return &putOutput{Status: status, Body: BindingOf(written)}, nil
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID: "delete-trust-binding",
		Method:      http.MethodDelete,
		Path:        "/v1/projects/{project}/trust-bindings/{binding}",
		Summary:     "Take a trust binding away",
		Description: "The binding ends every submit token it issued, live or expired, in the same transaction, so a job that holds one can " +
			"submit no more. A name the project does not hold is 404 trust-binding.not-found, and a project that is archived changes none: " +
			"409 project.archived.",
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusNoContent,
	}, authz.ProjectsWrite, func(ctx context.Context, in *bindingKey) (*struct{}, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			id, err := lockProject(ctx, q, in.Project)
			if err != nil {
				return err
			}
			held, err := q.GetTrustBinding(ctx, db.GetTrustBindingParams{ProjectID: id, Name: in.Binding})
			if errors.Is(err, store.ErrNoRows) {
				return notFound()
			}
			if err != nil {
				return err
			}
			if err := q.DeleteSubmitTokensOfBinding(ctx, held.ID); err != nil {
				return err
			}
			if _, err := q.DeleteTrustBinding(ctx, db.DeleteTrustBindingParams{ProjectID: id, Name: in.Binding}); err != nil {
				return err
			}
			return audit.Append(ctx, q, clock(), act(actor, audit.TrustBindingRemoved, held))
		})
		if err != nil {
			return nil, err
		}
		return &struct{}{}, nil
	})
}

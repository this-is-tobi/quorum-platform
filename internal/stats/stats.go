// Package stats is what the dashboards draw: the aggregates of a project's findings and runs, and of every project's
// the person who asks holds a role on. Every number is read from finding_state, the one view that says what a finding is now,
// or from tables under the organization's row-level security, in one repeatable-read snapshot a response,
// and every count that a queue's filter lists exactly carries that filter, so that the count and the list
// that opens from it cannot disagree.
//
// The import rule: nothing this package imports, directly or not, imports package projects, which imports
// this one. The packages that write (ingest, triage) never import projects either.
package stats

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// QueueFilter is the queue a count opens: the project's queue at Q, or every project's when Project is empty.
type QueueFilter struct {
	Project string `json:"project,omitempty" doc:"The project's slug; absent for the queue across projects."`
	Q       string `json:"q" doc:"The filter line, in the queue's language."`
	Sort    string `json:"sort,omitempty" enum:"level,first-seen,last-seen,file" doc:"The order; absent for the default."`
}

// Counted is a count and the queue that lists it.
type Counted struct {
	Count  int          `json:"count"`
	Filter *QueueFilter `json:"filter,omitempty" doc:"The queue that lists exactly these findings; absent when no filter does."`
}

// Stale is the findings shown for 14 days or more that nobody decided, and of how many that is.
type Stale struct {
	Count    int          `json:"count" doc:"Findings shown 14 days or more that are open and undecided."`
	Of       int          `json:"of" doc:"Findings shown 14 days or more, whatever they hold."`
	Filter   *QueueFilter `json:"filter,omitempty" doc:"The queue that lists the count."`
	OfFilter *QueueFilter `json:"ofFilter,omitempty" doc:"The queue that lists the findings the count is of."`
}

// minimumJudged is how many judgements a group or a week needs for its figure to be drawn as one: under it
// the figure is a few findings and not a measure.
const minimumJudged = 5

// staleAfterDays is how many whole days a finding is shown before it is stale, and attentionOldAfter how many
// before it is old enough for the attention list: a finding "older than 30 days" is 31 whole days old.
const (
	staleAfterDays    = 14
	attentionOldAfter = 31
)

// attentionItemsAtMost is the most items the attention list holds.
const attentionItemsAtMost = 8

// invalid is the answer for a request whose parameters do not go together: a rule of the field.
func invalid(field, rule string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: "+field+": "+rule+".")
}

// scope is the projects an aggregate counts: those in reach that are not archived, or the one a request names, archived or
// not, which is a reach of that project alone. Its zero value counts nothing.
type scope struct {
	authz.Reach
	archived bool
}

// ofProject is the scope of one project.
func ofProject(id uuid.UUID) scope {
	return scope{Reach: authz.Reach{Projects: []uuid.UUID{id}}, archived: true}
}

// scopeOf is what a request asks to count, of the projects in reach: every one when it names none, or the one it names.
func scopeOf(ctx context.Context, q *db.Queries, reach authz.Reach, slug string) (scope, error) {
	if slug == "" {
		return scope{Reach: reach}, nil
	}
	id, err := projectOf(ctx, q, reach, slug)
	if err != nil {
		return scope{}, err
	}
	return ofProject(id), nil
}

// projectOf resolves the project a request names: a request that names none is not valid, and a slug the organization does
// not hold, or whose project is out of reach, is the problem project.not-found. A database error is an error, never read as
// "no project".
func projectOf(ctx context.Context, q *db.Queries, reach authz.Reach, slug string) (uuid.UUID, error) {
	if slug == "" {
		return uuid.Nil, invalid("project", "it is required")
	}
	id, err := q.ProjectIDBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, authz.ProjectNotFound()
	}
	if err != nil {
		return uuid.Nil, err
	}
	if !reach.Holds(id) {
		return uuid.Nil, authz.ProjectNotFound()
	}
	return id, nil
}

// snapshot reads in one repeatable-read transaction, as the clock says it is, and says when: every number of
// an answer is of one state of the database. reach is the projects the person who asks holds the permission on,
// read in the same transaction, which is all that any number may count.
func snapshot(ctx context.Context, s *store.Store, clock func() time.Time, permission routes.Permission, fn func(q *db.Queries, reach authz.Reach, now time.Time) error) (time.Time, error) {
	now := store.Timestamp(clock())
	person, err := authn.Require(ctx)
	if err != nil {
		return now, err
	}
	return now, s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
		reach, err := authz.ReachOf(ctx, q, person, permission)
		if err != nil {
			return err
		}
		return fn(q, reach, now)
	})
}

// Register adds the aggregate operations to the API and the route table. They need findings.read, but the
// runs' need runs.read; none names a project in its path, so the permission is asked of any project, every number is of
// the projects it is held on, and the operations that take a project in the query answer project.not-found for another.
// held is the quorum releases the platform holds, which the attention list reads a stored release by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time, held *contracts.Contracts) {
	registerSummary(a, reg, s, clock)
	registerOpen(a, reg, s, clock)
	registerRuns(a, reg, s, clock)
	registerAge(a, reg, s, clock)
	registerJudgementTime(a, reg, s, clock)
	registerHeld(a, reg, s, clock)
	registerProposals(a, reg, s, clock)
	registerAttention(a, reg, s, clock, held)
}

// read is the permission of every aggregate but the runs'.
const read = authz.FindingsRead

// register adds one GET operation of the aggregates under the permission given.
func register[I, O any](a huma.API, reg *routes.Registry, id, path, summary string, perm routes.Permission, handler func(context.Context, *I) (*O, error)) {
	api.RegisterHeld(a, reg, huma.Operation{
		OperationID: id,
		Method:      http.MethodGet,
		Path:        path,
		Summary:     summary,
		Tags:        []string{"stats"},
	}, perm, handler)
}

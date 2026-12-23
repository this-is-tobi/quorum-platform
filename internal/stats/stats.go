// Package stats is what the dashboards draw: the aggregates of a project's findings and runs, and of the
// organization's. Every number is read from finding_state, the one view that says what a finding is now,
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
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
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

// notFound is the answer for a project the organization does not hold.
func notFound() *problem.Problem { return triage.ProjectNotFound() }

// invalid is the answer for a request whose parameters do not go together: a rule of the field.
func invalid(field, rule string) *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: "+field+": "+rule+".")
}

// projectOf resolves the project a request names, none when it names none: a slug the organization does not
// hold is the problem project.not-found, and a database error is an error, never read as "no project".
func projectOf(ctx context.Context, q *db.Queries, slug string) (*uuid.UUID, error) {
	if slug == "" {
		return nil, nil
	}
	id, err := q.ProjectIDBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return nil, notFound()
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// requiredProjectOf is projectOf for an operation that needs a project: a request that names none is not valid.
func requiredProjectOf(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	if slug == "" {
		return uuid.Nil, invalid("project", "it is required")
	}
	id, err := projectOf(ctx, q, slug)
	if err != nil {
		return uuid.Nil, err
	}
	return *id, nil
}

// snapshot reads in one repeatable-read transaction, as the clock says it is, and says when: every number of
// an answer is of one state of the database.
func snapshot(ctx context.Context, s *store.Store, clock func() time.Time, fn func(q *db.Queries, now time.Time) error) (time.Time, error) {
	now := store.Timestamp(clock())
	return now, s.WithOrgSnapshot(ctx, func(q *db.Queries) error { return fn(q, now) })
}

// Register adds the aggregate operations to the API and the route table. They need findings.read, but the
// runs' need runs.read; none names a project in its path, so the permission is the organization's, and the
// operations that take a project in the query answer project.not-found for a slug the organization does not
// hold. held is the quorum releases the platform holds, which the attention list reads a stored release by.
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

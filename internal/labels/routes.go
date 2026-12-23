package labels

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

type queueInput struct {
	Project string `path:"project" doc:"The project's slug."`
	After   string `query:"after" format:"uuid" doc:"The id of a finding to go past without answering it: the next is the one after it, and past the last the first again. With none, the first."`
}

type queueOutput struct{ Body LabelQueue }

// LabelAnswerInput is what a person answers of a claim they were shown.
type LabelAnswerInput struct {
	Occurrence string `json:"occurrence" format:"uuid" doc:"The id of the claim the person was shown, as the item names it."`
	Stage      string `json:"stage" enum:"blind,revised" doc:"blind for the first answer, revised to change it once, after the verdict."`
	Answer     string `json:"answer" enum:"true,false,not-exploitable,unsure" doc:"Whether the claim is true: true, false, true and not exploitable there, or the person cannot tell."`
	ElapsedMs  *int64 `json:"elapsedMs,omitempty" doc:"How long the person took, from the claim being shown to the answer, in milliseconds. Kept from 0 to 86,400,000."`
}

type progressInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

type progressOutput struct{ Body LabelProgress }

type answerInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    LabelAnswerInput
}

type answerOutput struct{ Body LabelAnswer }

// Register adds the routes of labels: the two of a person who labels blind, which need decisions.write on the project, and how far its
// labels are, which findings.read reads. clock is the time answers and the audit
// trail are dated by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "get-audit-queue",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/audit-queue",
		Summary:     "The next finding to label blind",
		Description: "A finding with its claim and the code it cites, and nothing of what the panel or a person said of it. The findings come in one " +
			"random order, the same for everyone, and are those of a full result, of the three lists alike, that the person neither answered nor " +
			"decided on. An archived project has none.",
		Tags: []string{"labels"},
	}, authz.DecisionsWrite, func(ctx context.Context, in *queueInput) (*queueOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		var after *uuid.UUID
		if in.After != "" {
			id, err := uuid.Parse(in.After)
			if err != nil {
				return nil, err
			}
			after = &id
		}
		var out LabelQueue
		err = s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			out, err = next(ctx, q, person, in.Project, after)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &queueOutput{Body: out}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "record-audit-answer",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/audit-answers",
		Summary:     "Answer whether a finding's claim is true",
		Description: "The first answer is blind and is kept as it is; the verdict comes back with it, and the person may change their mind once, " +
			"which is kept beside it (409 label.answered for a second of either, 409 label.blind-first for a change of no answer). A finding " +
			"the person decided on is not blind to them: 409 label.seen. An answer decides nothing of the finding, and nobody is shown " +
			"another's. An archived project takes none: 409 project.archived.",
		Tags:          []string{"labels"},
		DefaultStatus: http.StatusCreated,
	}, authz.DecisionsWrite, func(ctx context.Context, in *answerInput) (*answerOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		occurrence, err := uuid.Parse(in.Body.Occurrence)
		if err != nil {
			return nil, err
		}
		var out LabelAnswer
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			out, err = record(ctx, q, person, in.Project, given{
				occurrence: occurrence, stage: in.Body.Stage, answer: in.Body.Answer, elapsedMs: in.Body.ElapsedMs,
			}, clock())
			return err
		})
		if err != nil {
			return nil, err
		}
		return &answerOutput{Body: out}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-labels",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/labels",
		Summary:     "How far a project's labels are",
		Description: "How many findings people labelled true and false, from their blind answers and their judgements, how many of those labels are " +
			"blind, and how far the first two people who answered the same findings agree. It names no person and no finding.",
		Tags: []string{"labels"},
	}, authz.FindingsRead, func(ctx context.Context, in *progressInput) (*progressOutput, error) {
		var out LabelProgress
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			out, err = progress(ctx, q, in.Project)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &progressOutput{Body: out}, nil
	})
}

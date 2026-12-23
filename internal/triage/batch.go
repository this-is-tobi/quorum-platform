package triage

import (
	"context"
	"errors"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// maxBatch is the most findings a batch decides: a person narrows the filter past it.
const maxBatch = 100

// maxSlugBytes bounds a project's slug in an item, which no project's slug is longer than.
const maxSlugBytes = 256

// The outcomes of an item of a batch.
const (
	OutcomeRecorded = "recorded"
	OutcomeConflict = "conflict"
	OutcomeArchived = "archived"
	OutcomeMerged   = "merged"
	OutcomeNotFound = "not-found"
)

// Checker decides whether a person may do what a permission names to an object: authz's Check, which a batch asks
// of each project it names, so that a later version's project memberships change what it answers and not this
// package. A test stands one in front of the real one that refuses a project.
type Checker interface {
	Check(ctx context.Context, p authn.Principal, permission routes.Permission, obj authz.Object) error
}

// BatchItem is a finding of a batch, in its project.
type BatchItem struct {
	Project string  `json:"project" doc:"The project's slug."`
	Finding int     `json:"finding" minimum:"1" doc:"The finding's number in the project."`
	Follows *string `json:"follows,omitempty" format:"uuid" nullable:"true" doc:"As a single decision's follows: the id of the decision of this axis the person was shown, or none when they were shown none. When it is not the decision that holds the axis, the item is a conflict."`
	Run     *int64  `json:"run,omitempty" minimum:"1" doc:"As a single decision's run: the number of the run whose occurrence of the finding the person was shown, which the decision keeps as its evidence. When it is left out, the finding's last occurrence."`
}

// DecisionBatch is one decision made of up to 100 findings at once: the same value for each, which each item
// follows from the decision its person was shown.
type DecisionBatch struct {
	Items     []BatchItem `json:"items" minItems:"1" maxItems:"100" doc:"The findings, 1 to 100, each once."`
	Axis      string      `json:"axis" enum:"judgement,lifecycle" doc:"The axis the decisions are on."`
	Value     string      `json:"value" doc:"On the judgement axis undecided, true, false or not-exploitable; on the lifecycle axis open or resolved."`
	Reason    string      `json:"reason,omitempty" doc:"Why, as a single decision's reason is."`
	Locations []string    `json:"locations,omitempty" maxItems:"16" doc:"As a single decision's locations."`
	Note      string      `json:"note,omitempty" maxLength:"2000" doc:"As a single decision's note."`
}

// BatchOutcome is what became of one item.
type BatchOutcome struct {
	Project  string    `json:"project" doc:"The item's project."`
	Finding  int       `json:"finding" doc:"The item's finding."`
	Outcome  string    `json:"outcome" enum:"recorded,conflict,archived,merged,not-found" doc:"recorded; conflict when another decision holds the axis; archived when the project is archived; merged when the finding was merged into another, which takes the decision instead; not-found when the project, the finding, the run or the decision the item names is not there, or the project is one the person cannot read."`
	Decision *Decision `json:"decision,omitempty" doc:"For a recorded item: the decision."`
	Current  *Decision `json:"current,omitempty" doc:"For a conflict: the decision that holds the axis."`
}

// DecisionBatchResult is what a batch recorded.
type DecisionBatchResult struct {
	Batch    uuid.UUID      `json:"batch" format:"uuid" doc:"The batch's id, which each decision recorded carries."`
	Recorded int            `json:"recorded" doc:"How many items were recorded."`
	Outcomes []BatchOutcome `json:"outcomes" nullable:"false" doc:"One for each item, in the items' order."`
}

func tooMany() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "decision.too-many", "At most 100 findings at once: narrow the filter.")
}

// itemsRefused is the refusal of a list of items that is empty or names a finding twice, and of an item that names
// no project or finding.
func itemsRefused(rule string) *problem.Problem { return invalid("items", rule) }

// checkedItem is an item that passed: the finding's number as the database keeps it, and the choice the item makes,
// which is the batch's with the item's follows and run.
type checkedItem struct {
	number int32
	choice choice
}

// checkedItems holds the items to what a batch asks of them, before any is read: 1 to 100, each a finding once, with
// the follows and the run of each read as a single decision's are.
func checkedItems(items []BatchItem, base choice) ([]checkedItem, *problem.Problem) {
	if len(items) > maxBatch {
		return nil, tooMany()
	}
	if len(items) == 0 {
		return nil, itemsRefused("1 to 100 findings, each once")
	}
	type finding struct {
		project string
		number  int
	}
	seen := make(map[finding]bool, len(items))
	checked := make([]checkedItem, len(items))
	for i, item := range items {
		if item.Project == "" || len(item.Project) > maxSlugBytes || !utf8.ValidString(item.Project) || strings.ContainsRune(item.Project, 0) ||
			item.Finding < 1 || item.Finding > math.MaxInt32 {
			return nil, itemsRefused("each a project's slug and a finding's number")
		}
		checked[i].number = int32(item.Finding)
		key := finding{item.Project, item.Finding}
		if seen[key] {
			return nil, itemsRefused("1 to 100 findings, each once")
		}
		seen[key] = true
		checked[i].choice = base
		var refused *problem.Problem
		if checked[i].choice.follows, refused = followsOf(item.Follows); refused != nil {
			return nil, refused
		}
		if checked[i].choice.run, refused = runOf(item.Run); refused != nil {
			return nil, refused
		}
	}
	return checked, nil
}

// isDenied says whether an answer of the checker is its refusal of the person, which is no failure of the platform: their
// role does not hold the permission, or they hold none on the project, which is answered as if it did not exist.
func isDenied(err error) bool {
	var refusal *problem.Problem
	return errors.As(err, &refusal) && (refusal.Status == http.StatusForbidden || refusal.Status == http.StatusNotFound)
}

// readable is the projects of the batch that exist and that the person may read, by slug, with the id of each. It asks
// the checker for projects.read of each distinct project, which a refusal or an unknown slug leaves out. Any other
// answer of the checker, a failure of its source, ends the batch: a read that fails refuses, and never allows.
func readable(ctx context.Context, s *store.Store, checker Checker, person authn.Principal, items []BatchItem) (map[string]uuid.UUID, error) {
	var slugs []string
	for _, item := range items {
		if !slices.Contains(slugs, item.Project) {
			slugs = append(slugs, item.Project)
		}
	}
	known := make(map[string]uuid.UUID, len(slugs))
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		for _, slug := range slugs {
			id, err := q.ProjectIDBySlug(ctx, slug)
			switch {
			case errors.Is(err, store.ErrNoRows):
			case err != nil:
				return err
			default:
				known[slug] = id
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, slug := range slugs {
		// Asked of a project that does not exist too, whose id is none: the two are told apart by no time either.
		id, exists := known[slug]
		err := checker.Check(ctx, person, authz.ProjectsRead, authz.Object{Kind: authz.KindProject, ID: id})
		if err != nil && !isDenied(err) {
			return nil, err
		}
		if err != nil || !exists {
			delete(known, slug)
		}
	}
	return known, nil
}

// outcomeOf is what became of an item whose decision was tried: recorded, or the way it was not that a person is
// told. Anything else is a failure of the platform, which ends the batch.
func outcomeOf(item BatchItem, decision Decision, err error) (BatchOutcome, error) {
	out := BatchOutcome{Project: item.Project, Finding: item.Finding}
	var lost *errConflict
	var refusal *problem.Problem
	switch {
	case err == nil:
		out.Outcome, out.Decision = OutcomeRecorded, &decision
	case errors.As(err, &lost):
		out.Outcome, out.Current = OutcomeConflict, &lost.current
	case errors.As(err, &refusal) && refusal.Code == "project.archived":
		out.Outcome = OutcomeArchived
	case errors.As(err, &refusal) && refusal.Code == "finding.merged":
		out.Outcome = OutcomeMerged
	case errors.As(err, &refusal) && slices.Contains([]string{"project.not-found", "finding.not-found", "decision.invalid"}, refusal.Code):
		// The finding, the run it shows or the decision it follows is not there: what the person was shown is not what the platform holds.
		out.Outcome = OutcomeNotFound
	default:
		return out, err
	}
	return out, nil
}

// RecordBatch decides the findings of a batch, each in a transaction of its own, and says what became of each. The
// value is checked once, to the rules of a single decision, and the items to the batch's. Before anything is
// recorded, the person's projects.read is asked of each distinct project the items name, and the items of a project
// they cannot read, or that does not exist, are not-found; then decisions.write of each project they can read, any
// refusal of which is the whole request's, with nothing recorded.
//
// A project archived before an item is read, and one that is archived while the batch runs, refuse the items after
// it as archived, and the items recorded before stay recorded. A finding that was merged into another, which takes the
// decision instead, is merged: the item is not recorded, and the others are, as an archived project's items are not.
func RecordBatch(ctx context.Context, s *store.Store, checker Checker, person authn.Principal, in DecisionBatch, now time.Time) (DecisionBatchResult, error) {
	// A batch decides the judgement and the lifecycle: a suppression is of one finding, read by the person who suppresses it.
	if in.Axis != AxisJudgement && in.Axis != AxisLifecycle {
		return DecisionBatchResult{}, invalid("axis", "judgement or lifecycle")
	}
	base, refused := check(DecisionInput{Axis: in.Axis, Value: in.Value, Reason: in.Reason, Locations: in.Locations, Note: in.Note})
	if refused != nil {
		return DecisionBatchResult{}, refused
	}
	checked, refused := checkedItems(in.Items, base)
	if refused != nil {
		return DecisionBatchResult{}, refused
	}
	projects, err := readable(ctx, s, checker, person, in.Items)
	if err != nil {
		return DecisionBatchResult{}, err
	}
	for _, slug := range slices.Sorted(maps.Keys(projects)) {
		if err := checker.Check(ctx, person, authz.DecisionsWrite, authz.Object{Kind: authz.KindProject, ID: projects[slug]}); err != nil {
			return DecisionBatchResult{}, err
		}
	}

	batch := uuid.New()
	result := DecisionBatchResult{Batch: batch, Outcomes: make([]BatchOutcome, len(in.Items))}
	for i, item := range in.Items {
		projectID, ok := projects[item.Project]
		if !ok {
			result.Outcomes[i] = BatchOutcome{Project: item.Project, Finding: item.Finding, Outcome: OutcomeNotFound}
			continue
		}
		decision, err := recordChecked(ctx, s, person, item.Project, projectID, checked[i].number, checked[i].choice, &batch, now)
		if result.Outcomes[i], err = outcomeOf(item, decision, err); err != nil {
			return DecisionBatchResult{}, err
		}
		if result.Outcomes[i].Outcome == OutcomeRecorded {
			result.Recorded++
		}
	}
	// A decision's batch says how many decisions it made on the finding's project, which is known when the last item was tried.
	made := map[string]int{}
	for _, out := range result.Outcomes {
		if out.Decision != nil {
			made[out.Project]++
		}
	}
	for _, out := range result.Outcomes {
		if out.Decision != nil {
			out.Decision.Batch.Size = made[out.Project]
		}
	}
	return result, nil
}

type batchInput struct {
	Body DecisionBatch
	// RawBody is the body as it came, which is read once more to refuse a field the document does not list, an item's too.
	RawBody []byte
}

type batchOutput struct{ Body DecisionBatchResult }

// registerBatch adds the batch's route. The route asks decisions.write of any project; RecordBatch asks it of each project.
func registerBatch(a huma.API, reg *routes.Registry, s *store.Store, checker Checker, failure *huma.Response, clock func() time.Time) {
	api.RegisterHeld(a, reg, huma.Operation{
		OperationID: "record-decisions",
		Method:      http.MethodPost,
		Path:        "/v1/decisions",
		Summary:     "Record one decision on up to 100 findings",
		Description: "The same decision of an axis for each of 1 to 100 findings, each once, of one project or of several, as a single decision's rules say " +
			"(422 decision.invalid; more than 100 is 422 decision.too-many). Before anything is recorded, the person's access to every project the items name " +
			"is checked: a project they cannot read, or that does not exist, makes its items not-found, and a project they may read and not decide in " +
			"answers the whole request 403 and records nothing. Each item is then recorded on its own, following the decision it names in follows, " +
			"and the answer says what became of each in the items' order: recorded, conflict (with the decision that holds the axis), archived, merged (the finding was merged into another, which takes the decision instead) or not-found. " +
			"Every decision recorded carries the batch's id. A field the document does not list, in the body or in an item, is refused: 422 decision.invalid.",
		Tags: []string{"findings"},
		// The rules are the platform's and answer in their own words, as decision.invalid and decision.too-many: Huma's check of the
		// body would answer the same refusals in its own, so the body's schema documents them and the code holds them.
		SkipValidateBody: true,
		Responses:        map[string]*huma.Response{"default": failure},
	}, authz.DecisionsWrite, func(ctx context.Context, in *batchInput) (*batchOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		if refused := onlyTheDocumentsFields(in.RawBody, &DecisionBatch{}); refused != nil {
			return nil, refused
		}
		result, err := RecordBatch(ctx, s, checker, person, in.Body, clock())
		if err != nil {
			return nil, err
		}
		return &batchOutput{Body: result}, nil
	})
}

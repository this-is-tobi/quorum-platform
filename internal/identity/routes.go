package identity

import (
	"context"
	"errors"
	"net/http"
	"strconv"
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
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// The states of a proposal, as match_proposals keeps them.
const (
	statePending    = "pending"
	stateConfirmed  = "confirmed"
	stateSplit      = "split"
	stateSuperseded = "superseded"
)

// Decider is who answered a proposal, as who made a decision is.
type Decider = triage.Decider

// FindingRef is one side of a proposal, as the person who answers it needs to see it: where the finding is and what its last
// occurrence says.
type FindingRef struct {
	Number   int    `json:"number" doc:"The finding's number in its project."`
	File     string `json:"file" doc:"The file it is in."`
	Line     int    `json:"line" doc:"The line of its last occurrence, as the run that found it last wrote it."`
	Summary  string `json:"summary" doc:"What its last occurrence claims, as the result's text."`
	Evidence string `json:"evidence,omitempty" doc:"The rows of the diff that its last occurrence quotes, as the result's text."`
	LastRun  int    `json:"lastRun" doc:"The last run that found it."`
}

// Proposal is a question the platform asks of a person: that a finding a run made may be the same as an older one, which an
// edit of the code moved.
type Proposal struct {
	ID        uuid.UUID  `json:"id" format:"uuid" doc:"The proposal's id, which the routes that answer it name."`
	Finding   FindingRef `json:"finding" doc:"The new finding: the one a run made, which may be the older one."`
	Candidate FindingRef `json:"candidate" doc:"The older finding the new one may be: the one of its profile, file, category and function that was seen most recently, of those the run did not find."`
	Profile   string     `json:"profile" doc:"The profile of both findings."`
	Category  string     `json:"category" doc:"The category of both findings."`
	Function  string     `json:"function" doc:"The function both findings are in."`
	State     string     `json:"state" enum:"pending,confirmed,split,superseded" doc:"pending until a person answers: confirmed, when they said the two are one finding, or split, when they said they are two. superseded when its candidate was merged into another finding and the proposal could not be pointed at that finding instead: its new finding is that finding itself, or a person answered the pair already. A proposal that could be pointed at it stays pending, and names it."`
	Run       int        `json:"run" doc:"The number of the run whose read made the new finding."`
	DecidedBy *Decider   `json:"decidedBy,omitempty" doc:"The person who answered it. Absent while it waits, and for a proposal that was superseded."`
	DecidedAt *time.Time `json:"decidedAt,omitempty" doc:"When they did."`
}

// Proposals are the proposals a finding is on either side of, the oldest first.
type Proposals struct {
	Proposals []Proposal `json:"proposals" nullable:"false" doc:"The proposals of the finding, those that wait and those that were answered, the oldest first."`
}

// AnswerInput is what a person answers a proposal with, beside the answer the route names.
type AnswerInput struct {
	ElapsedMs *int64 `json:"elapsedMs,omitempty" doc:"How long the person took, from the finding's page loading to the answer, in milliseconds. Kept from 0 to 86,400,000."`
}

type listInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Finding int32  `path:"finding" minimum:"1" doc:"The finding's number in the project, on either side of the proposals."`
}

type listOutput struct{ Body Proposals }

type answerInput struct {
	Project  string `path:"project" doc:"The project's slug."`
	Finding  int32  `path:"finding" minimum:"1" doc:"The finding's number in the project, on either side of the proposal."`
	Proposal string `path:"proposal" format:"uuid" doc:"The proposal's id, as the finding's page or its proposals name it."`
	Body     AnswerInput
}

type answerOutput struct{ Body Proposal }

// proposalNotFound is the answer for a proposal that is none of the finding's: it has no such id, or it is about two other findings.
func proposalNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "proposal.not-found", "No proposal of this id for this finding.")
}

// proposalDecided is the answer for a proposal a person answered already, whichever answer it was.
func proposalDecided() *problem.Problem {
	return problem.New(http.StatusConflict, "proposal.decided", "The proposal was confirmed or split already.")
}

// proposalMerged is the answer for a proposal whose findings are no more two that may be one: one of them was merged into another.
func proposalMerged() *problem.Problem {
	return problem.New(http.StatusConflict, "proposal.merged", "One of the two findings was merged into another since.")
}

func proposalOf(r db.FindingProposalsRow) Proposal {
	p := Proposal{
		ID: r.ID, State: r.State, Run: int(r.Run), Profile: r.Profile, Category: r.Category, Function: deref(r.Function),
		Finding:   FindingRef{Number: int(r.FindingNumber), File: r.FindingFile, Line: lineOf(r.FindingLine), Summary: r.FindingSummary, Evidence: deref(r.FindingEvidence), LastRun: int(r.FindingLastRun)},
		Candidate: FindingRef{Number: int(r.CandidateNumber), File: r.CandidateFile, Line: lineOf(r.CandidateLine), Summary: r.CandidateSummary, Evidence: deref(r.CandidateEvidence), LastRun: int(r.CandidateLastRun)},
	}
	if r.DecidedAt != nil {
		p.DecidedAt = r.DecidedAt
		p.DecidedBy = &Decider{Name: r.Decider}
	}
	return p
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func lineOf(n *int32) int {
	if n == nil {
		return 0
	}
	return int(*n)
}

// answer is a person's answer to a proposal, in one transaction: confirmed, which merges the new finding into the older, or
// split, which keeps them two for good. It reads that the project is not archived, its row held for share until the
// transaction ends, as a decision does, and that the proposal is one of the finding's.
//
// A confirm holds both findings, in the order of their ids so that two confirms that share one never wait for each other, and
// then answers the proposal if it still waits: another answer that committed first leaves it decided, which is 409
// proposal.decided, or superseded, which is 409 proposal.merged, as is a proposal that names a finding that was merged since the
// route read it: a confirm of another proposal made its candidate an alias, and pointed this one at the finding it was merged into.
// The new finding becomes an alias of the older: it is merged into it, the aliases it had are the older's from now on, the older
// takes on its last run, its last seen and the runs that found it, and the proposals that wait with the new finding as their
// candidate name the older finding instead, or are superseded where they cannot. No occurrence and no decision moves, since the
// app's role cannot update them. A split answers the proposal and nothing else. The audit trail holds either answer, on the new
// finding whichever side the route named, with the older as the other.
func answer(ctx context.Context, s *store.Store, person authn.Principal, project string, number int32, id uuid.UUID, state string, in AnswerInput, now time.Time) (Proposal, error) {
	var out Proposal
	err := s.WithOrg(ctx, func(q *db.Queries) error {
		projectID, err := q.ProjectIDBySlug(ctx, project)
		if errors.Is(err, store.ErrNoRows) {
			return authz.ProjectNotFound()
		} else if err != nil {
			return err
		}
		if archived, err := archive.IsArchived(ctx, q, projectID); err != nil {
			return err
		} else if archived {
			return archive.Problem(project)
		}
		finding, err := q.FindingIDByNumber(ctx, db.FindingIDByNumberParams{ProjectID: projectID, Number: number})
		if errors.Is(err, store.ErrNoRows) {
			return triage.FindingNotFound()
		} else if err != nil {
			return err
		}
		named, err := q.FindingProposals(ctx, db.FindingProposalsParams{ProjectID: projectID, Finding: finding, Proposal: &id})
		if err != nil {
			return err
		}
		if len(named) == 0 {
			return proposalNotFound()
		}
		proposal := named[0]

		var merged map[uuid.UUID]bool
		if state == stateConfirmed {
			held, err := q.LockFindingPair(ctx, db.LockFindingPairParams{First: proposal.FindingID, Second: proposal.CandidateID})
			if err != nil {
				return err
			}
			merged = make(map[uuid.UUID]bool, len(held))
			for _, f := range held {
				merged[f.ID] = f.MergedInto != nil
			}
		}

		at := store.Timestamp(now)
		_, err = q.DecideProposal(ctx, db.DecideProposalParams{
			ID: id, State: state, DecidedBy: person.ID, DecidedAt: at, DecisionMs: triage.Elapsed(in.ElapsedMs),
		})
		if errors.Is(err, store.ErrNoRows) {
			// Another answer decided it between the read and the update, or a confirm of another proposal made its candidate an alias.
			current, err := q.ProposalState(ctx, id)
			if err != nil {
				return err
			}
			if current == stateSuperseded {
				return proposalMerged()
			}
			return proposalDecided()
		} else if err != nil {
			return err
		}

		if state == stateConfirmed {
			// The proposal was read before the findings were held, and a confirm of another proposal may have committed between the two:
			// the proposal then names the finding its candidate was merged into, and this confirm, which read the candidate, would merge
			// into an alias. It is refused, with nothing written, and the person who asked reads the proposal again.
			if merged[proposal.FindingID] || merged[proposal.CandidateID] {
				return proposalMerged()
			}
			if err := merge(ctx, q, proposal.FindingID, proposal.CandidateID, at); err != nil {
				return err
			}
		}

		answered, err := q.FindingProposals(ctx, db.FindingProposalsParams{ProjectID: projectID, Finding: finding, Proposal: &id})
		if err != nil {
			return err
		}
		if len(answered) == 0 {
			// The proposal was read from this finding's page, and a confirm of another proposal pointed it at another finding between the
			// read and the update: this finding is on neither side of it now. The answer is refused, with nothing written.
			return proposalMerged()
		}
		out = proposalOf(answered[0])
		action := audit.MatchSplit
		if state == stateConfirmed {
			action = audit.MatchConfirmed
		}
		return audit.Append(ctx, q, at, audit.Entry{
			Actor: person.Actor(), Action: action, ObjectType: audit.ObjectFinding, ObjectID: strconv.Itoa(out.Finding.Number), Project: projectID,
			Detail: map[string]any{"finding": out.Finding.Number, "other": out.Candidate.Number},
		})
	})
	return out, err
}

// merge makes the alias a finding the canonical one answers for, as a confirm does. The canonical takes on what the alias
// answered for first, since the alias's own last run, last seen and runs are restored when it is merged. The proposals that wait with
// the alias as their candidate name the canonical finding from then on, since what the new finding may be is what the alias was, and
// those that cannot (their new finding is the canonical itself, or its pair with it was answered) are superseded.
func merge(ctx context.Context, q *db.Queries, alias, canonical uuid.UUID, at time.Time) error {
	if err := q.AbsorbFinding(ctx, db.AbsorbFindingParams{Alias: alias, Canonical: canonical}); err != nil {
		return err
	}
	if err := q.MergeFinding(ctx, db.MergeFindingParams{Alias: alias, Canonical: canonical, MergedAt: at}); err != nil {
		return err
	}
	if err := q.RepointAliases(ctx, db.RepointAliasesParams{Alias: alias, Canonical: canonical}); err != nil {
		return err
	}
	if err := q.RepointProposals(ctx, db.RepointProposalsParams{Alias: alias, Canonical: canonical}); err != nil {
		return err
	}
	return q.SupersedeProposals(ctx, alias)
}

// idOf reads the id a route's path names, which the schema holds to the shape of one.
func idOf(text string) (uuid.UUID, error) {
	id, err := uuid.Parse(text)
	if err != nil {
		return uuid.Nil, proposalNotFound()
	}
	return id, nil
}

// Register adds the routes of a finding's proposals: reading them needs findings.read, and answering one needs decisions.write.
// clock is the time an answer is dated by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-proposals",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/findings/{finding}/proposals",
		Summary:     "The proposals of a finding: the questions whether it is the same as another",
		Description: "The proposals in which the finding is on either side, those that wait and those a person answered, the oldest first. " +
			"A proposal says that a finding a run made may be an older one, which an edit of the code moved: the new finding is its `finding` " +
			"and the older its `candidate`. Nothing merges until a person confirms it.",
		Tags: []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *listInput) (*listOutput, error) {
		out := Proposals{Proposals: []Proposal{}}
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			projectID, err := q.ProjectIDBySlug(ctx, in.Project)
			if errors.Is(err, store.ErrNoRows) {
				return authz.ProjectNotFound()
			} else if err != nil {
				return err
			}
			finding, err := q.FindingIDByNumber(ctx, db.FindingIDByNumberParams{ProjectID: projectID, Number: in.Finding})
			if errors.Is(err, store.ErrNoRows) {
				return triage.FindingNotFound()
			} else if err != nil {
				return err
			}
			rows, err := q.FindingProposals(ctx, db.FindingProposalsParams{ProjectID: projectID, Finding: finding})
			if err != nil {
				return err
			}
			for _, r := range rows {
				out.Proposals = append(out.Proposals, proposalOf(r))
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &listOutput{Body: out}, nil
	})

	answering := func(verb, summary, description, state string) {
		api.Register(a, reg, huma.Operation{
			OperationID: verb + "-proposal",
			Method:      http.MethodPost,
			Path:        "/v1/projects/{project}/findings/{finding}/proposals/{proposal}/" + verb,
			Summary:     summary,
			Description: description + " A proposal that was answered is 409 proposal.decided, one of whose findings was merged into another " +
				"since is 409 proposal.merged, and a project that is archived takes no answer: 409 project.archived.",
			Tags: []string{"findings"},
		}, authz.DecisionsWrite, func(ctx context.Context, in *answerInput) (*answerOutput, error) {
			person, err := authn.Require(ctx)
			if err != nil {
				return nil, err
			}
			id, err := idOf(in.Proposal)
			if err != nil {
				return nil, err
			}
			proposal, err := answer(ctx, s, person, in.Project, in.Finding, id, state, in.Body, clock())
			if err != nil {
				return nil, err
			}
			return &answerOutput{Body: proposal}, nil
		})
	}
	answering("confirm", "Confirm that a finding is the same as an older one",
		"The new finding becomes an alias of the older: the older finding answers for both, with the runs and the decisions of the older "+
			"finding and the runs of the alias, and the alias leaves every list and count. No occurrence and no decision is rewritten. "+
			"The answer is the proposal, confirmed.", stateConfirmed)
	answering("split", "Say that a finding is not the same as an older one",
		"The two stay two findings, and the pair is never proposed again. The answer is the proposal, split.", stateSplit)
}

// Package labels serves the findings of a project to people who say whether each claim is true before they are shown what the
// panel said of it, so that what they say measures the panel. An answer is no decision: it moves nothing of the finding, and each
// person is shown their own alone.
package labels

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// The stages of an answer. Only the first is blind.
const (
	Blind   = "blind"
	Revised = "revised"
)

// LabelPlace is a place of the related code, which the voters were shown too.
type LabelPlace struct {
	File  string `json:"file" doc:"The file it is in."`
	Start int    `json:"start" doc:"Its first line."`
	End   int    `json:"end" doc:"Its last line."`
	Kind  string `json:"kind" enum:"definition,caller" doc:"What it is of the name: its definition, or a caller of it."`
	Name  string `json:"name" doc:"The name in the cited code that led to it."`
	Cut   bool   `json:"cut,omitempty" doc:"Whether it was cut to fit."`
}

// LabelItem is a finding as a person is sent it before they answer: its claim and the code it cites. A field added here is one that
// tells nothing of what the panel or a person said.
type LabelItem struct {
	Finding     uuid.UUID            `json:"finding" format:"uuid" doc:"The finding's id, which after names to go past it. Its number is not here, since the number opens its page."`
	Occurrence  uuid.UUID            `json:"occurrence" format:"uuid" doc:"The id of the claim that is shown, which the answer names."`
	Profile     string               `json:"profile" doc:"The profile that found it."`
	Category    string               `json:"category" doc:"Its category."`
	Rule        string               `json:"rule,omitempty" doc:"The rule it was found under, when one."`
	Claim       string               `json:"claim" doc:"What the finding claims, as the result's text."`
	File        string               `json:"file" doc:"The file it is in."`
	Line        *int                 `json:"line,omitempty" doc:"The line, as the run wrote it: 0 for a finding of the whole file."`
	Evidence    string               `json:"evidence,omitempty" doc:"The rows of the diff that the finding quotes, as the result's text."`
	CitedRow    *int                 `json:"citedRow,omitempty" doc:"The row of the evidence that the line is."`
	RelatedCode []LabelPlace         `json:"relatedCode" nullable:"false" doc:"The places of the related code. Empty when the run read none."`
	Commit      string               `json:"commit,omitempty" doc:"The commit whose files the review read, when its source names one."`
	Link        *findings.SourceLink `json:"link,omitempty" doc:"Where the file is on the forge of the CI job that submitted the run. Absent for any other run."`
}

// LabelQueue is what a person has still to answer of a project's findings.
type LabelQueue struct {
	Item        *LabelItem `json:"item,omitempty" doc:"The next finding. Absent when none is left."`
	Answered    int        `json:"answered" doc:"How many findings of the project the person answered."`
	Left        int        `json:"left" doc:"How many are left for them, the next among them."`
	PublicViews int        `json:"publicViews" doc:"How many findings are left out because the last run that found them is a public view, which withholds what was discarded."`
}

// LabelVerdict is what the panel said of the claim the person answered.
type LabelVerdict struct {
	List  string          `json:"list" enum:"kept,discarded,unreviewed" doc:"The list the run holds it in."`
	Level string          `json:"level,omitempty" enum:"high,medium,low" doc:"The confidence of a kept finding."`
	Votes []findings.Vote `json:"votes" nullable:"false" doc:"The votes, in the order the result lists the lenses."`
}

// LabelAnswer is an answer as it is kept, and the verdict it was given without.
type LabelAnswer struct {
	Number  int          `json:"number" doc:"The finding's number in the project, which its page is opened by."`
	Stage   string       `json:"stage" enum:"blind,revised" doc:"Whether it is the first answer or the one after the verdict."`
	Answer  string       `json:"answer" enum:"true,false,not-exploitable,unsure" doc:"What the person answered."`
	Verdict LabelVerdict `json:"verdict" doc:"What the panel said of the claim."`

	// Run, Judgement and JudgementDecision are what a person who records their answer as the judgement is shown and sends: the run
	// whose claim they read, what holds the judgement now, and the decision theirs follows.
	Run               int                   `json:"run" doc:"The number of the run whose claim the person read."`
	Judgement         triage.JudgementState `json:"judgement" doc:"What holds the finding's judgement now, which no answer changes."`
	JudgementDecision *uuid.UUID            `json:"judgementDecision,omitempty" format:"uuid" doc:"The id of the decision that holds the judgement, which the next one names in follows. Absent while none was made."`
}

func answeredAlready() *problem.Problem {
	return problem.New(http.StatusConflict, "label.answered", "You answered this finding already.")
}

func blindFirst() *problem.Problem {
	return problem.New(http.StatusConflict, "label.blind-first", "Answer it blind first.")
}

func seenAlready() *problem.Problem {
	return problem.New(http.StatusConflict, "label.seen", "You decided on this finding already, so your answer would not be blind.")
}

func projectOf(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, error) {
	id, err := q.ProjectIDBySlug(ctx, slug)
	if errors.Is(err, store.ErrNoRows) {
		return uuid.Nil, authz.ProjectNotFound()
	}
	return id, err
}

// next is the queue of a person in a project, from the finding after the one named.
func next(ctx context.Context, q *db.Queries, person authn.Principal, project string, after *uuid.UUID) (LabelQueue, error) {
	id, err := projectOf(ctx, q, project)
	if err != nil {
		return LabelQueue{}, err
	}
	waiting, err := q.LabelQueue(ctx, db.LabelQueueParams{Project: id, Person: person.ID, After: after})
	if err != nil {
		return LabelQueue{}, err
	}
	out := LabelQueue{Answered: int(waiting.Answered), Left: int(waiting.Remaining), PublicViews: int(waiting.PublicViews)}
	if waiting.Next == uuid.Nil {
		return out, nil
	}
	row, err := q.LabelItem(ctx, waiting.Next)
	if err != nil {
		return LabelQueue{}, err
	}
	out.Item, err = itemOf(row)
	return out, err
}

func itemOf(row db.LabelItemRow) (*LabelItem, error) {
	source := findings.RunSource{Provenance: row.Provenance, Claims: row.Claims, Kind: row.SourceKind, Head: row.Head, PathsCommit: row.SourceCommit}
	item := &LabelItem{
		Finding: row.Finding, Occurrence: row.Occurrence, Profile: row.Profile, Category: row.Category, Rule: deref(row.Rule), Claim: row.Summary,
		File: row.File, Line: intOf(row.Line), Evidence: deref(row.Evidence), CitedRow: intOf(row.EvidenceRow), Commit: source.Commit(),
	}
	if err := json.Unmarshal(row.RelatedCode, &item.RelatedCode); err != nil {
		return nil, err
	}
	var err error
	item.Link, err = source.Link()
	return item, err
}

// given is an answer as the person gave it: of the claim they were shown, at a stage.
type given struct {
	occurrence    uuid.UUID
	stage, answer string
	elapsedMs     *int64
}

// record keeps a person's answer, in the transaction q belongs to, and answers with the verdict it was given without. The answer is
// of the claim they read, whatever a later run says of the finding, and of the finding that claim's was merged into since, if it
// was. Of two at once, the unique key keeps one.
func record(ctx context.Context, q *db.Queries, person authn.Principal, project string, in given, now time.Time) (LabelAnswer, error) {
	id, err := projectOf(ctx, q, project)
	if err != nil {
		return LabelAnswer{}, err
	}
	if archived, err := archive.IsArchived(ctx, q, id); err != nil {
		return LabelAnswer{}, err
	} else if archived {
		return LabelAnswer{}, archive.Problem(project)
	}
	read, err := claimOf(ctx, q, id, in.occurrence)
	if err != nil {
		return LabelAnswer{}, err
	}
	first, err := q.BlindAnswer(ctx, db.BlindAnswerParams{Person: person.ID, Finding: read.Finding})
	if err != nil && !errors.Is(err, store.ErrNoRows) {
		return LabelAnswer{}, err
	}
	answered := err == nil

	of := read.Finding
	switch {
	case in.stage == Blind && answered:
		return LabelAnswer{}, answeredAlready()
	case in.stage == Blind:
		if decided, err := q.PersonDecided(ctx, db.PersonDecidedParams{Person: person.ID, Finding: read.Finding}); err != nil {
			return LabelAnswer{}, err
		} else if decided {
			return LabelAnswer{}, seenAlready()
		}
	case !answered:
		return LabelAnswer{}, blindFirst()
	default:
		// The revision is of what the first answer was of.
		of = first.FindingID
		if read, err = claimOf(ctx, q, id, first.OccurrenceID); err != nil {
			return LabelAnswer{}, err
		}
	}
	_, err = q.InsertLabelAnswer(ctx, db.InsertLabelAnswerParams{
		FindingID: of, OccurrenceID: read.ID, PersonID: person.ID, Stage: in.stage, Answer: in.answer,
		AnswerMs: triage.Elapsed(in.elapsedMs), CreatedAt: store.Timestamp(now),
	})
	if errors.Is(err, store.ErrNoRows) {
		return LabelAnswer{}, answeredAlready()
	} else if err != nil {
		return LabelAnswer{}, err
	}

	number := int(read.Number)
	out := LabelAnswer{Number: number, Stage: in.stage, Answer: in.answer, Run: int(read.Run)}
	if out.Verdict, err = verdictOf(ctx, q, read); err != nil {
		return LabelAnswer{}, err
	}
	if out.Judgement, out.JudgementDecision, err = judgementOf(ctx, q, read.Finding, now); err != nil {
		return LabelAnswer{}, err
	}
	return out, audit.Append(ctx, q, now, audit.Entry{
		Actor: person.Actor(), Action: audit.LabelAnswered, ObjectType: audit.ObjectFinding, ObjectID: strconv.Itoa(number), Project: id,
		Detail: map[string]any{"finding": number, "stage": in.stage},
	})
}

// claimOf is the claim an answer names, of a run of the project whose result is whole.
func claimOf(ctx context.Context, q *db.Queries, project, occurrence uuid.UUID) (db.LabelledOccurrenceRow, error) {
	row, err := q.LabelledOccurrence(ctx, db.LabelledOccurrenceParams{Project: project, Occurrence: occurrence})
	if errors.Is(err, store.ErrNoRows) {
		return row, triage.FindingNotFound()
	}
	return row, err
}

func verdictOf(ctx context.Context, q *db.Queries, claim db.LabelledOccurrenceRow) (LabelVerdict, error) {
	stored, err := q.OccurrenceVotes(ctx, claim.ID)
	if err != nil {
		return LabelVerdict{}, err
	}
	votes, err := findings.VotesOf(stored)
	return LabelVerdict{List: claim.List, Level: deref(claim.Confidence), Votes: votes}, err
}

// judgementOf is what holds a finding's judgement now, and the decision that does, none while none was made.
func judgementOf(ctx context.Context, q *db.Queries, finding uuid.UUID, now time.Time) (triage.JudgementState, *uuid.UUID, error) {
	held, err := q.CurrentDecision(ctx, db.CurrentDecisionParams{FindingID: finding, Axis: triage.AxisJudgement})
	if errors.Is(err, store.ErrNoRows) {
		return triage.JudgementState{Value: triage.Undecided}, nil, nil
	} else if err != nil {
		return triage.JudgementState{}, nil, err
	}
	state, err := triage.JudgementOf(held.Value, held.Reason, held.Locations, held.ExpiresAt, held.ExpiresAt != nil && !now.Before(*held.ExpiresAt))
	return state, &held.ID, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func intOf(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

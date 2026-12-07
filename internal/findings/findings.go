// Package findings serves the queue and the finding's page: the findings of a project as their last occurrence
// says, the judgement and the lifecycle that people decided, the filter the queue is read through, and for one
// finding its last occurrence whole, its decisions and its history across runs.
//
// What a finding is, and what its history says, is the platform's reading of its runs (package ingest); what
// people decided of it is package triage's. This package puts them side by side, and answers for each row what
// is shown of its votes, which are read from the lenses of the finding's own profile.
package findings

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// kindUnknown is the kind of a failure of a vote that has an error and no failure: quorum's own word for one it
// cannot name.
const kindUnknown = "unknown"

// FailedVote is a vote that gave no answer, and why.
type FailedVote struct {
	Lens   string `json:"lens" doc:"The lens whose vote failed."`
	Status *int   `json:"status,omitempty" doc:"The HTTP status the provider answered, for a failure that has one."`
	Kind   string `json:"kind" doc:"quorum's word for the failure: http, timeout, no-answer and the others the result's schema lists."`
}

// Votes is what a row says of the panel's votes on its finding, read from the lenses of the finding's own profile.
type Votes struct {
	Kept    int          `json:"kept" doc:"The votes that kept the finding."`
	Total   int          `json:"total" doc:"The votes the panel cast."`
	Dissent []string     `json:"dissent" nullable:"false" doc:"For a kept finding, the lenses that rejected it, in the order the result lists them. Empty for any other."`
	Failed  []FailedVote `json:"failed" nullable:"false" doc:"The votes that gave no answer, with why."`
}

// ProjectRef names a project beside what is counted of it: its slug, which routes and filters name it by, and the
// name people read. It is declared here so that the aggregates, which count across projects, import it and this
// package never imports them.
type ProjectRef struct {
	Slug string `json:"slug" doc:"The project's slug."`
	Name string `json:"name" doc:"The name people read, as the admin who added the project wrote it."`
}

// FindingRow is a finding as the queue shows it: its last occurrence, and what people decided of it.
type FindingRow struct {
	Number    int                   `json:"number" doc:"The finding's number in its project."`
	Profile   string                `json:"profile" doc:"The profile that found it."`
	Level     string                `json:"level,omitempty" enum:"high,medium,low" doc:"The confidence of a kept finding. Empty for an unreviewed or a discarded one."`
	List      string                `json:"list" enum:"kept,discarded,unreviewed" doc:"The list the last run that found it holds it in."`
	Votes     Votes                 `json:"votes" doc:"The panel's votes on it."`
	Judgement triage.JudgementState `json:"judgement" doc:"What holds its judgement now."`
	Lifecycle string                `json:"lifecycle" enum:"open,resolved" doc:"open until a person resolves it."`
	// JudgementDecision, LifecycleDecision and Run are what a decision made from the row sends: as follows, for
	// the axis it decides, and as run.
	JudgementDecision *uuid.UUID `json:"judgementDecision,omitempty" format:"uuid" doc:"The id of the decision that holds its judgement, which the next decision of that axis names in follows. Absent while none was made. An expired not exploitable judgement still has it."`
	LifecycleDecision *uuid.UUID `json:"lifecycleDecision,omitempty" format:"uuid" doc:"The id of the decision that holds its lifecycle, which the next decision of that axis names in follows. Absent while none was made."`
	Run               int        `json:"run" doc:"The number of the run whose occurrence the row shows, the last run that found the finding: what a decision made from the row sends as run."`
	File              string     `json:"file" doc:"The file it is in."`
	Line              int        `json:"line" doc:"The line of it, as the last run that found it wrote it."`
	Rule              string     `json:"rule,omitempty" doc:"The rule it was found under, when one."`
	Summary           string     `json:"summary" doc:"What the finding claims, as the result's text."`
}

// LastRun is the latest run that was read, which the queue says it shows.
type LastRun struct {
	Number int    `json:"number" doc:"The run's number in its project."`
	Head   string `json:"head,omitempty" doc:"The commit its review's diff ended at, when its source names one."`
	View   string `json:"view" enum:"full,public" doc:"A full result or a public view."`
}

// Queue is the findings the filter keeps, in the order a person reads them, a page at a time.
type Queue struct {
	Rows            []FindingRow `json:"rows" nullable:"false" doc:"The page's findings, by level and then the most recently seen first."`
	Shown           int          `json:"shown" doc:"How many findings the filter shows, over every page."`
	Total           int          `json:"total" doc:"How many findings the project holds."`
	DiscardedHidden int          `json:"discardedHidden" doc:"How many discarded findings the list the filter asks for hides: those the rest of the filter keeps."`
	LastRun         *LastRun     `json:"lastRun,omitempty" doc:"The latest run that was read. Absent while none was."`
	Next            string       `json:"next,omitempty" doc:"The cursor that reads the next page. Absent on the last."`
}

// Failure is why a vote gave no answer, as quorum writes it.
type Failure struct {
	Kind     string `json:"kind" doc:"quorum's word for the failure."`
	Status   *int   `json:"status,omitempty" doc:"The HTTP status the provider answered, for a failure that has one."`
	NoAnswer string `json:"noAnswer,omitempty" enum:"reply,thinking,window,empty" doc:"For a vote that got no answer, what the reply held instead."`
}

// Vote is one lens's vote on an occurrence.
type Vote struct {
	Lens              string   `json:"lens" doc:"The lens that voted."`
	Keep              bool     `json:"keep" doc:"Whether it kept the finding. A vote that gave no answer rejects."`
	Reasoning         string   `json:"reasoning,omitempty" doc:"Why, as the voter wrote it: a full result's, and a public view holds none."`
	Error             string   `json:"error,omitempty" doc:"The error of a vote that gave no answer."`
	Failure           *Failure `json:"failure,omitempty" doc:"Why a vote gave no answer."`
	RelatedCode       *int     `json:"relatedCode,omitempty" doc:"The index of the related-code excerpt the vote was shown."`
	QuotesRelatedCode *bool    `json:"quotesRelatedCode,omitempty" doc:"Whether the vote quotes related code."`
}

// RunInfo is the run an occurrence is of, and what its result says that the occurrence's page needs.
type RunInfo struct {
	Number      int            `json:"number" doc:"The run's number in the project."`
	Head        string         `json:"head,omitempty" doc:"The commit its review's diff ended at, when its source names one."`
	View        string         `json:"view" enum:"full,public" doc:"A full result or a public view."`
	FailOn      string         `json:"failOn,omitempty" doc:"The level at which the finding's profile fails a run, as the result's meta states it: none for an advisory profile."`
	RelatedCode map[string]any `json:"relatedCode,omitempty" doc:"The run's meta.relatedCode, as it was stored: what related code was read and how much of it was given."`
}

// Occurrence is a finding's last occurrence as it was stored.
type Occurrence struct {
	Run          RunInfo        `json:"run" doc:"The run it is of."`
	ID           string         `json:"id,omitempty" doc:"The verdict's id in its result."`
	List         string         `json:"list" enum:"kept,discarded,unreviewed" doc:"The list the run holds it in."`
	Line         *int           `json:"line,omitempty" doc:"The line, as the run wrote it."`
	CitedLine    *int           `json:"citedLine,omitempty" doc:"The line the verdict cited before it moved to its quote."`
	Category     string         `json:"category,omitempty" doc:"The category, as the run wrote it."`
	Rule         string         `json:"rule,omitempty" doc:"The rule it was found under, when one."`
	Summary      string         `json:"summary" doc:"What the finding claims, as the result's text."`
	Evidence     string         `json:"evidence,omitempty" doc:"The rows of the diff that the finding quotes, as the result's text."`
	EvidenceRow  *int           `json:"evidenceRow,omitempty" doc:"The row of the evidence that the line is."`
	QuoteMatched *bool          `json:"quoteMatched,omitempty" doc:"Whether the quote matched the line it cites."`
	FoundBy      map[string]any `json:"foundBy,omitempty" doc:"Who found it: a model, or a scanner and its rule."`
	TestCoverage string         `json:"testCoverage,omitempty" doc:"What the tests cover of the cited line, when it was measured."`
	KeptVotes    *int           `json:"keptVotes,omitempty" doc:"The votes that kept it."`
	TotalVotes   *int           `json:"totalVotes,omitempty" doc:"The votes the panel cast."`
	Confidence   string         `json:"confidence,omitempty" doc:"The confidence of a kept finding."`
	RelatedCode  map[string]any `json:"relatedCode,omitempty" doc:"The related code the voters were shown, as the result wrote it."`
	Function     string         `json:"function,omitempty" doc:"The function it is in, as the run named it."`
	Votes        []Vote         `json:"votes" nullable:"false" doc:"The votes, in the order the result lists the lenses."`
}

// FindingPage is a finding whole: what it is, its last occurrence, what people decided and its history.
type FindingPage struct {
	Number      int                   `json:"number" doc:"The finding's number in its project."`
	Profile     string                `json:"profile" doc:"The profile that found it."`
	Category    string                `json:"category" doc:"Its category, as the verdict that made it wrote it."`
	Fingerprint string                `json:"fingerprint" doc:"What names it across runs and branches."`
	Function    string                `json:"function,omitempty" doc:"The latest function a verdict named."`
	FirstRun    int                   `json:"firstRun" doc:"The first run that found it."`
	LastRun     int                   `json:"lastRun" doc:"The last run that found it."`
	Runs        int                   `json:"runs" doc:"How many runs found it."`
	Occurrence  Occurrence            `json:"occurrence" doc:"Its last occurrence."`
	Judgement   triage.JudgementState `json:"judgement" doc:"What holds its judgement now."`
	Lifecycle   string                `json:"lifecycle" enum:"open,resolved" doc:"open until a person resolves it."`
	Decisions   []triage.Decision     `json:"decisions" nullable:"false" doc:"Every decision of it, the newest first."`
	History     []ingest.HistoryItem  `json:"history" nullable:"false" doc:"What each run that ran its profile says of it, in the order of the runs."`
}

type queueInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Q       string `query:"q" maxLength:"500" doc:"The filter line as the person typed it: status:open  judgement:undecided  profile:all, and the words status, judgement, profile, list, file, level, run, new and age, with free text. An unknown word is 422 filter.unknown."`
	Cursor  string `query:"cursor" maxLength:"200" doc:"The next of a page before, as that page gave it."`
	Limit   int32  `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"How many findings a page holds."`
}

type queueOutput struct{ Body Queue }

type pageInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Finding int32  `path:"finding" minimum:"1" doc:"The finding's number in the project."`
}

type pageOutput struct{ Body FindingPage }

// ranks are the number of kinds of row the queue orders by: the three levels, the unreviewed and the discarded.
const ranks = 5

// The times a cursor may name, which are the times a result is received at: from 1970, as microseconds, to the
// last second of the year 9999. A time past either is one the database may not keep, and no page gave it.
var (
	earliestSeen = time.UnixMicro(0).UTC()
	latestSeen   = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
)

// cursor is the place in the queue after which a page begins: the last row of the page before, by the three
// things the queue is ordered by.
type cursor struct {
	rank   int32
	seen   time.Time
	number int32
}

func (c cursor) String() string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%d:%d", c.rank, c.seen.UnixMicro(), c.number)))
}

func notACursor() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "request.invalid", "The request is not valid: cursor: it is not one this platform gave.")
}

// parseCursor reads a cursor a page gave, and refuses anything else.
func parseCursor(text string) (*cursor, error) {
	if text == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(text)
	parts := strings.Split(string(raw), ":")
	if err != nil || len(parts) != 3 {
		return nil, notACursor()
	}
	rank, errRank := strconv.ParseInt(parts[0], 10, 32)
	micros, errSeen := strconv.ParseInt(parts[1], 10, 64)
	number, errNumber := strconv.ParseInt(parts[2], 10, 32)
	if errRank != nil || errSeen != nil || errNumber != nil || rank < 0 || rank >= ranks || number < 1 ||
		micros < earliestSeen.UnixMicro() || micros > latestSeen.UnixMicro() {
		return nil, notACursor()
	}
	return &cursor{rank: int32(rank), seen: time.UnixMicro(micros).UTC(), number: int32(number)}, nil
}

// storedVote is a vote as the queue's row holds it, which the row reads for its tally.
type storedVote struct {
	Lens    string   `json:"lens"`
	Keep    bool     `json:"keep"`
	Error   *string  `json:"error"`
	Failure *Failure `json:"failure"`
}

// votesOf tallies the votes of a row: the votes kept and cast, the lenses of a kept finding that rejected it, and
// the votes that gave no answer, each with the kind of its failure. A vote that has an error and no failure gave
// no answer either, and its kind is unknown.
func votesOf(kept, total *int32, list string, raw []byte) (Votes, error) {
	votes := Votes{Dissent: []string{}, Failed: []FailedVote{}}
	if kept != nil {
		votes.Kept = int(*kept)
	}
	if total != nil {
		votes.Total = int(*total)
	}
	var stored []storedVote
	if err := json.Unmarshal(raw, &stored); err != nil {
		return Votes{}, err
	}
	for _, v := range stored {
		switch {
		case v.Failure != nil:
			votes.Failed = append(votes.Failed, FailedVote{Lens: v.Lens, Status: v.Failure.Status, Kind: v.Failure.Kind})
		case v.Error != nil:
			votes.Failed = append(votes.Failed, FailedVote{Lens: v.Lens, Kind: kindUnknown})
		case !v.Keep && list == "kept":
			votes.Dissent = append(votes.Dissent, v.Lens)
		}
	}
	return votes, nil
}

// decisionOf is the id of a decision a row names, none for the nil id the query writes for an axis that has no decision.
func decisionOf(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func rowOf(r db.QueueRowsRow) (FindingRow, error) {
	votes, err := votesOf(r.KeptVotes, r.TotalVotes, r.List, r.Votes)
	if err != nil {
		return FindingRow{}, err
	}
	judgement, err := triage.JudgementOf(r.Judgement, r.JudgementReason, r.JudgementLocations, r.JudgementExpiresAt, r.JudgementExpired)
	if err != nil {
		return FindingRow{}, err
	}
	row := FindingRow{
		Number: int(r.Number), Profile: r.Profile, List: r.List, Votes: votes, Judgement: judgement, Lifecycle: r.Lifecycle,
		File: r.File, Summary: r.Summary, Run: int(r.LastRun),
		JudgementDecision: decisionOf(r.JudgementDecision), LifecycleDecision: decisionOf(r.LifecycleDecision),
	}
	if r.List == "kept" && r.Confidence != nil {
		row.Level = *r.Confidence
	}
	if r.Line != nil {
		row.Line = int(*r.Line)
	}
	if r.Rule != nil {
		row.Rule = *r.Rule
	}
	return row, nil
}

// queueParams is what a filter asks of the queue's queries, over the project's findings and as of now.
func queueParams(project uuid.UUID, f Filter, now time.Time) db.QueueRowsParams {
	texts := f.Text
	if texts == nil {
		texts = []string{}
	}
	return db.QueueRowsParams{
		ProjectID: project, Now: now, Status: f.Status, Judgement: f.Judgement, Profile: f.Profile, File: f.File, Texts: texts, List: f.List,
		Level: f.Level, Run: f.Run, NewIn: f.New, AgeFrom: f.AgeFrom, AgeTo: f.AgeTo,
	}
}

// queueOf reads a page of a project's queue as the filter keeps it, as of now: the rows, how many the filter
// shows over every page, how many findings the project holds, how many discarded ones the filter hides, the
// latest run that was read, and the cursor of the next page.
func queueOf(ctx context.Context, s *store.Store, project string, f Filter, after *cursor, limit int32, now time.Time) (Queue, error) {
	out := Queue{Rows: []FindingRow{}}
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		id, err := q.ProjectIDBySlug(ctx, project)
		if errors.Is(err, store.ErrNoRows) {
			return triage.ProjectNotFound()
		} else if err != nil {
			return err
		}
		params := queueParams(id, f, now)
		// One row more than the page, to know whether another page follows.
		params.RowLimit = limit + 1
		if after != nil {
			rank, number := after.rank, after.number
			params.AfterRank, params.AfterSeen, params.AfterNumber = &rank, &after.seen, &number
		}
		rows, err := q.QueueRows(ctx, params)
		if err != nil {
			return err
		}
		counts, err := q.QueueCounts(ctx, db.QueueCountsParams{
			Now: now, ProjectID: id, Status: params.Status, Judgement: params.Judgement, Profile: params.Profile, File: params.File,
			Texts: params.Texts, List: params.List, Level: params.Level, Run: params.Run, NewIn: params.NewIn,
			AgeFrom: params.AgeFrom, AgeTo: params.AgeTo,
		})
		if err != nil {
			return err
		}
		out.Shown, out.Total, out.DiscardedHidden = int(counts.Shown), int(counts.Total), int(counts.DiscardedHidden)
		if len(rows) > int(limit) {
			rows = rows[:limit]
			last := rows[len(rows)-1]
			out.Next = cursor{rank: last.Rank, seen: last.LastSeenAt, number: last.Number}.String()
		}
		for _, r := range rows {
			row, err := rowOf(r)
			if err != nil {
				return err
			}
			out.Rows = append(out.Rows, row)
		}
		run, err := q.QueueLastRun(ctx, id)
		switch {
		case err == nil:
			out.LastRun = &LastRun{Number: int(run.Number), Head: run.Head}
			if run.View != nil {
				out.LastRun.View = *run.View
			}
		case !errors.Is(err, store.ErrNoRows):
			return err
		}
		return nil
	})
	return out, err
}

// intOf is a column of four bytes as a number, none when the column is null.
func intOf(n *int32) *int {
	if n == nil {
		return nil
	}
	v := int(*n)
	return &v
}

// objectOf reads a jsonb column that holds an object, none when the column is null.
func objectOf(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var object map[string]any
	err := json.Unmarshal(raw, &object)
	return object, err
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func occurrenceOf(o db.FindingOccurrenceRow, votes []db.OccurrenceVotesRow) (Occurrence, error) {
	out := Occurrence{
		Run: RunInfo{Number: int(o.Run), Head: o.Head, FailOn: o.FailOn, View: deref(o.View)},
		ID:  deref(o.VerdictID), List: o.List, Line: intOf(o.Line), CitedLine: intOf(o.CitedLine), Category: deref(o.Category),
		Rule: deref(o.Rule), Summary: o.Summary, Evidence: deref(o.Evidence), EvidenceRow: intOf(o.EvidenceRow), QuoteMatched: o.QuoteMatched,
		TestCoverage: deref(o.TestCoverage), KeptVotes: intOf(o.KeptVotes), TotalVotes: intOf(o.TotalVotes), Confidence: deref(o.Confidence),
		Function: deref(o.Function), Votes: make([]Vote, len(votes)),
	}
	var err error
	if out.Run.RelatedCode, err = objectOf(o.RunRelatedCode); err != nil {
		return Occurrence{}, err
	}
	if out.FoundBy, err = objectOf(o.FoundBy); err != nil {
		return Occurrence{}, err
	}
	if out.RelatedCode, err = objectOf(o.RelatedCode); err != nil {
		return Occurrence{}, err
	}
	for i, v := range votes {
		out.Votes[i] = Vote{
			Lens: v.Lens, Keep: v.Keep, Reasoning: deref(v.Reasoning), Error: deref(v.Error), RelatedCode: intOf(v.RelatedCode),
			QuotesRelatedCode: v.QuotesRelatedCode,
		}
		if len(v.Failure) > 0 {
			out.Votes[i].Failure = &Failure{}
			if err := json.Unmarshal(v.Failure, out.Votes[i].Failure); err != nil {
				return Occurrence{}, err
			}
		}
	}
	return out, nil
}

// pageOf reads a finding whole, as of now: its identity, its last occurrence with its votes, what holds its
// judgement and its lifecycle, every decision of it and its history. They are one transaction.
func pageOf(ctx context.Context, s *store.Store, project string, number int32, now time.Time) (FindingPage, error) {
	var page FindingPage
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		id, err := q.ProjectIDBySlug(ctx, project)
		if errors.Is(err, store.ErrNoRows) {
			return triage.ProjectNotFound()
		} else if err != nil {
			return err
		}
		params := queueParams(id, Filter{Status: all, Judgement: all, List: all}, now)
		params.Number, params.RowLimit = &number, 1
		rows, err := q.QueueRows(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return triage.FindingNotFound()
		}
		head := rows[0]
		row, err := rowOf(head)
		if err != nil {
			return err
		}
		stored, err := q.FindingOccurrence(ctx, db.FindingOccurrenceParams{Finding: head.ID})
		if err != nil {
			return err
		}
		votes, err := q.OccurrenceVotes(ctx, stored.ID)
		if err != nil {
			return err
		}
		occurrence, err := occurrenceOf(stored, votes)
		if err != nil {
			return err
		}
		decided, err := q.FindingDecisions(ctx, head.ID)
		if err != nil {
			return err
		}
		followers := map[uuid.UUID]uuid.UUID{}
		for _, d := range decided {
			if d.Supersedes != nil {
				followers[*d.Supersedes] = d.ID
			}
		}
		decisions := make([]triage.Decision, len(decided))
		for i, d := range decided {
			var follower *uuid.UUID
			if id, followed := followers[d.ID]; followed {
				follower = &id
			}
			if decisions[i], err = triage.DecisionOf(d, follower); err != nil {
				return err
			}
		}
		history, err := ingest.History(ctx, q, head.ID)
		if err != nil {
			return err
		}
		page = FindingPage{
			Number: int(head.Number), Profile: head.Profile, Category: head.Category, Fingerprint: head.Fingerprint, Function: deref(head.Function),
			FirstRun: int(head.FirstRun), LastRun: int(head.LastRun), Runs: int(head.Occurrences), Occurrence: occurrence,
			Judgement: row.Judgement, Lifecycle: row.Lifecycle, Decisions: decisions, History: history,
		}
		if page.History == nil {
			page.History = []ingest.HistoryItem{}
		}
		return nil
	})
	return page, err
}

// Register adds the queue and the finding's page, which need findings.read. clock is the time a judgement's
// expiry is read at.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-findings",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/findings",
		Summary:     "The queue: a project's findings, as the filter keeps them",
		Description: "Each finding is read as its last occurrence says, in the order of level and then the most recently seen. With no filter the queue " +
			"shows the open findings that are undecided, of every profile, kept or unreviewed: the discarded ones are hidden, and counted.",
		Tags: []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *queueInput) (*queueOutput, error) {
		filter, err := ParseFilter(in.Q)
		if err != nil {
			return nil, err
		}
		after, err := parseCursor(in.Cursor)
		if err != nil {
			return nil, err
		}
		queue, err := queueOf(ctx, s, in.Project, filter, after, in.Limit, store.Timestamp(clock()))
		if err != nil {
			return nil, err
		}
		return &queueOutput{Body: queue}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-finding",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/findings/{finding}",
		Summary:     "A finding: its last occurrence, its decisions and its history",
		Tags:        []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *pageInput) (*pageOutput, error) {
		page, err := pageOf(ctx, s, in.Project, in.Finding, store.Timestamp(clock()))
		if err != nil {
			return nil, err
		}
		return &pageOutput{Body: page}, nil
	})
}

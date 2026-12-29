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
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/ingest"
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
// name people read. It is declared in ingest, whose upload's outcome names its project as well, and kept under its name
// here so that the aggregates, which count across projects, import it from this package as they did and the document
// holds one schema of it.
type ProjectRef = ingest.ProjectRef

// FindingRow is a finding as the queue shows it: its last occurrence, and what people decided of it.
type FindingRow struct {
	Number    int                   `json:"number" doc:"The finding's number in its project."`
	Profile   string                `json:"profile" doc:"The profile that found it."`
	Level     string                `json:"level,omitempty" enum:"high,medium,low" doc:"The confidence of a kept finding. Empty for an unreviewed or a discarded one."`
	List      string                `json:"list" enum:"kept,discarded,unreviewed" doc:"The list the last run that found it holds it in."`
	Votes     Votes                 `json:"votes" doc:"The panel's votes on it."`
	Judgement triage.JudgementState `json:"judgement" doc:"What holds its judgement now."`
	Lifecycle string                `json:"lifecycle" enum:"open,resolved" doc:"open until a person or the project's rule resolves it."`
	// JudgementDecision, LifecycleDecision and Run are what a decision made from the row sends: as follows, for
	// the axis it decides, and as run.
	JudgementDecision *uuid.UUID  `json:"judgementDecision,omitempty" format:"uuid" doc:"The id of the decision that holds its judgement, which the next decision of that axis names in follows. Absent while none was made. An expired not exploitable judgement still has it."`
	LifecycleDecision *uuid.UUID  `json:"lifecycleDecision,omitempty" format:"uuid" doc:"The id of the decision that holds its lifecycle, which the next decision of that axis names in follows. Absent while none was made."`
	Run               int         `json:"run" doc:"The number of the run whose occurrence the row shows, the last run that found the finding: what a decision made from the row sends as run."`
	FirstSeen         time.Time   `json:"firstSeen" doc:"When the platform first received a result that held it."`
	FirstRun          int         `json:"firstRun" doc:"The first run that found it."`
	Runs              int         `json:"runs" doc:"The runs that held it."`
	Project           *ProjectRef `json:"project,omitempty" doc:"The project it is of, on the queue across projects."`
	File              string      `json:"file" doc:"The file it is in."`
	Line              int         `json:"line" doc:"The line of it, as the last run that found it wrote it."`
	Rule              string      `json:"rule,omitempty" doc:"The rule it was found under, when one."`
	Summary           string      `json:"summary" doc:"What the finding claims, as the result's text."`
}

// Hidden is what a queue does not list, and says how many there are.
type Hidden struct {
	Suppressed int `json:"suppressed" doc:"How many suppressed findings the filter's suppression hides: those the rest of the filter keeps and whose suppression holds now. None when the filter asks for them (suppression:suppressed or suppression:all)."`
}

// LastRun is the latest run that was read, which the queue says it shows.
type LastRun struct {
	Number int    `json:"number" doc:"The run's number in its project."`
	Head   string `json:"head,omitempty" doc:"The commit its review's diff ended at, when its source names one."`
	View   string `json:"view" enum:"full,public" doc:"A full result or a public view."`
}

// Queue is the findings the filter keeps, in the order a person reads them, a page at a time.
type Queue struct {
	Rows            []FindingRow `json:"rows" nullable:"false" doc:"The page's findings, in the order of the sort: by default level and then the most recently seen first."`
	Shown           int          `json:"shown" doc:"How many findings the filter shows, over every page."`
	Total           int          `json:"total" doc:"How many findings the project holds; across projects, the active projects together, or the project the filter's project word names, archived or not."`
	DiscardedHidden int          `json:"discardedHidden" doc:"How many discarded findings the list the filter asks for hides: those the rest of the filter keeps."`
	Hidden          Hidden       `json:"hidden" doc:"What the filter holds back that a person may ask for."`
	ReadRuns        int          `json:"readRuns" doc:"The runs of the project read so far; across projects, of every active project."`
	LastRun         *LastRun     `json:"lastRun,omitempty" doc:"The latest run that was read. Absent while none was, and across projects."`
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
	Link         *SourceLink    `json:"link,omitempty" doc:"Where its file is on the forge of the CI job that submitted the run, for a run whose provenance is ci and whose source names a commit. Absent for any other run, and for claims an address could not be built from."`
	ID           string         `json:"id,omitempty" doc:"The verdict's id in its result."`
	List         string         `json:"list" enum:"kept,discarded,unreviewed" doc:"The list the run holds it in."`
	Line         *int           `json:"line,omitempty" doc:"The line, as the run wrote it."`
	CitedLine    *int           `json:"citedLine,omitempty" doc:"The line the verdict cited before it moved to its quote."`
	Category     string         `json:"category,omitempty" doc:"The category, as the run wrote it."`
	Rule         string         `json:"rule,omitempty" doc:"The rule it was found under, when one."`
	Summary      string         `json:"summary" doc:"What the finding claims, as the result's text."`
	Evidence     string         `json:"evidence,omitempty" doc:"The rows of the diff that the finding quotes, as the result's text."`
	EvidenceRow  *int           `json:"evidenceRow,omitempty" doc:"The row of the evidence that the line is."`
	QuoteMatched *bool          `json:"quoteMatched,omitempty" doc:"Whether the code the finder quoted is in the evidence."`
	FoundBy      map[string]any `json:"foundBy,omitempty" doc:"Who found it: a model, or a scanner and its rule."`
	TestCoverage string         `json:"testCoverage,omitempty" doc:"What the tests cover of the cited line, when it was measured."`
	KeptVotes    *int           `json:"keptVotes,omitempty" doc:"The votes that kept it."`
	TotalVotes   *int           `json:"totalVotes,omitempty" doc:"The votes the panel cast."`
	Confidence   string         `json:"confidence,omitempty" doc:"The confidence of a kept finding."`
	RelatedCode  map[string]any `json:"relatedCode,omitempty" doc:"The related code the voters were shown, as the result wrote it."`
	Function     string         `json:"function,omitempty" doc:"The function it is in, as the run named it."`
	Votes        []Vote         `json:"votes" nullable:"false" doc:"The votes, in the order the result lists the lenses."`
}

// MergedRef says what a finding that was merged into another was merged into, and by whom.
type MergedRef struct {
	Number int            `json:"number" doc:"The number of the finding it was merged into, whose page answers for both."`
	By     triage.Decider `json:"by" doc:"The person who confirmed that the two are one."`
	At     time.Time      `json:"at" doc:"When they did."`
}

// The roles a finding has in a proposal: it is the new finding, or the older one it may be.
const (
	RoleNew       = "new"
	RoleCandidate = "candidate"
)

// ProposalRef names the proposal of a finding that waits for a person's answer, which the finding's own page offers.
type ProposalRef struct {
	ID    uuid.UUID `json:"id" format:"uuid" doc:"The proposal's id, which the answer's route names."`
	Other int       `json:"other" doc:"The number of the finding on the other side of the proposal."`
	Role  string    `json:"role" enum:"new,candidate" doc:"What this finding is in it: new, the finding a run made that may be one an edit moved, or candidate, the older finding the new one may be."`
}

// FindingPage is a finding whole: what it is, its last occurrence, what people decided and its history.
type FindingPage struct {
	Number      int                     `json:"number" doc:"The finding's number in its project."`
	Profile     string                  `json:"profile" doc:"The profile that found it."`
	File        string                  `json:"file" doc:"The file it is in."`
	Category    string                  `json:"category" doc:"Its category, as the verdict that made it wrote it."`
	Fingerprint string                  `json:"fingerprint" doc:"What names it across runs and branches."`
	Function    string                  `json:"function,omitempty" doc:"The latest function a verdict named."`
	FirstRun    int                     `json:"firstRun" doc:"The first run that found it."`
	LastRun     int                     `json:"lastRun" doc:"The last run that found it."`
	Runs        int                     `json:"runs" doc:"How many runs found it."`
	Occurrence  Occurrence              `json:"occurrence" doc:"Its last occurrence."`
	Judgement   triage.JudgementState   `json:"judgement" doc:"What holds its judgement now."`
	Lifecycle   string                  `json:"lifecycle" enum:"open,resolved" doc:"open until a person or the project's rule resolves it."`
	Suppression triage.SuppressionState `json:"suppression" doc:"What holds its suppression now."`
	Decisions   []triage.Decision       `json:"decisions" nullable:"false" doc:"Every decision of it, the newest first."`
	History     []ingest.HistoryItem    `json:"history" nullable:"false" doc:"What each run that ran its profile says of it, in the order of the runs."`
	Neighbours  Neighbours              `json:"neighbours" doc:"Where it stands in the list the q and the sort say, whether or not that list holds it."`
	MergedInto  *MergedRef              `json:"mergedInto,omitempty" doc:"Present when a person confirmed that it is the same finding as another: it is in no queue and no count, and its page says which finding answers for it. What is here is the record it kept."`
	Aliases     []int                   `json:"aliases" nullable:"false" doc:"The numbers of the findings that were merged into it, the lowest first. Its history, its runs and its last occurrence are theirs as well."`
	Proposal    *ProposalRef            `json:"proposal,omitempty" doc:"The proposal that waits for a person's answer, on either side of it: its own when it is a new finding, else the latest naming it as the candidate. Absent when none waits."`
}

type queueInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Q       string `query:"q" maxLength:"500" doc:"The filter line as the person typed it: status:open  judgement:undecided  profile:all, and the words status, judgement, profile, list, file, folder, level, run, new, age, identity and suppression, with free text. An unknown word is 422 filter.unknown."`
	Sort    Sort   `query:"sort" enum:"level,first-seen,last-seen,file" default:"level" doc:"The order: level (high first, then the most recently seen), first-seen (the oldest first), last-seen (the most recently seen first) or file (by path, then line; across projects, by project first). Each ends in the finding's number."`
	Cursor  string `query:"cursor" maxLength:"4096" doc:"The next of a page before, as that page gave it. It holds for the sort that page was read in."`
	Limit   int32  `query:"limit" default:"50" minimum:"1" maximum:"200" doc:"How many findings a page holds."`
}

type queueOutput struct{ Body Queue }

type pageInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Finding int32  `path:"finding" minimum:"1" doc:"The finding's number in the project."`
	Q       string `query:"q" maxLength:"500" doc:"The queue's filter line the finding was opened from, which its neighbours are read in. With none, the queue's own default."`
	Sort    Sort   `query:"sort" enum:"level,first-seen,last-seen,file" default:"level" doc:"The queue's sort the finding was opened from."`
}

type pageOutput struct{ Body FindingPage }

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

// rowOf is a row of the queue as the API shows it. Across projects it names the project the finding is of.
func rowOf(r db.QueueRowsRow, across bool) (FindingRow, error) {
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
		File: r.File, Summary: r.Summary, Run: int(r.LastRun), FirstSeen: r.FirstSeenAt, FirstRun: int(r.FirstRun), Runs: int(r.Occurrences),
		JudgementDecision: decisionOf(r.JudgementDecision), LifecycleDecision: decisionOf(r.LifecycleDecision),
	}
	if across {
		row.Project = &ProjectRef{Slug: r.ProjectSlug, Name: r.ProjectName}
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

// scope is the findings a queue reads: a project's, every active project's, or the project a filter names, archived
// or not (the queue across projects leaves an archived project out unless it is named), and of those the ones of the
// projects in reach alone. Its zero value reads nothing.
type scope struct {
	reach   authz.Reach
	project *uuid.UUID
	slug    *string
}

// acrossProjects is the scope of a queue across the projects in reach, from its filter.
func acrossProjects(reach authz.Reach, f Filter) scope {
	if f.Project == "" {
		return scope{reach: reach}
	}
	return scope{reach: reach, slug: &f.Project}
}

// ofProject is the scope of one project's queue, whose route was asked the permission of that project.
func ofProject(id uuid.UUID) scope {
	return scope{reach: authz.Reach{Projects: []uuid.UUID{id}}, project: &id}
}

// queueParams is what a filter and a sort ask of the queue's queries, in a scope and as of now.
func queueParams(in scope, f Filter, sort Sort, now time.Time) db.QueueRowsParams {
	texts := f.Text
	if texts == nil {
		texts = []string{}
	}
	return db.QueueRowsParams{
		AllProjects: in.reach.All, Projects: in.reach.Projects, ProjectID: in.project, ProjectSlug: in.slug, Now: now, Status: f.Status, Judgement: f.Judgement, Profile: f.Profile, File: f.File, Folder: f.Folder, Texts: texts,
		List: f.List, Level: f.Level, Run: f.Run, NewIn: f.New, AgeFrom: f.AgeFrom, AgeTo: f.AgeTo, Identity: f.Identity,
		Suppression: suppressionOf(f), Sort: string(sort),
	}
}

// suppressionOf is the suppression a filter asks of the queries, none for a filter that says nothing of it.
func suppressionOf(f Filter) string {
	if f.Suppression == "" {
		return none
	}
	return f.Suppression
}

// countsParams is the same filter, sort and scope, asked of the query that counts and places a finding.
func countsParams(p db.QueueRowsParams) db.QueueCountsParams {
	return db.QueueCountsParams{
		AllProjects: p.AllProjects, Projects: p.Projects,
		Status: p.Status, Judgement: p.Judgement, Now: p.Now, Profile: p.Profile, File: p.File, Folder: p.Folder, Texts: p.Texts, Level: p.Level, Run: p.Run,
		NewIn: p.NewIn, AgeFrom: p.AgeFrom, AgeTo: p.AgeTo, Identity: p.Identity, Suppression: p.Suppression, List: p.List, Sort: p.Sort,
		ProjectID: p.ProjectID, ProjectSlug: p.ProjectSlug, Number: p.Number,
	}
}

// queueOf reads a page of a queue as the filter keeps it, in the sort and as of now. project is the slug of the project
// whose queue it is, or empty for the queue across the projects the person holds findings.read on. It answers the rows,
// how many the filter shows over every page, how many findings the scope holds, how many discarded ones the filter
// hides, the runs that were read, the latest of them for a project's queue, and the cursor of the next page.
func queueOf(ctx context.Context, s *store.Store, person authn.Principal, project string, f Filter, sort Sort, after *cursor, limit int32, now time.Time) (Queue, error) {
	out := Queue{Rows: []FindingRow{}}
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		var in scope
		var id uuid.UUID
		if project != "" {
			var err error
			if id, err = q.ProjectIDBySlug(ctx, project); errors.Is(err, store.ErrNoRows) {
				return authz.ProjectNotFound()
			} else if err != nil {
				return err
			}
			in = ofProject(id)
		} else {
			reach, err := authz.ReachOf(ctx, q, person, authz.FindingsRead)
			if err != nil {
				return err
			}
			in = acrossProjects(reach, f)
		}
		params := queueParams(in, f, sort, now)
		// One row more than the page, to know whether another page follows.
		params.RowLimit = limit + 1
		if after != nil {
			k1, k2, k3, k4, k5, slug := after.k1, after.k2, after.k3, after.k4, after.number, after.slug
			if project != "" {
				// A project's own cursor does not name its project, which is the same for every row.
				slug = project
			}
			params.AfterK1, params.AfterK2, params.AfterK3, params.AfterK4, params.AfterK5, params.AfterSlug = &k1, &k2, &k3, &k4, &k5, &slug
		}
		rows, err := q.QueueRows(ctx, params)
		if err != nil {
			return err
		}
		counts, err := q.QueueCounts(ctx, countsParams(params))
		if err != nil {
			return err
		}
		out.Shown, out.Total, out.DiscardedHidden = int(counts.Shown), int(counts.Total), int(counts.DiscardedHidden)
		out.Hidden.Suppressed = int(counts.HiddenSuppressed)
		if len(rows) > int(limit) {
			rows = rows[:limit]
			out.Next = cursorOf(sort, rows[len(rows)-1]).String(project == "")
		}
		for _, r := range rows {
			row, err := rowOf(r, project == "")
			if err != nil {
				return err
			}
			out.Rows = append(out.Rows, row)
		}
		read, err := q.QueueReadRuns(ctx, db.QueueReadRunsParams{
			AllProjects: params.AllProjects, Projects: params.Projects, ProjectID: params.ProjectID, ProjectSlug: params.ProjectSlug,
		})
		if err != nil {
			return err
		}
		out.ReadRuns = int(read)
		if project == "" {
			return nil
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
		Function: deref(o.Function),
	}
	var err error
	source := RunSource{Provenance: o.Provenance, Claims: o.Claims, Kind: o.SourceKind, Head: o.Head, PathsCommit: o.SourceCommit}
	if out.Link, err = source.Link(); err != nil {
		return Occurrence{}, err
	}
	if out.Run.RelatedCode, err = objectOf(o.RunRelatedCode); err != nil {
		return Occurrence{}, err
	}
	if out.FoundBy, err = objectOf(o.FoundBy); err != nil {
		return Occurrence{}, err
	}
	if out.RelatedCode, err = objectOf(o.RelatedCode); err != nil {
		return Occurrence{}, err
	}
	out.Votes, err = VotesOf(votes)
	return out, err
}

// VotesOf is the votes behind an occurrence as the API shows them, in the order the result lists the lenses.
func VotesOf(stored []db.OccurrenceVotesRow) ([]Vote, error) {
	votes := make([]Vote, len(stored))
	for i, v := range stored {
		votes[i] = Vote{
			Lens: v.Lens, Keep: v.Keep, Reasoning: deref(v.Reasoning), Error: deref(v.Error), RelatedCode: intOf(v.RelatedCode),
			QuotesRelatedCode: v.QuotesRelatedCode,
		}
		if len(v.Failure) > 0 {
			votes[i].Failure = &Failure{}
			if err := json.Unmarshal(v.Failure, votes[i].Failure); err != nil {
				return nil, err
			}
		}
	}
	return votes, nil
}

// pageOf reads a finding whole, as of now: its identity, its last occurrence with its votes, what holds its
// judgement and its lifecycle, every decision of it and its history. They are one transaction.
func pageOf(ctx context.Context, s *store.Store, project string, number int32, f Filter, sort Sort, now time.Time) (FindingPage, error) {
	var page FindingPage
	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		id, err := q.ProjectIDBySlug(ctx, project)
		if errors.Is(err, store.ErrNoRows) {
			return authz.ProjectNotFound()
		} else if err != nil {
			return err
		}
		params := queueParams(ofProject(id), Filter{Status: all, Judgement: all, List: all, Suppression: all}, SortLevel, now)
		params.Number, params.RowLimit = &number, 1
		rows, err := q.QueueRows(ctx, params)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return triage.FindingNotFound()
		}
		head := rows[0]
		row, err := rowOf(head, false)
		if err != nil {
			return err
		}
		placed := queueParams(ofProject(id), f, sort, now)
		placed.Number = &number
		counts, err := q.QueueCounts(ctx, countsParams(placed))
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
			Number: int(head.Number), Profile: head.Profile, File: head.File, Category: head.Category, Fingerprint: head.Fingerprint, Function: deref(head.Function),
			FirstRun: int(head.FirstRun), LastRun: int(head.LastRun), Runs: int(head.Occurrences), Occurrence: occurrence,
			Judgement: row.Judgement, Lifecycle: row.Lifecycle,
			Suppression: triage.SuppressionOf(head.SuppressionValue, head.SuppressionExpiresAt, head.SuppressionExpired), Decisions: decisions, History: history, Neighbours: neighboursOf(counts),
		}
		if page.History == nil {
			page.History = []ingest.HistoryItem{}
		}
		return identityOf(ctx, q, head.ID, &page)
	})
	return page, err
}

// identityOf adds to the page of a finding what its identity says: the finding it was merged into, if it is an alias, the
// findings merged into it, and the proposal that waits for a person's answer, if one does.
func identityOf(ctx context.Context, q *db.Queries, finding uuid.UUID, page *FindingPage) error {
	merge, err := q.FindingMerge(ctx, finding)
	switch {
	case err == nil:
		page.MergedInto = &MergedRef{Number: int(merge.Number), By: triage.Decider{Name: merge.Decider}}
		if merge.MergedAt != nil {
			page.MergedInto.At = *merge.MergedAt
		}
	case !errors.Is(err, store.ErrNoRows):
		return err
	}
	aliases, err := q.FindingAliases(ctx, &finding)
	if err != nil {
		return err
	}
	page.Aliases = make([]int, len(aliases))
	for i, number := range aliases {
		page.Aliases[i] = int(number)
	}
	ref, err := q.FindingProposalRef(ctx, finding)
	switch {
	case err == nil:
		page.Proposal = &ProposalRef{ID: ref.ID, Other: int(ref.Other), Role: ref.Role}
	case !errors.Is(err, store.ErrNoRows):
		return err
	}
	return nil
}

// Register adds the queue and the finding's page, which need findings.read. clock is the time a judgement's
// expiry is read at.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-findings",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/findings",
		Summary:     "The queue: a project's findings, as the filter keeps them",
		Description: "Each finding is read as its last occurrence says, in the order of the sort: by default level and then the most recently seen. " +
			"With no filter the queue shows the open findings that are undecided, of every profile, kept or unreviewed: the discarded ones are hidden, " +
			"and counted. A cursor holds for the sort it was given in.",
		Tags: []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *queueInput) (*queueOutput, error) {
		filter, err := ParseFilter(in.Q)
		if err != nil {
			return nil, err
		}
		after, err := parseCursor(in.Cursor, in.Sort, false)
		if err != nil {
			return nil, err
		}
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		queue, err := queueOf(ctx, s, person, in.Project, filter, in.Sort, after, in.Limit, store.Timestamp(clock()))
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
		Description: "With the queue's q and sort, the finding it stands between in that list: the finding before it, the finding after it, " +
			"and its place, which is absent when the list no longer holds it.",
		Tags: []string{"findings"},
	}, authz.FindingsRead, func(ctx context.Context, in *pageInput) (*pageOutput, error) {
		filter, err := ParseFilter(in.Q)
		if err != nil {
			return nil, err
		}
		page, err := pageOf(ctx, s, in.Project, in.Finding, filter, in.Sort, store.Timestamp(clock()))
		if err != nil {
			return nil, err
		}
		return &pageOutput{Body: page}, nil
	})

	registerOrg(a, reg, s, clock)
}

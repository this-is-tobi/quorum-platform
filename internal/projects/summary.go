package projects

import (
	"context"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// trendRuns is how many of the last runs the trend shows the kept findings of.
	trendRuns = 8
	// changeRuns is how many of the last runs that were read the change line looks through for a pull request's.
	changeRuns = 20
	// week is how far back the summary's week, and the median's window, reach.
	week = 7 * 24 * time.Hour
	day  = 24 * time.Hour
)

// SummaryRun is the latest run that was read.
type SummaryRun struct {
	Number     int       `json:"number" doc:"The run's number in its project."`
	Head       string    `json:"head,omitempty" doc:"The commit its review's diff ended at, when its source names one."`
	ReceivedAt time.Time `json:"receivedAt" doc:"When the platform received the result."`
	View       string    `json:"view" enum:"full,public" doc:"A full result or a public view."`
	Kept       int       `json:"kept" doc:"The findings the run kept."`
	Gaps       int       `json:"gaps" doc:"The gaps its result lists."`
}

// ChangeLine is what the newest pull request run says of its change.
type ChangeLine struct {
	Run         int `json:"run" doc:"The run's number in its project."`
	PullRequest int `json:"pullRequest" doc:"The pull request's number, as the run's claims name it."`
	New         int `json:"new" doc:"The findings the run made: its kept findings that no earlier run had found."`
	NotSeen     int `json:"notSeen" doc:"The open findings of the profiles the run ran that it holds no occurrence of while it reviewed their file whole."`
	Gaps        int `json:"gaps" doc:"The gaps its result lists."`
}

// ProfileCount is how many open findings a profile holds.
type ProfileCount struct {
	Profile string             `json:"profile" doc:"The profile's id."`
	Count   int                `json:"count" doc:"How many open findings it holds."`
	Filter  *stats.QueueFilter `json:"filter,omitempty" doc:"The queue that lists them."`
}

// OpenCounts is the findings that are open: those whose lifecycle is open and whose last occurrence was kept or unreviewed.
type OpenCounts struct {
	Total     int            `json:"total" doc:"How many findings are open: the sum of the profiles'."`
	ByProfile []ProfileCount `json:"byProfile" nullable:"false" doc:"How many each profile holds, the most first, those with none left out."`
	// Filter is the queue that lists them, which a count of findings carries (the queue and its counts agree).
	Filter *stats.QueueFilter `json:"filter,omitempty" doc:"The queue that lists exactly the open findings."`
}

// TriageCounts is what the judgements of the open findings say, and how long a person takes to make one.
type TriageCounts struct {
	Undecided      int    `json:"undecided" doc:"The open findings no judgement was made of, or whose not exploitable one expired, that are not suppressed."`
	True           int    `json:"true" doc:"The open findings judged true, that are not suppressed."`
	False          int    `json:"false" doc:"The open findings judged false, that are not suppressed."`
	NotExploitable int    `json:"notExploitable" doc:"The open findings judged not exploitable, and not expired, that are not suppressed."`
	MedianDecision *int64 `json:"medianDecisionMs,omitempty" doc:"The median time from a finding being shown to a person's judgement of it, in milliseconds, over the judgements of the last 7 days that a time was measured for. Absent while there is none."`
}

// OldestOpen is the open finding that was first seen longest ago, of those that are not suppressed.
type OldestOpen struct {
	Days    int    `json:"days" doc:"How many whole days ago the platform first saw it."`
	Profile string `json:"profile" doc:"The profile that found it."`
	Level   string `json:"level,omitempty" enum:"high,medium,low" doc:"The level it was kept at. Absent for an unreviewed finding."`
}

// Trend is how the findings moved.
type Trend struct {
	KeptPerRun       []int `json:"keptPerRun" nullable:"false" doc:"The findings the panel kept in each of the last 8 runs that were read, the oldest first, over every profile."`
	NewThisWeek      int   `json:"newThisWeek" doc:"The findings first seen in the last 7 days, of those the summary counts."`
	ResolvedThisWeek int   `json:"resolvedThisWeek" doc:"The findings resolved in the last 7 days that are still resolved, of those the summary counts."`
}

// Summary is what a project holds, in numbers that were read from one snapshot of the database.
type Summary struct {
	LastRun    *SummaryRun  `json:"lastRun,omitempty" doc:"The latest run that was read. Absent while none was."`
	Open       OpenCounts   `json:"open" doc:"The findings that are open."`
	Triage     TriageCounts `json:"triage" doc:"What the judgements of the open findings say."`
	OldestOpen *OldestOpen  `json:"oldestOpen,omitempty" doc:"The open finding that was first seen longest ago, of those that are not suppressed. Absent while none is."`
	Trend      Trend        `json:"trend" doc:"How the findings moved."`
	Change     *ChangeLine  `json:"change,omitempty" doc:"What the newest pull request run says of its change. Absent while no run that was read is a CI job's on a pull request."`

	Undecided             stats.Counted          `json:"undecided" doc:"The open findings no judgement was made of, or whose not exploitable one expired, that are not suppressed, with the queue that lists them."`
	Unreviewed            stats.Counted          `json:"unreviewed" doc:"The open findings the panel could not review, that are not suppressed, with the queue that lists them."`
	Suppressed            int                    `json:"suppressed" doc:"The open findings whose suppression holds: they leave the queue until it ends, and no count of work to do holds them. The queue at suppression:suppressed lists them."`
	JudgedLast7Days       int                    `json:"judgedLast7Days" doc:"The findings a person judged in the last 7 days, batches included."`
	NoDecisionAfter14Days stats.Stale            `json:"noDecisionAfter14Days" doc:"The findings shown for 14 days or more, and how many of them are open and undecided."`
	OldestUndecided       *stats.OldestUndecided `json:"oldestUndecided,omitempty" doc:"The open undecided finding that was first seen longest ago. Absent while none is."`
}

// summaryOf reads a project's summary as of now, in the snapshot q belongs to: every number of it is of one
// state of the database, so that the open total is the sum of its profiles and the triage counts and the suppressed findings
// add up to it whatever a result read meanwhile changes.
func summaryOf(ctx context.Context, q *db.Queries, project uuid.UUID, slug string, now time.Time) (Summary, error) {
	since := store.Timestamp(now.Add(-week))
	summary := Summary{Open: OpenCounts{ByProfile: []ProfileCount{}}, Trend: Trend{KeptPerRun: []int{}}}

	counts, err := q.SummaryFindings(ctx, db.SummaryFindingsParams{ProjectID: project, Now: now, WeekStart: since})
	if err != nil {
		return Summary{}, err
	}
	for _, c := range counts {
		summary.Trend.NewThisWeek += int(c.NewThisWeek)
		summary.Trend.ResolvedThisWeek += int(c.ResolvedThisWeek)
		summary.Triage.Undecided += int(c.Undecided)
		summary.Triage.True += int(c.IsTrue)
		summary.Triage.False += int(c.IsFalse)
		summary.Triage.NotExploitable += int(c.NotExploitable)
		summary.Suppressed += int(c.Suppressed)
		if c.Open > 0 {
			summary.Open.Total += int(c.Open)
			summary.Open.ByProfile = append(summary.Open.ByProfile, ProfileCount{Profile: c.Profile, Count: int(c.Open), Filter: stats.ProfileOpenQueue(slug, c.Profile)})
		}
	}
	slices.SortStableFunc(summary.Open.ByProfile, func(a, b ProfileCount) int { return b.Count - a.Count })

	median, err := q.SummaryMedianDecision(ctx, db.SummaryMedianDecisionParams{ProjectID: project, WeekStart: since, Now: now})
	if err != nil {
		return Summary{}, err
	}
	if median.Decided > 0 {
		ms := int64(math.Round(median.MedianMs))
		summary.Triage.MedianDecision = &ms
	}

	oldest, err := q.SummaryOldestOpen(ctx, db.SummaryOldestOpenParams{ProjectID: project, Now: now})
	switch {
	case err == nil:
		summary.OldestOpen = &OldestOpen{Days: max(0, int(now.Sub(oldest.FirstSeenAt)/day)), Profile: oldest.Profile}
		if oldest.Level != nil {
			summary.OldestOpen.Level = *oldest.Level
		}
	case !errors.Is(err, store.ErrNoRows):
		return Summary{}, err
	}

	run, err := q.SummaryLastRun(ctx, project)
	switch {
	case err == nil:
		summary.LastRun = &SummaryRun{Number: int(run.Number), Head: run.Head, ReceivedAt: run.ReceivedAt, Kept: int(run.Kept), Gaps: int(run.Gaps)}
		if run.View != nil {
			summary.LastRun.View = *run.View
		}
	case !errors.Is(err, store.ErrNoRows):
		return Summary{}, err
	}

	if summary.Change, err = changeOf(ctx, q, project); err != nil {
		return Summary{}, err
	}

	kept, err := q.SummaryKeptPerRun(ctx, db.SummaryKeptPerRunParams{ProjectID: project, Limit: trendRuns})
	if err != nil {
		return Summary{}, err
	}
	for _, n := range slices.Backward(kept) {
		summary.Trend.KeptPerRun = append(summary.Trend.KeptPerRun, int(n))
	}

	tiles, err := stats.ProjectTiles(ctx, q, project, slug, now)
	if err != nil {
		return Summary{}, err
	}
	summary.Open.Filter = tiles.Open.Filter
	summary.Undecided, summary.Unreviewed = tiles.Undecided, tiles.Unreviewed
	summary.JudgedLast7Days, summary.NoDecisionAfter14Days, summary.OldestUndecided = tiles.JudgedLast7Days, tiles.NoDecisionAfter14Days, tiles.OldestUndecided
	return summary, nil
}

// changeOf reads what the newest pull request run says of its change, none while there is no such run: the findings
// it made, as the runs' list counts them, and the open ones of the profiles it ran that it did not see, as every
// reader of a run's silence reads it (stats.OpenNotSeen).
func changeOf(ctx context.Context, q *db.Queries, project uuid.UUID) (*ChangeLine, error) {
	run, err := q.SummaryChangeRun(ctx, db.SummaryChangeRunParams{ProjectID: project, Last: changeRuns})
	if errors.Is(err, store.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	numbers := []int32{run.Number}
	made, err := q.RunFoundFirst(ctx, db.RunFoundFirstParams{ProjectID: project, Runs: numbers})
	if err != nil {
		return nil, err
	}
	notSeen, err := stats.OpenNotSeen(ctx, q, project, run.Number)
	if err != nil {
		return nil, err
	}
	line := &ChangeLine{Run: int(run.Number), PullRequest: int(run.PullRequest), NotSeen: notSeen, Gaps: int(run.Gaps)}
	for _, found := range made {
		line.New += int(found.FoundFirst)
	}
	return line, nil
}

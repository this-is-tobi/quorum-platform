package stats

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// week is how far back a summary's week reaches.
	week = 7 * 24 * time.Hour
	day  = 24 * time.Hour
)

// OrgSummary is the figures of every project together, which the projects page says in its sentences and in the first
// line of what needs a person.
type OrgSummary struct {
	AsOf                  time.Time `json:"asOf" doc:"The time every number of the answer is of."`
	Projects              int       `json:"projects" doc:"The active projects the person holds a role on, which every number of the answer is of."`
	Open                  Counted   `json:"open" doc:"Findings whose lifecycle is open and whose last occurrence was kept or unreviewed, the suppressed ones among them."`
	Undecided             Counted   `json:"undecided" doc:"Of those, the ones no judgement holds, or whose not exploitable one expired, and that are not suppressed."`
	Suppressed            int       `json:"suppressed" doc:"Of those, the ones whose suppression holds: the open findings that leave the queue until their suppression ends. The queue at suppression:suppressed lists them."`
	JudgedLast7Days       int       `json:"judgedLast7Days" doc:"Findings a person judged (not undecided) in the 7 days before asOf, batches included."`
	MedianDecisionMs      *int64    `json:"medianDecisionMs,omitempty" doc:"Over the single decisions of those 7 days that kept a time; absent with none."`
	NoDecisionAfter14Days Stale     `json:"noDecisionAfter14Days" doc:"Findings shown 14 days or more that are not suppressed, and how many of them are open and undecided."`
	RunsLast7Days         RunsWeek  `json:"runsLast7Days" doc:"The runs received in the 7 days before asOf."`
}

// RunsWeek is the runs of the last 7 days.
type RunsWeek struct {
	Count        int `json:"count" doc:"Runs received in the 7 days before asOf."`
	WithGap      int `json:"withGap" doc:"Of those read, the ones whose result lists a gap."`
	StoredUnread int `json:"storedUnread" doc:"Of those, the ones stored unread, for a release the platform does not hold."`
}

// OldestUndecided is the open finding no judgement holds that was first seen longest ago.
type OldestUndecided struct {
	Days    int          `json:"days" doc:"How many whole days ago the platform first saw it."`
	Profile string       `json:"profile" doc:"The profile that found it."`
	Level   string       `json:"level,omitempty" enum:"high,medium,low" doc:"The level it was kept at. Absent for an unreviewed finding."`
	Filter  *QueueFilter `json:"filter,omitempty" doc:"The queue of the undecided findings, the oldest first."`
}

type summaryOutput struct{ Body OrgSummary }

// openWords are the queue's words for the open findings of a judgement, and for all of them when it is empty. The queue leaves
// the suppressed findings out unless it is asked for them.
func openWords(judgement string, more ...string) []string {
	if judgement == "" {
		judgement = wordAnyJudgement
	}
	return append([]string{wordOpen, judgement}, more...)
}

// openAllWords are the queue's words for every open finding, the suppressed ones included: what a count of the open findings counts.
func openAllWords(more ...string) []string {
	return append(openWords("", more...), wordAnySuppression)
}

// staleOf is what nobody decided for 14 days in a project, or in every project when its slug is empty.
func staleOf(project string, count, of int) Stale {
	return Stale{
		Count:    count,
		Of:       of,
		Filter:   queueOf(project, openWords(wordUndecided, ageWords(staleAfterDays, nil))...),
		OfFilter: queueOf(project, wordAnyStatus, wordAnyJudgement, ageWords(staleAfterDays, nil)),
	}
}

// medianOf is the median time to decide of the single decisions of a window, none with no decision that kept a time.
func medianOf(decided int32, median float64) *int64 {
	if decided == 0 {
		return nil
	}
	ms := int64(math.Round(median))
	return &ms
}

func registerSummary(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-summary", "/v1/stats/summary", "The figures of the projects page, counted over every project the person holds a role on", read,
		func(ctx context.Context, _ *struct{}) (*summaryOutput, error) {
			var out OrgSummary
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				since := store.Timestamp(now.Add(-week))
				counts, err := q.OrgSummaryCounts(ctx, db.OrgSummaryCountsParams{Now: now, AllProjects: reach.All, Projects: reach.Projects})
				if err != nil {
					return err
				}
				judged, err := q.JudgedSince(ctx, db.JudgedSinceParams{Since: since, Now: now, AllProjects: reach.All, Projects: reach.Projects})
				if err != nil {
					return err
				}
				median, err := q.MedianDecisionSince(ctx, db.MedianDecisionSinceParams{Since: since, Now: now, AllProjects: reach.All, Projects: reach.Projects})
				if err != nil {
					return err
				}
				runs, err := q.RunsSince(ctx, db.RunsSinceParams{Since: since, AllProjects: reach.All, Projects: reach.Projects})
				if err != nil {
					return err
				}
				out = OrgSummary{
					Projects:              int(counts.Projects),
					Open:                  Counted{Count: int(counts.Open), Filter: queueOf("", openAllWords()...)},
					Undecided:             Counted{Count: int(counts.Undecided), Filter: queueOf("", openWords(wordUndecided)...)},
					Suppressed:            int(counts.Suppressed),
					JudgedLast7Days:       int(judged),
					MedianDecisionMs:      medianOf(median.Decided, median.MedianMs),
					NoDecisionAfter14Days: staleOf("", int(counts.Stale), int(counts.StaleOf)),
					RunsLast7Days:         RunsWeek{Count: int(runs.Received), WithGap: int(runs.WithGap), StoredUnread: int(runs.StoredUnread)},
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &summaryOutput{Body: out}, nil
		})
}

// Tiles is what a project's summary says of its findings in counts, each with the queue that lists it.
type Tiles struct {
	Open                  Counted
	Undecided             Counted
	Unreviewed            Counted
	JudgedLast7Days       int
	NoDecisionAfter14Days Stale
	OldestUndecided       *OldestUndecided
}

// ProjectTiles reads a project's Tiles as of now, in the snapshot q belongs to, so that they are of the same
// state as the rest of the summary.
func ProjectTiles(ctx context.Context, q *db.Queries, project uuid.UUID, slug string, now time.Time) (Tiles, error) {
	counts, err := q.ProjectSummaryCounts(ctx, db.ProjectSummaryCountsParams{ProjectID: project, Now: now})
	if err != nil {
		return Tiles{}, err
	}
	of := ofProject(project)
	judged, err := q.JudgedSince(ctx, db.JudgedSinceParams{Since: store.Timestamp(now.Add(-week)), Now: now, AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
	if err != nil {
		return Tiles{}, err
	}
	tiles := Tiles{
		Open:                  Counted{Count: int(counts.Open), Filter: queueOf(slug, openAllWords()...)},
		Undecided:             Counted{Count: int(counts.Undecided), Filter: queueOf(slug, openWords(wordUndecided)...)},
		Unreviewed:            Counted{Count: int(counts.Unreviewed), Filter: queueOf(slug, openWords("", wordUnreviewed)...)},
		JudgedLast7Days:       int(judged),
		NoDecisionAfter14Days: staleOf(slug, int(counts.Stale), int(counts.StaleOf)),
	}
	oldest, err := q.SummaryOldestUndecided(ctx, db.SummaryOldestUndecidedParams{ProjectID: project, Now: now})
	switch {
	case err == nil:
		tiles.OldestUndecided = &OldestUndecided{
			Days:    max(0, int(now.Sub(oldest.FirstSeenAt)/day)),
			Profile: oldest.Profile,
			Filter:  queueSortedOf(slug, sortFirstSeen, openWords(wordUndecided)...),
		}
		if oldest.Level != nil {
			tiles.OldestUndecided.Level = *oldest.Level
		}
	case !errors.Is(err, store.ErrNoRows):
		return Tiles{}, err
	}
	return tiles, nil
}

package projects

import (
	"context"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/stats"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The statuses a run holds, as the project list words its last run.
const statusRead = "read"

// ProjectCounts is what the project list says of a project: how many findings are open, how many of them nobody
// judged, how long the oldest of those has waited, and the last run it received.
type ProjectCounts struct {
	Open                stats.Counted   `json:"open" doc:"Findings whose lifecycle is open and whose last occurrence was kept or unreviewed, with the queue that lists them."`
	Undecided           stats.Counted   `json:"undecided" doc:"Of those, the ones no judgement holds, or whose not exploitable one expired, with the queue that lists them."`
	OldestUndecidedDays *int            `json:"oldestUndecidedDays,omitempty" doc:"How many whole days ago the platform first saw the oldest undecided finding. Absent with no undecided finding."`
	LastRun             *ProjectLastRun `json:"lastRun,omitempty" doc:"The last run received, of any status; absent with none."`
}

// ProjectLastRun is the last run a project received.
type ProjectLastRun struct {
	Number     int       `json:"number" doc:"The run's number in its project."`
	ReceivedAt time.Time `json:"receivedAt" doc:"When the platform received the result."`
	Status     string    `json:"status" enum:"read,stored-unread,refused" doc:"What became of the result."`
	Gaps       *int      `json:"gaps,omitempty" doc:"The gaps a read run's result lists."`
}

// countsOf reads the counts of every project of the reach at once, by slug, in the snapshot q belongs to: one statement for
// the organization, never one for each project.
func countsOf(ctx context.Context, q *db.Queries, reach authz.Reach, now time.Time) (map[string]ProjectCounts, error) {
	rows, err := q.ProjectCountsAll(ctx, db.ProjectCountsAllParams{Now: now, AllProjects: reach.All, Projects: reach.Projects})
	if err != nil {
		return nil, err
	}
	counts := make(map[string]ProjectCounts, len(rows))
	for _, r := range rows {
		c := ProjectCounts{
			Open:      stats.Counted{Count: int(r.Open), Filter: stats.OpenQueue(r.Slug)},
			Undecided: stats.Counted{Count: int(r.Undecided), Filter: stats.UndecidedQueue(r.Slug)},
		}
		if r.Undecided > 0 {
			days := int(r.OldestUndecidedDays)
			c.OldestUndecidedDays = &days
		}
		if r.LastRun > 0 {
			c.LastRun = &ProjectLastRun{Number: int(r.LastRun), ReceivedAt: r.LastReceivedAt, Status: r.LastStatus}
			if r.LastStatus == statusRead {
				gaps := int(r.LastGaps)
				c.LastRun.Gaps = &gaps
			}
		}
		counts[r.Slug] = c
	}
	return counts, nil
}

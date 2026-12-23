package stats

import (
	"context"
	"math"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	defaultWeeks = 12
	mostWeeks    = 52
	dateLayout   = "2006-01-02"
)

// JudgementTimeStats is how long a finding waits for its first judgement, by the week of the judgement.
type JudgementTimeStats struct {
	AsOf    time.Time       `json:"asOf" doc:"The time every number of the answer is of."`
	Minimum int             `json:"minimum" doc:"5: a week with fewer first judgements is drawn hollow."`
	Weeks   []JudgementWeek `json:"weeks" nullable:"false" doc:"The last weeks, the oldest first, the current one included."`
}

// JudgementWeek is the first judgements made in one week.
type JudgementWeek struct {
	WeekStart    string `json:"weekStart" format:"date" doc:"Monday, UTC."`
	Judged       int    `json:"judged" doc:"Findings whose first judgement by a person was made in the week, batches included."`
	MedianMs     *int64 `json:"medianMs,omitempty" doc:"The median of the time from a finding being first seen to its first judgement; present from one judgement on."`
	P90Ms        *int64 `json:"p90Ms,omitempty" doc:"The 90th percentile of the same time."`
	BelowMinimum bool   `json:"belowMinimum" doc:"Judged is under the minimum."`
}

type judgementTimeInput struct {
	Project string `query:"project" maxLength:"64" doc:"The project's slug; every active project the person holds a role on when it is left out."`
	Weeks   int32  `query:"weeks" default:"12" minimum:"1" maximum:"52" doc:"How many weeks, the current one included."`
}

type judgementTimeOutput struct{ Body JudgementTimeStats }

// mondayOf is the Monday, 00:00 UTC, of the week a time is in.
func mondayOf(t time.Time) time.Time {
	t = t.UTC().Truncate(day)
	return t.AddDate(0, 0, -((int(t.Weekday()) + 6) % 7))
}

func milliseconds(ms float64) *int64 {
	v := int64(math.Round(ms))
	return &v
}

func registerJudgementTime(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-judgement-time", "/v1/stats/judgement-time", "How long findings wait for a first judgement, by the week of it", read,
		func(ctx context.Context, in *judgementTimeInput) (*judgementTimeOutput, error) {
			out := JudgementTimeStats{Minimum: minimumJudged, Weeks: []JudgementWeek{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				of, err := scopeOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				first := mondayOf(now).AddDate(0, 0, -7*int(in.Weeks-1))
				rows, err := q.FirstJudgements(ctx, db.FirstJudgementsParams{WindowStart: first, AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
				if err != nil {
					return err
				}
				byWeek := make(map[string]db.FirstJudgementsRow, len(rows))
				for _, r := range rows {
					byWeek[r.WeekStart.Time.UTC().Format(dateLayout)] = r
				}
				for i := range int(in.Weeks) {
					start := first.AddDate(0, 0, 7*i).Format(dateLayout)
					week := JudgementWeek{WeekStart: start, BelowMinimum: true}
					if r, found := byWeek[start]; found {
						week.Judged, week.MedianMs, week.P90Ms = int(r.Judged), milliseconds(r.MedianMs), milliseconds(r.P90Ms)
						week.BelowMinimum = week.Judged < minimumJudged
					}
					out.Weeks = append(out.Weeks, week)
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &judgementTimeOutput{Body: out}, nil
		})
}

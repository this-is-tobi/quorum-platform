package stats

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// AgeStats is the open undecided findings by their age.
type AgeStats struct {
	AsOf     time.Time `json:"asOf" doc:"The time every number of the answer is of."`
	Bins     []AgeBin  `json:"bins" nullable:"false" doc:"Four bins, the youngest first."`
	DueDates string    `json:"dueDates" enum:"none" doc:"none: the platform holds no due date, so none is drawn."`
}

// AgeBin is the findings of one age.
type AgeBin struct {
	Key       string  `json:"key" enum:"0-7,8-30,31-90,91-" doc:"The days it covers, from and to, whole days since the finding was first seen."`
	FromDays  int     `json:"fromDays" doc:"The first day it covers."`
	ToDays    *int    `json:"toDays,omitempty" doc:"The last day it covers; absent for the last bin."`
	Undecided Counted `json:"undecided" doc:"Open undecided findings of that age."`
}

type ageInput struct {
	Project string `query:"project" maxLength:"64" doc:"The project's slug; every active project the person holds a role on when it is left out."`
}

type ageOutput struct{ Body AgeStats }

// ageBins are the bins of the age graph: where each begins and ends, in whole days.
var ageBins = []struct {
	from int
	to   *int
}{{0, intPointer(7)}, {8, intPointer(30)}, {31, intPointer(90)}, {91, nil}}

func intPointer(n int) *int { return &n }

func registerAge(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-age", "/v1/stats/age", "The open undecided findings by whole days since they were first seen", read,
		func(ctx context.Context, in *ageInput) (*ageOutput, error) {
			out := AgeStats{DueDates: "none", Bins: []AgeBin{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				of, err := scopeOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				bins, err := q.AgeBins(ctx, db.AgeBinsParams{Now: now, AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
				if err != nil {
					return err
				}
				for i, count := range []int32{bins.Days07, bins.Days830, bins.Days3190, bins.Days91} {
					bin := ageBins[i]
					key := ageWords(bin.from, bin.to)[len("age:"):]
					out.Bins = append(out.Bins, AgeBin{
						Key: key, FromDays: bin.from, ToDays: bin.to,
						Undecided: Counted{Count: int(count), Filter: queueOf(in.Project, openWords(wordUndecided, ageWords(bin.from, bin.to))...)},
					})
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &ageOutput{Body: out}, nil
		})
}

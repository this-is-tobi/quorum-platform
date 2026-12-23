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

// ProposalStats is how people answered the proposals, which are the platform's questions whether a finding a run made is one that an
// edit moved. The share they confirm says whether the questions are worth asking, so it is a count of each answer, never a percentage:
// a person reads how many it is of.
type ProposalStats struct {
	AsOf      time.Time `json:"asOf" doc:"The time every number of the answer is of."`
	Confirmed int       `json:"confirmed" doc:"Proposals a person confirmed: the two findings were one."`
	Split     int       `json:"split" doc:"Proposals a person split: the two findings were two."`
	Pending   int       `json:"pending" doc:"Proposals that wait for an answer. A proposal that a confirm of another superseded, because its older finding was merged into another finding that it could not be pointed at, is no one of them, and none of the others either. A proposal whose new finding is suppressed waits for no one."`
}

type proposalsInput struct {
	Project string `query:"project" maxLength:"64" doc:"The project's slug; every active project the person holds a role on when it is left out."`
}

type proposalsOutput struct{ Body ProposalStats }

func registerProposals(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "stats-proposals", "/v1/stats/proposals", "How many proposals people confirmed, split, and have yet to answer", read,
		func(ctx context.Context, in *proposalsInput) (*proposalsOutput, error) {
			var out ProposalStats
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				of, err := scopeOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				counts, err := q.ProposalCounts(ctx, db.ProposalCountsParams{Now: now, AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
				if err != nil {
					return err
				}
				out.Confirmed, out.Split, out.Pending = int(counts.Confirmed), int(counts.Split), int(counts.Pending)
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &proposalsOutput{Body: out}, nil
		})
}

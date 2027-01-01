package stats

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/findings"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The kinds of what needs attention, in the order the list shows them.
const (
	kindRefused      = "run-refused"
	kindStoredUnread = "run-stored-unread"
	kindGaps         = "run-gaps"
	kindProposals    = "proposals"
	kindNewNotJudged = "new-not-judged"
	kindUndecidedOld = "undecided-old"
)

var attentionKinds = []string{kindRefused, kindStoredUnread, kindGaps, kindProposals, kindNewNotJudged, kindUndecidedOld}

// Attention is what a person should look at first.
type Attention struct {
	AsOf  time.Time       `json:"asOf" doc:"The time every number of the answer is of."`
	Items []AttentionItem `json:"items" nullable:"false" doc:"At most 8."`
}

// AttentionItem is one thing that wants a person's eyes.
type AttentionItem struct {
	Kind        string              `json:"kind" enum:"run-refused,run-stored-unread,run-gaps,proposals,new-not-judged,undecided-old" doc:"What it is."`
	Project     findings.ProjectRef `json:"project" doc:"The project it is of."`
	Count       int                 `json:"count,omitempty" doc:"How many gaps, how many proposals wait for a person's answer, or how many findings."`
	Run         int                 `json:"run,omitempty" doc:"The run it is of."`
	Version     string              `json:"version,omitempty" doc:"The version of quorum of a run stored, not read."`
	Newer       bool                `json:"newer,omitempty" doc:"For a run stored, not read: its release is newer than the newest this platform holds."`
	NotReleased bool                `json:"notReleased,omitempty" doc:"Its version is a pre-release or a build, which no release of the platform reads: the result stays unread."`
	Reason      string              `json:"reason,omitempty" doc:"A refused run's problem title, or the first gap's reason code."`
	Filter      *QueueFilter        `json:"filter,omitempty" doc:"The queue that lists the findings, for the kinds that count findings or proposals: for proposals, the findings on either side of one that waits."`
}

type attentionInput struct {
	Project string `query:"project" maxLength:"64" doc:"The project's slug; every active project the person holds a role on when it is left out."`
}

type attentionOutput struct{ Body Attention }

// attentionOrder sorts items by kind, then project name, then the newest run first, which is the order the
// list shows them in.
func attentionOrder(a, b AttentionItem) int {
	return cmp.Or(
		cmp.Compare(slices.Index(attentionKinds, a.Kind), slices.Index(attentionKinds, b.Kind)),
		cmp.Compare(a.Project.Name, b.Project.Name),
		cmp.Compare(a.Project.Slug, b.Project.Slug),
		cmp.Compare(b.Run, a.Run),
	)
}

func registerAttention(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time, held *contracts.Contracts) {
	register(a, reg, "get-attention", "/v1/attention", "What needs a person's attention first: runs refused or not read, and findings nobody judged", authz.FindingsRead,
		func(ctx context.Context, in *attentionInput) (*attentionOutput, error) {
			out := Attention{Items: []AttentionItem{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				of, err := scopeOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				runs, err := q.AttentionRuns(ctx, db.AttentionRunsParams{AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
				if err != nil {
					return err
				}
				counts, err := q.AttentionCounts(ctx, db.AttentionCountsParams{Now: now, AllProjects: of.All, Projects: of.Projects, Archived: of.archived})
				if err != nil {
					return err
				}
				var items []AttentionItem
				for _, r := range runs {
					item := AttentionItem{Kind: r.Kind, Project: findings.ProjectRef{Slug: r.Slug, Name: r.Name}, Run: int(r.Number), Reason: r.Reason}
					switch r.Kind {
					case kindStoredUnread:
						item.Version, item.Newer, item.NotReleased = r.Version, held.Newer(r.Version), !contracts.Released(r.Version)
					case kindGaps:
						item.Count = int(r.Gaps)
					}
					items = append(items, item)
				}
				for _, c := range counts {
					project := findings.ProjectRef{Slug: c.Slug, Name: c.Name}
					if c.Proposals > 0 {
						items = append(items, AttentionItem{
							Kind: kindProposals, Project: project, Count: int(c.Proposals),
							Filter: queueOf(c.Slug, wordAnyStatus, wordAnyJudgement, wordProposed),
						})
					}
					if c.NewUndecided > 0 {
						items = append(items, AttentionItem{
							Kind: kindNewNotJudged, Project: project, Count: int(c.NewUndecided), Run: int(c.LastReadRun),
							Filter: queueOf(c.Slug, openWords(wordUndecided, newWord+strconv.Itoa(int(c.LastReadRun)))...),
						})
					}
					if c.OldUndecided > 0 {
						items = append(items, AttentionItem{
							Kind: kindUndecidedOld, Project: project, Count: int(c.OldUndecided),
							Filter: queueOf(c.Slug, openWords(wordUndecided, ageWords(attentionOldAfter, nil))...),
						})
					}
				}
				slices.SortStableFunc(items, attentionOrder)
				out.Items = append(out.Items, items[:min(len(items), attentionItemsAtMost)]...)
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &attentionOutput{Body: out}, nil
		})
}

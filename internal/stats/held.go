package stats

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// The groupings of the held graph, and the fixed groups of the first two, in the order they are drawn.
const (
	byAgreement = "agreement"
	byLevel     = "level"
	byProfile   = "profile"
)

var (
	agreementKeys = []string{"all-kept", "one-dissent", "two-or-more-dissent", "a-vote-failed"}
	levelKeys     = []string{"high", "medium", "low"}
)

// HeldStats is how often the panel's kept claims held, of those a person judged.
type HeldStats struct {
	AsOf       time.Time   `json:"asOf" doc:"The time every number of the answer is of."`
	Minimum    int         `json:"minimum" doc:"5: a group with fewer judged findings has no interval."`
	NotCounted NotCounted  `json:"notCounted" doc:"The kept findings the graph leaves out."`
	By         string      `json:"by" enum:"agreement,level,profile" doc:"What the groups are of."`
	Groups     []HeldGroup `json:"groups" nullable:"false" doc:"The groups with a judged finding, the fixed ones in their order, a profile's by judged and then key."`
}

// NotCounted is the kept findings that the graph says nothing of.
type NotCounted struct {
	Undecided    Counted `json:"undecided" doc:"Kept findings whose judgement is undecided, with the queue that lists them."`
	NotByAPerson int     `json:"notByAPerson" doc:"Kept findings judged by a rule or a model: none in 0.2.0."`
}

// HeldGroup is the kept findings of one group that a person judged.
type HeldGroup struct {
	Key        string    `json:"key" doc:"all-kept, one-dissent, two-or-more-dissent, a-vote-failed; high, medium, low; or a profile's id."`
	Label      string    `json:"label,omitempty" doc:"A profile's id; absent for the fixed groups, which the web app words."`
	Judged     int       `json:"judged" doc:"Kept findings of the group a person judged true, not exploitable or false."`
	Held       int       `json:"held" doc:"Judged true or not exploitable."`
	DidNotHold Counted   `json:"didNotHold" doc:"Judged false; the queue lists them by level and by profile, and no queue lists them by agreement."`
	Interval   *Interval `json:"interval,omitempty" doc:"The 95% Wilson interval of held over judged, as shares; absent under the minimum."`
}

type heldInput struct {
	Project string `query:"project" required:"true" maxLength:"64" doc:"The project's slug."`
	By      string `query:"by" required:"true" enum:"agreement,level,profile" doc:"What the groups are of."`
}

type heldOutput struct{ Body HeldStats }

// heldRow is a group as the three queries give it.
type heldRow struct {
	key                      string
	judged, held, didNotHold int
}

// groupOf is a group of rows, with its interval when enough findings were judged and, where a queue lists
// exactly the findings that did not hold, the filter of it: those of a level or of a profile.
func groupOf(project, by string, r heldRow) HeldGroup {
	group := HeldGroup{Key: r.key, Judged: r.judged, Held: r.held, DidNotHold: Counted{Count: r.didNotHold}}
	words := []string{wordAnyStatus, wordFalse, wordKept, wordAnySuppression}
	switch by {
	case byLevel:
		group.DidNotHold.Filter = queueOf(project, append(words, levelWord+r.key)...)
	case byProfile:
		group.Label = r.key
		group.DidNotHold.Filter = queueOf(project, append(words, profileWord+r.key)...)
	}
	if r.judged >= minimumJudged {
		interval := Wilson(r.held, r.judged)
		group.Interval = &interval
	}
	return group
}

// ordered puts the rows of a grouping in the order it draws them: the fixed groups in theirs, and those left out
// that no judged finding is in; a profile's by the most judged, then key.
func ordered(by string, rows []heldRow) []heldRow {
	rows = slices.DeleteFunc(rows, func(r heldRow) bool { return r.judged == 0 })
	switch by {
	case byAgreement, byLevel:
		keys := agreementKeys
		if by == byLevel {
			keys = levelKeys
		}
		rows = slices.DeleteFunc(rows, func(r heldRow) bool { return !slices.Contains(keys, r.key) })
		slices.SortFunc(rows, func(a, b heldRow) int { return cmp.Compare(slices.Index(keys, a.key), slices.Index(keys, b.key)) })
	default:
		slices.SortFunc(rows, func(a, b heldRow) int { return cmp.Or(cmp.Compare(b.judged, a.judged), cmp.Compare(a.key, b.key)) })
	}
	return rows
}

func registerHeld(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-held", "/v1/stats/held", "How often the panel's kept claims held, of the findings a person judged", read,
		func(ctx context.Context, in *heldInput) (*heldOutput, error) {
			out := HeldStats{Minimum: minimumJudged, By: in.By, Groups: []HeldGroup{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				id, err := projectOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				var rows []heldRow
				switch in.By {
				case byAgreement:
					got, err := q.HeldByAgreement(ctx, db.HeldByAgreementParams{ProjectID: id, Now: now})
					if err != nil {
						return err
					}
					for _, r := range got {
						rows = append(rows, heldRow{r.Key, int(r.Judged), int(r.Held), int(r.DidNotHold)})
					}
				case byLevel:
					got, err := q.HeldByLevel(ctx, db.HeldByLevelParams{ProjectID: id, Now: now})
					if err != nil {
						return err
					}
					for _, r := range got {
						rows = append(rows, heldRow{r.Key, int(r.Judged), int(r.Held), int(r.DidNotHold)})
					}
				default:
					got, err := q.HeldByProfile(ctx, db.HeldByProfileParams{ProjectID: id, Now: now})
					if err != nil {
						return err
					}
					for _, r := range got {
						rows = append(rows, heldRow{r.Key, int(r.Judged), int(r.Held), int(r.DidNotHold)})
					}
				}
				for _, r := range ordered(in.By, rows) {
					out.Groups = append(out.Groups, groupOf(in.Project, in.By, r))
				}
				left, err := q.NotCountedHeld(ctx, db.NotCountedHeldParams{ProjectID: id, Now: now})
				if err != nil {
					return err
				}
				out.NotCounted = NotCounted{
					Undecided:    Counted{Count: int(left.Undecided), Filter: queueOf(in.Project, wordAnyStatus, wordUndecided, wordKept)},
					NotByAPerson: int(left.NotByAPerson),
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &heldOutput{Body: out}, nil
		})
}

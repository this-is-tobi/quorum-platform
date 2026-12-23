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

// OpenStats is the open findings by judgement, one group for each project or each profile.
type OpenStats struct {
	AsOf   time.Time   `json:"asOf" doc:"The time every number of the answer is of."`
	By     string      `json:"by" enum:"project,profile" doc:"What the groups are of."`
	Groups []OpenGroup `json:"groups" nullable:"false" doc:"Groups with an open finding, by undecided, then open, then key."`
}

// OpenGroup is how many findings a project or a profile holds that are open, and what their judgements say.
type OpenGroup struct {
	Key            string  `json:"key" doc:"The project's slug or the profile's id."`
	Label          string  `json:"label" doc:"The project's name, or the profile's id."`
	Open           Counted `json:"open" doc:"Findings whose lifecycle is open and whose last occurrence was kept or unreviewed, the suppressed ones among them."`
	Undecided      Counted `json:"undecided" doc:"Of those, the ones no judgement holds, or whose not exploitable one expired, that are not suppressed."`
	True           Counted `json:"true" doc:"Of those, the ones judged true, that are not suppressed."`
	NotExploitable Counted `json:"notExploitable" doc:"Of those, the ones judged not exploitable, and not expired, that are not suppressed."`
	False          Counted `json:"false" doc:"Of those, the ones judged false, that are not suppressed."`
	Unreviewed     Counted `json:"unreviewed" doc:"Of those, the ones the panel could not review, that are not suppressed."`
	Suppressed     Counted `json:"suppressed" doc:"Of those, the ones whose suppression holds. The judgements and these add up to open."`
}

type openInput struct {
	By      string `query:"by" required:"true" enum:"project,profile" doc:"The groups: every project's, or one project's profiles."`
	Project string `query:"project" maxLength:"64" doc:"The project's slug: required by profile, and not given by project."`
}

type openOutput struct{ Body OpenStats }

// openGroup is a group's counts, each with the queue that lists it: the project's, and the profile's when it
// is one, since a count of a profile is of the findings that profile found.
func openGroup(project, key, label string, profile bool, open, undecided, isTrue, notExploitable, isFalse, unreviewed, suppressed int32) OpenGroup {
	var more []string
	if profile {
		more = []string{profileWord + key}
	}
	counted := func(count int32, judgement string, extra ...string) Counted {
		return Counted{Count: int(count), Filter: queueOf(project, append(openWords(judgement, extra...), more...)...)}
	}
	return OpenGroup{
		Key: key, Label: label,
		Open:           Counted{Count: int(open), Filter: queueOf(project, openAllWords(more...)...)},
		Undecided:      counted(undecided, wordUndecided),
		True:           counted(isTrue, wordTrue),
		NotExploitable: counted(notExploitable, wordNotExploitable),
		False:          counted(isFalse, wordFalse),
		Unreviewed:     counted(unreviewed, "", wordUnreviewed),
		Suppressed:     counted(suppressed, "", wordSuppressed),
	}
}

func registerOpen(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-open", "/v1/stats/open", "The open findings by judgement, for each project or each profile of one", read,
		func(ctx context.Context, in *openInput) (*openOutput, error) {
			switch {
			case in.By == "profile" && in.Project == "":
				return nil, invalid("project", "by=profile needs a project")
			case in.By == "project" && in.Project != "":
				return nil, invalid("project", "by=project reads every project")
			}
			out := OpenStats{By: in.By, Groups: []OpenGroup{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				if in.By == "project" {
					rows, err := q.OrgOpenByProject(ctx, db.OrgOpenByProjectParams{Now: now, AllProjects: reach.All, Projects: reach.Projects})
					if err != nil {
						return err
					}
					for _, r := range rows {
						out.Groups = append(out.Groups, openGroup(r.Key, r.Key, r.Label, false, r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed))
					}
					return nil
				}
				id, err := projectOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				rows, err := q.ProjectOpenByProfile(ctx, db.ProjectOpenByProfileParams{ProjectID: id, Now: now})
				if err != nil {
					return err
				}
				for _, r := range rows {
					out.Groups = append(out.Groups, openGroup(in.Project, r.Key, r.Label, true, r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed))
				}
				return nil
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &openOutput{Body: out}, nil
		})
}

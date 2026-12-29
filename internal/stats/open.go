package stats

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// OpenStats is the open findings by judgement, one group for each project, or for each profile or folder of one.
type OpenStats struct {
	AsOf    time.Time   `json:"asOf" doc:"The time every number of the answer is of."`
	By      string      `json:"by" enum:"project,profile,folder" doc:"What the groups are of."`
	Groups  []OpenGroup `json:"groups" nullable:"false" doc:"Groups with an open finding, by undecided, then open, then key in byte order for folders."`
	Total   *OpenGroup  `json:"total,omitempty" doc:"The project's own counts, for the profiles or the folders of one."`
	Folders int         `json:"folders,omitempty" doc:"How many folders hold an open finding; the groups are the eight with most to judge."`
}

// OpenGroup is how many findings a project, a profile or a folder holds that are open, and what their judgements say.
type OpenGroup struct {
	Key            string  `json:"key" doc:"The project's slug, the profile's id, or the folder's path, . for the root."`
	Label          string  `json:"label" doc:"The project's name, the profile's id or the folder's path; the slug for a total."`
	Open           Counted `json:"open" doc:"Findings whose lifecycle is open and whose last occurrence was kept or unreviewed, the suppressed ones among them."`
	Undecided      Counted `json:"undecided" doc:"Of those, the ones no judgement holds, or whose not exploitable one expired, that are not suppressed."`
	True           Counted `json:"true" doc:"Of those, the ones judged true, that are not suppressed."`
	NotExploitable Counted `json:"notExploitable" doc:"Of those, the ones judged not exploitable, and not expired, that are not suppressed."`
	False          Counted `json:"false" doc:"Of those, the ones judged false, that are not suppressed."`
	Unreviewed     Counted `json:"unreviewed" doc:"Of those, the ones the panel could not review, that are not suppressed."`
	Suppressed     Counted `json:"suppressed" doc:"Of those, the ones whose suppression holds. The judgements and these add up to open."`
}

type openInput struct {
	By      string `query:"by" required:"true" enum:"project,profile,folder" doc:"The groups: every project's, or one project's profiles or folders. A folder is the one a file sits in, not those above it."`
	Project string `query:"project" maxLength:"64" doc:"The project's slug: required by profile and folder, and not given by project."`
}

type openOutput struct{ Body OpenStats }

// openCounts is how many open findings a group holds, and what holds each.
type openCounts struct {
	open, undecided, isTrue, notExploitable, isFalse, unreviewed, suppressed int32
}

func (c *openCounts) add(o openCounts) {
	c.open += o.open
	c.undecided += o.undecided
	c.isTrue += o.isTrue
	c.notExploitable += o.notExploitable
	c.isFalse += o.isFalse
	c.unreviewed += o.unreviewed
	c.suppressed += o.suppressed
}

// openGroup is a group's counts, each with the queue that lists it: the project's, narrowed by the words of the
// group, since a count of a profile or of a folder is of the findings that profile found or that folder holds. A
// project's own group has none.
func openGroup(project, key, label string, c openCounts, narrowedBy ...string) OpenGroup {
	counted := func(count int32, judgement string, extra ...string) Counted {
		return Counted{Count: int(count), Filter: queueOf(project, append(openWords(judgement, extra...), narrowedBy...)...)}
	}
	return OpenGroup{
		Key: key, Label: label,
		Open:           Counted{Count: int(c.open), Filter: queueOf(project, openAllWords(narrowedBy...)...)},
		Undecided:      counted(c.undecided, wordUndecided),
		True:           counted(c.isTrue, wordTrue),
		NotExploitable: counted(c.notExploitable, wordNotExploitable),
		False:          counted(c.isFalse, wordFalse),
		Unreviewed:     counted(c.unreviewed, "", wordUnreviewed),
		Suppressed:     counted(c.suppressed, "", wordSuppressed),
	}
}

// byProject answers a group for each project in reach.
func (out *OpenStats) byProject(ctx context.Context, q *db.Queries, reach authz.Reach, now time.Time) error {
	rows, err := q.OrgOpenByProject(ctx, db.OrgOpenByProjectParams{Now: now, AllProjects: reach.All, Projects: reach.Projects})
	if err != nil {
		return err
	}
	for _, r := range rows {
		counts := openCounts{r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed}
		out.Groups = append(out.Groups, openGroup(r.Key, r.Key, r.Label, counts))
	}
	return nil
}

// byProfile answers a group for each profile of a project. Every open finding is of one profile, so the total is
// what the groups add up to.
func (out *OpenStats) byProfile(ctx context.Context, q *db.Queries, project string, id uuid.UUID, now time.Time) error {
	rows, err := q.ProjectOpenByProfile(ctx, db.ProjectOpenByProfileParams{ProjectID: id, Now: now})
	if err != nil {
		return err
	}
	var total openCounts
	for _, r := range rows {
		counts := openCounts{r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed}
		total.add(counts)
		out.Groups = append(out.Groups, openGroup(project, r.Key, r.Label, counts, profileWord+r.Key))
	}
	whole := openGroup(project, project, project, total)
	out.Total = &whole
	return nil
}

// byFolder answers a group for each of the folders of a project with most to judge. The total is read apart: the
// groups are not every folder.
func (out *OpenStats) byFolder(ctx context.Context, q *db.Queries, project string, id uuid.UUID, now time.Time) error {
	rows, err := q.ProjectOpenByFolder(ctx, db.ProjectOpenByFolderParams{ProjectID: id, Now: now})
	if err != nil {
		return err
	}
	for _, r := range rows {
		counts := openCounts{r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed}
		out.Folders = int(r.Folders)
		out.Groups = append(out.Groups, openGroup(project, r.Key, r.Label, counts, folderWord+r.Key))
	}
	r, err := q.ProjectOpenTotal(ctx, db.ProjectOpenTotalParams{ProjectID: id, Now: now})
	if err != nil {
		return err
	}
	whole := openGroup(project, project, project, openCounts{r.Open, r.Undecided, r.IsTrue, r.NotExploitable, r.IsFalse, r.Unreviewed, r.Suppressed})
	out.Total = &whole
	return nil
}

func registerOpen(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	register(a, reg, "get-stats-open", "/v1/stats/open", "The open findings by judgement, for each project, or each profile or folder of one", read,
		func(ctx context.Context, in *openInput) (*openOutput, error) {
			switch {
			case in.By != "project" && in.Project == "":
				return nil, invalid("project", "by="+in.By+" needs a project")
			case in.By == "project" && in.Project != "":
				return nil, invalid("project", "by=project reads every project")
			}
			out := OpenStats{By: in.By, Groups: []OpenGroup{}}
			asOf, err := snapshot(ctx, s, clock, read, func(q *db.Queries, reach authz.Reach, now time.Time) error {
				if in.By == "project" {
					return out.byProject(ctx, q, reach, now)
				}
				id, err := projectOf(ctx, q, reach, in.Project)
				if err != nil {
					return err
				}
				if in.By == "profile" {
					return out.byProfile(ctx, q, in.Project, id, now)
				}
				return out.byFolder(ctx, q, in.Project, id, now)
			})
			if err != nil {
				return nil, err
			}
			out.AsOf = asOf
			return &openOutput{Body: out}, nil
		})
}

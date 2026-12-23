// Package projects is the repositories an organization follows: the admin adds one, with the
// address of the repository, a name, the slug its routes name it by and its default branch, changes
// what it says of them, archives it and restores it, and every role that reads reads them back. A
// project is what results are uploaded to; one that is archived takes no new result.
package projects

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	defaultBranch = "main"
	// maxRepository is the most characters a repository's address may hold: quorum's own bound
	// of the address in a panel suite.
	maxRepository = 200
)

// Project is a repository the organization follows.
type Project struct {
	Slug          string         `json:"slug" doc:"The name its routes and its pages call it by: lower-case letters, digits, dots, underscores and hyphens."`
	Name          string         `json:"name" doc:"The name people read, as the admin who added it wrote it."`
	Repository    string         `json:"repository" doc:"The repository's address, https://<host>/<owner>/<name>."`
	DefaultBranch string         `json:"defaultBranch" doc:"The branch results are measured against."`
	CreatedAt     time.Time      `json:"createdAt" doc:"When the project was added."`
	ArchivedAt    *time.Time     `json:"archivedAt,omitempty" doc:"When the project was archived: it takes no new result. Absent while it is active."`
	ArchivedBy    *Person        `json:"archivedBy,omitempty" doc:"Who archived it, as a decision names its decider. Absent while it is active."`
	Role          string         `json:"role,omitempty" enum:"viewer,triager,admin" doc:"The highest role the person who asks holds on the project: the one in the organization, their own on the project or a team's. Only the routes that list the projects and read one answer it."`
	Permissions   []string       `json:"permissions,omitempty" doc:"What the person who asks may do on the project, in the words of the roles' table: the highest of their role in the organization, their own on the project and their teams'. Only the routes that list the projects and read one answer it."`
	Summary       *Summary       `json:"summary,omitempty" doc:"What the project holds, in numbers of one snapshot. Only the route that reads one project answers it."`
	Counts        *ProjectCounts `json:"counts,omitempty" doc:"What the list says of the project, in numbers of one snapshot. Only the route that lists the projects answers it."`
}

// Person is who archived a project, in the shape a decision shows its decider.
type Person struct {
	Name string `json:"name" doc:"The person's name, or their subject when the identity provider gave no name."`
}

type createInput struct {
	Body struct {
		Repository    string `json:"repository" doc:"The repository's address, https://<host>/<owner>/<name>, with no credentials, port, query or fragment. A final .git is dropped."`
		Name          string `json:"name" minLength:"1" maxLength:"100" pattern:"^[^\\x00-\\x1F\\x7F-\\x9F]*$" patternDescription:"text with no control character" doc:"The name people read, with no control character."`
		Slug          string `json:"slug" pattern:"^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$" doc:"Lower-case letters, digits, dots, underscores and hyphens, from 1 to 64 characters, starting and ending with a letter or a digit."`
		DefaultBranch string `json:"defaultBranch,omitempty" pattern:"^[A-Za-z0-9._/-]{1,100}$" doc:"The branch results are measured against. Default: main."`
	}
}

type projectOutput struct{ Body Project }

type listOutput struct {
	Body []Project `nullable:"false"`
}

type listInput struct {
	Archived string `query:"archived" enum:"exclude,include,only" default:"exclude" doc:"Which projects to list: exclude leaves the archived ones out, include lists every project, only lists the archived ones."`
}

type getInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

func projectOf(slug, name, repository, branch string, created time.Time) Project {
	return Project{Slug: slug, Name: name, Repository: repository, DefaultBranch: branch, CreatedAt: created}
}

// archivedAs is the project with who archived it and when, as the row says: unchanged while the row says it
// is active.
func (p Project) archivedAs(at *time.Time, by string) Project {
	if at != nil {
		p.ArchivedAt = at
		p.ArchivedBy = &Person{Name: by}
	}
	return p
}

// words is a list of permissions as the API says them.
func words(permissions []routes.Permission) []string {
	out := make([]string, len(permissions))
	for i, permission := range permissions {
		out[i] = string(permission)
	}
	return out
}

func slugTaken(slug string) *problem.Problem {
	return problem.New(http.StatusConflict, "project.slug-taken", "Another project of the organization is called "+slug+".")
}

func repositoryInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "project.repository-invalid",
		"The repository must read https://<host>/<owner>/<name>, with no credentials, port, query or fragment.")
}

var (
	hostShape    = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$`)
	segmentShape = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
)

// validRepository says whether a repository's address reads https://<host>/<owner>/<name>: https,
// a host that names a machine and no address with a port or brackets, no credentials, query or
// fragment, and a path of exactly two segments of letters, digits, dots, underscores and hyphens,
// neither of them a dot or two. It is what a link on the platform's pages leads to, so it is a
// repository's page and nothing else.
func validRepository(raw string) bool {
	if len(raw) > maxRepository || strings.ContainsAny(raw, " \t\r\n") {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery ||
		u.Fragment != "" || u.RawFragment != "" || u.Port() != "" || strings.Contains(raw, "#") || strings.Contains(raw, "?") {
		return false
	}
	if u.Host == "" || !hostShape.MatchString(u.Host) {
		return false
	}
	segments := strings.Split(strings.TrimPrefix(u.EscapedPath(), "/"), "/")
	if len(segments) != 2 || !strings.HasPrefix(u.EscapedPath(), "/") {
		return false
	}
	for _, segment := range segments {
		if segment == "." || segment == ".." || !segmentShape.MatchString(segment) {
			return false
		}
	}
	return true
}

// repositoryAddress is the address a project keeps of the one it was given, and whether it reads right. The address a
// forge gives to clone a repository ends in .git, which is no part of the repository's name: a CI token never carries
// it, and the forge's API knows no repository by it.
func repositoryAddress(raw string) (string, bool) {
	address := strings.TrimSuffix(raw, ".git")
	return address, validRepository(address)
}

// Register adds the routes of the projects: the admin adds one, archives one and restores one, which need
// projects.manage, and changes one, which needs projects.write, and every role that reads lists them and reads
// one, which needs projects.read.
// The one project's answer carries its summary, as of the clock's time, by which the audit trail dates a change too.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	registerChange(a, reg, s, clock)
	registerArchive(a, reg, s, clock)

	api.Register(a, reg, huma.Operation{
		OperationID:   "create-project",
		Method:        http.MethodPost,
		Path:          "/v1/projects",
		Summary:       "Add a project",
		Description:   "The repository must read https://<host>/<owner>/<name>. A slug another project holds is refused.",
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusCreated,
	}, authz.ProjectsManage, func(ctx context.Context, in *createInput) (*projectOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		body := in.Body
		repository, valid := repositoryAddress(body.Repository)
		if !valid {
			return nil, repositoryInvalid()
		}
		if body.DefaultBranch == "" {
			body.DefaultBranch = defaultBranch
		}
		var made db.CreateProjectRow
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			made, err = q.CreateProject(ctx, db.CreateProjectParams{
				Slug: body.Slug, Name: body.Name, Repository: repository, DefaultBranch: body.DefaultBranch, CreatedBy: &actor.ID,
			})
			if err != nil {
				return err
			}
			return audit.Append(ctx, q, clock(), act(actor, audit.ProjectCreated, made.ID, made.Slug))
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, slugTaken(body.Slug)
		}
		if err != nil {
			return nil, err
		}
		return &projectOutput{Body: projectOf(made.Slug, made.Name, made.Repository, made.DefaultBranch, made.CreatedAt)}, nil
	})

	api.RegisterHeld(a, reg, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/v1/projects",
		Summary:     "The projects the person holds a role on, by slug, each with its counts",
		Description: "A role in the organization is held on every project. The projects that are archived are left out unless archived says include or only.",
		Tags:        []string{"projects"},
	}, authz.ProjectsRead, func(ctx context.Context, in *listInput) (*listOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		var held authz.Held
		var rows []db.ListProjectsRow
		var counts map[string]ProjectCounts
		err = s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			var err error
			if held, err = authz.HeldBy(ctx, q, person); err != nil {
				return err
			}
			reach := held.Reach(authz.ProjectsRead)
			if rows, err = q.ListProjects(ctx, db.ListProjectsParams{Archived: in.Archived, AllProjects: reach.All, Projects: reach.Projects}); err != nil {
				return err
			}
			counts, err = countsOf(ctx, q, reach, store.Timestamp(clock()))
			return err
		})
		if err != nil {
			return nil, err
		}
		listed := make([]Project, len(rows))
		for i, r := range rows {
			listed[i] = projectOf(r.Slug, r.Name, r.Repository, r.DefaultBranch, r.CreatedAt).archivedAs(r.ArchivedAt, r.ArchivedBy)
			c := counts[r.Slug]
			listed[i].Counts = &c
			on := held.On(r.ID)
			listed[i].Role, listed[i].Permissions = string(on.Project), words(authz.PermissionsOn(on))
		}
		return &listOutput{Body: listed}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}",
		Summary:     "A project, with its summary",
		Description: "The summary counts the open findings by profile, what the judgements say, how long a person takes to decide, the age of the oldest open finding and the trend of the last runs, all of one snapshot of the database.",
		Tags:        []string{"projects"},
	}, authz.ProjectsRead, func(ctx context.Context, in *getInput) (*projectOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		var held authz.Roles
		var row db.GetProjectRow
		var summary Summary
		err = s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
			var err error
			if row, err = q.GetProject(ctx, in.Project); err != nil {
				return err
			}
			id, err := q.ProjectIDBySlug(ctx, in.Project)
			if err != nil {
				return err
			}
			if held, err = authz.RolesOn(ctx, q, person, id); err != nil {
				return err
			}
			summary, err = summaryOf(ctx, q, id, in.Project, store.Timestamp(clock()))
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, authz.ProjectNotFound()
		}
		if err != nil {
			return nil, err
		}
		project := projectOf(row.Slug, row.Name, row.Repository, row.DefaultBranch, row.CreatedAt).archivedAs(row.ArchivedAt, row.ArchivedBy)
		project.Role, project.Permissions = string(held.Project), words(authz.PermissionsOn(held))
		project.Summary = &summary
		return &projectOutput{Body: project}, nil
	})
}

// Package projects is the repositories an organization follows: the admin adds one, with the
// address of the repository, a name, the slug its routes name it by and its default branch, and
// every role that reads reads them back. A project is what results are uploaded to.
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
	Slug          string    `json:"slug" doc:"The name its routes and its pages call it by: lower-case letters, digits, dots, underscores and hyphens."`
	Name          string    `json:"name" doc:"The name people read, as the admin who added it wrote it."`
	Repository    string    `json:"repository" doc:"The repository's address, https://<host>/<owner>/<name>."`
	DefaultBranch string    `json:"defaultBranch" doc:"The branch results are measured against."`
	CreatedAt     time.Time `json:"createdAt" doc:"When the project was added."`
}

type createInput struct {
	Body struct {
		Repository    string `json:"repository" doc:"The repository's address, https://<host>/<owner>/<name>, with no credentials, port, query or fragment."`
		Name          string `json:"name" minLength:"1" maxLength:"100" pattern:"^[^\\x00-\\x1F\\x7F-\\x9F]*$" patternDescription:"text with no control character" doc:"The name people read, with no control character."`
		Slug          string `json:"slug" pattern:"^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$" doc:"Lower-case letters, digits, dots, underscores and hyphens, from 1 to 64 characters, starting and ending with a letter or a digit."`
		DefaultBranch string `json:"defaultBranch,omitempty" pattern:"^[A-Za-z0-9._/-]{1,100}$" doc:"The branch results are measured against. Default: main."`
	}
}

type projectOutput struct{ Body Project }

type listOutput struct {
	Body []Project `nullable:"false"`
}

type getInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

func projectOf(slug, name, repository, branch string, created time.Time) Project {
	return Project{Slug: slug, Name: name, Repository: repository, DefaultBranch: branch, CreatedAt: created}
}

func notFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "project.not-found", "No such project.")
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

// Register adds the three routes of the projects: the admin adds one, which needs projects.write,
// and every role that reads lists them and reads one, which needs projects.read.
func Register(a huma.API, reg *routes.Registry, s *store.Store) {
	api.Register(a, reg, huma.Operation{
		OperationID:   "create-project",
		Method:        http.MethodPost,
		Path:          "/v1/projects",
		Summary:       "Add a project",
		Description:   "The repository must read https://<host>/<owner>/<name>. A slug another project holds is refused.",
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusCreated,
	}, authz.ProjectsWrite, func(ctx context.Context, in *createInput) (*projectOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		body := in.Body
		if !validRepository(body.Repository) {
			return nil, repositoryInvalid()
		}
		if body.DefaultBranch == "" {
			body.DefaultBranch = defaultBranch
		}
		var made db.CreateProjectRow
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			var err error
			made, err = q.CreateProject(ctx, db.CreateProjectParams{
				Slug: body.Slug, Name: body.Name, Repository: body.Repository, DefaultBranch: body.DefaultBranch, CreatedBy: &actor.ID,
			})
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, slugTaken(body.Slug)
		}
		if err != nil {
			return nil, err
		}
		return &projectOutput{Body: projectOf(made.Slug, made.Name, made.Repository, made.DefaultBranch, made.CreatedAt)}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "list-projects",
		Method:      http.MethodGet,
		Path:        "/v1/projects",
		Summary:     "The projects of the organization, by slug",
		Tags:        []string{"projects"},
	}, authz.ProjectsRead, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		var rows []db.ListProjectsRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			rows, err = q.ListProjects(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		listed := make([]Project, len(rows))
		for i, r := range rows {
			listed[i] = projectOf(r.Slug, r.Name, r.Repository, r.DefaultBranch, r.CreatedAt)
		}
		return &listOutput{Body: listed}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-project",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}",
		Summary:     "A project",
		Tags:        []string{"projects"},
	}, authz.ProjectsRead, func(ctx context.Context, in *getInput) (*projectOutput, error) {
		var row db.GetProjectRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			row, err = q.GetProject(ctx, in.Project)
			return err
		})
		if errors.Is(err, store.ErrNoRows) {
			return nil, notFound()
		}
		if err != nil {
			return nil, err
		}
		return &projectOutput{Body: projectOf(row.Slug, row.Name, row.Repository, row.DefaultBranch, row.CreatedAt)}, nil
	})
}

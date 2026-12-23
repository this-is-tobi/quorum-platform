package rules

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// A rule resolves a finding after this many complete runs, which the table's check holds as well: one run in a row would resolve a
// finding that a single run missed, and more than twenty is no rule a person waits for.
const (
	MinRuns = 2
	MaxRuns = 20
)

// Rule is the rule of a project that resolves a finding, with the project's default branch, which the rule counts the runs of.
type Rule struct {
	ResolveAfterRuns *int   `json:"resolveAfterRuns" nullable:"true" doc:"How many complete runs on the default branch that do not see an open finding resolve it, 2 to 20, or null when the project has no rule, which is how every project begins."`
	DefaultBranch    string `json:"defaultBranch" doc:"The project's default branch. The rule counts the runs of CI on it, by a push, a schedule or a manual start."`
}

// RuleInput is the rule a person sets.
type RuleInput struct {
	ResolveAfterRuns *int `json:"resolveAfterRuns" required:"true" nullable:"true" doc:"How many complete runs on the default branch that do not see an open finding resolve it, 2 to 20 (else 422 rules.runs-invalid), or null to turn the rule off, which removes it. A project with no default branch takes none (422 rules.needs-default-branch)."`
}

type projectInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

type putInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    RuleInput
}

type ruleOutput struct{ Body Rule }

func runsInvalid() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "rules.runs-invalid", "A rule resolves after 2 to 20 complete runs.")
}

func needsDefaultBranch() *problem.Problem {
	return problem.New(http.StatusUnprocessableEntity, "rules.needs-default-branch", "The rule needs the project's default branch: set it in the project's details first.")
}

func ruleOf(row db.ProjectRuleRow) Rule {
	out := Rule{DefaultBranch: row.DefaultBranch}
	if row.ResolveAfterRuns != nil {
		runs := int(*row.ResolveAfterRuns)
		out.ResolveAfterRuns = &runs
	}
	return out
}

// Register adds the two routes of a project's rule: reading it needs projects.read, which every role holds, since the project's
// settings say what the rule does to a person who cannot set it, and setting it needs settings.write, an admin's. The rule
// resolves findings, which a person resolves otherwise, and the roles that decide findings do not decide that. clock is the time
// the audit trail dates a change by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	schemas := a.OpenAPI().Components.Schemas
	failure := &huma.Response{
		Description: "Error",
		Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schemas.Schema(reflect.TypeFor[problem.Problem](), true, "")}},
	}

	api.Register(a, reg, huma.Operation{
		OperationID: "get-project-rules",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/rules",
		Summary:     "The rule of a project that resolves a finding",
		Description: "The number of complete runs on the project's default branch that resolve a finding they do not see, or null for a project " +
			"with no rule, and the default branch the runs are counted on. An archived project's rule is read as it was.",
		Tags:      []string{"projects"},
		Responses: map[string]*huma.Response{"default": failure},
	}, authz.ProjectsRead, func(ctx context.Context, in *projectInput) (*ruleOutput, error) {
		var out Rule
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			id, err := q.ProjectIDBySlug(ctx, in.Project)
			if errors.Is(err, store.ErrNoRows) {
				return authz.ProjectNotFound()
			}
			if err != nil {
				return err
			}
			row, err := q.ProjectRule(ctx, id)
			out = ruleOf(row)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &ruleOutput{Body: out}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "put-project-rules",
		Method:      http.MethodPut,
		Path:        "/v1/projects/{project}/rules",
		Summary:     "Set the rule of a project that resolves a finding, or turn it off",
		Description: "resolveAfterRuns, 2 to 20 (else 422 rules.runs-invalid), makes the rule or changes its count; null removes it. A rule resolves an " +
			"open finding once that many complete runs, which are runs of CI on the project's default branch that reviewed the finding's file " +
			"whole, no longer see it; a decision of a person on the finding's lifecycle always wins. It needs the project's default branch, " +
			"else 422 rules.needs-default-branch. A rule that is removed leaves what it resolved resolved. A project that is archived changes " +
			"none: 409 project.archived.",
		Tags:      []string{"projects"},
		Responses: map[string]*huma.Response{"default": failure},
	}, authz.SettingsWrite, func(ctx context.Context, in *putInput) (*ruleOutput, error) {
		person, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		if runs := in.Body.ResolveAfterRuns; runs != nil && (*runs < MinRuns || *runs > MaxRuns) {
			return nil, runsInvalid()
		}
		var out Rule
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			id, branch, err := lockProject(ctx, q, in.Project)
			if err != nil {
				return err
			}
			row, err := q.ProjectRule(ctx, id)
			if err != nil {
				return err
			}
			before := ruleOf(row)
			out = Rule{DefaultBranch: branch}
			if in.Body.ResolveAfterRuns == nil {
				if err := q.DeleteLifecycleRule(ctx, id); err != nil {
					return err
				}
			} else {
				if branch == "" {
					return needsDefaultBranch()
				}
				runs, err := q.UpsertLifecycleRule(ctx, db.UpsertLifecycleRuleParams{
					ProjectID: id, ResolveAfterRuns: int32(min(max(*in.Body.ResolveAfterRuns, MinRuns), MaxRuns)), UpdatedBy: person.ID,
				})
				if err != nil {
					return err
				}
				saved := int(runs)
				out.ResolveAfterRuns = &saved
			}
			return recordChange(ctx, q, person, id, before, out, clock())
		})
		if err != nil {
			return nil, err
		}
		return &ruleOutput{Body: out}, nil
	})
}

// recordChange writes to the audit trail how many runs the rule of a project waited for and waits for now, each left out while
// there is no rule, and nothing when it is what it was.
func recordChange(ctx context.Context, q *db.Queries, person authn.Principal, project uuid.UUID, before, after Rule, at time.Time) error {
	detail := map[string]any{}
	from, to := before.ResolveAfterRuns, after.ResolveAfterRuns
	if from != nil {
		detail["resolveAfterRunsFrom"] = *from
	}
	if to != nil {
		detail["resolveAfterRunsTo"] = *to
	}
	if (from == nil && to == nil) || (from != nil && to != nil && *from == *to) {
		return nil
	}
	return audit.Append(ctx, q, at, audit.Entry{
		Actor: person.Actor(), Action: audit.RulesChanged, ObjectType: audit.ObjectProject, ObjectID: project.String(), Project: project, Detail: detail,
	})
}

// lockProject is the id and the default branch of the project a path names, for a write: its row is held until the transaction
// ends, so that an archive, which updates the row, waits for the write and a write waits for it. A project that is archived takes
// no change to its rule.
func lockProject(ctx context.Context, q *db.Queries, slug string) (uuid.UUID, string, error) {
	held, err := q.LockProjectForChange(ctx, slug)
	switch {
	case errors.Is(err, store.ErrNoRows):
		return uuid.Nil, "", authz.ProjectNotFound()
	case err != nil:
		return uuid.Nil, "", err
	case held.Archived:
		return uuid.Nil, "", archive.Problem(slug)
	}
	return held.ID, held.DefaultBranch, nil
}

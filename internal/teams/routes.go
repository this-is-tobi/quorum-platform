package teams

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

type teamInput struct {
	Team string `path:"team" doc:"The team's slug."`
}

// NewTeam is what makes a team.
type NewTeam struct {
	Slug string `json:"slug" pattern:"^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$" doc:"Lower-case letters, digits, dots, underscores and hyphens, from 1 to 64 characters, starting and ending with a letter or a digit. It never changes."`
	Name string `json:"name" minLength:"1" maxLength:"100" pattern:"^[^\\x00-\\x1F\\x7F-\\x9F]*[^\\s\\x00-\\x1F\\x7F-\\x9F][^\\x00-\\x1F\\x7F-\\x9F]*$" patternDescription:"text with no control character, and more than spaces" doc:"The name people read, with no control character."`
}

// TeamChange is what an admin changes of a team, its name: its slug never changes.
type TeamChange struct {
	Name string `json:"name" minLength:"1" maxLength:"100" pattern:"^[^\\x00-\\x1F\\x7F-\\x9F]*[^\\s\\x00-\\x1F\\x7F-\\x9F][^\\x00-\\x1F\\x7F-\\x9F]*$" patternDescription:"text with no control character, and more than spaces" doc:"The name people read, with no control character."`
}

type createInput struct{ Body NewTeam }

type renameInput struct {
	Team string `path:"team" doc:"The team's slug."`
	Body TeamChange
}

type memberInput struct {
	Team      string `path:"team" doc:"The team's slug."`
	Principal string `path:"principal" format:"uuid" doc:"The id of the person, as the members' list names it."`
}

type listOutput struct {
	Body []TeamSummary `nullable:"false"`
}

type summaryOutput struct{ Body TeamSummary }

type teamOutput struct{ Body Team }

// Register adds the teams' routes, which are the organization's admin's, and the three that read and give the roles on
// one project, which an admin of that project holds too. clock is the time the audit trail dates a change by.
func Register(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	registerTeams(a, reg, s, clock)
	registerPeople(a, reg, s, clock)
	registerProject(a, reg, s, clock)
}

func registerTeams(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-teams",
		Method:      http.MethodGet,
		Path:        "/v1/teams",
		Summary:     "The teams, with how many people and projects each has",
		Tags:        []string{"teams"},
	}, authz.MembersRead, func(ctx context.Context, _ *struct{}) (*listOutput, error) {
		var rows []db.ListTeamsRow
		err := s.WithOrgRead(ctx, func(q *db.Queries) (err error) {
			rows, err = q.ListTeams(ctx)
			return err
		})
		if err != nil {
			return nil, err
		}
		listed := make([]TeamSummary, len(rows))
		for i, row := range rows {
			listed[i] = TeamSummary{Slug: row.Slug, Name: row.Name, People: int(row.People), Projects: int(row.Projects)}
		}
		return &listOutput{Body: listed}, nil
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "create-team",
		Method:        http.MethodPost,
		Path:          "/v1/teams",
		Summary:       "Make a team, with nobody in it and no role",
		Description:   "A slug another team has is 409 team.slug-taken.",
		Tags:          []string{"teams"},
		DefaultStatus: http.StatusCreated,
	}, authz.MembersWrite, func(ctx context.Context, in *createInput) (*summaryOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			id, err := q.CreateTeam(ctx, db.CreateTeamParams{Slug: in.Body.Slug, Name: in.Body.Name, CreatedBy: &actor.ID})
			if errors.Is(err, store.ErrNoRows) {
				return slugTaken()
			} else if err != nil {
				return err
			}
			return audit.Append(ctx, q, clock(), teamAct(actor, audit.TeamCreated, id, in.Body.Slug))
		})
		if err != nil {
			return nil, err
		}
		return &summaryOutput{Body: TeamSummary{Slug: in.Body.Slug, Name: in.Body.Name}}, nil
	})

	api.Register(a, reg, huma.Operation{
		OperationID: "get-team",
		Method:      http.MethodGet,
		Path:        "/v1/teams/{team}",
		Summary:     "One team, with its people and the roles it gives them",
		Tags:        []string{"teams"},
	}, authz.MembersRead, func(ctx context.Context, in *teamInput) (*teamOutput, error) {
		var out Team
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			team, err := teamOf(ctx, q, in.Team)
			if err != nil {
				return err
			}
			people, err := q.TeamMembers(ctx, team.ID)
			if err != nil {
				return err
			}
			projects, err := q.TeamProjects(ctx, team.ID)
			if err != nil {
				return err
			}
			out = Team{Slug: team.Slug, Name: team.Name, Members: make([]TeamMember, len(people)), Projects: make([]TeamProject, len(projects))}
			for i, person := range people {
				out.Members[i] = TeamMember{ID: person.ID, Name: person.Name, IssuerHost: issuerHost(person.Issuer), Subject: person.Subject}
			}
			for i, project := range projects {
				out.Projects[i] = TeamProject{Slug: project.Slug, Name: project.Name, Role: project.Role, Archived: project.Archived}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return &teamOutput{Body: out}, nil
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID: "rename-team",
		Method:      http.MethodPatch,
		Path:        "/v1/teams/{team}",
		Summary:     "Change a team's name",
		Description: "The slug never changes.",
		Tags:        []string{"teams"},
	}, authz.MembersWrite, func(ctx context.Context, in *renameInput) (*summaryOutput, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		var team db.TeamBySlugRow
		err = s.WithOrg(ctx, func(q *db.Queries) error {
			id, err := lockTeam(ctx, q, in.Team)
			if err != nil {
				return err
			}
			if team, err = teamOf(ctx, q, in.Team); err != nil || team.Name == in.Body.Name {
				return err
			}
			team.Name = in.Body.Name
			if err := q.RenameTeam(ctx, db.RenameTeamParams{ID: id, Name: in.Body.Name}); err != nil {
				return err
			}
			return audit.Append(ctx, q, clock(), teamAct(actor, audit.TeamRenamed, id, in.Team))
		})
		if err != nil {
			return nil, err
		}
		return &summaryOutput{Body: summaryOf(team)}, nil
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "delete-team",
		Method:        http.MethodDelete,
		Path:          "/v1/teams/{team}",
		Summary:       "Delete a team, and end every role it gave",
		Description:   "Its people keep the roles they hold otherwise.",
		Tags:          []string{"teams"},
		DefaultStatus: http.StatusNoContent,
	}, authz.MembersWrite, func(ctx context.Context, in *teamInput) (*struct{}, error) {
		actor, err := authn.Require(ctx)
		if err != nil {
			return nil, err
		}
		return nil, s.WithOrg(ctx, func(q *db.Queries) error {
			id, err := lockTeam(ctx, q, in.Team)
			if err != nil {
				return err
			}
			team, err := teamOf(ctx, q, in.Team)
			if err != nil {
				return err
			}
			if err := q.DeleteTeam(ctx, id); err != nil {
				return err
			}
			entry := teamAct(actor, audit.TeamDeleted, id, in.Team)
			entry.Detail["people"], entry.Detail["projects"] = int(team.People), int(team.Projects)
			return audit.Append(ctx, q, clock(), entry)
		})
	})
}

// changePeople puts a person in a team or takes them out of it, which write does, holding the team's row. It reports how many
// rows it wrote: none for a person who was in the team already, or was not, which changes nothing and leaves no entry.
func changePeople(ctx context.Context, s *store.Store, in *memberInput, action audit.Action, at time.Time,
	write func(q *db.Queries, actor authn.Principal, team, person uuid.UUID) (int64, error),
) error {
	actor, err := authn.Require(ctx)
	if err != nil {
		return err
	}
	person, err := uuid.Parse(in.Principal)
	if err != nil {
		return err
	}
	return s.WithOrg(ctx, func(q *db.Queries) error {
		team, err := lockTeam(ctx, q, in.Team)
		if err != nil {
			return err
		}
		if written, err := write(q, actor, team, person); err != nil || written == 0 {
			return err
		}
		entry := teamAct(actor, action, team, in.Team)
		entry.Detail["person"] = person.String()
		return audit.Append(ctx, q, at, entry)
	})
}

// registerPeople adds the two routes that say who is in a team.
func registerPeople(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "add-team-member",
		Method:        http.MethodPut,
		Path:          "/v1/teams/{team}/members/{principal}",
		Summary:       "Put a person in a team",
		Description:   "They hold the team's role on each of its projects from their next request. A person who is in it stays in it.",
		Tags:          []string{"teams"},
		DefaultStatus: http.StatusNoContent,
	}, authz.MembersWrite, func(ctx context.Context, in *memberInput) (*struct{}, error) {
		return nil, changePeople(ctx, s, in, audit.TeamMemberAdded, clock(), func(q *db.Queries, actor authn.Principal, team, person uuid.UUID) (int64, error) {
			if err := requirePerson(ctx, q, person); err != nil {
				return 0, err
			}
			return q.AddTeamMember(ctx, db.AddTeamMemberParams{SubjectID: person, ObjectID: team, CreatedBy: &actor.ID})
		})
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "remove-team-member",
		Method:        http.MethodDelete,
		Path:          "/v1/teams/{team}/members/{principal}",
		Summary:       "Take a person out of a team",
		Description:   "The roles they held through it end at their next request. A person who is not in it is 204 too.",
		Tags:          []string{"teams"},
		DefaultStatus: http.StatusNoContent,
	}, authz.MembersWrite, func(ctx context.Context, in *memberInput) (*struct{}, error) {
		return nil, changePeople(ctx, s, in, audit.TeamMemberRemoved, clock(), func(q *db.Queries, _ authn.Principal, team, person uuid.UUID) (int64, error) {
			return q.RemoveTeamMember(ctx, db.RemoveTeamMemberParams{SubjectID: person, ObjectID: team})
		})
	})
}

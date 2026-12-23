package teams

import (
	"context"
	"errors"
	"net/http"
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

// ProjectMembers is who holds what on a project.
type ProjectMembers struct {
	People []ProjectMember `json:"people" nullable:"false" doc:"Everyone who signed in, by name, those who hold no role on the project included: a role is given from this list."`
	Teams  []ProjectTeam   `json:"teams" nullable:"false" doc:"Every team, by name, those that hold no role on the project included."`
}

// ProjectMember is a person, and the roles that reach them on a project. It says nothing of what they hold elsewhere.
type ProjectMember struct {
	ID         uuid.UUID    `json:"id" format:"uuid" doc:"The person's id in the platform, which names them in the request that sets their role."`
	Name       string       `json:"name" doc:"The person's name, as the identity provider gave it at their last sign-in."`
	IssuerHost string       `json:"issuerHost" doc:"The host of the issuer they signed in through, which names it; empty for the local sign-in."`
	Subject    string       `json:"subject" doc:"The person's subject at the issuer: with the issuer, what identifies them."`
	Role       string       `json:"role" enum:"viewer,triager,admin,none" doc:"The highest role they hold on the project, none while they hold none."`
	Own        string       `json:"own" enum:"viewer,triager,admin,none" doc:"The role given to them on the project itself, which set-project-member sets."`
	Sources    []RoleSource `json:"sources" nullable:"false" doc:"Every role that reaches them on the project: the organization's, their own there, then their teams' by name."`
}

// RoleSource is one role that reaches a person on a project, and where it comes from.
type RoleSource struct {
	From string   `json:"from" enum:"organization,project,team" doc:"Where the role is held."`
	Team *TeamRef `json:"team,omitempty" doc:"The team that gives it, for a team's."`
	Role string   `json:"role" enum:"viewer,triager,admin" doc:"The role."`
}

// TeamRef names a team.
type TeamRef struct {
	Slug string `json:"slug" doc:"The team's slug."`
	Name string `json:"name" doc:"The team's name."`
}

// ProjectTeam is a team, and the role it gives its people on a project.
type ProjectTeam struct {
	Slug   string `json:"slug" doc:"The team's slug, which names it in the request that sets its role."`
	Name   string `json:"name" doc:"The team's name."`
	People int    `json:"people" doc:"How many people are in it."`
	Role   string `json:"role" enum:"viewer,triager,admin,none" doc:"The role it gives them on the project, none while it gives none."`
}

type projectInput struct {
	Project string `path:"project" doc:"The project's slug."`
}

type roleBody struct {
	Role string `json:"role" enum:"viewer,triager,admin,none" doc:"The role to give on the project, or none to take away the one given there."`
}

type setMemberInput struct {
	Project   string `path:"project" doc:"The project's slug."`
	Principal string `path:"principal" format:"uuid" doc:"The id of the person, as the list names it."`
	Body      roleBody
}

type setTeamInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Team    string `path:"team" doc:"The team's slug."`
	Body    roleBody
}

type projectMembersOutput struct{ Body ProjectMembers }

func ownRole() *problem.Problem {
	return problem.New(http.StatusConflict, "member.own-role", "You cannot change your own role on this project: ask another admin.")
}

// orNone is a role as the API writes it.
func orNone(role string) string {
	if role == "" {
		return noRole
	}
	return role
}

func registerProject(a huma.API, reg *routes.Registry, s *store.Store, clock func() time.Time) {
	api.Register(a, reg, huma.Operation{
		OperationID: "list-project-members",
		Method:      http.MethodGet,
		Path:        "/v1/projects/{project}/members",
		Summary:     "Who holds which role on a project, and where each role comes from",
		Description: "Everyone who signed in and every team, so that a role can be given to any of them. What they hold on another project, " +
			"and when they were last seen, is not said.",
		Tags: []string{"projects"},
	}, authz.MembersRead, func(ctx context.Context, in *projectInput) (*projectMembersOutput, error) {
		var out ProjectMembers
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			project, err := q.ProjectIDBySlug(ctx, in.Project)
			if errors.Is(err, store.ErrNoRows) {
				return authz.ProjectNotFound()
			} else if err != nil {
				return err
			}
			out, err = membersOf(ctx, q, project)
			return err
		})
		if err != nil {
			return nil, err
		}
		return &projectMembersOutput{Body: out}, nil
	})

	const refusals = "A person who is no admin of the organization changes neither their own role nor that of a team they are in: 409 member.own-role. " +
		"A project that is archived changes none: 409 project.archived."

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "set-project-member",
		Method:        http.MethodPut,
		Path:          "/v1/projects/{project}/members/{principal}",
		Summary:       "Give a person a role of their own on a project, change it or take it away",
		Description:   "The roles that reach them from the organization and from their teams stay, and the highest counts. " + refusals,
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusNoContent,
	}, authz.MembersWrite, func(ctx context.Context, in *setMemberInput) (*struct{}, error) {
		person, err := uuid.Parse(in.Principal)
		if err != nil {
			return nil, err
		}
		return nil, change(ctx, s, in.Project, in.Body.Role, clock(), func(q *db.Queries, actor authn.Principal, project uuid.UUID) (given, error) {
			none := given{}
			if err := requirePerson(ctx, q, person); err != nil {
				return none, err
			}
			if err := refuseOwn(ctx, q, actor, project, person == actor.ID); err != nil {
				return none, err
			}
			held, err := q.OwnProjectRole(ctx, db.OwnProjectRoleParams{SubjectID: person, ObjectID: project})
			if err != nil {
				return none, err
			}
			if in.Body.Role == noRole {
				err = q.DeleteProjectRole(ctx, db.DeleteProjectRoleParams{SubjectID: person, ObjectID: project})
			} else {
				err = q.SetProjectRole(ctx, db.SetProjectRoleParams{SubjectID: person, Relation: in.Body.Role, ObjectID: project, CreatedBy: &actor.ID})
			}
			return given{action: audit.ProjectMemberRoleChanged, object: audit.ObjectPerson, id: person, from: orNone(held)}, err
		})
	})

	api.RegisterStepUp(a, reg, huma.Operation{
		OperationID:   "set-project-team",
		Method:        http.MethodPut,
		Path:          "/v1/projects/{project}/teams/{team}",
		Summary:       "Give a team a role on a project, change it or take it away",
		Description:   "Everyone in the team holds it from their next request. " + refusals,
		Tags:          []string{"projects"},
		DefaultStatus: http.StatusNoContent,
	}, authz.MembersWrite, func(ctx context.Context, in *setTeamInput) (*struct{}, error) {
		return nil, change(ctx, s, in.Project, in.Body.Role, clock(), func(q *db.Queries, actor authn.Principal, project uuid.UUID) (given, error) {
			none := given{}
			team, err := lockTeam(ctx, q, in.Team)
			if err != nil {
				return none, err
			}
			theirs, err := q.IsInTeam(ctx, db.IsInTeamParams{SubjectID: actor.ID, ObjectID: team})
			if err != nil {
				return none, err
			}
			if err := refuseOwn(ctx, q, actor, project, theirs); err != nil {
				return none, err
			}
			held, err := q.TeamRole(ctx, db.TeamRoleParams{TeamID: team, ProjectID: project})
			if err != nil {
				return none, err
			}
			if in.Body.Role == noRole {
				err = q.DeleteTeamRole(ctx, db.DeleteTeamRoleParams{TeamID: team, ProjectID: project})
			} else {
				err = q.SetTeamRole(ctx, db.SetTeamRoleParams{TeamID: team, ProjectID: project, Relation: in.Body.Role, CreatedBy: &actor.ID})
			}
			return given{action: audit.ProjectTeamRoleChanged, object: audit.ObjectTeam, id: team, team: in.Team, from: orNone(held)}, err
		})
	})
}

// membersOf reads who holds what on a project, in the transaction q belongs to.
func membersOf(ctx context.Context, q *db.Queries, project uuid.UUID) (ProjectMembers, error) {
	people, err := q.ListMembers(ctx)
	if err != nil {
		return ProjectMembers{}, err
	}
	held, err := q.ProjectRoleSources(ctx, project)
	if err != nil {
		return ProjectMembers{}, err
	}
	teams, err := q.ProjectTeams(ctx, project)
	if err != nil {
		return ProjectMembers{}, err
	}

	sources := map[uuid.UUID][]RoleSource{}
	for _, row := range held {
		source := RoleSource{From: row.Source, Role: row.Role}
		if row.Source == "team" {
			source.Team = &TeamRef{Slug: row.TeamSlug, Name: row.TeamName}
		}
		sources[row.SubjectID] = append(sources[row.SubjectID], source)
	}
	out := ProjectMembers{People: make([]ProjectMember, len(people)), Teams: make([]ProjectTeam, len(teams))}
	for i, person := range people {
		member := ProjectMember{
			ID: person.ID, Name: person.Name, IssuerHost: issuerHost(person.Issuer), Subject: person.Subject,
			Own: noRole, Sources: append([]RoleSource{}, sources[person.ID]...),
		}
		var highest authz.Role
		for _, source := range member.Sources {
			highest = authz.Higher(highest, authz.Role(source.Role))
			if source.From == "project" {
				member.Own = source.Role
			}
		}
		member.Role = orNone(string(highest))
		out.People[i] = member
	}
	for i, team := range teams {
		out.Teams[i] = ProjectTeam{Slug: team.Slug, Name: team.Name, People: int(team.People), Role: orNone(team.Role)}
	}
	return out, nil
}

// given is a role on a project that was given, changed or taken away: whose it is, and what they held there before.
type given struct {
	action audit.Action
	object string
	id     uuid.UUID
	// team is the team's slug, empty for a person.
	team string
	from string
}

// change runs a change of a role on a project to the role to, in a transaction that holds the project's row: an archive waits
// for it, and it finds the project archived once one was made. The audit trail holds a role that changed, and nothing for one
// that was held already.
func change(ctx context.Context, s *store.Store, slug, to string, at time.Time,
	write func(q *db.Queries, actor authn.Principal, project uuid.UUID) (given, error),
) error {
	actor, err := authn.Require(ctx)
	if err != nil {
		return err
	}
	return s.WithOrg(ctx, func(q *db.Queries) error {
		project, err := q.LockProjectForChange(ctx, slug)
		switch {
		case errors.Is(err, store.ErrNoRows):
			return authz.ProjectNotFound()
		case err != nil:
			return err
		case project.Archived:
			return archive.Problem(slug)
		}
		role, err := write(q, actor, project.ID)
		if err != nil || role.from == to {
			return err
		}
		detail := map[string]any{"from": role.from, "to": to}
		if role.team != "" {
			detail["team"] = role.team
		}
		return audit.Append(ctx, q, at, audit.Entry{
			Actor: actor.Actor(), Action: role.action, ObjectType: role.object, ObjectID: role.id.String(), Project: project.ID, Detail: detail,
		})
	})
}

// refuseOwn refuses a change that reaches the actor's own role on the project, unless they are an admin of the
// organization, who holds every project and gains nothing by it: an admin by a team could otherwise make the role that ends
// with the team a role that stays.
func refuseOwn(ctx context.Context, q *db.Queries, actor authn.Principal, project uuid.UUID, theirs bool) error {
	if !theirs {
		return nil
	}
	held, err := authz.RolesOn(ctx, q, actor, project)
	if err != nil {
		return err
	}
	if held.Organization != authz.Admin {
		return ownRole()
	}
	return nil
}

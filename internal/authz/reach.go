package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ranks are the roles, the lowest first: each holds what the ones before it hold.
var ranks = []Role{Viewer, Triager, Admin}

// higher is the higher of two roles, where one the table does not know is none.
func higher(a, b Role) Role {
	if slices.Index(ranks, b) > slices.Index(ranks, a) {
		return b
	}
	return a
}

// Roles are the roles a person holds where a permission is asked: the one in the organization, and the highest of all that
// reach the project, which are the organization's, their own on the project and those of the teams they are in.
type Roles struct{ Organization, Project Role }

// add counts one more role, of the organization's or of the project's.
func (r *Roles) add(role Role, organization bool) {
	if organization {
		r.Organization = higher(r.Organization, role)
	}
	r.Project = higher(r.Project, role)
}

// PermissionsOn is what the roles let a person do on the project: what the highest holds, less what is the organization's to
// give, unless they hold that there. It is empty for a person who holds none.
func PermissionsOn(held Roles) []routes.Permission {
	return slices.DeleteFunc(PermissionsOf(held.Project), func(permission routes.Permission) bool {
		return slices.Contains(organizationAlone, permission) && !slices.Contains(permissions[held.Organization], permission)
	})
}

// RolesOn reads the roles p holds on a project, in the transaction q belongs to. A project that does not exist is read as any
// other is, so that the two take as long: an organization's role is held on it, and no other.
func RolesOn(ctx context.Context, q *db.Queries, p authn.Principal, project uuid.UUID) (Roles, error) {
	var held Roles
	if p.ID == uuid.Nil {
		return held, nil
	}
	rows, err := q.RolesOnProject(ctx, db.RolesOnProjectParams{SubjectID: p.ID, ProjectID: project})
	for _, row := range rows {
		held.add(Role(row.Relation), row.Source == "organization")
	}
	return held, err
}

// HoldsIn says whether p holds a permission on a project, read in the transaction q belongs to. It is for a handler that
// decides on what a person may do inside a transaction of its own, which Check could not be asked from without taking a second
// connection of the pool while it holds the first. A submit token holds one permission over one project and a CI job has no
// role, so neither holds one here. A read that fails is an error and never a refusal read as a role.
func HoldsIn(ctx context.Context, q *db.Queries, p authn.Principal, permission routes.Permission, project uuid.UUID) (bool, error) {
	if p.Scope != nil {
		return false, nil
	}
	held, err := RolesOn(ctx, q, p, project)
	if err != nil {
		return false, err
	}
	return slices.Contains(PermissionsOn(held), permission), nil
}

// Reach is the projects a read may show a person: every one, or those listed. Its zero value is none, so that a read that
// was given no reach shows nothing.
type Reach struct {
	All      bool
	Projects []uuid.UUID
}

// Holds says whether the reach holds a project.
func (r Reach) Holds(project uuid.UUID) bool { return r.All || slices.Contains(r.Projects, project) }

// Held is every role a person holds: the one in the organization, and the highest of their own and their teams' on each
// project. Its zero value is no role at all.
type Held struct {
	organization Role
	projects     map[uuid.UUID]Role
}

// HeldBy reads every role p holds, in the transaction q belongs to, which is the one that reads what it narrows: a role taken
// away and a project's rows are then of one moment. A submit token holds none: the one project it names is asked by the route
// it is for.
func HeldBy(ctx context.Context, q *db.Queries, p authn.Principal) (Held, error) {
	if p.ID == uuid.Nil || p.Scope != nil {
		return Held{}, nil
	}
	rows, err := q.RolesHeld(ctx, p.ID)
	if err != nil {
		return Held{}, err
	}
	held := Held{projects: map[uuid.UUID]Role{}}
	for _, row := range rows {
		if row.ProjectID == nil {
			held.organization = higher(held.organization, Role(row.Relation))
		} else {
			held.projects[*row.ProjectID] = higher(held.projects[*row.ProjectID], Role(row.Relation))
		}
	}
	return held, nil
}

// On is the roles held on a project.
func (h Held) On(project uuid.UUID) Roles {
	return Roles{Organization: h.organization, Project: higher(h.organization, h.projects[project])}
}

// Reach is the projects a permission is held on.
func (h Held) Reach(permission routes.Permission) Reach {
	if slices.Contains(permissions[h.organization], permission) {
		return Reach{All: true}
	}
	var reach Reach
	for project := range h.projects {
		if slices.Contains(PermissionsOn(h.On(project)), permission) {
			reach.Projects = append(reach.Projects, project)
		}
	}
	return reach
}

// ReachOf is the projects p holds a permission on, read as HeldBy reads them.
func ReachOf(ctx context.Context, q *db.Queries, p authn.Principal, permission routes.Permission) (Reach, error) {
	held, err := HeldBy(ctx, q, p)
	return held.Reach(permission), err
}

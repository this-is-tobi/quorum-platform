// Package authz decides what a person may do. Every route names the permission it
// needs, and one function, Check, answers for each of them before the route's
// handler runs: the handler never decides access itself.
//
// A role is held in the organization, which every project inherits, or on one project, by
// the person or through a team they are in: the highest counts. A person who holds none on
// a project is told nothing of it, not that it exists.
package authz

import (
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Role is what a person may do, in the organization or on a project.
type Role string

const (
	// Viewer reads what the platform holds.
	Viewer Role = "viewer"
	// Triager is a viewer who also uploads results and decides findings.
	Triager Role = "triager"
	// Admin is a triager who also changes a project, its rules and what it trusts of CI, and gives the roles on it. In
	// the organization they add and archive projects too, and read what the platform chose.
	Admin Role = "admin"
)

// The atoms of the roles' table, which routes name.
const (
	ProjectsRead routes.Permission = "projects.read"
	// ProjectsWrite changes a project's details and what it trusts of CI.
	ProjectsWrite routes.Permission = "projects.write"
	// ProjectsManage adds, archives and restores projects.
	ProjectsManage routes.Permission = "projects.manage"
	RunsRead       routes.Permission = "runs.read"
	RunsUpload     routes.Permission = "runs.upload"
	FindingsRead   routes.Permission = "findings.read"
	DecisionsWrite routes.Permission = "decisions.write"
	// FindingsExport takes the findings of a project out of the platform, in one file.
	FindingsExport routes.Permission = "findings.export"
	SettingsRead   routes.Permission = "settings.read"
	SettingsWrite  routes.Permission = "settings.write"
	MembersRead    routes.Permission = "members.read"
	MembersWrite   routes.Permission = "members.write"
	// AuditRead reads the audit trail.
	AuditRead routes.Permission = "audit.read"
)

// permissions are what each role holds. proofs.view and keys.manage are reserved for the
// versions that need them and are granted to no role: they are not atoms either, so a
// route cannot name one before its version registers it.
var permissions = func() map[Role][]routes.Permission {
	viewer := []routes.Permission{ProjectsRead, RunsRead, FindingsRead}
	triager := append(slices.Clone(viewer), RunsUpload, DecisionsWrite, FindingsExport)
	admin := append(slices.Clone(triager), ProjectsWrite, ProjectsManage, MembersRead, MembersWrite, SettingsRead, SettingsWrite, AuditRead)
	return map[Role][]routes.Permission{Viewer: viewer, Triager: triager, Admin: admin}
}()

// organizationAlone are the permissions no role on a project holds, however high: adding and archiving projects, and reading
// what the platform chose and what everyone did, are the organization's.
var organizationAlone = []routes.Permission{ProjectsManage, SettingsRead, AuditRead}

// init makes the atoms known to the registry of routes, which refuses a route that
// names a permission nothing defines. Whatever names one of these constants imports
// this package, so the atoms are registered by the time the route is added.
func init() {
	routes.Atoms(permissions[Admin]...)
}

// PermissionsOf is what a role may do, empty for a role the table does not know.
func PermissionsOf(role Role) []routes.Permission {
	return slices.Clone(permissions[role])
}

// The kinds of object a permission is asked of, which are what a route may ask it of.
const (
	KindOrganization = routes.Organization
	KindProject      = routes.Project
	// KindHeld is any project the person holds the permission on, and names none.
	KindHeld = routes.Held
)

// Object is what a permission is asked of: the organization, one of its projects, or any.
type Object struct {
	Kind routes.Of
	ID   uuid.UUID
}

// source is what a Checker reads the roles and the projects from: the store, which a test
// may stand a counting reader in front of.
type source interface {
	Org() uuid.UUID
	WithOrgRead(ctx context.Context, fn func(*db.Queries) error) error
}

// Checker decides access from the roles the store holds. With no store it knows no role,
// so every permission that needs one is refused.
type Checker struct {
	source source
}

// New is a Checker that reads roles from s, which may be nil.
func New(s *store.Store) *Checker {
	if s == nil {
		return &Checker{}
	}
	return &Checker{source: s}
}

func required() *problem.Problem {
	return problem.New(http.StatusUnauthorized, "auth.required", "Sign in first.")
}

func denied() *problem.Problem {
	return problem.New(http.StatusForbidden, "authz.denied", "Your role cannot do this.")
}

// ProjectNotFound is the refusal of a person who holds no role on a project, which is the answer for a project that does
// not exist: the two are told apart by nothing.
func ProjectNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "project.not-found", "No such project.")
}

// TokenScope is the refusal of a submit token asked for what it does not hold, with the challenge RFC 6750 section 3
// asks of it. Check makes it, and so does an upload that finds its token held to another project than the route's.
func TokenScope() *problem.Problem {
	return problem.New(http.StatusForbidden, "auth.token-scope", "The submit token is for another project, or for submitting alone.").
		WithHeader("WWW-Authenticate", `Bearer error="insufficient_scope"`)
}

// roleIn reads p's role in the transaction q belongs to.
func roleIn(ctx context.Context, q *db.Queries, p authn.Principal) (Role, error) {
	relation, err := q.GetOrganizationRole(ctx, p.ID)
	if errors.Is(err, store.ErrNoRows) {
		return "", nil
	}
	return Role(relation), err
}

// Describe is what GET /v1/me shows of p's roles: the one in the organization and what it lets them do, as words, both
// empty while they hold none, and on how many projects they hold a role of their own or a team's.
func (c *Checker) Describe(ctx context.Context, p authn.Principal) (role string, permissions []string, projects int, err error) {
	if c.source == nil {
		return "", nil, 0, nil
	}
	var held Held
	err = c.source.WithOrgRead(ctx, func(q *db.Queries) (err error) {
		held, err = HeldBy(ctx, q, p)
		return err
	})
	for _, permission := range PermissionsOf(held.organization) {
		permissions = append(permissions, string(permission))
	}
	return string(held.organization), permissions, len(held.projects), err
}

// Check says whether p may do what permission names to obj: nil when they may, a 401
// problem when no one is signed in, a 404 when they hold no role on the project obj names,
// as for one that does not exist, and a 403 when their role does not hold it.
//
// A public permission and a session's are answered alone: neither reads a role. What is not
// known is refused: a permission no role holds, an object of no kind this version reads, and
// every atom when there is no store to read a role from.
//
// A principal with a scope, a submit token's, is held to it first: it holds the permission its scope names, over the
// project its scope names, and nothing else, whatever a role would give.
func (c *Checker) Check(ctx context.Context, p authn.Principal, permission routes.Permission, obj Object) error {
	if permission == routes.Public {
		return nil
	}
	if p.Scope == nil {
		if p.ID == uuid.Nil {
			return required()
		}
		if permission == routes.Session {
			return nil
		}
	}
	var held Roles
	if c.source != nil {
		if err := c.source.WithOrgRead(ctx, func(q *db.Queries) (err error) {
			held, err = rolesFor(ctx, q, p, obj)
			return err
		}); err != nil {
			return err
		}
	}
	return decide(p, permission, obj, held)
}

// rolesFor reads the roles p holds that count for an object, in the transaction q belongs to. Of any project, the
// project's is the highest they hold on one: since a role holds what every lower one does, it holds a permission exactly
// when they hold it on some project.
func rolesFor(ctx context.Context, q *db.Queries, p authn.Principal, obj Object) (Roles, error) {
	var held Roles
	// A CI job has no row, and so no role to read.
	if p.ID == uuid.Nil {
		return held, nil
	}
	switch obj.Kind {
	case KindProject:
		return RolesOn(ctx, q, p, obj.ID)
	case KindHeld:
		rows, err := q.RolesHeld(ctx, p.ID)
		for _, row := range rows {
			held.add(Role(row.Relation), row.ProjectID == nil)
		}
		return held, err
	case KindOrganization:
		role, err := roleIn(ctx, q, p)
		held.add(role, true)
		return held, err
	default:
		return held, nil
	}
}

// decide is what Check and Route answer once the roles are read: the one place a permission
// is held or not, so that the two never read a table differently.
//
// A scope is read before the person is: a submit token holds what its scope names and no more, and a CI job has no
// person to read a role of. With a scope, the permission must be the scope's, the object a project, and the project
// the scope's own; a project that does not exist has no id, which no scope names. The scope of a person's token also
// needs a role on the project that holds the permission, and a CI job's needs none.
//
// A person who holds no role on a project is answered as for one that does not exist, before anything else is said of the
// request: a 403 would say the project is there.
func decide(p authn.Principal, permission routes.Permission, obj Object, held Roles) error {
	switch {
	case permission == routes.Public:
		return nil
	case p.Scope != nil:
		if permission != p.Scope.Permission || obj.Kind != KindProject || obj.ID == uuid.Nil || obj.ID != p.Scope.Project {
			return TokenScope()
		}
		if p.ID == uuid.Nil {
			return nil
		}
	case p.ID == uuid.Nil:
		return required()
	case permission == routes.Session:
		return nil
	}
	var holds []routes.Permission
	switch obj.Kind {
	case KindOrganization:
		holds = permissions[held.Organization]
	case KindProject:
		if held.Project == "" {
			return ProjectNotFound()
		}
		holds = PermissionsOn(held)
	case KindHeld:
		holds = PermissionsOn(held)
	}
	if !slices.Contains(holds, permission) {
		return denied()
	}
	return nil
}

// access is what a request asks its permission of and the roles the person holds there, read in
// one transaction: the project the route's path names, the organization, or any project, and the
// roles that count for it. They are one snapshot, so a role and a project that changed between two
// reads are never decided on together, and a project request costs one read transaction here and not
// two. A project that does not exist is the project all the same, with no id, and the roles are read
// for it as for any: whoever holds a role in the organization reaches its handler, which answers
// 404, and whoever holds none is answered the same here.
//
// A read that fails is an error and never a role: the request is refused, not allowed.
func (c *Checker) access(ctx context.Context, p authn.Principal, route routes.Route, slug string) (Object, Roles, error) {
	object := Object{Kind: route.Of()}
	if c.source == nil {
		return object, Roles{}, nil
	}
	if object.Kind == KindOrganization {
		object.ID = c.source.Org()
	}
	var held Roles
	err := c.source.WithOrgRead(ctx, func(q *db.Queries) error {
		if object.Kind == KindProject && slug != "" {
			id, err := q.ProjectIDBySlug(ctx, slug)
			switch {
			case errors.Is(err, store.ErrNoRows):
			case err != nil:
				return err
			default:
				object.ID = id
			}
		}
		var err error
		held, err = rolesFor(ctx, q, p, object)
		return err
	})
	if err != nil {
		return Object{}, Roles{}, err
	}
	return object, held, nil
}

// Route is the registry's check of a request: the session's part, which authn answers
// for the route, then the permission's, which decide holds for what the route asks it of.
// A public route is served, and a session's needs the session alone, as authn says; an
// atom needs the role that holds it. A route that asks for a step-up asks it last, of who
// may do the act: anyone else is refused as on every other route, and is not sent to sign
// in again for nothing.
func (c *Checker) Route(r *http.Request, route routes.Route) error {
	if err := authn.Authenticate(r, route); err != nil {
		return err
	}
	if route.Permission == routes.Public || route.Permission == routes.Session {
		return nil
	}
	principal, err := authn.Require(r.Context())
	if err != nil {
		return err
	}
	object, held, err := c.access(r.Context(), principal, route, r.PathValue("project"))
	if err != nil {
		return err
	}
	if err := decide(principal, route.Permission, object, held); err != nil || !route.StepUp {
		return err
	}
	return authn.RequireRecent(r.Context())
}

// Package authz decides what a person may do. Every route names the permission it
// needs, and one function, Check, answers for each of them before the route's
// handler runs: the handler never decides access itself.
//
// A role is held at the organization's level, and a project inherits it. Check takes
// the project the request names all the same, so that the project memberships a later
// version adds change what Check reads and none of its callers.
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

// Role is what an organization lets a person do, as a whole.
type Role string

const (
	// Viewer reads what the platform holds.
	Viewer Role = "viewer"
	// Triager is a viewer who also uploads results and decides findings.
	Triager Role = "triager"
	// Admin is a triager who also adds projects and gives the roles.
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
	SettingsRead   routes.Permission = "settings.read"
	SettingsWrite  routes.Permission = "settings.write"
	MembersRead    routes.Permission = "members.read"
	MembersWrite   routes.Permission = "members.write"
)

// permissions are what each role holds. findings.export, proofs.view, keys.manage and
// audit.read are reserved for the versions that need them and are granted to no role:
// they are not atoms either, so a route cannot name one before its version registers it.
var permissions = func() map[Role][]routes.Permission {
	viewer := []routes.Permission{ProjectsRead, RunsRead, FindingsRead}
	triager := append(slices.Clone(viewer), RunsUpload, DecisionsWrite)
	admin := append(slices.Clone(triager), ProjectsWrite, ProjectsManage, MembersRead, MembersWrite, SettingsRead, SettingsWrite)
	return map[Role][]routes.Permission{Viewer: viewer, Triager: triager, Admin: admin}
}()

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

// The kinds of object a permission is asked of.
const (
	KindOrganization = "organization"
	KindProject      = "project"
)

// Object is what a permission is asked of: the organization, or one of its projects.
type Object struct {
	Kind string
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

// TokenScope is the refusal of a submit token asked for what it does not hold, with the challenge RFC 6750 section 3
// asks of it. Check makes it, and so does an upload that finds its token held to another project than the route's.
func TokenScope() *problem.Problem {
	return problem.New(http.StatusForbidden, "auth.token-scope", "The submit token is for another project, or for submitting alone.").
		WithHeader("WWW-Authenticate", `Bearer error="insufficient_scope"`)
}

// RoleOf is the role p holds in the organization, empty when they hold none. A failure
// of the database is returned as it is, and never read as a role.
func (c *Checker) RoleOf(ctx context.Context, p authn.Principal) (Role, error) {
	if c.source == nil || p.ID == uuid.Nil {
		return "", nil
	}
	var role Role
	err := c.source.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		role, err = roleIn(ctx, q, p)
		return err
	})
	return role, err
}

// roleIn reads p's role in the transaction q belongs to.
func roleIn(ctx context.Context, q *db.Queries, p authn.Principal) (Role, error) {
	relation, err := q.GetOrganizationRole(ctx, p.ID)
	if errors.Is(err, store.ErrNoRows) {
		return "", nil
	}
	return Role(relation), err
}

// HoldsIn says whether the role p holds in the organization, read in the transaction q belongs to, holds the permission. It
// is for a handler that decides on what a person may do inside a transaction of its own, which Check could not be asked from
// without taking a second connection of the pool while it holds the first. A submit token holds one permission over one
// project and a CI job has no role, so neither holds one here. A read that fails is an error and never a refusal read as a role.
func HoldsIn(ctx context.Context, q *db.Queries, p authn.Principal, permission routes.Permission) (bool, error) {
	if p.ID == uuid.Nil || p.Scope != nil {
		return false, nil
	}
	role, err := roleIn(ctx, q, p)
	if err != nil {
		return false, err
	}
	return slices.Contains(permissions[role], permission), nil
}

// Describe is p's role and what it lets them do, as words, which GET /v1/me shows: both
// empty while they hold none.
func (c *Checker) Describe(ctx context.Context, p authn.Principal) (role string, held []string, err error) {
	r, err := c.RoleOf(ctx, p)
	if err != nil {
		return "", nil, err
	}
	for _, permission := range PermissionsOf(r) {
		held = append(held, string(permission))
	}
	return string(r), held, nil
}

// Check says whether p may do what permission names to obj: nil when they may, a 401
// problem when no one is signed in, a 403 when their role does not hold it.
//
// A public permission and a session's are answered alone: neither reads a role. An atom
// is held when the principal's role at the organization holds it, and what is not known
// is refused: a permission no role holds, an object of no kind this version reads, and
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
	if !knownKind(obj.Kind) {
		return denied()
	}
	role, err := c.RoleOf(ctx, p)
	if err != nil {
		return err
	}
	return decide(p, permission, obj, role)
}

// decide is what Check and Route answer once the role is read: the one place a permission
// is held or not, so that the two never read a table differently.
//
// A scope is read before the person is: a submit token holds what its scope names and no more, and a CI job has no
// person to read a role of. With a scope, the permission must be the scope's, the object a project, and the project
// the scope's own; a project that does not exist has no id, which no scope names. The scope of a person's token also
// needs the role that holds the permission, and a CI job's needs none.
func decide(p authn.Principal, permission routes.Permission, obj Object, role Role) error {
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
	if !knownKind(obj.Kind) || !slices.Contains(permissions[role], permission) {
		return denied()
	}
	return nil
}

func knownKind(kind string) bool { return kind == KindOrganization || kind == KindProject }

// access is what a request asks its permission of and the role the person holds, read in
// one transaction: the project the route's path names, or the organization, and the role at
// the organization, which a project inherits. They are one snapshot, so a role and a project
// that changed between two reads are never decided on together, and a project request costs
// one read here and not two. A project that does not exist is the project all the same, with
// no id: its handler answers 404, and a request that would not be allowed is refused first.
//
// A read that fails is an error and never a role: the request is refused, not allowed.
func (c *Checker) access(ctx context.Context, p authn.Principal, route routes.Route, slug string) (Object, Role, error) {
	inProject := route.Of() == routes.Project
	object := Object{Kind: KindOrganization}
	if inProject {
		object.Kind = KindProject
	}
	if c.source == nil {
		return object, "", nil
	}
	if !inProject {
		object.ID = c.source.Org()
	}
	var role Role
	err := c.source.WithOrgRead(ctx, func(q *db.Queries) error {
		if inProject && slug != "" {
			id, err := q.ProjectIDBySlug(ctx, slug)
			switch {
			case errors.Is(err, store.ErrNoRows):
			case err != nil:
				return err
			default:
				object.ID = id
			}
		}
		// A CI job has no row, and so no role to read.
		if p.ID == uuid.Nil {
			return nil
		}
		var err error
		role, err = roleIn(ctx, q, p)
		return err
	})
	if err != nil {
		return Object{}, "", err
	}
	return object, role, nil
}

// Route is the registry's check of a request: the session's part, which authn answers
// for the route, then the permission's, which decide holds for the organization or the
// project the path names. A public route is served, and a session's needs the session
// alone, as authn says; an atom needs the role that holds it.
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
	object, role, err := c.access(r.Context(), principal, route, r.PathValue("project"))
	if err != nil {
		return err
	}
	return decide(principal, route.Permission, object, role)
}

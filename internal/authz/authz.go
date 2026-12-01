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
	"strings"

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
	ProjectsRead   routes.Permission = "projects.read"
	ProjectsWrite  routes.Permission = "projects.write"
	RunsRead       routes.Permission = "runs.read"
	RunsUpload     routes.Permission = "runs.upload"
	FindingsRead   routes.Permission = "findings.read"
	DecisionsWrite routes.Permission = "decisions.write"
	SettingsRead   routes.Permission = "settings.read"
	MembersRead    routes.Permission = "members.read"
	MembersWrite   routes.Permission = "members.write"
)

// permissions are what each role holds. findings.export, proofs.view, keys.manage and
// audit.read are reserved for the versions that need them and are granted to no role:
// they are not atoms either, so a route cannot name one before its version registers it.
var permissions = func() map[Role][]routes.Permission {
	viewer := []routes.Permission{ProjectsRead, RunsRead, FindingsRead}
	triager := append(slices.Clone(viewer), RunsUpload, DecisionsWrite)
	admin := append(slices.Clone(triager), ProjectsWrite, MembersRead, MembersWrite, SettingsRead)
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

// Checker decides access from the roles the store holds. With no store it knows no role,
// so every permission that needs one is refused.
type Checker struct {
	store *store.Store
}

// New is a Checker that reads roles from s, which may be nil.
func New(s *store.Store) *Checker { return &Checker{store: s} }

func required() *problem.Problem {
	return problem.New(http.StatusUnauthorized, "auth.required", "Sign in first.")
}

func denied() *problem.Problem {
	return problem.New(http.StatusForbidden, "authz.denied", "Your role cannot do this.")
}

// RoleOf is the role p holds in the organization, empty when they hold none. A failure
// of the database is returned as it is, and never read as a role.
func (c *Checker) RoleOf(ctx context.Context, p authn.Principal) (Role, error) {
	if c.store == nil || p.ID == uuid.Nil {
		return "", nil
	}
	var relation string
	err := c.store.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		relation, err = q.GetOrganizationRole(ctx, p.ID)
		return err
	})
	if errors.Is(err, store.ErrNoRows) {
		return "", nil
	}
	return Role(relation), err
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
func (c *Checker) Check(ctx context.Context, p authn.Principal, permission routes.Permission, obj Object) error {
	if permission == routes.Public {
		return nil
	}
	if p.ID == uuid.Nil {
		return required()
	}
	if permission == routes.Session {
		return nil
	}
	if obj.Kind != KindOrganization && obj.Kind != KindProject {
		return denied()
	}
	role, err := c.RoleOf(ctx, p)
	if err != nil {
		return err
	}
	if !slices.Contains(permissions[role], permission) {
		return denied()
	}
	return nil
}

// ObjectOf is what a request asks its permission of: the project its path names, or the
// organization. A project that does not exist is the project all the same, with no id:
// its handler answers 404, and a request that would not be allowed is refused first.
func (c *Checker) ObjectOf(r *http.Request, route routes.Route) (Object, error) {
	if c.store == nil {
		return Object{Kind: kindOf(route)}, nil
	}
	if kindOf(route) != KindProject {
		return Object{Kind: KindOrganization, ID: c.store.Org()}, nil
	}
	object := Object{Kind: KindProject}
	slug := r.PathValue("project")
	if slug == "" {
		return object, nil
	}
	err := c.store.WithOrgRead(r.Context(), func(q *db.Queries) error {
		id, err := q.ProjectIDBySlug(r.Context(), slug)
		if errors.Is(err, store.ErrNoRows) {
			return nil
		}
		object.ID = id
		return err
	})
	return object, err
}

func kindOf(route routes.Route) string {
	if strings.Contains(route.Pattern, "{project}") {
		return KindProject
	}
	return KindOrganization
}

// Route is the registry's check of a request: the session's part, which authn answers
// for the route, then the permission's, which Check decides for the organization or
// the project the path names. A public route is served, and a session's needs the
// session alone, as authn says; an atom needs the role that holds it.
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
	object, err := c.ObjectOf(r, route)
	if err != nil {
		return err
	}
	return c.Check(r.Context(), principal, route.Permission, object)
}

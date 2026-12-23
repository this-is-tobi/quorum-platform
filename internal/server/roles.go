package server

import (
	"context"
	"log/slog"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// wireRoles gives the sign-in what it asks of the roles. authn imports neither authz nor
// members, which both import it (PF1), so the server hands it two functions: what a person's
// role and permissions are, for GET /v1/me, and the naming of the first admin, which runs in the
// transaction that begins a session. A function a caller already set is left as it is.
func wireRoles(cfg config.Config, deps Deps, checker *authz.Checker, issuer string) {
	s := deps.Sessions
	if s == nil {
		return
	}
	if s.RoleOf == nil {
		s.RoleOf = checker.Describe
	}
	if s.OnSignIn == nil {
		s.OnSignIn = bootstrapAtSignIn(cfg, deps.Clock, deps.Logger)
	}
	if s.NoAdmin == nil && deps.Store != nil {
		s.NoAdmin = noAdmin(deps.Store, issuer)
	}
}

// rolesOf is each role of the platform with the permissions it holds, as authz's table gives them, the lowest
// first: what GET /v1/config says, for the pages that tell a person which role can do what theirs cannot.
// The server reads the table here because internal/api may not (PF1).
func rolesOf() []api.Role {
	named := []authz.Role{authz.Viewer, authz.Triager, authz.Admin}
	roles := make([]api.Role, 0, len(named))
	for _, role := range named {
		held := authz.PermissionsOf(role)
		permissions := make([]string, len(held))
		for i, permission := range held {
			permissions[i] = string(permission)
		}
		roles = append(roles, api.Role{Name: string(role), Permissions: permissions})
	}
	return roles
}

// noAdmin says whether the organization has no admin among the people the issuer signs in:
// what a person with no role is told, so that they know the first admin is still to be named.
func noAdmin(st *store.Store, issuer string) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		var has bool
		err := st.WithOrgRead(ctx, func(q *db.Queries) error {
			var err error
			has, err = q.OrganizationHasAdmin(ctx, issuer)
			return err
		})
		return !has, err
	}
}

// bootstrapAtSignIn names the first admin at the sign-in of the subject
// QUORUM_PLATFORM_BOOTSTRAP_ADMIN holds, at the configured issuer alone: a person of
// another issuer who has the same subject is no one the deployment named. With no subject
// named it does nothing and returns no function. In the local mode there is no issuer, and
// the local admin is the one who signs in: it is given the admin role at every sign-in.
func bootstrapAtSignIn(cfg config.Config, clock func() time.Time, logger *slog.Logger) func(context.Context, *db.Queries, authn.Principal) error {
	if cfg.OIDC == nil {
		return bootstrapTheLocalAdmin(clock)
	}
	if cfg.BootstrapAdmin == "" {
		return nil
	}
	return func(ctx context.Context, q *db.Queries, p authn.Principal) error {
		if p.Issuer != cfg.OIDC.Issuer {
			return nil
		}
		return members.Bootstrap(ctx, q, p, cfg.BootstrapAdmin, clock(), logger)
	}
}

// bootstrapTheLocalAdmin gives the local admin the admin role at every sign-in, whatever
// admins the organization has (PF51): the one who can sign in in the local mode is this one,
// and a database that an issuer's admin was in first must not lock them out. It is no
// bootstrap of members.Bootstrap's kind, whose log names QUORUM_PLATFORM_BOOTSTRAP_ADMIN, which
// is not where this subject comes from, and it says nothing: the start log's sign-in line
// already says what the mode is.
func bootstrapTheLocalAdmin(clock func() time.Time) func(context.Context, *db.Queries, authn.Principal) error {
	return func(ctx context.Context, q *db.Queries, p authn.Principal) error {
		return members.GrantLocalAdmin(ctx, q, p, clock())
	}
}

// signInIssuer is the issuer of the people who can sign in: the configured one, or `local` in
// the local mode. The organization's admins that count are theirs (PF52).
func signInIssuer(cfg config.Config) string {
	if cfg.OIDC != nil {
		return cfg.OIDC.Issuer
	}
	return authn.LocalIssuer
}

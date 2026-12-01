package server

import (
	"context"
	"log/slog"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// wireRoles gives the sign-in what it asks of the roles. authn imports neither authz nor
// members, which both import it (PF1), so the server hands it two functions: what a person's
// role and permissions are, for GET /v1/me, and the naming of the first admin, which runs in the
// transaction that begins a session. A function a caller already set is left as it is.
func wireRoles(cfg config.Config, deps Deps, checker *authz.Checker) {
	s := deps.Sessions
	if s == nil {
		return
	}
	if s.RoleOf == nil {
		s.RoleOf = checker.Describe
	}
	if s.OnSignIn == nil {
		s.OnSignIn = bootstrapAtSignIn(cfg, deps.Logger)
	}
}

// bootstrapAtSignIn names the first admin at the sign-in of the subject
// QUORUM_PLATFORM_BOOTSTRAP_ADMIN holds, at the configured issuer alone: a person of
// another issuer who has the same subject is no one the deployment named. With no
// subject named, or no issuer, as in the local mode, where the local admin is the one admin,
// it does nothing and returns no function.
func bootstrapAtSignIn(cfg config.Config, logger *slog.Logger) func(context.Context, *db.Queries, authn.Principal) error {
	if cfg.BootstrapAdmin == "" || cfg.OIDC == nil {
		return nil
	}
	return func(ctx context.Context, q *db.Queries, p authn.Principal) error {
		if p.Issuer != cfg.OIDC.Issuer {
			return nil
		}
		return members.Bootstrap(ctx, q, p, cfg.BootstrapAdmin, logger)
	}
}

package server

import (
	"context"
	"errors"
	"log/slog"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// signIn builds the OIDC sign-in from the settings and the secrets authn.Load read:
// the provider's discovery, then the sessions it begins, kept in the database. A
// provider refused at start is the settings' problem, and the server does not start.
func signIn(ctx context.Context, cfg config.Config, deps Deps) (*authn.Sessions, error) {
	if deps.Store == nil {
		return nil, errors.New("the OIDC sign-in keeps its sessions in the database, and the server was given none")
	}
	o, err := authn.NewOIDC(ctx, *cfg.OIDC, cfg.PublicURL, deps.Secrets)
	if err != nil {
		return nil, err
	}
	return &authn.Sessions{
		Store: deps.Store, OIDC: o, Secrets: deps.Secrets,
		Idle: cfg.SessionIdle, Max: cfg.SessionMax, Clock: deps.Clock,
	}, nil
}

// issuerReadiness tells readiness, under the issuer's own source, whether the
// identity provider answered at start, and the log why not. It is why the issuer
// has not answered, nil when it has or there is none.
func issuerReadiness(deps Deps) error {
	if deps.Sessions == nil || deps.Sessions.OIDC == nil {
		return nil
	}
	ready, cause := deps.Sessions.OIDC.Ready()
	if ready {
		return nil
	}
	if cause == nil {
		cause = errors.New("the issuer was never asked")
	}
	deps.Readiness.Set(SourceOIDC, false, authn.NotReadyReason)
	logIssuer(deps.Logger, cause)
	return cause
}

// watchIssuer asks an issuer that did not answer again, every IssuerRetryEvery, until
// it does, then tells readiness. The log says each new reason once, not each look.
func watchIssuer(ctx context.Context, deps Deps, last error) {
	said := last.Error()
	deps.Sessions.OIDC.Watch(ctx, deps.IssuerRetryEvery, func(ready bool, cause error) {
		if ready {
			deps.Readiness.Set(SourceOIDC, true, "")
			deps.Logger.Info("the OIDC issuer answered")
			return
		}
		if cause.Error() != said {
			logIssuer(deps.Logger, cause)
			said = cause.Error()
		}
	})
}

// logIssuer says why the issuer is not ready: it did not answer, or its discovery
// document is refused, as a later look may find.
func logIssuer(logger *slog.Logger, cause error) {
	var problem config.Problem
	if errors.As(cause, &problem) {
		logger.Warn("the OIDC issuer's discovery document is refused", "problem", problem.String())
		return
	}
	logger.Warn(authn.NotReadyReason, "cause", cause.Error())
}

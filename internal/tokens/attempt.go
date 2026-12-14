package tokens

import (
	"context"
	"errors"

	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// attempt is what an exchange learned as it went, for the line the log keeps of it.
type attempt struct {
	// project is the slug the form's resource named, once it is read.
	project string
	// claims are the token's, once they verified.
	claims *citrust.Claims
	// reason is which claim failed, in the words of Decision 8, and issuerHost the host of the trusted issuer a refused
	// token names, and cause what an unavailable issuer left: what the platform met.
	reason, issuerHost string
	cause              error
	// device says that the request was a poll of a device code, which the log names so and says no more of than its outcome.
	device bool
}

// record writes the one line an exchange leaves in the log: what it came to, and what a person who fixes a workflow
// needs to know of why, which the answer withholds for a binding that refuses. Never the CI's token, the submit
// token, a hash of either or the token's subject. A poll of a device code leaves its outcome and nothing else: no code of
// the sign-in, no hash of one, and no one's name.
func (s *service) record(ctx context.Context, a *attempt, err error) {
	outcome := "issued"
	var refused *problem.Problem
	switch {
	case errors.As(err, &refused):
		outcome = refused.Code
	case err != nil:
		outcome = "internal"
	}
	if a.device {
		s.Log.InfoContext(ctx, "device token", "outcome", outcome, "id", obs.RequestID(ctx))
		return
	}
	fields := []any{"outcome", outcome, "id", obs.RequestID(ctx)}
	if a.claims != nil {
		fields = append(fields,
			"issuer_host", hostOf(a.claims.Issuer), "repository", a.claims.Repository, "repository_id", a.claims.RepositoryID,
			"event", a.claims.Event, "ref", a.claims.Ref, "run_id", a.claims.RunID)
	}
	if a.issuerHost != "" {
		fields = append(fields, "issuer_host", a.issuerHost)
	}
	if a.project != "" {
		fields = append(fields, "project", a.project)
	}
	if a.reason != "" {
		fields = append(fields, "reason", a.reason)
	}
	if a.cause != nil {
		fields = append(fields, "cause", a.cause.Error())
	}
	s.Log.InfoContext(ctx, "token exchange", fields...)
}

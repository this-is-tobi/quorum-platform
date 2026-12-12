package tokens

import (
	"net/http"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// OAuthProblem is a problem of the token service: the platform's own, with a dotted code and a title a person reads,
// and the two members RFC 6749 section 5.2 asks of an error, so that an OAuth client reads it as it would any.
// error_description is the title, which says what the person who fixes a workflow needs and holds no value of the
// request.
func OAuthProblem(status int, code, oauthError, title string) *problem.Problem {
	p := problem.New(status, code, title)
	p.OAuthError, p.ErrorDescription = oauthError, title
	return p
}

// The refusals of the token service, each a code with its fixed title. Every one but noBinding is about the token
// itself, which only its holder has, so naming it tells an attacker nothing of the platform; the log says more.

func invalidRequest() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.invalid-request", "invalid_request", "The token request is malformed: it needs grant_type, subject_token, subject_token_type, audience and resource, each once, as RFC 8693 writes them.")
}

func unsupportedGrant() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.unsupported-grant", "unsupported_grant_type", "The token service takes a token exchange, and no other grant.")
}

func wrongAudience() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.audience", "invalid_target", "The audience is not this platform's address.")
}

func untrustedIssuer() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.untrusted-issuer", "invalid_request", "The CI token's issuer is not one this platform trusts.")
}

func invalidToken() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.invalid", "invalid_request", "The CI token did not verify: its signature, its audience or its times are wrong.")
}

func staleToken() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.stale", "invalid_request", "The CI token was issued more than 10 minutes ago: ask the CI for a new one.")
}

func replayedToken() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.replayed", "invalid_request", "The CI token was exchanged already: ask the CI for a new one.")
}

func eventRefused() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.event-refused", "invalid_request", "The CI token is of a pull_request_target run, which never submits.")
}

func noBinding() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.no-binding", "invalid_target", "No trust binding of the project named accepts the CI token's claims.")
}

// issuerUnavailable is the one refusal of the token service that is a failure of something else, not of the request:
// the caller is asked to try again in 30 seconds.
func issuerUnavailable() *problem.Problem {
	return OAuthProblem(http.StatusServiceUnavailable, "token.issuer-unavailable", "temporarily_unavailable", "The CI token's issuer did not answer, so the token cannot be verified: try again.").
		WithHeader("Retry-After", retryUnavailable)
}

const retryUnavailable = "30"

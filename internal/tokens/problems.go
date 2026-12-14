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
	return OAuthProblem(http.StatusBadRequest, "token.unsupported-grant", "unsupported_grant_type", "The token service takes a token exchange or a device code, and no other grant.")
}

// invalidDeviceRequest is the malformed poll of a device code: the grant is the device grant's and its parameters are not
// RFC 8628 section 3.4's.
func invalidDeviceRequest() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.invalid-request", "invalid_request", "The device token request is malformed: it needs grant_type, device_code and client_id quorum-runner, each once, as RFC 8628 writes them.")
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

// The refusals of the device grant, which RFC 8628 section 3.5 names by their `error`. A terminal that polls reads the
// error and not the title: the first two are the answers of a sign-in that waits, and no failure.

func authorizationPending() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.authorization-pending", "authorization_pending", "The sign-in waits for a person to allow it.")
}

func slowDown() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.slow-down", "slow_down", "The terminal asked too often: wait 5 seconds more between asks.")
}

func accessDenied() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.access-denied", "access_denied", "The sign-in was denied at the platform.")
}

func expiredCode() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.expired", "expired_token", "The code expired before it was allowed: start again.")
}

// invalidGrant is the answer for a device code that no sign-in holds, whatever the reason: it never existed, or it was spent.
func invalidGrant() *problem.Problem {
	return OAuthProblem(http.StatusBadRequest, "token.invalid-grant", "invalid_grant", "The device code is unknown or was used already.")
}

// issuerUnavailable is the one refusal of the token service that is a failure of something else, not of the request:
// the caller is asked to try again in 30 seconds.
func issuerUnavailable() *problem.Problem {
	return OAuthProblem(http.StatusServiceUnavailable, "token.issuer-unavailable", "temporarily_unavailable", "The CI token's issuer did not answer, so the token cannot be verified: try again.").
		WithHeader("Retry-After", retryUnavailable)
}

const retryUnavailable = "30"

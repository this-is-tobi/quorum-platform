package runner

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
)

// The variables a GitHub Actions job is given when its permissions hold id-token: write: where to ask for the job's
// OpenID Connect token, and the token that proves the job is the one asking.
const (
	requestURLVariable   = "ACTIONS_ID_TOKEN_REQUEST_URL"
	requestTokenVariable = "ACTIONS_ID_TOKEN_REQUEST_TOKEN"
)

// ciRequestOf is where a job asks its forge for a token, and the token it asks with, when the job has both. A job
// that has neither, or one alone, is not given a CI token, and the command has none to exchange.
func ciRequestOf(env Env) (address, requestToken string, found bool) {
	address, _ = env(requestURLVariable)
	requestToken, _ = env(requestTokenVariable)
	return address, requestToken, address != "" && requestToken != ""
}

// ciAddressOf is the address a job asks its CI for a token at, when it is one the request token may be sent to: the
// rule of the platform's address, so that the token is never sent in the clear to a host that is not this machine.
func ciAddressOf(address string) (*url.URL, bool) {
	target, err := url.Parse(address)
	if err != nil || target.Hostname() == "" || !carriesTokens(target) {
		return nil, false
	}
	return target, true
}

// askCI asks the job's forge for its token, for the platform as its audience: GitHub's documented way, a GET of the
// address the job was given with the audience added to the query it already holds and the request token as a bearer.
// The answer's `value` is the token. The request token and the token are never printed, and no redirect is followed,
// so neither goes anywhere but where the job was told.
func (s *session) askCI(ctx context.Context, address *url.URL, requestToken string) (string, *failure) {
	target := *address
	query := target.Query()
	query.Set("audience", s.origin)
	target.RawQuery = query.Encode()

	req, err := s.newRequest(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "", &failure{stop: couldNot("the CI did not give a token: it cannot be asked")}
	}
	req.Header.Set("Authorization", "bearer "+requestToken)
	got, err := s.do(req, requestTimeout)
	if err != nil {
		return "", &failure{stop: couldNot("the CI did not give a token: it did not answer"), retryable: true}
	}
	if got.status != http.StatusOK {
		return "", &failure{
			stop:       couldNot("the CI did not give a token: it answered " + strconv.Itoa(got.status)),
			retryable:  retryableStatus(got.status),
			retryAfter: got.header.Get("Retry-After"),
		}
	}
	var given struct {
		Value string `json:"value"`
	}
	if json.Unmarshal(got.body, &given) != nil || !usable(given.Value) {
		return "", &failure{stop: couldNot("the CI did not give a token: its answer could not be read")}
	}
	return given.Value, nil
}

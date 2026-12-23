package authn

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"golang.org/x/oauth2"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

const (
	// StepUpFor is how long after a person signed in they may change who can do what: past it, they sign in again first.
	StepUpFor = 10 * time.Minute
	// clockSkew is how far the provider's clock may be from the platform's when it says that a person signed in.
	clockSkew = time.Minute

	// What the sign-in page is told of a step-up the platform refused: the time of the sign-in is not known or is not the
	// one asked for, it is of another strength than the one named, or of another person.
	stepUpTime     = "step-up-time"
	stepUpStrength = "step-up-strength"
	stepUpPerson   = "step-up-person"
)

func stepUpRequired() *problem.Problem {
	return problem.New(http.StatusForbidden, "auth.step-up-required", "Confirm it is you first: this needs a sign-in from the last 10 minutes.")
}

// RequireRecent is nil when the person of the request ctx belongs to signed in within StepUpFor and, when the operator names
// one, in the way they name; else the problem that asks them to sign in again. Requests and refreshes keep a session alive
// and count for nothing here. A token is no person at a browser, and no route that takes one asks this.
func RequireRecent(ctx context.Context) error {
	p, err := Require(ctx)
	if err != nil {
		return err
	}
	req, ok := ctx.Value(requestKey{}).(*request)
	if !ok || p.Scope != nil || req.sessions.recentFor(p) <= 0 {
		return stepUpRequired()
	}
	return nil
}

// recentFor is for how much longer the person's sign-in lets them change who can do what, zero or less when it does not.
func (s *Sessions) recentFor(p Principal) time.Duration {
	if p.AuthAt.IsZero() || (s.stepUpACR() != "" && p.ACR != s.stepUpACR()) {
		return 0
	}
	return p.AuthAt.Add(StepUpFor).Sub(s.now())
}

// stepUpACR is the strength the operator names for a step-up, empty when they name none and in the local mode.
func (s *Sessions) stepUpACR() string {
	if s.OIDC == nil {
		return ""
	}
	return s.OIDC.stepUpACR
}

// StepUp is what GET /v1/me says of the sign-in a change of who can do what needs.
type StepUp struct {
	SecondsLeft int    `json:"secondsLeft" minimum:"0" doc:"For how many more seconds the person may change who can do what, counted from the answer. At 0 they sign in again first: such a change is refused with 403 auth.step-up-required."`
	How         string `json:"how" enum:"provider,code" doc:"How they sign in again: at the identity provider, through GET /auth/login?step-up=true, or with a new one-time code on one machine."`
}

func (s *Sessions) stepUp(p Principal) StepUp {
	how := "provider"
	if s.signsInLocally() {
		how = "code"
	}
	return StepUp{SecondsLeft: int(max(0, s.recentFor(p)) / time.Second), How: how}
}

// stepUpOptions ask the provider to sign the person in anew whatever session it holds of them, to say when it did, and to do
// it in the way named, if any, or not at all.
func (o *OIDC) stepUpOptions() []oauth2.AuthCodeOption {
	options := append(make([]oauth2.AuthCodeOption, 0, 3), oauth2.SetAuthURLParam("prompt", "login"), oauth2.SetAuthURLParam("max_age", "0"))
	if o.stepUpACR == "" {
		return options
	}
	type claim struct {
		Essential bool     `json:"essential"`
		Values    []string `json:"values"`
	}
	claims, _ := json.Marshal(map[string]map[string]claim{"id_token": {"acr": {Essential: true, Values: []string{o.stepUpACR}}}}) // Two strings and a boolean always marshal.
	return append(options, oauth2.SetAuthURLParam("claims", string(claims)))
}

// stepUpRefusal is why the provider's answer to a step-up is refused, with what the log says of it, both empty when it is taken.
// began is when the platform sent the person to the provider.
func (o *OIDC) stepUpRefusal(asked, answered Principal, began time.Time) (cause string, err error) {
	switch {
	case answered.Issuer != asked.Issuer || answered.Subject != asked.Subject:
		return stepUpPerson, errors.New("another person signed in")
	case answered.AuthAt.IsZero():
		return stepUpTime, errors.New("the ID token holds no auth_time the platform can use: none, or one more than a minute ahead")
	case answered.AuthAt.Before(began.Add(-clockSkew)):
		return stepUpTime, errors.New("the ID token's auth_time is from before the step-up: the provider did not ask the person again")
	case o.stepUpACR != "" && answered.ACR != o.stepUpACR:
		return stepUpStrength, errors.New("the ID token's acr is not the one QUORUM_PLATFORM_OIDC_STEP_UP_ACR names")
	}
	return "", nil
}

// instant is a claim OpenID Connect writes as a number of seconds since 1970, zero when a provider writes anything else: the
// platform then does not know the time, which is no reason to refuse a sign-in.
type instant struct{ time.Time }

func (i *instant) UnmarshalJSON(raw []byte) error {
	const furthest = 1 << 40 // Past any date a provider means, and far within what a time holds.
	var seconds float64
	if json.Unmarshal(raw, &seconds) == nil && seconds > 0 && seconds < furthest {
		i.Time = time.Unix(int64(seconds), 0).UTC()
	}
	return nil
}

// by is the instant by the platform's clock: a provider's clock may be ahead by the clock difference allowed, and what it says
// then counts from now; one further ahead is not known, since it would count for as long as the clock is ahead.
func (i instant) by(now time.Time) time.Time {
	switch {
	case i.After(now.Add(clockSkew)):
		return time.Time{}
	case i.After(now):
		return now
	}
	return i.Time
}

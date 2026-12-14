package runner

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// deviceGrant and deviceClientID are what RFC 8628 section 3.4 asks of a poll, and the one client the platform's device
	// grant takes.
	deviceGrant    = "urn:ietf:params:oauth:grant-type:device_code"
	deviceClientID = "quorum-runner"

	// defaultInterval is what RFC 8628 section 3.2 says a terminal waits between two polls when the platform names none.
	defaultInterval = 5 * time.Second
	// slowDownStep is what a terminal that is told to slow down adds to its interval, for every poll after, as section 3.5 gives it.
	slowDownStep = 5 * time.Second
	// maxCodeLife is the longest the command waits for a person, whatever a platform says: the platform's own code lives ten
	// minutes, and what a platform of other hands writes must not make the command wait for days.
	maxCodeLife = time.Hour

	// ciVariable is the one GitHub Actions and most CIs set: a job that has it never waits for a person. Where a CI sets none,
	// only the terminal check keeps a job from waiting.
	ciVariable = "CI"

	// slowDown, authorizationPending, accessDenied and expiredToken are RFC 8628 section 3.5's errors of a poll.
	authorizationPending = "authorization_pending"
	slowDown             = "slow_down"
	accessDenied         = "access_denied"
	expiredToken         = "expired_token"
)

// deniedWords and expiredWords are Decision 16's words for a sign-in that a person refused and one that no one allowed in time.
const (
	deniedWords  = "the sign-in was denied at the platform"
	expiredWords = "the code expired before it was allowed"
)

// atATerminal says whether the command has a person to ask: stderr is a terminal, since the code and the address are shown on
// it, and no CI variable is set, since a job that waited for a person would hang until its own timeout.
func (d Deps) atATerminal(env Env) bool {
	if ci, _ := env(ciVariable); ci != "" {
		return false
	}
	if d.Terminal != nil {
		return d.Terminal()
	}
	return stderrIsTerminal()
}

// stderrIsTerminal is the standard library's answer to whether stderr is a terminal: a character device that is not the null
// device, which is what a redirect to /dev/null is and no person reads.
func stderrIsTerminal() bool {
	info, err := os.Stderr.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

// signIn is what the platform answered the start of a device sign-in with: the secret the terminal polls with, and what it shows
// the person, which is the address of the project's page, the code to type there, and how long the code lives.
type signIn struct {
	deviceCode, userCode, address string
	life, interval                time.Duration
}

// startSignIn begins a sign-in for the project: RFC 8628's device authorization request, a form of the client and the project's
// resource. Every text of the answer is the platform's, and is shown as it was written, drawn inert.
func (s *session) startSignIn(ctx context.Context) (signIn, *failure) {
	form := url.Values{"client_id": {deviceClientID}, "resource": {s.origin + "/v1/projects/" + s.project}}
	req, err := s.newRequest(ctx, http.MethodPost, s.origin+"/auth/device", strings.NewReader(form.Encode()))
	if err != nil {
		return signIn{}, s.unanswered()
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := s.do(req, requestTimeout)
	if err != nil {
		return signIn{}, s.unanswered()
	}
	if got.status != http.StatusOK {
		return signIn{}, refusedBy(got)
	}
	var given struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	if json.Unmarshal(got.body, &given) != nil || !usable(given.DeviceCode) || strings.TrimSpace(given.UserCode) == "" ||
		strings.TrimSpace(given.VerificationURI) == "" || given.ExpiresIn < 1 {
		return signIn{}, unreadable()
	}
	interval := defaultInterval
	if given.Interval > 0 {
		interval = min(time.Duration(min(given.Interval, int(maxWait/time.Second)))*time.Second, maxWait)
	}
	return signIn{
		deviceCode: given.DeviceCode, userCode: given.UserCode, address: given.VerificationURI,
		life: min(time.Duration(min(given.ExpiresIn, int(maxCodeLife/time.Second)))*time.Second, maxCodeLife), interval: interval,
	}, nil
}

// polled is what a poll came to when it was no refusal: the token, or that the person has not allowed the code yet, and whether
// the platform said to slow down.
type polled struct {
	token    string
	slowDown bool
}

// pollDevice asks the token service for what a person allowed. RFC 8628's errors of a poll are read by their `error` member:
// the first two are answers of a sign-in that waits, and the others end it.
func (s *session) pollDevice(ctx context.Context, deviceCode string) (polled, *failure) {
	form := url.Values{"grant_type": {deviceGrant}, "device_code": {deviceCode}, "client_id": {deviceClientID}}
	req, err := s.newRequest(ctx, http.MethodPost, s.origin+"/v1/token", strings.NewReader(form.Encode()))
	if err != nil {
		return polled{}, s.unanswered()
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	got, err := s.do(req, requestTimeout)
	if err != nil {
		return polled{}, s.unanswered()
	}
	if got.status == http.StatusOK {
		token, failed := bearerOf(got)
		return polled{token: token}, failed
	}
	if got.status == http.StatusBadRequest {
		switch oauthError(got) {
		case authorizationPending:
			return polled{}, nil
		case slowDown:
			return polled{slowDown: true}, nil
		case accessDenied:
			return polled{}, &failure{stop: refused(deniedWords)}
		case expiredToken:
			return polled{}, &failure{stop: expiredCode()}
		}
	}
	return polled{}, refusedBy(got)
}

func expiredCode() *stop { return couldNot(expiredWords) }

// oauthError is the `error` member of a problem the token service answered with, which RFC 6749 section 5.2 names.
func oauthError(a answer) string {
	if _, found := problemTitle(a); !found {
		return ""
	}
	var problem struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(a.body, &problem) != nil {
		return ""
	}
	return problem.Error
}

// deviceToken signs the person in at the platform for the project, as RFC 8628 writes it, and returns the submit token that is
// theirs. It shows the person the address of the project's page and the code to type there, on stderr, and polls the token
// service until the person has allowed it or denied it, or the code's life is over. Its error is always a *stop.
//
// How long it waits is the code's own life, which the start told it, and not --timeout: the person is told the code lasts ten
// minutes, and a timeout of five would cut that in half behind a line that says otherwise. The timeout bounds the start; each
// poll is held to a request's limit; and the command's timeout begins again when the token is given, for the submission.
func (s *session) deviceToken(ctx context.Context, stderr io.Writer) (string, error) {
	starting, cancel := context.WithTimeout(ctx, s.timeout)
	began, ended := retrying(starting, s, func() (signIn, *failure) { return s.startSignIn(starting) })
	cancel()
	if ended != nil {
		return "", ended
	}
	say(stderr, "to submit as yourself, open "+began.address+" and enter "+began.userCode)
	say(stderr, "waiting for you to allow it there (the code expires in "+lifeWords(began.life)+")")

	waiting, cancel := context.WithTimeout(ctx, began.life)
	defer cancel()
	interval := began.interval
	for {
		if err := s.deps.sleep(waiting, interval); err != nil {
			return "", s.waitOver(ctx)
		}
		answered, ended := retrying(waiting, s, func() (polled, *failure) { return s.pollDevice(waiting, began.deviceCode) })
		switch {
		case ended != nil && waiting.Err() != nil:
			return "", s.waitOver(ctx)
		case ended != nil:
			return "", ended
		case answered.token != "":
			return answered.token, nil
		case answered.slowDown:
			interval += slowDownStep
		}
	}
}

// waitOver is the stop of a wait that ended with no answer: the command was told to stop, or the code's life is over.
func (s *session) waitOver(ctx context.Context) *stop {
	if ctx.Err() != nil {
		return s.over(ctx)
	}
	return expiredCode()
}

// lifeWords is how long a code lives, as a person reads it: `10 minutes`, `1 minute`, `90 seconds`.
func lifeWords(life time.Duration) string {
	seconds := int(life / time.Second)
	if seconds >= 60 && seconds%60 == 0 {
		return plural(seconds/60, "minute")
	}
	return plural(seconds, "second")
}

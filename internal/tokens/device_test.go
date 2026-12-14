package tokens_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

const (
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	runnerID    = "quorum-runner"
	startPath   = "/auth/device"
	decidePath  = "/v1/projects/" + slug + "/device-sign-ins"
)

// The device grant's problems, as the API's page writes them.
const (
	titlePending       = "The sign-in waits for a person to allow it."
	titleSlowDown      = "The terminal asked too often: wait 5 seconds more between asks."
	titleAccessDenied  = "The sign-in was denied at the platform."
	titleCodeExpired   = "The code expired before it was allowed: start again."
	titleInvalidGrant  = "The device code is unknown or was used already."
	titleInvalidDevice = "The device token request is malformed: it needs grant_type, device_code and client_id quorum-runner, each once, as RFC 8628 writes them."
	titleRoleDenied    = "Your role cannot do this."
)

// signIn is what the platform answers a terminal that begins a device sign-in.
type signIn struct {
	DeviceCode string `json:"device_code"`
	UserCode   string `json:"user_code"`
}

// start begins a device sign-in for the project, as quorum-runner does.
func (e *env) start() signIn {
	e.T.Helper()
	form := url.Values{"client_id": {runnerID}, "resource": {e.audience + "/v1/projects/" + slug}}
	rec := e.DoWith(http.MethodPost, startPath, nil, form.Encode(), http.Header{"Content-Type": {formType}})
	if rec.Code != http.StatusOK {
		e.T.Fatalf("starting a sign-in answered %d %q, want 200", rec.Code, rec.Body)
	}
	return decode[signIn](e.T, rec)
}

// poll asks the token service for the token of a device code.
func (e *env) poll(deviceCode string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.exchange(url.Values{"grant_type": {deviceGrant}, "device_code": {deviceCode}, "client_id": {runnerID}})
}

// decide is a person's choice for a code on the project's page.
func (e *env) decide(cookie *http.Cookie, code, decision string) *httptest.ResponseRecorder {
	e.T.Helper()
	body, err := json.Marshal(map[string]string{"userCode": code, "decision": decision})
	if err != nil {
		e.T.Fatal(err)
	}
	return e.Do(http.MethodPost, decidePath, cookie, string(body))
}

// allowed is a device token the person given allowed for the project: a terminal that started, a person who allowed it,
// and the terminal's poll, five seconds on.
func (e *env) allowed(cookie *http.Cookie) string {
	e.T.Helper()
	started := e.start()
	if rec := e.decide(cookie, started.UserCode, "allow"); rec.Code != http.StatusOK {
		e.T.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(5 * time.Second)
	return issued(e.T, e.poll(started.DeviceCode)).AccessToken
}

func (e *env) deviceState(deviceCode string) (state string, interval int) {
	e.T.Helper()
	hash := sha256.Sum256([]byte(deviceCode))
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&state, &interval}, "select state, interval_s from device_logins where device_hash = $1", hash[:])
	})
	return state, interval
}

// A device code is polled, and once a person allowed it gives one token, which is the person's and no job's.
func TestADeviceCodeGivesOneTokenOnce(t *testing.T) {
	e := newEnv(t)
	tia, person := e.SignIn("tia", authz.Triager)
	started := e.start()

	refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	if rec := e.decide(tia, started.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(5 * time.Second)
	rec := e.poll(started.DeviceCode)

	answer := issued(t, rec)
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Error("the answer that holds a token may be cached")
	}
	if answer.ExpiresIn != 595 || answer.TokenType != "Bearer" || answer.IssuedTokenType != accessType || !strings.HasPrefix(answer.AccessToken, authn.SubmitTokenPrefix) {
		t.Errorf("the answer is %+v, want a submit token of the 595 seconds left of the ten the allow began", answer)
	}
	// The code is spent: the same code asks again and finds nothing, whoever asks.
	refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.invalid-grant", "invalid_grant", titleInvalidGrant)
	if n := e.submitTokens(); n != 1 {
		t.Errorf("a code polled three times left %d submit tokens, want the one it gave", n)
	}

	// The token is the person's, for this project: no binding, no issuer, no claims of a job.
	var holder, project uuid.UUID
	var binding *uuid.UUID
	var issuer *string
	var claims *string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&holder, &project, &binding, &issuer, &claims},
			"select person_id, project_id, binding_id, issuer, claims::text from submit_tokens")
	})
	if holder != person.ID || project != e.project || binding != nil || issuer != nil || claims != nil {
		t.Errorf("the token is of %v for %v with binding %v, issuer %v and claims %v, want the triager's and the project's alone",
			holder, project, binding, issuer, claims)
	}
	if state, _ := e.deviceState(started.DeviceCode); state != "used" {
		t.Errorf("the sign-in is %q, want used", state)
	}

	// A run it submits is an upload by that person, as the page shows any upload.
	if rec := e.submit(answer.AccessToken, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("the token's upload answered %d %q, want 201", rec.Code, rec.Body)
	}
	submitted := e.run("1")
	if submitted["provenance"] != "upload" || submitted["uploadedBy"] != person.Name {
		t.Errorf("the run says %v by %v, want an upload by %q", submitted["provenance"], submitted["uploadedBy"], person.Name)
	}
	if claims, held := submitted["claims"]; held {
		t.Errorf("a person's upload holds the claims %v of a job", claims)
	}
}

func TestADeniedSignInIsRefused(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	started := e.start()
	if rec := e.decide(tia, started.UserCode, "deny"); rec.Code != http.StatusOK {
		t.Fatalf("denying answered %d %q, want 200", rec.Code, rec.Body)
	}

	for range 2 {
		e.clock.Advance(5 * time.Second)
		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.access-denied", "access_denied", titleAccessDenied)
	}

	if n := e.submitTokens(); n != 0 {
		t.Errorf("a denied sign-in left %d submit tokens", n)
	}
}

func TestPollingFasterThanTheIntervalSlowsDown(t *testing.T) {
	e := newEnv(t)
	started := e.start()

	refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	e.clock.Advance(time.Second)
	refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.slow-down", "slow_down", titleSlowDown)

	if _, interval := e.deviceState(started.DeviceCode); interval != 10 {
		t.Errorf("the stored interval is %d, want 10: five more than it was", interval)
	}
	t.Run("a poll that waits the new interval is only pending", func(t *testing.T) {
		e.clock.Advance(10 * time.Second)

		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
		if _, interval := e.deviceState(started.DeviceCode); interval != 10 {
			t.Errorf("the stored interval is %d, want 10: a poll in time does not grow it", interval)
		}
	})
	t.Run("a poll that is too fast again grows it again", func(t *testing.T) {
		e.clock.Advance(9 * time.Second)

		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.slow-down", "slow_down", titleSlowDown)
		if _, interval := e.deviceState(started.DeviceCode); interval != 15 {
			t.Errorf("the stored interval is %d, want 15", interval)
		}
	})
	t.Run("the first poll is never too fast, and a poll that finds the code allowed is answered at once", func(t *testing.T) {
		tia, _ := e.SignIn("tia", authz.Triager)
		another := e.start()
		if rec := e.decide(tia, another.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
		}

		issued(t, e.poll(another.DeviceCode))
	})
}

func TestAnExpiredCodeIsRefused(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	pending, allowedLate := e.start(), e.start()
	if rec := e.decide(tia, allowedLate.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}

	e.clock.Advance(599 * time.Second)
	refused(t, e.poll(pending.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	e.clock.Advance(time.Second)

	refused(t, e.poll(pending.DeviceCode), http.StatusBadRequest, "token.expired", "expired_token", titleCodeExpired)
	// What was allowed and not taken in time is not taken after it either.
	refused(t, e.poll(allowedLate.DeviceCode), http.StatusBadRequest, "token.expired", "expired_token", titleCodeExpired)
	if n := e.submitTokens(); n != 0 {
		t.Errorf("an expired code left %d submit tokens", n)
	}
}

func TestTheDeviceTokenHoldsOnlyWhileThePersonsRoleDoes(t *testing.T) {
	e := newEnv(t)
	tia, person := e.SignIn("tia", authz.Triager)
	token := e.allowed(tia)
	if rec := e.submit(token, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("the triager's token uploaded with %d %q, want 201", rec.Code, rec.Body)
	}

	e.SetRole(person.ID, authz.Viewer)
	rec := e.submit(token, slug, result(t, 2))

	problemIs(t, rec, http.StatusForbidden, "authz.denied", titleRoleDenied, "")
	if n := e.runs(); n != 1 {
		t.Errorf("a token whose person lost the role left %d runs, want the one from before", n)
	}
	t.Run("and again when the role comes back", func(t *testing.T) {
		e.SetRole(person.ID, authz.Triager)

		if rec := e.submit(token, slug, result(t, 3)); rec.Code != http.StatusCreated {
			t.Errorf("answered %d %q, want 201: the token is the same and the person holds the role", rec.Code, rec.Body)
		}
	})
	t.Run("a token is held to its project", func(t *testing.T) {
		e.AddProject(otherSlug)

		rec := e.submit(token, otherSlug, result(t, 4))

		problemIs(t, rec, http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	})
	t.Run("a token cannot allow a code, nor read what a session reads", func(t *testing.T) {
		started := e.start()
		body := `{"userCode":"` + started.UserCode + `","decision":"allow"}`

		rec := e.DoWith(http.MethodPost, decidePath, nil, body, asBearer(token))

		problemIs(t, rec, http.StatusUnauthorized, "auth.token-not-accepted", titleNotAccepted, "")
		if state, _ := e.deviceState(started.DeviceCode); state != "pending" {
			t.Errorf("the sign-in a token tried to allow is %q, want pending", state)
		}
	})
}

// The ten minutes of a device token are counted from the allow, which is the time the page tells the person: a code that was
// allowed late is no shorter lived for it, and the terminal that takes the token a few seconds after is given what is left.
func TestTheDeviceTokenLivesTenMinutesFromTheAllow(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	started := e.start()
	e.clock.Advance(9 * time.Minute)

	rec := e.decide(tia, started.UserCode, "allow")

	if rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	end := decode[struct {
		ExpiresAt time.Time `json:"expiresAt"`
	}](t, rec).ExpiresAt
	if want := store.Timestamp(e.clock.Now().Add(10 * time.Minute)); !end.Equal(want) {
		t.Errorf("the allow answers expiresAt %v, want %v, ten minutes after the allow", end, want)
	}
	e.clock.Advance(5 * time.Second)
	answer := issued(t, e.poll(started.DeviceCode))
	if answer.ExpiresIn != 595 {
		t.Errorf("expires_in is %d, want 595: the seconds left of the ten that began at the allow", answer.ExpiresIn)
	}
	var expires time.Time
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&expires}, "select expires_at from submit_tokens") })
	if !expires.Equal(end) {
		t.Errorf("expires_at is %v, want %v, the time the allow gave the person", expires, end)
	}

	e.clock.Advance(end.Sub(e.clock.Now()) - time.Second)
	if rec := e.submit(answer.AccessToken, slug, result(t, 1)); rec.Code != http.StatusCreated {
		t.Fatalf("an upload one second before the end the allow gave answered %d %q, want 201", rec.Code, rec.Body)
	}
	e.clock.Advance(2 * time.Second)
	problemIs(t, e.submit(answer.AccessToken, slug, result(t, 2)), http.StatusUnauthorized, "auth.token-invalid", titleTokenGone, invalidToken)
}

// Two polls of one allowed code that reach the database together are told apart by the one statement that spends the code:
// the first to take the row's lock gets the token, and the second finds the code spent.
func TestTwoPollsAtOnceGetOneToken(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	started := e.start()
	if rec := e.decide(tia, started.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(5 * time.Second)
	hash := sha256.Sum256([]byte(started.DeviceCode))
	ctx := context.Background()
	tx, err := e.DB.Connect(t, e.DB.OwnerConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var once sync.Once
	release := func() { once.Do(func() { _ = tx.Rollback(ctx) }) }
	t.Cleanup(release)
	for _, statement := range []struct {
		sql  string
		args []any
	}{
		{"select set_config('app.org', $1, true)", []any{e.Store.Org().String()}},
		{"select 1 from device_logins where device_hash = $1 for update", []any{hash[:]}},
	} {
		if _, err := tx.Exec(ctx, statement.sql, statement.args...); err != nil {
			t.Fatalf("%s: %v", statement.sql, err)
		}
	}

	// Both polls read the sign-in as allowed, which a read of it does not wait for, and then wait for its row.
	var wg sync.WaitGroup
	results := make([]*httptest.ResponseRecorder, 2)
	for i := range results {
		wg.Go(func() { results[i] = e.poll(started.DeviceCode) })
	}
	conn := e.DB.Super(t)
	platformtest.WaitFor(t, func() bool {
		var waiting int
		err := conn.QueryRow(ctx,
			"select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'", e.DB.Name).Scan(&waiting)
		return err == nil && waiting >= 2
	})
	release()
	wg.Wait()

	var tokens, refusals int
	for _, rec := range results {
		switch rec.Code {
		case http.StatusOK:
			tokens++
		default:
			refused(t, rec, http.StatusBadRequest, "token.invalid-grant", "invalid_grant", titleInvalidGrant)
			refusals++
		}
	}
	if tokens != 1 || refusals != 1 {
		t.Errorf("the two polls gave %d tokens and %d refusals, want one of each", tokens, refusals)
	}
	if n := e.submitTokens(); n != 1 {
		t.Errorf("two polls at once left %d submit tokens, want one", n)
	}
}

func TestADevicePollTakesOnlyItsForm(t *testing.T) {
	e := newEnv(t)
	started := e.start()
	valid := url.Values{"grant_type": {deviceGrant}, "device_code": {started.DeviceCode}, "client_id": {runnerID}}
	with := func(name, value string) url.Values {
		form := url.Values{"grant_type": {deviceGrant}, "device_code": {started.DeviceCode}, "client_id": {runnerID}}
		form.Set(name, value)
		return form
	}
	without := func(name string) url.Values {
		form := url.Values{"grant_type": {deviceGrant}, "device_code": {started.DeviceCode}, "client_id": {runnerID}}
		form.Del(name)
		return form
	}
	for _, tc := range []struct {
		name, body string
		code       string
		oauth      string
		title      string
	}{
		{"no device_code", without("device_code").Encode(), "token.invalid-request", "invalid_request", titleInvalidDevice},
		{"an empty device_code", with("device_code", "").Encode(), "token.invalid-request", "invalid_request", titleInvalidDevice},
		{"no client_id", without("client_id").Encode(), "token.invalid-request", "invalid_request", titleInvalidDevice},
		{"another client_id", with("client_id", "other-client").Encode(), "token.invalid-request", "invalid_request", titleInvalidDevice},
		{"a device_code twice", valid.Encode() + "&device_code=" + started.DeviceCode, "token.invalid-request", "invalid_request", titleInvalidDevice},
		{"a device code that is none of the platform's shape", with("device_code", "not-a-code").Encode(), "token.invalid-grant", "invalid_grant", titleInvalidGrant},
		{"a device code of the shape that no sign-in holds", with("device_code", strings.Repeat("A", 43)).Encode(), "token.invalid-grant", "invalid_grant", titleInvalidGrant},
		{"a device code with a NUL", with("device_code", started.DeviceCode[:42]+"\x00").Encode(), "token.invalid-grant", "invalid_grant", titleInvalidGrant},
		{"the password grant", with("grant_type", "password").Encode(), "token.unsupported-grant", "unsupported_grant_type", titleUnsupportedGrant},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.post(formType, tc.body)

			refused(t, rec, http.StatusBadRequest, tc.code, tc.oauth, tc.title)
		})
	}
	if state, _ := e.deviceState(started.DeviceCode); state != "pending" {
		t.Errorf("the sign-in is %q after the refused polls, want pending", state)
	}
	t.Run("the sign-in is still its own", func(t *testing.T) {
		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	})
}

// A code of one project is a token of that project: the resource the start named is the one the token is for.
func TestADeviceSignInIsOfTheProjectItNamed(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	e.AddProject(otherSlug)
	form := url.Values{"client_id": {runnerID}, "resource": {e.audience + "/v1/projects/" + otherSlug}}
	rec := e.DoWith(http.MethodPost, startPath, nil, form.Encode(), http.Header{"Content-Type": {formType}})
	started := decode[signIn](t, rec)

	// The code is of the other project: the page of this one does not know it.
	problemIs(t, e.decide(tia, started.UserCode, "allow"), http.StatusNotFound, "device.unknown-code",
		"No sign-in waits for this code at this project: check the code on your terminal, or start again.", "")
	body, err := json.Marshal(map[string]string{"userCode": started.UserCode, "decision": "allow"})
	if err != nil {
		t.Fatal(err)
	}
	if rec := e.Do(http.MethodPost, "/v1/projects/"+otherSlug+"/device-sign-ins", tia, string(body)); rec.Code != http.StatusOK {
		t.Fatalf("allowing at the project the code is of answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(5 * time.Second)

	token := issued(t, e.poll(started.DeviceCode)).AccessToken

	problemIs(t, e.submit(token, slug, result(t, 1)), http.StatusForbidden, "auth.token-scope", titleTokenScope, insufficientScope)
	if rec := e.submit(token, otherSlug, result(t, 2)); rec.Code != http.StatusCreated {
		t.Errorf("the token's own project answered %d %q, want 201", rec.Code, rec.Body)
	}
}

// What a poll writes of itself is its outcome and never a code, as the exchange's line is never a token.
func TestADevicePollLeavesOneLineWithItsOutcome(t *testing.T) {
	e := newEnv(t)
	tia, _ := e.SignIn("tia", authz.Triager)
	started := e.start()

	e.poll(started.DeviceCode)
	if rec := e.decide(tia, started.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(5 * time.Second)
	issued(t, e.poll(started.DeviceCode))

	var outcomes []string
	for _, line := range bytes.Split([]byte(e.Logs.String()), []byte("\n")) {
		var record map[string]any
		if json.Unmarshal(line, &record) == nil && record["msg"] == "device token" {
			outcomes = append(outcomes, record["outcome"].(string))
		}
	}
	if len(outcomes) != 2 || outcomes[0] != "token.authorization-pending" || outcomes[1] != "issued" {
		t.Errorf("the polls' records say %v, want token.authorization-pending then issued", outcomes)
	}
}

// anotherSource is a source other than the one every request of a test comes from.
func anotherSource(r *http.Request) { r.RemoteAddr = "192.0.2.77:40000" }

// spend sends requests that are counted, from the source the edits give, until the allowance left is spent: the number
// that is left must all be answered, 400 each, and the next is 429 request.throttled with the seconds to wait.
func (e *env) spend(t *testing.T, left int, edits ...func(*http.Request)) {
	t.Helper()
	for i := range left {
		if rec := e.post(formType, "", edits...); rec.Code != http.StatusBadRequest {
			t.Fatalf("counted request %d of the %d left answered %d %q, want 400: the polls took some of the allowance", i+1, left, rec.Code, rec.Body)
		}
	}
	rec := e.post(formType, "", edits...)
	if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
		t.Fatalf("the request after the %d left answered %d %v, want 429 request.throttled: the polls gave some of the allowance back", left, rec.Code, body)
	}
}

// A terminal polls every five seconds for ten minutes, and behind a gateway every terminal of the organization has the one
// source address: counted, the polls would spend the allowance of the organization. The poll of a sign-in that waits, from a
// terminal that keeps its interval, takes nothing from either bucket, the source's or the server's. The limiter's clock is
// frozen, as the platform's own follows the test's, so that the five seconds of each poll give nothing back: more polls than
// the burst allows are answered, and what is left of each bucket is what the start left.
func TestAPollOfAStoredDeviceCodeIsNotCounted(t *testing.T) {
	frozen := time.Now()
	for name, run := range map[string]struct {
		limiter *api.SourceLimiter
		// spendFrom is the source whose allowance is spent after the polls: the polls' own for the bucket of the source,
		// another for the bucket of the server. Each bucket holds 20 and the start took one.
		spendFrom []func(*http.Request)
	}{
		"the source's bucket": {limiter: api.NewSourceLimiter(60, 20, 1000, 100, func() time.Time { return frozen })},
		"the server's bucket": {limiter: api.NewSourceLimiter(6000, 1000, 20, 100, func() time.Time { return frozen }), spendFrom: []func(*http.Request){anotherSource}},
	} {
		t.Run(name, func(t *testing.T) {
			forge, _ := serveForge(t)
			e := newEnvLimited(t, forge, run.limiter)
			started := e.start()

			for range 40 {
				e.clock.Advance(5 * time.Second)

				refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
			}

			e.spend(t, 19, run.spendFrom...)
		})
	}
}

// What the limit leaves alone is the poll of a sign-in that waits and no other request: a code that no sign-in holds, of any
// shape, is counted, so that a flood of made-up codes meets the limit, and the one that is stored is answered all the same
// when the source has nothing left.
func TestAPollOfAnUnknownDeviceCodeIsCounted(t *testing.T) {
	e := newEnv(t)
	started := e.start()
	made := func() string {
		raw, _, err := tokens.MintDeviceCode()
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for i := range 19 {
		code := made()
		if i%2 == 1 {
			code = "not-a-device-code"
		}

		refused(t, e.poll(code), http.StatusBadRequest, "token.invalid-grant", "invalid_grant", titleInvalidGrant)
	}

	rec := e.poll(made())

	body := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
		t.Fatalf("the 21st request of the source, a made-up code, answered %d %v, want 429 request.throttled", rec.Code, body)
	}
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After is %q, want whole seconds", rec.Header().Get("Retry-After"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Error("the throttled answer may be cached")
	}
	t.Run("a stored code is answered with nothing left", func(t *testing.T) {
		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	})
	t.Run("a stored code asked by another client is counted", func(t *testing.T) {
		rec := e.exchange(url.Values{"grant_type": {deviceGrant}, "device_code": {started.DeviceCode}, "client_id": {"another-runner"}})

		if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
			t.Errorf("answered %d %v, want 429 request.throttled", rec.Code, body)
		}
	})
	t.Run("a stored code in a form that repeats a parameter is counted", func(t *testing.T) {
		form := "grant_type=" + url.QueryEscape(deviceGrant) + "&device_code=" + started.DeviceCode + "&client_id=" + runnerID + "&client_id=" + runnerID

		rec := e.post(formType, form)

		if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
			t.Errorf("answered %d %v, want 429 request.throttled", rec.Code, body)
		}
	})
	t.Run("a stored code whose lookup fails is counted: nothing fails open", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		form := url.Values{"grant_type": {deviceGrant}, "device_code": {started.DeviceCode}, "client_id": {runnerID}}

		rec := e.post(formType, form.Encode(), func(r *http.Request) { *r = *r.WithContext(ctx) })

		if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
			t.Errorf("answered %d %v, want 429 request.throttled", rec.Code, body)
		}
	})
	t.Run("the allowance refills", func(t *testing.T) {
		e.clock.Advance(2 * time.Second)

		refused(t, e.poll(made()), http.StatusBadRequest, "token.invalid-grant", "invalid_grant", titleInvalidGrant)
	})
}

// drain spends the allowance of the source the requests come from: counted requests, until one is refused. The limiter of a
// test that calls it has a clock that is frozen, so that nothing is given back.
func (e *env) drain(t *testing.T) {
	t.Helper()
	for range 100 {
		if e.post(formType, "").Code == http.StatusTooManyRequests {
			return
		}
	}
	t.Fatal("a hundred requests did not spend the allowance of the source")
}

// frozenLimiter is a limit per source of 60 a minute that never refills, with the burst given.
func frozenLimiter(burst int) *api.SourceLimiter {
	frozen := time.Now()
	return api.NewSourceLimiter(60, burst, 1000, 100, func() time.Time { return frozen })
}

// A terminal that polls faster than its interval is no honest one, and the interval does not stop it: it is answered
// slow_down and the row is written, at the pace it chooses. Its polls are counted, so that it meets the limit like any
// request, 429 once the allowance is spent. Only the first poll, which cannot be too soon, was left alone.
func TestAStoredCodePolledFasterThanItsIntervalIsCounted(t *testing.T) {
	forge, _ := serveForge(t)
	e := newEnvLimited(t, forge, frozenLimiter(20))
	started := e.start()
	refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)

	for i := range 19 {
		e.clock.Advance(time.Second)

		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.slow-down", "slow_down", titleSlowDown)
		if t.Failed() {
			t.Fatalf("poll %d a second after the one before was not answered slow_down: it should be counted and have 19 to spend", i+1)
		}
	}

	e.clock.Advance(time.Second)
	rec := e.poll(started.DeviceCode)

	body := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
		t.Fatalf("the 20th poll a second after the one before answered %d %v, want 429 request.throttled", rec.Code, body)
	}
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After is %q, want whole seconds", rec.Header().Get("Retry-After"))
	}
}

// The polls the limit leaves alone are bounded in total, and not only one sign-in by one: a source that starts as many sign-ins
// as it may and polls each at its interval spends an allowance of its own, the server's, and past it the polls are counted like
// any request and meet the limit. The limiter's clock is frozen, so that nothing is given back.
func TestThePollsLeftAloneAreBoundedInTotal(t *testing.T) {
	const signIns, allowance, left = 30, 40, 5
	frozen := time.Now()
	limiter := api.NewSourceLimiter(60, signIns+left, 1000, 100, func() time.Time { return frozen }).WithExemptions(1, allowance)
	forge, _ := serveForge(t)
	e := newEnvLimited(t, forge, limiter)
	var codes []string
	for range signIns {
		codes = append(codes, e.start().DeviceCode)
	}

	var answered int
	var throttled *httptest.ResponseRecorder
	for round := 0; throttled == nil && round < 10; round++ {
		e.clock.Advance(5 * time.Second)
		for _, code := range codes {
			rec := e.poll(code)
			if rec.Code == http.StatusTooManyRequests {
				throttled = rec
				break
			}
			refused(t, rec, http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
			answered++
		}
	}

	if throttled == nil {
		t.Fatalf("%d polls at their interval were all answered: nothing bounds the polls the limit leaves alone", answered)
	}
	if want := allowance + left; answered != want {
		t.Errorf("%d polls were answered before the limit, want %d: the allowance of %d left alone, then the %d the source had left", answered, want, allowance, left)
	}
	if body := platformtest.ProblemOf(t, throttled); body["code"] != "request.throttled" {
		t.Errorf("the poll past the allowance answered %v, want 429 request.throttled", body)
	}
	if seconds, err := strconv.Atoi(throttled.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After is %q, want whole seconds", throttled.Header().Get("Retry-After"))
	}
}

// A sign-in that was used, denied or ended has nothing more to say to its terminal, which has no reason to poll again: a poll
// of it is counted, and answered 429 when its source has nothing left, so that it is no free way to read the database.
func TestThePollsOfASignInThatEndedAreCounted(t *testing.T) {
	setups := map[string]func(t *testing.T, e *env, tia *http.Cookie) signIn{
		"used": func(t *testing.T, e *env, tia *http.Cookie) signIn {
			started := e.start()
			if rec := e.decide(tia, started.UserCode, "allow"); rec.Code != http.StatusOK {
				t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
			}
			e.clock.Advance(5 * time.Second)
			issued(t, e.poll(started.DeviceCode))
			return started
		},
		"denied": func(t *testing.T, e *env, tia *http.Cookie) signIn {
			started := e.start()
			if rec := e.decide(tia, started.UserCode, "deny"); rec.Code != http.StatusOK {
				t.Fatalf("denying answered %d %q, want 200", rec.Code, rec.Body)
			}
			e.clock.Advance(5 * time.Second)
			return started
		},
		"expired": func(t *testing.T, e *env, _ *http.Cookie) signIn {
			started := e.start()
			e.clock.Advance(11 * time.Minute)
			return started
		},
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			forge, _ := serveForge(t)
			e := newEnvLimited(t, forge, frozenLimiter(20))
			tia, _ := e.SignIn("tia", authz.Triager)
			started := setup(t, e, tia)
			e.drain(t)

			rec := e.poll(started.DeviceCode)

			if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
				t.Errorf("the poll of a %s sign-in with nothing left answered %d %v, want 429 request.throttled", name, rec.Code, body)
			}
		})
	}
}

// unreadable is a body that fails the test that reads it: a request that is counted first, and is refused, costs the platform
// none of its body.
type unreadable struct{ t testing.TB }

func (u unreadable) Read([]byte) (int, error) {
	u.t.Error("the body of a request that was counted first was read")
	return 0, io.EOF
}

func (unreadable) Close() error { return nil }

// stalled is a body that says it is being read, and then waits to be released: a request that holds a place while it reads.
type stalled struct {
	reading chan<- struct{}
	release <-chan struct{}
	once    sync.Once
}

func (s *stalled) Read([]byte) (int, error) {
	s.once.Do(func() { s.reading <- struct{}{} })
	<-s.release
	return 0, io.EOF
}

func (*stalled) Close() error { return nil }

// Of the requests of the token service, four at once are read before they are counted, which is what leaves a poll that keeps
// its interval out of the count. A fifth that finds the four places taken is counted first, as every request of any other
// route is, and costs no body when its source has nothing left, and it is no exception to the limit however honest it is.
func TestOnlyFourRequestsAreReadBeforeTheyAreCounted(t *testing.T) {
	forge, _ := serveForge(t)
	e := newEnvLimited(t, forge, frozenLimiter(20))
	started := e.start()
	e.drain(t)
	release, reading := make(chan struct{}), make(chan struct{}, 4)
	var once sync.Once
	free := func() { once.Do(func() { close(release) }) }
	var running sync.WaitGroup
	t.Cleanup(func() { free(); running.Wait() })
	for range 4 {
		running.Go(func() {
			rec := &deadlines{ResponseRecorder: httptest.NewRecorder()}
			e.Handler.ServeHTTP(rec, e.request(formType, "", func(r *http.Request) { r.Body = &stalled{reading: reading, release: release} }))
		})
	}
	for range 4 {
		select {
		case <-reading:
		case <-time.After(10 * time.Second):
			t.Fatal("four requests did not begin to be read")
		}
	}

	t.Run("a fifth request is counted before its body is read", func(t *testing.T) {
		rec := e.post(formType, "", func(r *http.Request) { r.Body = unreadable{t} })

		if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
			t.Errorf("answered %d %v, want 429 request.throttled", rec.Code, body)
		}
	})
	t.Run("and so is a poll that keeps its interval", func(t *testing.T) {
		rec := e.poll(started.DeviceCode)

		if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
			t.Errorf("answered %d %v, want 429 request.throttled", rec.Code, body)
		}
	})
	t.Run("the places are given back, and the poll is left alone again", func(t *testing.T) {
		free()
		running.Wait()

		refused(t, e.poll(started.DeviceCode), http.StatusBadRequest, "token.authorization-pending", "authorization_pending", titlePending)
	})
}

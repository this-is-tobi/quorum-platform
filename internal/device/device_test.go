package device_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/device"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	slug        = "example-project"
	startPath   = "/auth/device"
	tokenPath   = "/v1/token"
	decidePath  = "/v1/projects/" + slug + "/device-sign-ins"
	checkPath   = decidePath + "/check"
	formType    = "application/x-www-form-urlencoded"
	deviceGrant = "urn:ietf:params:oauth:grant-type:device_code"
	runner      = "quorum-runner"
)

// The problems of the page of the API, each in words of its own, so that a title edited in the code is seen here.
const (
	titleBadStart     = "The device sign-in request is malformed: it needs client_id quorum-runner and the resource of a project of this platform, each once, as RFC 8628 writes them."
	titleUnknownCode  = "No sign-in waits for this code at this project: check the code on your terminal, or start again."
	titleTooManyCodes = "Too many wrong codes: try again after the time Retry-After gives."
	titleDenied       = "Your role cannot do this."
	titleNoProject    = "No such project."
)

// answer is what a start of a device sign-in answers, as RFC 8628 section 3.2 writes it.
type answer struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// normalized is the user code as the platform keeps its hash of: the eight letters, with no dash.
func (a answer) normalized() string { return strings.ReplaceAll(a.UserCode, "-", "") }

// env is a platform with the project example-project, an admin, a triager, who may allow a code, and a viewer, who may not,
// and a clock a test moves.
type env struct {
	*platformtest.Platform
	clock                  *platformtest.Clock
	project                uuid.UUID
	admin, triager, viewer *http.Cookie
	person                 authn.Principal
}

func newEnv(t *testing.T) *env {
	t.Helper()
	clock := platformtest.NewClockWithNanoseconds()
	p := platformtest.New(t, platformtest.Options{Clock: clock.Now})
	e := &env{Platform: p, clock: clock, project: p.AddProject(slug)}
	e.admin, _ = p.SignIn("ada", authz.Admin)
	e.triager, e.person = p.SignIn("tia", authz.Triager)
	e.viewer, _ = p.SignIn("vic", authz.Viewer)
	return e
}

func (e *env) resource() string { return e.Config.PublicURL.String() + "/v1/projects/" + slug }

func (e *env) startForm() url.Values {
	return url.Values{"client_id": {runner}, "resource": {e.resource()}}
}

// post sends a form to the platform, as a terminal does.
func (e *env) post(path, contentType, body string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.DoWith(http.MethodPost, path, nil, body, http.Header{"Content-Type": {contentType}})
}

func (e *env) begin() *httptest.ResponseRecorder {
	e.T.Helper()
	return e.beginAt(slug)
}

// beginAt begins a sign-in for the project a slug names, whether there is one or not.
func (e *env) beginAt(name string) *httptest.ResponseRecorder {
	e.T.Helper()
	form := e.startForm()
	form.Set("resource", e.Config.PublicURL.String()+"/v1/projects/"+name)
	return e.post(startPath, formType, form.Encode())
}

// archive and restore are an admin's, through the API.
func (e *env) archive(name string) { e.T.Helper(); e.setArchived(name, "archive") }
func (e *env) restore(name string) { e.T.Helper(); e.setArchived(name, "restore") }

func (e *env) setArchived(name, action string) {
	e.T.Helper()
	if rec := e.Do(http.MethodPost, "/v1/projects/"+name+"/"+action, e.admin, ""); rec.Code != http.StatusOK {
		e.T.Fatalf("%s of %s answered %d %q, want 200", action, name, rec.Code, rec.Body)
	}
}

// start begins a sign-in that works, and returns the platform's answer.
func (e *env) start() answer {
	e.T.Helper()
	rec := e.begin()
	if rec.Code != http.StatusOK {
		e.T.Fatalf("starting a sign-in answered %d %q, want 200", rec.Code, rec.Body)
	}
	return decode[answer](e.T, rec)
}

// poll asks for the token of a device code, as the terminal does.
func (e *env) poll(deviceCode string) *httptest.ResponseRecorder {
	e.T.Helper()
	form := url.Values{"grant_type": {deviceGrant}, "device_code": {deviceCode}, "client_id": {runner}}
	return e.post(tokenPath, formType, form.Encode())
}

// decide is a person's choice of Allow or Deny for a code, typed as they typed it.
func (e *env) decide(cookie *http.Cookie, code, decision string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.decideAt(decidePath, cookie, code, decision)
}

func (e *env) decideAt(path string, cookie *http.Cookie, code, decision string) *httptest.ResponseRecorder {
	e.T.Helper()
	body, err := json.Marshal(map[string]string{"userCode": code, "decision": decision})
	if err != nil {
		e.T.Fatal(err)
	}
	return e.Do(http.MethodPost, path, cookie, string(body))
}

// check is the first step of the page: the code a person typed, asked after and nothing decided.
func (e *env) check(cookie *http.Cookie, code string) *httptest.ResponseRecorder {
	e.T.Helper()
	return e.checkAt(checkPath, cookie, code)
}

func (e *env) checkAt(path string, cookie *http.Cookie, code string) *httptest.ResponseRecorder {
	e.T.Helper()
	body, err := json.Marshal(map[string]string{"userCode": code})
	if err != nil {
		e.T.Fatal(err)
	}
	return e.Do(http.MethodPost, path, cookie, string(body))
}

func (e *env) count(sql string, args ...any) int {
	e.T.Helper()
	var n int
	e.AsOwner(func(o platformtest.Owner) { o.Scan([]any{&n}, sql, args...) })
	return n
}

// tryAsOwner runs one statement as the database's owner and returns what the database says of it, keeping nothing.
func (e *env) tryAsOwner(sql string, args ...any) error {
	e.T.Helper()
	ctx := context.Background()
	tx, err := e.DB.Connect(e.T, e.DB.OwnerConfig).Begin(ctx)
	if err != nil {
		e.T.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", e.Store.Org().String()); err != nil {
		e.T.Fatal(err)
	}
	_, err = tx.Exec(ctx, sql, args...)
	return err
}

// refusedPoll holds the answer of a poll to one refusal of the token service.
func refusedPoll(t testing.TB, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if body := platformtest.ProblemOf(t, rec); rec.Code != http.StatusBadRequest || body["code"] != code {
		t.Errorf("the poll answered %d %v, want 400 %s", rec.Code, body, code)
	}
}

func decode[T any](t testing.TB, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	return out
}

// refused holds a response to a problem of the status, the code and the title.
func refused(t testing.TB, rec *httptest.ResponseRecorder, status int, code, title string) map[string]any {
	t.Helper()
	body := platformtest.ProblemOf(t, rec)
	if rec.Code != status || body["code"] != code || body["title"] != title {
		t.Errorf("answered %d %v, want %d %s %q", rec.Code, body, status, code, title)
	}
	return body
}

// refusedStart holds a response to the one refusal a start has, which RFC 6749 gives its `error`.
func refusedStart(t testing.TB, rec *httptest.ResponseRecorder) {
	t.Helper()
	body := refused(t, rec, http.StatusBadRequest, "token.invalid-request", titleBadStart)
	if body["error"] != "invalid_request" || body["error_description"] != titleBadStart {
		t.Errorf("the problem is %v, want RFC 6749's error invalid_request and its description", body)
	}
}

func TestAUserCodeIsEightLettersOfTheBaseTwentyAlphabet(t *testing.T) {
	shape := regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`)
	seen := map[string]bool{}
	letters := map[rune]bool{}
	for range 1000 {
		display, normalized, err := device.NewUserCode()
		if err != nil {
			t.Fatal(err)
		}
		if !shape.MatchString(display) {
			t.Fatalf("the code %q is not two groups of four letters of the alphabet", display)
		}
		if normalized != strings.ReplaceAll(display, "-", "") {
			t.Errorf("the normalized code is %q, want %q without its dash", normalized, display)
		}
		seen[display] = true
		for _, letter := range normalized {
			letters[letter] = true
		}
	}

	if len(device.Alphabet) != 20 || device.Alphabet != "BCDFGHJKLMNPQRSTVWXZ" {
		t.Errorf("the alphabet is %q, want the twenty consonants with no vowel, no Y and nothing that looks like another", device.Alphabet)
	}
	if len(seen) < 990 {
		t.Errorf("1000 codes were %d codes: the draw is not random", len(seen))
	}
	if len(letters) != 20 {
		t.Errorf("1000 codes used %d of the 20 letters", len(letters))
	}

	// What a person types is read as the platform's own: the case and the separators are theirs, the letters are not.
	for _, typed := range []string{"wdjb mjht", "WDJB-MJHT", "WDJBMJHT", " wdjb-mjht ", "wd jb-mj ht", "wDjB\tmJhT\n"} {
		if got, ok := device.Normalize(typed); !ok || got != "WDJBMJHT" {
			t.Errorf("Normalize(%q) is %q, %v, want WDJBMJHT", typed, got, ok)
		}
	}
	// A long s upper-cases to S in Unicode, which is a letter of the alphabet: it is none of what the platform shows.
	longS := string(rune(0x17F))
	for _, typed := range []string{
		"WDJB-MJH", "WDJB-MJHTB", "WDJB-MJHA", "WDJB-MJH1", "WDJB-MJH_", "", "----", "WDJB-MJH" + longS, "WDJB-MJHT\x00",
		strings.Repeat("B", 1<<16),
	} {
		if got, ok := device.Normalize(typed); ok {
			t.Errorf("Normalize(%.20q) is %q, true, want it refused", typed, got)
		}
	}
	if device.CodeLifetime != 10*time.Minute || device.Interval != 5 || device.MaxWrongCodes != 5 {
		t.Errorf("the lifetime is %v, the interval %d and the wrong codes %d, want 10 minutes, 5 and 5",
			device.CodeLifetime, device.Interval, device.MaxWrongCodes)
	}
}

func TestTheDeviceAnswerIsRFC8628s(t *testing.T) {
	e := newEnv(t)

	rec := e.begin()

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("answered %d as %q with %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Errorf("Cache-Control is %q and Pragma %q, want no-store and no-cache: the answer holds the device code",
			rec.Header().Get("Cache-Control"), rec.Header().Get("Pragma"))
	}
	var members map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	if len(members) != 5 {
		t.Errorf("the answer holds %d members, want the five of RFC 8628 and no verification_uri_complete: %v", len(members), members)
	}
	got := decode[answer](t, rec)
	if !regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`).MatchString(got.DeviceCode) {
		t.Errorf("the device code has the wrong shape: %d characters", len(got.DeviceCode))
	}
	if !regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`).MatchString(got.UserCode) {
		t.Errorf("the user code is %q, want two groups of four letters", got.UserCode)
	}
	// The address is the project's page: the platform's address, the project's path and the page of devices.
	if want := e.Config.PublicURL.String() + "/projects/" + slug + "/device"; got.VerificationURI != want {
		t.Errorf("verification_uri is %q, want %q", got.VerificationURI, want)
	}
	if got.ExpiresIn != 600 || got.Interval != 5 {
		t.Errorf("expires_in is %d and interval %d, want 600 and 5", got.ExpiresIn, got.Interval)
	}

	var state string
	var expires time.Time
	var interval int
	var person *uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&state, &expires, &interval, &person}, "select state, expires_at, interval_s, person_id from device_logins")
	})
	if state != "pending" || interval != 5 || person != nil {
		t.Errorf("the row is %q with interval %d and person %v, want a pending sign-in nobody decided", state, interval, person)
	}
	if want := store.Timestamp(e.clock.Now().Add(10 * time.Minute)); !expires.Equal(want) {
		t.Errorf("expires_at is %v, want %v, 600 seconds after the clock", expires, want)
	}
}

func TestTheStartTakesOnlyItsForm(t *testing.T) {
	e := newEnv(t)
	valid := e.startForm()
	with := func(name, value string) url.Values {
		form := e.startForm()
		form.Set(name, value)
		return form
	}
	without := func(name string) url.Values {
		form := e.startForm()
		form.Del(name)
		return form
	}
	for _, tc := range []struct{ name, contentType, body string }{
		{"a JSON content type over a valid form", "application/json", valid.Encode()},
		{"no content type", "", valid.Encode()},
		{"another client", formType, with("client_id", "other-client").Encode()},
		{"no client", formType, without("client_id").Encode()},
		{"a client twice", formType, valid.Encode() + "&client_id=" + runner},
		{"no resource", formType, without("resource").Encode()},
		{"a resource twice", formType, valid.Encode() + "&resource=" + url.QueryEscape(e.resource())},
		{"a resource on another origin", formType, with("resource", "https://other.example.com/v1/projects/"+slug).Encode()},
		{"a resource that is none of a project", formType, with("resource", e.resource()+"/runs").Encode()},
		{"a resource that is a project's with a slash", formType, with("resource", e.resource()+"/").Encode()},
		{"a resource with a NUL in its slug", formType, with("resource", e.Config.PublicURL.String()+"/v1/projects/a\x00b").Encode()},
		{"a body that is no form", formType, "client_id=%zz"},
		{"a body of 5 KiB", formType, valid.Encode() + "&padding=" + strings.Repeat("a", 5<<10)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := e.post(startPath, tc.contentType, tc.body)

			refusedStart(t, rec)
			if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
				t.Error("the refusal may be cached")
			}
		})
	}
	if n := e.count("select count(*) from device_logins"); n != 0 {
		t.Errorf("the refused starts left %d sign-ins", n)
	}
	t.Run("a content type with a charset is the form", func(t *testing.T) {
		if rec := e.post(startPath, formType+"; charset=UTF-8", valid.Encode()); rec.Code != http.StatusOK {
			t.Errorf("answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
}

// The start and the token service share one allowance for a source, so that neither is the cheaper way to ask.
func TestTheStartAndThePollsShareTheAllowanceOfASource(t *testing.T) {
	e := newEnv(t)
	for i := range 10 {
		if rec := e.post(startPath, formType, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("start %d of the burst answered %d %q, want 400", i+1, rec.Code, rec.Body)
		}
		if rec := e.post(tokenPath, formType, ""); rec.Code != http.StatusBadRequest {
			t.Fatalf("poll %d of the burst answered %d %q, want 400", i+1, rec.Code, rec.Body)
		}
	}

	rec := e.begin()

	body := platformtest.ProblemOf(t, rec)
	if rec.Code != http.StatusTooManyRequests || body["code"] != "request.throttled" {
		t.Fatalf("the 21st request in a second answered %d %v, want 429 request.throttled", rec.Code, body)
	}
	if seconds, err := strconv.Atoi(rec.Header().Get("Retry-After")); err != nil || seconds < 1 {
		t.Errorf("Retry-After is %q, want whole seconds", rec.Header().Get("Retry-After"))
	}
	if rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Pragma") != "no-cache" {
		t.Error("the throttled answer may be cached")
	}
	if n := e.count("select count(*) from device_logins"); n != 0 {
		t.Errorf("a throttled start left %d sign-ins", n)
	}
	t.Run("the allowance refills", func(t *testing.T) {
		e.clock.Advance(2 * time.Second)

		e.start()
	})
}

// wrongCodes are codes of the right shape that no sign-in holds, which a person who mistyped writes.
var wrongCodes = []string{"BCDF-GHJK", "LMNP-QRST", "VWXZ-BCDF", "GHJK-LMNP", "QRST-VWXZ", "BBBB-BBBB", "ZZZZ-ZZZZ"}

// The wrong codes are counted for a person, whatever session they hold, and for no one else: 5 in 10 minutes, then 429
// until the oldest of them is 10 minutes old.
func TestWrongCodesAreLimitedPerSession(t *testing.T) {
	t.Run("five wrong codes, then the sixth is throttled", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()
		anotherSession, same := e.SignIn("tia", authz.Triager)
		if same.ID != e.person.ID {
			t.Fatalf("a second sign-in of tia is %v, want the same person %v", same.ID, e.person.ID)
		}
		other, _ := e.SignIn("tom", authz.Triager)

		for i := range device.MaxWrongCodes {
			refused(t, e.decide(e.triager, wrongCodes[i], "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		}
		sixth := e.decide(e.triager, wrongCodes[5], "allow")

		body := refused(t, sixth, http.StatusTooManyRequests, "request.throttled", titleTooManyCodes)
		if seconds, err := strconv.Atoi(sixth.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 600 {
			t.Errorf("Retry-After is %q, want whole seconds up to 600 (%v)", sixth.Header().Get("Retry-After"), body)
		}
		// The count is the person's: their other session, and the right code, wait as well.
		if rec := e.decide(anotherSession, started.UserCode, "allow"); rec.Code != http.StatusTooManyRequests {
			t.Errorf("tia's other session with the right code answered %d %q, want 429", rec.Code, rec.Body)
		}
		// Another person is not held by what tia mistyped.
		rec := e.decide(other, started.UserCode, "allow")
		if rec.Code != http.StatusOK {
			t.Fatalf("another person's right code answered %d %q, want 200", rec.Code, rec.Body)
		}
		if state := e.count("select count(*) from device_logins where state = 'allowed'"); state != 1 {
			t.Errorf("%d sign-ins are allowed, want the one the other person allowed", state)
		}
	})
	t.Run("the count empties after ten minutes", func(t *testing.T) {
		e := newEnv(t)
		for i := range device.MaxWrongCodes {
			e.decide(e.triager, wrongCodes[i], "allow")
		}
		if rec := e.decide(e.triager, wrongCodes[5], "allow"); rec.Code != http.StatusTooManyRequests {
			t.Fatalf("the sixth answered %d %q, want 429", rec.Code, rec.Body)
		}

		e.clock.Advance(10 * time.Minute)
		started := e.start()

		if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Errorf("a right code ten minutes after the wrong ones answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
	t.Run("a right code does not count, and a wrong one is one however it is written", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()
		for i := range 3 {
			refused(t, e.decide(e.triager, wrongCodes[i], "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		}
		// A code that is not even a code's shape is as wrong as one that no sign-in holds.
		refused(t, e.decide(e.triager, "not a code", "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)

		if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Fatalf("the right code after four wrong ones answered %d %q, want 200", rec.Code, rec.Body)
		}

		refused(t, e.decide(e.triager, wrongCodes[4], "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.decide(e.triager, wrongCodes[5], "allow"), http.StatusTooManyRequests, "request.throttled", titleTooManyCodes)
	})
	t.Run("a request that is refused before the code is looked at counts for nothing", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()
		for range 6 {
			body, err := json.Marshal(map[string]string{"userCode": wrongCodes[0], "decision": "maybe"})
			if err != nil {
				t.Fatal(err)
			}
			if rec := e.Do(http.MethodPost, decidePath, e.triager, string(body)); rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("a decision that is neither allow nor deny answered %d %q, want 422", rec.Code, rec.Body)
			}
			if rec := e.Do(http.MethodPost, "/v1/projects/no-such-project/device-sign-ins", e.triager, `{"userCode":"`+wrongCodes[0]+`","decision":"allow"}`); rec.Code != http.StatusNotFound {
				t.Fatalf("a project that does not exist answered %d %q, want 404", rec.Code, rec.Body)
			}
		}

		if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Errorf("the right code after twelve refused requests answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
}

// The first step of the page asks what a code is before the person is shown it: when the terminal began, and nothing else.
func TestTheCheckAnswersWhenTheTerminalBeganAndChangesNothing(t *testing.T) {
	e := newEnv(t)
	started := e.start()
	began := store.Timestamp(e.clock.Now())
	e.clock.Advance(90 * time.Second)

	rec := e.check(e.triager, strings.ToLower(started.UserCode))

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("checking answered %d as %q with %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	var members map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &members); err != nil {
		t.Fatal(err)
	}
	if len(members) != 1 {
		t.Errorf("the answer holds %v, want startedAt and nothing else: the code, the person and the decision are not told", members)
	}
	if got := decode[device.DeviceSignInChecked](t, rec); !got.StartedAt.Equal(began) {
		t.Errorf("startedAt is %v, want %v, when the terminal began the sign-in", got.StartedAt, began)
	}

	// It is asked as often as the person likes, and what it asked after waits for a decision still.
	if again := e.check(e.triager, started.UserCode); again.Code != http.StatusOK {
		t.Errorf("checking again answered %d %q, want 200", again.Code, again.Body)
	}
	var state string
	var person *uuid.UUID
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&state, &person}, "select state, person_id from device_logins where user_hash = $1", userHash(started))
	})
	if state != "pending" || person != nil {
		t.Errorf("the sign-in is %q by %v after two checks, want pending and decided by no one", state, person)
	}
	if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Errorf("allowing after a check answered %d %q, want 200", rec.Code, rec.Body)
	}
}

// The check has the answers of the decision for what is wrong with the request, so that the page says the same under the field at the
// first step as at the second.
func TestTheCheckRefusesAsTheDecisionDoes(t *testing.T) {
	t.Run("a role without runs.upload and no session", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()

		refused(t, e.check(e.viewer, started.UserCode), http.StatusForbidden, "authz.denied", titleDenied)
		refused(t, e.check(nil, started.UserCode), http.StatusUnauthorized, "auth.required", "Sign in first.")
		if rec := e.check(e.admin, started.UserCode); rec.Code != http.StatusOK {
			t.Errorf("an admin's check answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
	t.Run("a code that is wrong, decided or ended", func(t *testing.T) {
		e := newEnv(t)
		decided, ended := e.start(), e.start()
		e.decide(e.admin, decided.UserCode, "deny")
		e.clock.Advance(device.CodeLifetime)
		waiting := e.start()

		refused(t, e.check(e.triager, wrongCodes[0]), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.check(e.triager, "not a code"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.check(e.triager, decided.UserCode), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.check(e.triager, ended.UserCode), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		if rec := e.check(e.triager, waiting.UserCode); rec.Code != http.StatusOK {
			t.Errorf("the code that waits answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
	t.Run("a project that is archived or missing", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()

		refused(t, e.checkAt("/v1/projects/no-such-project/device-sign-ins/check", e.triager, started.UserCode),
			http.StatusNotFound, "project.not-found", titleNoProject)
		if rec := e.Do(http.MethodPost, "/v1/projects/"+slug+"/archive", e.admin, ""); rec.Code != http.StatusOK {
			t.Fatalf("archiving answered %d %q, want 200", rec.Code, rec.Body)
		}
		refused(t, e.check(e.triager, started.UserCode), http.StatusConflict, "project.archived", slug+" is archived: it takes no new result.")
	})
	t.Run("a body that holds no code", func(t *testing.T) {
		e := newEnv(t)

		for _, body := range []string{`{}`, `{"userCode":""}`, `{"userCode":"` + strings.Repeat("B", 65) + `"}`} {
			if rec := e.Do(http.MethodPost, checkPath, e.triager, body); rec.Code != http.StatusUnprocessableEntity {
				t.Errorf("the body %.40q answered %d %q, want 422", body, rec.Code, rec.Body)
			}
		}
	})
}

// A wrong code is counted for the person whichever of the two routes read it: five in ten minutes, over both.
func TestTheCheckAndTheDecisionShareTheCountOfWrongCodes(t *testing.T) {
	t.Run("wrong codes of both are the person's five", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()

		refused(t, e.check(e.triager, wrongCodes[0]), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.decide(e.triager, wrongCodes[1], "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.check(e.triager, wrongCodes[2]), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.decide(e.triager, wrongCodes[3], "deny"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
		refused(t, e.check(e.triager, wrongCodes[4]), http.StatusNotFound, "device.unknown-code", titleUnknownCode)

		checked := e.check(e.triager, started.UserCode)
		body := refused(t, checked, http.StatusTooManyRequests, "request.throttled", titleTooManyCodes)
		if seconds, err := strconv.Atoi(checked.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 600 {
			t.Errorf("Retry-After is %q, want whole seconds up to 600 (%v)", checked.Header().Get("Retry-After"), body)
		}
		refused(t, e.decide(e.triager, started.UserCode, "allow"), http.StatusTooManyRequests, "request.throttled", titleTooManyCodes)
		// Another person is not held by what tia mistyped, and the count empties after ten minutes.
		other, _ := e.SignIn("tom", authz.Triager)
		if rec := e.check(other, started.UserCode); rec.Code != http.StatusOK {
			t.Errorf("another person's check answered %d %q, want 200", rec.Code, rec.Body)
		}
		e.clock.Advance(10 * time.Minute)
		started = e.start()
		if rec := e.check(e.triager, started.UserCode); rec.Code != http.StatusOK {
			t.Errorf("a right code ten minutes after the wrong ones answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
	t.Run("a right code and a request refused before its code is read cost nothing", func(t *testing.T) {
		e := newEnv(t)
		started := e.start()

		for range 6 {
			if rec := e.check(e.triager, started.UserCode); rec.Code != http.StatusOK {
				t.Fatalf("a right code answered %d %q, want 200", rec.Code, rec.Body)
			}
			if rec := e.Do(http.MethodPost, checkPath, e.triager, `{}`); rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("a body with no code answered %d %q, want 422", rec.Code, rec.Body)
			}
			if rec := e.checkAt("/v1/projects/no-such-project/device-sign-ins/check", e.triager, wrongCodes[0]); rec.Code != http.StatusNotFound {
				t.Fatalf("a project that does not exist answered %d %q, want 404", rec.Code, rec.Body)
			}
		}

		if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Errorf("the right code after eighteen requests answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
}

func TestAViewerCannotAllowACode(t *testing.T) {
	e := newEnv(t)
	started := e.start()

	refused(t, e.decide(e.viewer, started.UserCode, "allow"), http.StatusForbidden, "authz.denied", titleDenied)
	refused(t, e.decide(nil, started.UserCode, "allow"), http.StatusUnauthorized, "auth.required", "Sign in first.")

	if n := e.count("select count(*) from device_logins where state = 'pending' and person_id is null"); n != 1 {
		t.Errorf("%d sign-ins wait, want the one nobody could allow", n)
	}
	t.Run("a triager can", func(t *testing.T) {
		if rec := e.decide(e.triager, started.UserCode, "allow"); rec.Code != http.StatusOK {
			t.Errorf("a triager answered %d %q, want 200", rec.Code, rec.Body)
		}
	})
}

func TestAnExpiredCodeCannotBeAllowed(t *testing.T) {
	e := newEnv(t)
	waiting, late := e.start(), e.start()

	e.clock.Advance(device.CodeLifetime - time.Second)
	rec := e.decide(e.triager, waiting.UserCode, "allow")
	if rec.Code != http.StatusOK {
		t.Fatalf("a code one second before its end answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.clock.Advance(time.Second)

	refused(t, e.decide(e.triager, late.UserCode, "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
	if n := e.count("select count(*) from device_logins where state = 'pending'"); n != 1 {
		t.Errorf("%d sign-ins wait, want the one that ended unallowed", n)
	}
}

func TestACodeIsDecidedOnceByOnePerson(t *testing.T) {
	e := newEnv(t)
	allowed, denied := e.start(), e.start()
	e.clock.Advance(4 * time.Minute)

	rec := e.decide(e.triager, strings.ToLower(allowed.UserCode), "allow")

	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("allowing answered %d as %q with %q, want 200 JSON", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	got := decode[device.DeviceSignInDecided](t, rec)
	if want := store.Timestamp(e.clock.Now().Add(10 * time.Minute)); got.Decision != "allowed" || !got.ExpiresAt.Equal(want) {
		t.Errorf("the answer is %+v, want allowed, until ten minutes after the allow, %v", got, want)
	}
	var state string
	var person uuid.UUID
	var decided time.Time
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&state, &person, &decided}, "select state, person_id, decided_at from device_logins where user_hash = $1", userHash(allowed))
	})
	if state != "allowed" || person != e.person.ID || !decided.Equal(store.Timestamp(e.clock.Now())) {
		t.Errorf("the row is %q by %v at %v, want allowed by the triager at the clock's now", state, person, decided)
	}

	// A decided code waits for no one: a second decision, either way, is a code no sign-in holds.
	refused(t, e.decide(e.admin, allowed.UserCode, "deny"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
	rec = e.decide(e.admin, denied.UserCode, "deny")
	if got := decode[device.DeviceSignInDecided](t, rec); rec.Code != http.StatusOK || got.Decision != "denied" {
		t.Errorf("denying answered %d %+v, want 200 denied", rec.Code, got)
	}
	var states []string
	for _, user := range []answer{allowed, denied} {
		var s string
		e.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&s}, "select state from device_logins where user_hash = $1", userHash(user))
		})
		states = append(states, s)
	}
	if states[0] != "allowed" || states[1] != "denied" {
		t.Errorf("the sign-ins are %v, want allowed, denied: the first decision stands", states)
	}
}

func TestADecisionOfAProjectThatIsArchivedOrMissingIsRefused(t *testing.T) {
	e := newEnv(t)
	started := e.start()

	refused(t, e.decideAt("/v1/projects/no-such-project/device-sign-ins", e.triager, started.UserCode, "allow"),
		http.StatusNotFound, "project.not-found", titleNoProject)
	e.archive(slug)

	refused(t, e.decide(e.triager, started.UserCode, "allow"), http.StatusConflict, "project.archived", slug+" is archived: it takes no new result.")
	if n := e.count("select count(*) from device_logins where state = 'pending'"); n != 1 {
		t.Errorf("%d sign-ins wait, want the one an archived project did not allow", n)
	}
}

// Anyone may begin a sign-in, so its answer must not say which projects the organization has: a slug that names none, an
// archived project's and an active one's are answered alike, and the page tells the person who may see the project.
func TestTheStartAnswersAlikeForEverySlug(t *testing.T) {
	e := newEnv(t)
	e.AddProject("archived-project")
	e.archive("archived-project")
	type shape struct {
		status, expiresIn, interval int
		contentType, cache, pragma  string
		keys                        []string
		deviceCode, userCode        int
	}
	shapes := map[string]shape{}
	for _, name := range []string{slug, "archived-project", "no-such-project"} {
		rec := e.beginAt(name)
		started := decode[answer](t, rec)
		shapes[name] = shape{
			status: rec.Code, expiresIn: started.ExpiresIn, interval: started.Interval,
			contentType: rec.Header().Get("Content-Type"), cache: rec.Header().Get("Cache-Control"), pragma: rec.Header().Get("Pragma"),
			keys:       slices.Sorted(maps.Keys(decode[map[string]any](t, rec))),
			deviceCode: len(started.DeviceCode), userCode: len(started.UserCode),
		}
		if want := e.Config.PublicURL.String() + "/projects/" + name + "/device"; started.VerificationURI != want {
			t.Errorf("%s: verification_uri is %q, want %q", name, started.VerificationURI, want)
		}
	}
	if shapes[slug].status != http.StatusOK {
		t.Fatalf("the start for an active project answered %d, want 200", shapes[slug].status)
	}
	for name, got := range shapes {
		if !reflect.DeepEqual(got, shapes[slug]) {
			t.Errorf("%s is answered %+v, want what an active project is: %+v", name, got, shapes[slug])
		}
	}
	if n := e.count("select count(*) from device_logins where project_id is null"); n != 2 {
		t.Errorf("%d sign-ins name no project, want the archived project's and the missing one's", n)
	}
}

// A code that was given for no project waits as any does and ends unallowed, and stays a code of no project when the
// project is restored or a project of that slug is added while it waits.
func TestACodeOfNoProjectIsNeverAllowed(t *testing.T) {
	for _, tc := range []struct {
		name string
		// before makes the slug one that takes no result, and after makes it one that does.
		before, after func(e *env, name string)
	}{
		{"an archived project, restored", func(e *env, name string) { e.AddProject(name); e.archive(name) }, func(e *env, name string) { e.restore(name) }},
		{"a missing project, added", func(*env, string) {}, func(e *env, name string) { e.AddProject(name) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			const name = "later-project"
			tc.before(e, name)
			rec := e.beginAt(name)
			if rec.Code != http.StatusOK {
				t.Fatalf("the start answered %d %q, want 200", rec.Code, rec.Body)
			}
			started := decode[answer](t, rec)

			refusedPoll(t, e.poll(started.DeviceCode), "token.authorization-pending")
			refusedPoll(t, e.poll(started.DeviceCode), "token.slow-down")
			tc.after(e, name)
			path := "/v1/projects/" + name + "/device-sign-ins"
			refused(t, e.checkAt(path+"/check", e.triager, started.UserCode), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
			refused(t, e.decideAt(path, e.triager, started.UserCode, "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)
			refused(t, e.decide(e.triager, started.UserCode, "allow"), http.StatusNotFound, "device.unknown-code", titleUnknownCode)

			e.clock.Advance(device.CodeLifetime)
			refusedPoll(t, e.poll(started.DeviceCode), "token.expired")
		})
	}
}

// The database holds that a sign-in of no project is never one a person decided, whatever the code around it does.
func TestTheDatabaseRefusesADecidedSignInOfNoProject(t *testing.T) {
	e := newEnv(t)
	if rec := e.beginAt("no-such-project"); rec.Code != http.StatusOK {
		t.Fatalf("the start answered %d %q, want 200", rec.Code, rec.Body)
	}

	for _, state := range []string{"allowed", "denied", "used"} {
		err := e.tryAsOwner("update device_logins set state = $1, person_id = $2, decided_at = now()", state, e.person.ID)
		if err == nil || !strings.Contains(err.Error(), "device_logins_decided_at_a_project") {
			t.Errorf("a sign-in of no project moved to %s gave %v, want the constraint's refusal", state, err)
		}
	}
}

// The log says which project a sign-in is for only when it is for one, so that it holds no name a stranger made up.
func TestTheLogNamesNoProjectForAStartOfNone(t *testing.T) {
	e := newEnv(t)

	e.beginAt(slug)
	e.beginAt("no-such-project")

	if log := e.Logs.String(); !strings.Contains(log, slug) || strings.Contains(log, "no-such-project") {
		t.Errorf("the log is %q, want the project that exists and not the name of the one that does not", log)
	}
}

func TestADeviceCodeIsStoredAsItsHash(t *testing.T) {
	e := newEnv(t)
	started := e.start()

	var deviceHash, userHash []byte
	var row string
	e.AsOwner(func(o platformtest.Owner) {
		o.Scan([]any{&deviceHash, &userHash, &row}, "select device_hash, user_hash, row_to_json(t)::text from device_logins t")
	})

	deviceSum := sha256.Sum256([]byte(started.DeviceCode))
	userSum := sha256.Sum256([]byte(started.normalized()))
	if !bytes.Equal(deviceHash, deviceSum[:]) {
		t.Error("device_hash is not the SHA-256 of the device code")
	}
	if !bytes.Equal(userHash, userSum[:]) {
		t.Error("user_hash is not the SHA-256 of the user code, normalized: upper case, no dash")
	}
	for name, secret := range map[string]string{
		"the device code": started.DeviceCode, "the user code": started.UserCode, "the user code, normalized": started.normalized(),
		"the user code, in lower case": strings.ToLower(started.normalized()),
	} {
		if strings.Contains(row, secret) {
			t.Errorf("a column of the row holds %s", name)
		}
	}
}

func userHash(a answer) []byte {
	sum := sha256.Sum256([]byte(a.normalized()))
	return sum[:]
}

// Two terminals that began at once at one project are told apart by the code a person types: the table holds a code once
// among those that wait, and draws no second.
func TestTwoWaitingSignInsOfAProjectNeverShareAUserCode(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	other := e.AddProject("other-project")
	user := sha256.Sum256([]byte("WDJBMJHT"))
	now := store.Timestamp(e.clock.Now())
	insert := func(q *db.Queries, project uuid.UUID, name string) error {
		hash := sha256.Sum256([]byte(name))
		_, err := q.InsertDeviceLogin(ctx, db.InsertDeviceLoginParams{
			ProjectID: &project, DeviceHash: hash[:], UserHash: user[:], CreatedAt: now, ExpiresAt: now.Add(device.CodeLifetime),
		})
		return err
	}

	err := e.Store.WithOrg(ctx, func(q *db.Queries) error {
		if err := insert(q, e.project, "first"); err != nil {
			t.Errorf("the first sign-in with the code was refused: %v", err)
		}
		if err := insert(q, e.project, "second"); !errors.Is(err, store.ErrNoRows) {
			t.Errorf("a second waiting sign-in of the project with the code gave %v, want no row: the caller draws another", err)
		}
		if err := insert(q, other, "third"); err != nil {
			t.Errorf("another project's sign-in with the code was refused: %v", err)
		}
		if _, err := q.DecideDeviceLogin(ctx, db.DecideDeviceLoginParams{
			State: "denied", PersonID: e.person.ID, Now: now, ProjectID: e.project, UserHash: user[:],
		}); err != nil {
			t.Errorf("deciding the first sign-in: %v", err)
		}
		if err := insert(q, e.project, "fourth"); err != nil {
			t.Errorf("a sign-in with a code whose first holder was decided was refused: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheSweepDeletesSignInsEndedAnHourAgo(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	now := store.Timestamp(e.clock.Now())
	hashes := map[string][]byte{}
	err := e.Store.WithOrg(ctx, func(q *db.Queries) error {
		for i, row := range []struct {
			name string
			end  time.Duration
		}{
			{"ended two hours ago", -2 * time.Hour}, {"ended 61 minutes ago", -61 * time.Minute},
			{"ended 59 minutes ago", -59 * time.Minute}, {"ended a minute ago", -time.Minute}, {"lives", 5 * time.Minute},
		} {
			deviceSum := sha256.Sum256([]byte(row.name))
			user := sha256.Sum256([]byte{byte(i)})
			hashes[row.name] = deviceSum[:]
			if _, err := q.InsertDeviceLogin(ctx, db.InsertDeviceLoginParams{
				ProjectID: &e.project, DeviceHash: deviceSum[:], UserHash: user[:], CreatedAt: now.Add(-3 * time.Hour), ExpiresAt: now.Add(row.end),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := e.Store.WithOrg(ctx, func(q *db.Queries) error { return device.Sweep(ctx, q, now) }); err != nil {
		t.Fatal(err)
	}

	for name, hash := range hashes {
		held := e.count("select count(*) from device_logins where device_hash = $1", hash)
		want := 1
		if name == "ended two hours ago" || name == "ended 61 minutes ago" {
			want = 0
		}
		if held != want {
			t.Errorf("the sign-in that %s has %d rows after the sweep, want %d: an ended sign-in keeps its record for an hour", name, held, want)
		}
	}
}

// No code of a sign-in is written to the log, in any form: the device code, the user code as it is shown and as it is kept,
// what a person typed, the hash of each, the token that was issued and its hash.
func TestNoCodeIsWrittenToTheLog(t *testing.T) {
	e := newEnv(t)
	var secrets []string
	remember := func(a answer) answer {
		secrets = append(secrets, a.DeviceCode, a.UserCode, a.normalized(), strings.ToLower(a.UserCode))
		return a
	}
	allowed, denied, ended, polled := remember(e.start()), remember(e.start()), remember(e.start()), remember(e.start())

	// Wrong codes up to the throttle's trip, and one more, each a code that someone typed.
	for _, typed := range wrongCodes {
		secrets = append(secrets, typed)
		e.decide(e.triager, typed, "allow")
	}
	secrets = append(secrets, "not a code")
	e.decide(e.admin, "not a code", "allow")
	// The check reads a code as the decision does: wrong ones, the ones that wait and one that was decided.
	e.check(e.admin, "XZXZ-XZXZ")
	secrets = append(secrets, "XZXZ-XZXZ")
	for _, a := range []answer{allowed, denied, ended, polled} {
		e.check(e.admin, a.UserCode)
		e.check(e.admin, strings.ToLower(a.normalized()))
	}
	// The decisions, and the polls of each kind.
	e.poll(polled.DeviceCode)
	e.clock.Advance(time.Second)
	e.poll(polled.DeviceCode)
	if rec := e.decide(e.admin, denied.UserCode, "deny"); rec.Code != http.StatusOK {
		t.Fatalf("denying answered %d %q, want 200", rec.Code, rec.Body)
	}
	if rec := e.decide(e.admin, allowed.UserCode, "allow"); rec.Code != http.StatusOK {
		t.Fatalf("allowing answered %d %q, want 200", rec.Code, rec.Body)
	}
	e.check(e.admin, allowed.UserCode)
	e.poll(denied.DeviceCode)
	rec := e.poll(allowed.DeviceCode)
	if rec.Code != http.StatusOK {
		t.Fatalf("the allowed sign-in's poll answered %d %q, want 200", rec.Code, rec.Body)
	}
	token := decode[struct {
		AccessToken string `json:"access_token"`
	}](t, rec).AccessToken
	secrets = append(secrets, token)
	e.poll(allowed.DeviceCode)
	e.clock.Advance(device.CodeLifetime)
	e.poll(ended.DeviceCode)
	unknown := strings.Repeat("A", 43)
	secrets = append(secrets, unknown)
	e.poll(unknown)
	// A start that is refused names no code, and one for a project that does not exist gives codes as any does.
	e.post(startPath, formType, url.Values{"client_id": {"other"}, "resource": {e.resource()}}.Encode())
	remember(decode[answer](t, e.beginAt("no-such-project")))

	logs := e.Logs.String()
	for _, record := range []string{"device token", "device sign-in started", "device sign-in decided"} {
		if !strings.Contains(logs, `"msg":"`+record+`"`) {
			t.Fatalf("the log holds no %q record, so that the search for a code in it proves nothing:\n%s", record, logs)
		}
	}
	var leaked []string
	for _, secret := range secrets {
		sums := [][32]byte{sha256.Sum256([]byte(secret)), sha256.Sum256([]byte(strings.ReplaceAll(secret, "-", "")))}
		forms := []string{secret}
		for _, sum := range sums {
			forms = append(forms, hex.EncodeToString(sum[:]), base64.RawURLEncoding.EncodeToString(sum[:]),
				base64.URLEncoding.EncodeToString(sum[:]), base64.StdEncoding.EncodeToString(sum[:]))
		}
		for _, text := range forms {
			if strings.Contains(logs, text) {
				leaked = append(leaked, text)
			}
		}
	}
	if len(leaked) != 0 {
		t.Errorf("the log holds %d values of a code or a token: %q", len(leaked), leaked)
	}
}

package authn_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
)

// ---------------------------------------------------------------------------
// The step-up: a new sign-in, asked before a change of who can do what
// ---------------------------------------------------------------------------

const (
	backTo      = "/settings/members?q=ada"
	allSessions = "select count(*) from sessions"
)

// stepUp asks to confirm who is at the browser, as the page does, and returns the address of the provider it is sent to.
func (b *browser) stepUp() string {
	b.p.t.Helper()
	target := "/auth/login?step-up=true&return=" + url.QueryEscape(backTo)
	a := b.get(target)
	if a.status != http.StatusFound || !strings.HasPrefix(a.location(), b.p.issuer+"/authorize?") {
		b.p.t.Fatalf("GET %s answered %d to %q (%s), want 302 to the provider's authorization endpoint", target, a.status, a.location(), a.body)
	}
	return a.location()
}

// stepsUp is the whole step-up, and the callback's answer.
func (b *browser) stepsUp(subject string) answer {
	b.p.t.Helper()
	return b.get(b.authorize(b.stepUp(), subject))
}

// recent is what GET /v1/me says of the step-up: for how many more seconds the sign-in counts, and how the next is made.
func recent(t *testing.T, me answer) (seconds int, how string) {
	t.Helper()
	var got struct {
		StepUp struct {
			SecondsLeft *int
			How         string
		}
	}
	if err := json.Unmarshal([]byte(me.body), &got); err != nil || me.status != http.StatusOK || got.StepUp.SecondsLeft == nil {
		t.Fatalf("GET /v1/me answered %d %q (%v), want 200 with stepUp", me.status, me.body, err)
	}
	return *got.StepUp.SecondsLeft, got.StepUp.How
}

// lasts says whether a sign-in counts for the ten minutes, less the second the provider cuts off and the clock difference given.
func lasts(seconds int, less time.Duration) bool {
	most := int((authn.StepUpFor - less) / time.Second)
	return seconds <= most && seconds >= most-2
}

// refusedStepUp fails unless the answer sends the person to the page that says cause, with the way back, and the session they
// had holds as it was, no more recent than before.
func refusedStepUp(t *testing.T, b *browser, before map[string]string, a answer, cause string) {
	t.Helper()
	got := signInFailure(t, a)
	if got.Get("failed") != cause || got.Get("step-up") != "true" || got.Get("return") != backTo {
		t.Errorf("the sign-in page is sent %v, want failed=%s of a step-up that returns to %s", got, cause, backTo)
	}
	if b.cookies[authn.CookieName] != before[authn.CookieName] || a.cookie(authn.CookieName) != nil {
		t.Error("the refused step-up touched the session's cookie")
	}
	if left, _ := recent(t, b.me()); left != 0 {
		t.Errorf("after a refused step-up the sign-in counts for %d seconds, want none", left)
	}
	if n := b.p.count(allSessions); n != 1 {
		t.Errorf("%d sessions are kept, want the one the person had", n)
	}
}

// held is a copy of the cookies the browser holds now.
func held(b *browser) map[string]string {
	kept := map[string]string{}
	for name, value := range b.cookies {
		kept[name] = value
	}
	return kept
}

func TestAnOrdinaryRecentSignInNeedsNoStepUp(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)

	left, how := recent(t, b.me())
	if !lasts(left, 0) || how != "provider" {
		t.Errorf("just signed in, the sign-in counts for %d seconds more by the %s, want 10 minutes by the provider", left, how)
	}
	p.clock.Advance(9*time.Minute + 50*time.Second)
	if left, _ := recent(t, b.me()); left < 8 || left > 10 {
		t.Errorf("10 seconds before the end, it counts for %d seconds more", left)
	}
	p.clock.Advance(10 * time.Second)
	if left, _ := recent(t, b.me()); left != 0 {
		t.Errorf("ten minutes on, it counts for %d seconds more, want none", left)
	}
}

// Requests keep a session alive and refresh its tokens. Neither is a sign-in, whatever time a refreshed ID token says.
func TestARefreshIsNoStepUp(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute, hostile: oidctest.Hostile{FreshAuthTimeOnRefresh: true}})
	b := p.browser()
	b.signedIn(ada.Subject)
	p.clock.Advance(11 * time.Minute)

	left, _ := recent(t, b.me())

	if p.token.refreshes.Load() != 1 {
		t.Fatalf("%d refreshes, want the one this test is about", p.token.refreshes.Load())
	}
	if left != 0 {
		t.Errorf("after a refresh the sign-in counts for %d seconds, want none", left)
	}
}

func TestTheStepUpAsksTheProviderToSignInAgain(t *testing.T) {
	for _, tc := range []struct{ name, acr, claims string }{
		{"with no strength named", "", ""},
		{"with one", "gold", `{"id_token":{"acr":{"essential":true,"values":["gold"]}}}`},
		{"with one that JSON escapes", `urn:x:"1"`, `{"id_token":{"acr":{"essential":true,"values":["urn:x:\"1\""]}}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{stepUpACR: tc.acr})
			b := p.browser()
			b.signedIn(ada.Subject)

			ordinary, err := url.Parse(p.browser().login(backTo))
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"prompt", "max_age", "claims"} {
				if ordinary.Query().Has(name) {
					t.Errorf("an ordinary sign-in sends %s=%q, want none", name, ordinary.Query().Get(name))
				}
			}
			again, err := url.Parse(b.stepUp())
			if err != nil {
				t.Fatal(err)
			}
			query := again.Query()
			if query.Get("prompt") != "login" || query.Get("max_age") != "0" {
				t.Errorf("the step-up sends prompt=%q and max_age=%q, want login and 0", query.Get("prompt"), query.Get("max_age"))
			}
			if query.Get("claims") != tc.claims || query.Has("claims") != (tc.claims != "") {
				t.Errorf("the step-up sends claims=%s, want %s", query.Get("claims"), tc.claims)
			}
			// It is a sign-in in everything else.
			if query.Get("redirect_uri") != p.url.String()+"/auth/callback" || query.Get("code_challenge_method") != "S256" || query.Get("nonce") == "" || query.Get("state") == "" {
				t.Errorf("the step-up is sent to %s, want the exact redirect URI, PKCE S256, a nonce and a state", again)
			}
		})
	}
}

func TestTheStepUpBeginsANewSessionAndEndsTheOld(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	old := &browser{p: p, cookies: held(b)}
	p.clock.Advance(11 * time.Minute)

	a := b.stepsUp(ada.Subject)

	if a.status != http.StatusFound || a.location() != backTo {
		t.Fatalf("the callback answered %d to %q (%s), want 302 to %s", a.status, a.location(), a.body, backTo)
	}
	if b.cookies[authn.CookieName] == old.cookies[authn.CookieName] {
		t.Error("the step-up kept the session's cookie, want a new session")
	}
	if left, _ := recent(t, b.me()); !lasts(left, 0) {
		t.Errorf("after the step-up the sign-in counts for %d seconds, want 10 minutes", left)
	}
	if again := old.me(); !ended(again) {
		t.Errorf("the old session answered %d %q, want 401 auth.session-ended", again.status, again.body)
	}
	if n := p.count(allSessions); n != 1 {
		t.Errorf("%d sessions are kept, want the new one alone", n)
	}
}

// The old page of the person may be asking for something when the step-up ends its session, its tokens being refreshed: neither
// request fails, and the new session is the one that holds.
func TestARefreshUnderWayWhileTheStepUpEndsItsSessionEndsQuietly(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute})
	b := p.browser()
	b.signedIn(ada.Subject)
	old := &browser{p: p, cookies: held(b)}
	p.clock.Advance(11 * time.Minute)
	callback := b.authorize(b.stepUp(), ada.Subject)

	release := p.token.hold()
	asked := make(chan answer, 1)
	go func() { asked <- old.me() }()
	for p.token.refreshes.Load() == 0 {
		time.Sleep(time.Millisecond)
	}
	stepped := make(chan answer, 1)
	go func() { stepped <- b.get(callback) }()
	release()

	if a := <-asked; a.status != http.StatusOK && !ended(a) {
		t.Errorf("the request under way answered %d %q, want 200 or 401 auth.session-ended", a.status, a.body)
	}
	if a := <-stepped; a.status != http.StatusFound || a.location() != backTo {
		t.Errorf("the step-up answered %d to %q (%s), want 302 to %s", a.status, a.location(), a.body, backTo)
	}
	if left, _ := recent(t, b.me()); !lasts(left, 0) {
		t.Errorf("the new session's sign-in counts for %d seconds, want 10 minutes", left)
	}
	if strings.Contains(p.logs.String(), `"level":"ERROR"`) {
		t.Errorf("the log holds an error: %s", p.logs.String())
	}
}

func TestTheStepUpRefusesAnOldOrMissingAuthTime(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hostile oidctest.Hostile
	}{
		{"a provider that does not say when the person signed in", oidctest.Hostile{NoAuthTime: true}},
		{"a provider that did not ask again", oidctest.Hostile{StaleAuthTime: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{hostile: tc.hostile})
			b := p.browser()
			b.signedIn(ada.Subject)
			before := held(b)
			if left, _ := recent(t, b.me()); left != 0 {
				t.Errorf("the ordinary sign-in counts for %d seconds, want none: nothing says that it is recent", left)
			}

			refusedStepUp(t, b, before, b.stepsUp(ada.Subject), "step-up-time")
		})
	}
}

func TestTheStepUpRefusesAnotherPerson(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	before := held(b)
	p.clock.Advance(11 * time.Minute)

	refusedStepUp(t, b, before, b.stepsUp(grace.Subject), "step-up-person")

	if p.count("select count(*) from principals where subject = 'grace'") != 0 {
		t.Error("the person who signed in at the prompt was made a member, want nothing changed")
	}
}

func TestASignInBelowTheNamedStrengthDoesNotStepUp(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hostile oidctest.Hostile
	}{
		{"a lower one", oidctest.Hostile{OtherACR: "1"}},
		{"none", oidctest.Hostile{NoACR: true}},
		{"another spelling", oidctest.Hostile{OtherACR: "GOLD"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{stepUpACR: "gold", hostile: tc.hostile})
			b := p.browser()
			b.signedIn(grace.Subject)
			before := held(b)

			refusedStepUp(t, b, before, b.stepsUp(grace.Subject), "step-up-strength")
		})
	}

	t.Run("the one named steps up, and a recent sign-in below it counts for nothing", func(t *testing.T) {
		p := newPlatform(t, setup{stepUpACR: "gold"})
		b := p.browser()
		b.signedIn(grace.Subject)
		if left, _ := recent(t, b.me()); left != 0 {
			t.Errorf("a recent sign-in of level 1 counts for %d seconds, want none", left)
		}

		if a := b.stepsUp(grace.Subject); a.status != http.StatusFound || a.location() != backTo {
			t.Fatalf("the callback answered %d to %q, want 302 to %s", a.status, a.location(), backTo)
		}
		if left, _ := recent(t, b.me()); !lasts(left, 0) {
			t.Errorf("a sign-in of the level gold counts for %d seconds, want 10 minutes", left)
		}
	})
}

// Clocks differ. A provider within a minute of the platform is taken at its word, and one ahead of it by more could say that a
// sign-in is recent for as long as it is ahead.
func TestAProviderAheadOrBehindByAMinuteStepsUp(t *testing.T) {
	for _, tc := range []struct {
		skew  time.Duration
		takes bool
		less  time.Duration
	}{
		{50 * time.Second, true, 0},
		{-50 * time.Second, true, 50 * time.Second},
		{70 * time.Second, false, 0},
		{-70 * time.Second, false, 0},
	} {
		t.Run(tc.skew.String(), func(t *testing.T) {
			p := newPlatform(t, setup{skew: tc.skew})
			b := p.browser()
			b.signedIn(ada.Subject)
			before := held(b)
			p.clock.Advance(11 * time.Minute)

			a := b.stepsUp(ada.Subject)

			if !tc.takes {
				refusedStepUp(t, b, before, a, "step-up-time")
				return
			}
			if a.location() != backTo {
				t.Fatalf("the callback answered %d to %q, want 302 to %s", a.status, a.location(), backTo)
			}
			if left, _ := recent(t, b.me()); !lasts(left, tc.less) {
				t.Errorf("the sign-in counts for %d seconds, want 10 minutes less %v", left, tc.less)
			}
		})
	}
}

// With no session there is nobody to confirm: the address begins a sign-in, whose ID token alone says how much it counts for.
func TestAStepUpWithNoSessionIsASignIn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		leave func(p *platform, b *browser)
	}{
		{"never signed in", func(*platform, *browser) {}},
		{"signed out", func(_ *platform, b *browser) {
			b.signedIn(ada.Subject)
			b.post("/auth/logout")
		}},
		{"a session that ended", func(p *platform, b *browser) {
			b.signedIn(ada.Subject)
			p.clock.Advance(2 * time.Hour)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{})
			b := p.browser()
			tc.leave(p, b)

			a := b.stepsUp(grace.Subject)

			if a.status != http.StatusFound || a.location() != backTo {
				t.Fatalf("answered %d to %q, want 302 to %s", a.status, a.location(), backTo)
			}
			if left, _ := recent(t, b.me()); !lasts(left, 0) {
				t.Errorf("the sign-in counts for %d seconds, want 10 minutes", left)
			}
		})
	}
}

// A person who gives up at the provider, or whom it cannot sign in as asked, is still signed in and is told so with the way back.
func TestAStepUpTheProviderRefusesSaysSoWithTheWayBack(t *testing.T) {
	for _, tc := range []struct{ reason, failed, code string }{
		{"access_denied", "refused", "access_denied"},
		{"unmet_authentication_requirements", "step-up-strength", ""},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			p := newPlatform(t, setup{stepUpACR: "gold"})
			b := p.browser()
			b.signedIn(ada.Subject)
			before := held(b)
			asked, err := url.Parse(b.stepUp())
			if err != nil {
				t.Fatal(err)
			}

			a := b.get("/auth/callback?" + url.Values{"state": {asked.Query().Get("state")}, "iss": {p.issuer}, "error": {tc.reason}}.Encode())

			refusedStepUp(t, b, before, a, tc.failed)
			if got := signInFailure(t, a).Get("code"); got != tc.code {
				t.Errorf("code=%q, want %q", got, tc.code)
			}
		})
	}

	t.Run("an ordinary sign-in with the same answer is refused as before", func(t *testing.T) {
		p := newPlatform(t, setup{})
		b := p.browser()
		asked, err := url.Parse(b.login(backTo))
		if err != nil {
			t.Fatal(err)
		}

		got := signInFailure(t, b.get("/auth/callback?"+url.Values{"state": {asked.Query().Get("state")}, "iss": {p.issuer}, "error": {"unmet_authentication_requirements"}}.Encode()))

		if got.Get("failed") != "refused" || got.Get("code") != "an error" || got.Has("step-up") {
			t.Errorf("the sign-in page is sent %v, want failed=refused of no step-up", got)
		}
	})
}

// What holds a sign-in's answer to the browser that began it holds a step-up's too.
func TestTheStepUpsCallbackIsTheBrowsersThatBeganItAndServesOnce(t *testing.T) {
	p := newPlatform(t, setup{})
	attacker, victim := p.browser(), p.browser()
	attacker.signedIn(grace.Subject)
	victim.signedIn(ada.Subject)
	callback := attacker.authorize(attacker.stepUp(), grace.Subject)
	binding := held(attacker)

	if failed := signInFailure(t, victim.get(callback)).Get("failed"); failed != "expired" {
		t.Errorf("another browser's callback: failed=%q, want expired", failed)
	}
	if a := attacker.get(callback); a.location() != backTo {
		t.Fatalf("the browser that began the step-up answered %d to %q, want 302 to %s", a.status, a.location(), backTo)
	}
	if failed := signInFailure(t, (&browser{p: p, cookies: binding}).get(callback)).Get("failed"); failed != "expired" {
		t.Errorf("the same callback again: failed=%q, want expired", failed)
	}
}

// A session begun before the platform kept when a person signed in counts for nothing until they sign in again.
func TestASessionThatDoesNotSayWhenItsPersonSignedInIsNotRecent(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	p.asOwner(func(exec func(string, ...any)) { exec("update sessions set auth_at = null") })

	if left, _ := recent(t, b.me()); left != 0 {
		t.Errorf("the sign-in counts for %d seconds, want none", left)
	}
}

func TestTheLocalCodeStepsUp(t *testing.T) {
	l := startLocal(t, localSetup{})
	old := l.signedIn()
	if left, how := recent(t, l.get("/v1/me", old)); !lasts(left, 0) || how != "code" {
		t.Errorf("just signed in, the sign-in counts for %d seconds more by the %s, want 10 minutes by the code", left, how)
	}
	l.clock.Advance(11 * time.Minute)
	if left, _ := recent(t, l.get("/v1/me", old)); left != 0 {
		t.Errorf("11 minutes on, it counts for %d seconds more, want none", left)
	}
	if a := l.askForACode(); a.status != http.StatusNoContent {
		t.Fatalf("asking for a code answered %d %q", a.status, a.body)
	}

	if a := l.signIn(wrongCode, old); a.status != http.StatusUnauthorized || a.cookie(authn.LocalCookieName) != nil {
		t.Errorf("a wrong code answered %d with the cookie %v, want 401 and none", a.status, a.cookie(authn.LocalCookieName))
	}
	if a := l.get("/v1/me", old); a.status != http.StatusOK {
		t.Errorf("after a wrong code the session answered %d, want 200: it is left as it was", a.status)
	}
	a := l.signIn(l.code(), old)

	cookie := a.cookie(authn.LocalCookieName)
	if a.status != http.StatusNoContent || cookie == nil || cookie.Value == old.Value {
		t.Fatalf("a new code answered %d with the cookie %v, want 204 and a new session's", a.status, cookie)
	}
	if left, _ := recent(t, l.get("/v1/me", cookie)); !lasts(left, 0) {
		t.Errorf("after the new code the sign-in counts for %d seconds, want 10 minutes", left)
	}
	if again := l.get("/v1/me", old); again.status != http.StatusUnauthorized || again.problemCode() != "auth.session-ended" {
		t.Errorf("the old session answered %d %q, want 401 auth.session-ended", again.status, again.body)
	}
	if n := l.count(allSessions); n != 1 {
		t.Errorf("%d sessions are kept, want the new one alone", n)
	}
}

package authn_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// ended says whether the answer is the one a request of a session that ended gets:
// 401 auth.session-ended, with the cookie cleared.
func ended(a answer) bool {
	cleared := a.cookie(authn.CookieName)
	return a.status == http.StatusUnauthorized && a.problemCode() == "auth.session-ended" && cleared != nil && cleared.MaxAge < 0
}

func TestTheSessionEndsWhenIdleAndAtItsAbsoluteEnd(t *testing.T) {
	t.Run("idle", func(t *testing.T) {
		p := newPlatform(t, setup{idle: time.Hour, max: 12 * time.Hour})
		b := p.browser()
		b.signedIn(ada.Subject)

		p.clock.Advance(59 * time.Minute)
		if a := b.me(); a.status != http.StatusOK {
			t.Fatalf("a request after 59 minutes idle answered %d %q, want 200", a.status, a.body)
		}
		p.clock.Advance(time.Hour)
		if a := b.me(); !ended(a) {
			t.Errorf("a request after an hour idle answered %d %q, want the session ended", a.status, a.body)
		}
		if _, found := p.session(b); found {
			t.Error("the idle session's row is still there")
		}
	})

	t.Run("at its absolute end", func(t *testing.T) {
		p := newPlatform(t, setup{idle: time.Hour, max: 2 * time.Hour})
		b := p.browser()
		b.signedIn(ada.Subject)
		cookie := b.cookies[authn.CookieName]

		// Never idle for long, and still out at the end.
		for range 2 {
			p.clock.Advance(50 * time.Minute)
			if a := b.me(); a.status != http.StatusOK {
				t.Fatalf("a request 50 minutes after the last answered %d %q, want 200", a.status, a.body)
			}
		}
		p.clock.Advance(20 * time.Minute)
		if a := b.me(); !ended(a) {
			t.Errorf("a request at the session's absolute end answered %d %q, want the session ended", a.status, a.body)
		}
		if again := (&browser{p: p, cookies: map[string]string{authn.CookieName: cookie}}).me(); !ended(again) {
			t.Errorf("the ended session's cookie, sent again, answered %d %q, want the session ended", again.status, again.body)
		}
	})
}

// Sessions with neither the OIDC provider nor the local sign-in have no issuer to hold a
// session's person to, which would make a session of any issuer good here. They fail
// closed: they begin no session and resolve none, and their error says why, which is
// the platform's own failure and no problem a person is answered with.
func TestSessionsOfNoSignInModeBeginAndResolveNothing(t *testing.T) {
	ctx := context.Background()
	sessions := &authn.Sessions{Store: dbtest.New(t).Store(t), Idle: time.Hour, Max: 12 * time.Hour}
	rec := httptest.NewRecorder()
	person := authn.Principal{Issuer: "https://keycloak.example.com/realms/example", Subject: ada.Subject, Name: ada.Name}

	beginErr := sessions.Begin(ctx, rec, person, authn.Arrival{Mode: "oidc"})

	if beginErr == nil || !strings.Contains(beginErr.Error(), "no sign-in mode") {
		t.Errorf("Begin returned %v, want the refusal that names the missing sign-in mode", beginErr)
	}
	if cookies := rec.Result().Cookies(); len(cookies) != 0 {
		t.Errorf("a refused Begin set %v, want no cookie", cookies)
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(&http.Cookie{Name: authn.CookieName, Value: strings.Repeat("A", 43)})
	_, resolveErr := sessions.Resolve(ctx, req)
	var asked *problem.Problem
	if resolveErr == nil || !strings.Contains(resolveErr.Error(), "no sign-in mode") || errors.As(resolveErr, &asked) {
		t.Errorf("Resolve returned %v, want the same refusal, and no problem for a person", resolveErr)
	}
}

func TestLastSeenIsWrittenAtMostOnceAMinute(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	signedIn, _ := p.session(b)

	p.clock.Advance(30 * time.Second)
	b.me()
	if row, _ := p.session(b); !row.LastSeenAt.Equal(signedIn.LastSeenAt) {
		t.Errorf("last seen moved to %v half a minute on, want it kept at %v", row.LastSeenAt, signedIn.LastSeenAt)
	}

	p.clock.Advance(31 * time.Second)
	b.me()
	// The request's time as the database keeps it, to the microsecond.
	row, _ := p.session(b)
	if want := store.Timestamp(p.clock.Now()); !row.LastSeenAt.Equal(want) {
		t.Errorf("last seen is %v a minute on, want the request's time %v", row.LastSeenAt, want)
	}
}

// tokensOf is what the browser's session keeps, opened with the platform's key.
func tokensOf(t *testing.T, p *platform, b *browser) string {
	t.Helper()
	row, found := p.session(b)
	if !found {
		t.Fatal("no session")
	}
	plain, err := authn.Open(p.key, row.Tokens, idHash(t, b.cookies[authn.CookieName]))
	if err != nil {
		t.Fatalf("the session's tokens do not open under the platform's key: %v", err)
	}
	return string(plain)
}

// lastRefreshToken is the newest refresh token the provider issued: the second of
// the three tokens it issues at once.
func lastRefreshToken(t *testing.T, p *platform) string {
	t.Helper()
	issued := p.provider.Issued()
	if len(issued) < 3 {
		t.Fatalf("the provider issued %d codes and tokens, want a token response", len(issued))
	}
	return issued[len(issued)-2]
}

func TestAnExpiredAccessTokenIsRefreshedAndTheRotatedTokenKept(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute})
	b := p.browser()
	b.signedIn(ada.Subject)
	first := lastRefreshToken(t, p)
	if !strings.Contains(tokensOf(t, p, b), first) {
		t.Fatal("the session does not keep the refresh token of the sign-in")
	}
	signedIn, _ := p.session(b)

	p.clock.Advance(30 * time.Second)
	if a := b.me(); a.status != http.StatusOK || p.token.refreshes.Load() != 0 {
		t.Fatalf("within the access token's life: %d, %d refreshes, want 200 and none", a.status, p.token.refreshes.Load())
	}

	p.clock.Advance(31 * time.Second)
	if a := b.me(); a.status != http.StatusOK || p.token.refreshes.Load() != 1 {
		t.Fatalf("past the access token's life: %d %q, %d refreshes, want 200 and one", a.status, a.body, p.token.refreshes.Load())
	}
	rotated := lastRefreshToken(t, p)
	kept := tokensOf(t, p, b)
	if rotated == first || !strings.Contains(kept, rotated) || strings.Contains(kept, first) {
		t.Error("the session does not keep the rotated refresh token in place of the first")
	}
	row, _ := p.session(b)
	if !row.AccessExpiresAt.After(*signedIn.AccessExpiresAt) {
		t.Errorf("the access token expires at %v, want later than %v", row.AccessExpiresAt, signedIn.AccessExpiresAt)
	}

	// The provider revokes the whole family when a used refresh token comes back, so a
	// second refresh succeeds only with the rotated one.
	p.clock.Advance(2 * time.Minute)
	if a := b.me(); a.status != http.StatusOK || p.token.refreshes.Load() != 2 {
		t.Errorf("a second refresh: %d %q, %d refreshes, want 200 and two", a.status, a.body, p.token.refreshes.Load())
	}
}

// refreshAtTheProvider uses a refresh token at the provider's token endpoint as the
// client, past the platform, as whoever copied it would, and returns the status.
func refreshAtTheProvider(t *testing.T, p *platform, refreshToken string) int {
	t.Helper()
	form := url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, p.issuer+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(clientID, clientSecret)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// A refresh is the provider's word that the person may still be signed in: when it
// answers invalid_grant, because the person was disabled there, or because the
// session's refresh token was used elsewhere first, which revokes its family, the
// session ends at its next refresh.
func TestTheProvidersRefusalOfARefreshEndsTheSession(t *testing.T) {
	cases := []struct {
		name   string
		refuse func(t *testing.T, p *platform)
	}{
		{"the person disabled at the provider", func(_ *testing.T, p *platform) { p.provider.Disable(ada.Subject) }},
		{"the refresh token used elsewhere first", func(t *testing.T, p *platform) {
			// The platform's own refresh is then the token's second use.
			if status := refreshAtTheProvider(t, p, lastRefreshToken(t, p)); status != http.StatusOK {
				t.Fatalf("the copied refresh token answered %d at the provider, want 200", status)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{accessTTL: time.Minute})
			b := p.browser()
			b.signedIn(ada.Subject)
			cookie := map[string]string{authn.CookieName: b.cookies[authn.CookieName]}

			tc.refuse(t, p)
			if a := b.me(); a.status != http.StatusOK {
				t.Fatalf("within the access token's life answered %d, want 200: the platform asks at the next refresh", a.status)
			}
			p.clock.Advance(time.Minute + time.Second)

			if a := b.me(); !ended(a) {
				t.Errorf("past the access token's life answered %d %q, want 401 auth.session-ended", a.status, a.body)
			}
			if _, found := p.session(&browser{p: p, cookies: cookie}); found {
				t.Error("the session's row is still there")
			}
		})
	}
}

// Most providers but Keycloak issue no refresh token to a client that does not ask
// for offline_access, which the platform does not. A session then ends when its access
// token expires, 401 auth.session-ended, so a person disabled at the provider is still
// out within the token's life; the provider is not asked, and the next session is not
// refused for it. The log says so once, with the provider's setting.
func TestAProviderThatIssuesNoRefreshTokenEndsEachSessionWithItsAccessToken(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute, hostile: oidctest.Hostile{NoRefreshToken: true}})
	first, second := p.browser(), p.browser()
	first.signedIn(ada.Subject)
	second.signedIn(grace.Subject)
	cookie := map[string]string{authn.CookieName: first.cookies[authn.CookieName]}

	logs := p.logs.String()
	if got := strings.Count(logs, "issued no refresh token"); got != 1 {
		t.Errorf("the log says %d times that the provider issued no refresh token, want once for two sign-ins:\n%s", got, logs)
	}
	if !strings.Contains(logs, "offline_access") || !strings.Contains(logs, "Use refresh tokens") {
		t.Errorf("the log does not name the provider's setting, offline_access or Keycloak's:\n%s", logs)
	}
	for _, token := range p.provider.Issued() {
		if strings.Contains(logs, token) {
			t.Error("the log holds a token of the provider's")
		}
	}
	p.clock.Advance(time.Minute + time.Second)

	if a := first.me(); !ended(a) {
		t.Errorf("past the access token's life answered %d %q, want 401 auth.session-ended", a.status, a.body)
	}
	if _, found := p.session(&browser{p: p, cookies: cookie}); found {
		t.Error("the session's row is still there")
	}
	if a := second.me(); !ended(a) {
		t.Errorf("another session past its access token's life answered %d %q, want it ended for its own reason, not refused for the first's",
			a.status, a.body)
	}
	if got := p.token.refreshes.Load(); got != 0 {
		t.Errorf("the provider was asked for %d refreshes, want none: there is no refresh token to ask with", got)
	}
}

// dropRefreshToken seals the session's tokens again without the refresh token, as a
// session begun at a provider that issued none keeps them.
func (p *platform) dropRefreshToken(b *browser) {
	p.t.Helper()
	id := idHash(p.t, b.cookies[authn.CookieName])
	var kept map[string]string
	if err := json.Unmarshal([]byte(tokensOf(p.t, p, b)), &kept); err != nil {
		p.t.Fatal(err)
	}
	delete(kept, "refresh_token")
	plain, err := json.Marshal(kept)
	if err != nil {
		p.t.Fatal(err)
	}
	sealed, err := authn.Seal(p.key, plain, id)
	if err != nil {
		p.t.Fatal(err)
	}
	p.asOwner(func(exec func(string, ...any)) {
		exec("update sessions set tokens = $1 where id_hash = $2", sealed, id)
	})
}

// The memo that spares every request a wait on a provider that does not answer is
// armed by the provider's own call failing, by its transport or with a 5xx answer,
// and by nothing else: another refusal, or a session with no refresh token to ask
// with, is that session's alone, and the next session's refresh goes through.
func TestOnlyAProviderThatIsAwayHoldsTheOtherSessionsRefreshes(t *testing.T) {
	cases := []struct {
		name   string
		before func(p *platform, first *browser)
		// ended says the first session ends; else it is refused for now, and kept.
		ended bool
	}{
		{"the provider refuses a refresh with another error than invalid_grant", func(p *platform, _ *browser) { p.token.refuseNext.Store(true) }, false},
		{"a session kept no refresh token", func(p *platform, first *browser) { p.dropRefreshToken(first) }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{accessTTL: time.Minute})
			first, second := p.browser(), p.browser()
			first.signedIn(ada.Subject)
			second.signedIn(grace.Subject)
			tc.before(p, first)
			p.clock.Advance(time.Minute + time.Second)

			a := first.me()
			switch {
			case tc.ended && !ended(a):
				t.Errorf("the first session answered %d %q, want it ended", a.status, a.body)
			case !tc.ended && (a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable"):
				t.Errorf("the first session answered %d %q, want 503 auth.unavailable, the session kept", a.status, a.body)
			}
			if a := second.me(); a.status != http.StatusOK {
				t.Errorf("the next session's request answered %d %q, want its refresh to go through", a.status, a.body)
			}
			if !tc.ended {
				if a := first.me(); a.status != http.StatusOK {
					t.Errorf("the first session asked again answered %d %q, want it refreshed now the provider does", a.status, a.body)
				}
			}
		})
	}
}

// A session belongs to the issuer its person signed in through. Once the platform is
// pointed at another issuer, with the same session key, a session begun under the
// previous one is none: its next request ends it, and its sign-out hands the
// previous issuer's ID token to no other provider.
func TestASessionBegunUnderAPreviousIssuerEndsWhenTheIssuerChanges(t *testing.T) {
	p := newPlatform(t, setup{})
	kept, signingOut := p.browser(), p.browser()
	kept.signedIn(ada.Subject)
	signingOut.signedIn(grace.Subject)
	previous := p.issuer

	p.useIssuer(startProvider(t, setup{}, p.url.String()+"/auth/callback", nil))

	if a := kept.me(); !ended(a) {
		t.Errorf("a session of the previous issuer answered %d %q, want it ended", a.status, a.body)
	}
	a := signingOut.post("/auth/logout")
	var got struct {
		EndSessionURL string `json:"endSessionUrl"`
	}
	if err := json.Unmarshal([]byte(a.body), &got); err != nil || a.status != http.StatusOK {
		t.Fatalf("POST /auth/logout answered %d %q (%v), want 200 and the end-session URL", a.status, a.body, err)
	}
	end, err := url.Parse(got.EndSessionURL)
	if err != nil || end.Scheme+"://"+end.Host+end.Path != p.issuer+"/logout" {
		t.Fatalf("the end-session URL is %q, want the configured provider's", got.EndSessionURL)
	}
	if end.Query().Get("id_token_hint") != "" || end.Query().Get("client_id") != clientID {
		t.Errorf("the end-session URL's query is %v, want the client's id and no hint: the session's ID token is %s's", end.Query(), previous)
	}
	// The people of the issuer now configured sign in as ever.
	p.browser().signedIn(ada.Subject)
}

// Two servers of the platform, each asked by the same session at once: the row's
// lock makes the second find the token the first refreshed, so the provider sees one
// refresh, and its rotation revokes nothing.
func TestTwoRequestsRefreshOnce(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute, tokenDelay: 200 * time.Millisecond})
	b := p.browser()
	b.signedIn(ada.Subject)
	other := p.anotherPod()
	p.clock.Advance(2 * time.Minute)

	var wg sync.WaitGroup
	answers := make([]answer, 2)
	cookie := map[string]string{authn.CookieName: b.cookies[authn.CookieName]}
	wg.Go(func() { answers[0] = (&browser{p: p, cookies: cookie}).me() })
	wg.Go(func() { answers[1] = (&browser{p: p, cookies: cookie}).through(other, http.MethodGet, "/v1/me") })
	wg.Wait()

	for i, a := range answers {
		if a.status != http.StatusOK {
			t.Errorf("request %d answered %d %q, want 200", i, a.status, a.body)
		}
	}
	if got := p.token.refreshes.Load(); got != 1 {
		t.Errorf("the provider was asked for %d refreshes, want one for both requests", got)
	}
	if a := b.me(); a.status != http.StatusOK {
		t.Errorf("the session after both answered %d %q, want it alive", a.status, a.body)
	}
}

func TestLogoutDeletesTheSessionAndNamesTheEndSessionURL(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	cookie := b.cookies[authn.CookieName]
	issued := p.provider.Issued()
	idToken := issued[len(issued)-1]

	if a := b.do(http.MethodPost, "/auth/logout", nil); a.status != http.StatusForbidden || a.problemCode() != "request.cross-site" {
		t.Errorf("a logout without the custom header answered %d %q, want 403 request.cross-site", a.status, a.body)
	}
	if a := p.browser().post("/auth/logout"); a.status != http.StatusUnauthorized || a.problemCode() != "auth.required" {
		t.Errorf("a logout with no session's cookie answered %d %q, want 401 auth.required", a.status, a.body)
	}
	a := b.post("/auth/logout")

	var got struct {
		EndSessionURL string `json:"endSessionUrl"`
	}
	if err := json.Unmarshal([]byte(a.body), &got); err != nil || a.status != http.StatusOK {
		t.Fatalf("POST /auth/logout answered %d %q (%v), want 200 and the end-session URL", a.status, a.body, err)
	}
	end, err := url.Parse(got.EndSessionURL)
	if err != nil || end.Scheme+"://"+end.Host+end.Path != p.issuer+"/logout" {
		t.Fatalf("the end-session URL is %q, want the provider's end-session endpoint", got.EndSessionURL)
	}
	if end.Query().Get("id_token_hint") != idToken || end.Query().Get("post_logout_redirect_uri") != p.url.String()+"/" {
		t.Errorf("the end-session URL's query is %v, want the ID token as the hint and the public URL's root", end.Query())
	}
	if cleared := a.cookie(authn.CookieName); cleared == nil || cleared.MaxAge >= 0 || cleared.Value != "" {
		t.Errorf("the logout's cookie is %v, want it cleared", cleared)
	}
	if _, found := p.session(&browser{p: p, cookies: map[string]string{authn.CookieName: cookie}}); found {
		t.Error("the session row is still there")
	}
	if again := (&browser{p: p, cookies: map[string]string{authn.CookieName: cookie}}).me(); !ended(again) {
		t.Errorf("the cookie after the logout answered %d %q, want the session ended", again.status, again.body)
	}

	// The provider takes the URL as it is, and sends the person back to the platform.
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, got.EndSessionURL, nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != p.url.String()+"/" {
		t.Errorf("the provider answered the end-session URL with %d to %q, want 302 to the platform", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// A person can always sign out, here and at the provider: the sign-out asks for the
// session's cookie alone, refreshes nothing, and names the provider's end-session URL
// whatever state the session is in.
func TestASignOutEndsTheSessionInWhateverStateItIs(t *testing.T) {
	cases := []struct {
		name   string
		before func(t *testing.T, p *platform, b *browser)
		// hinted says the session's ID token is still there to be the hint.
		hinted bool
	}{
		{"while the provider does not answer a refresh", func(t *testing.T, p *platform, b *browser) {
			p.token.down.Store(true)
			p.clock.Advance(2 * time.Minute)
			if a := b.me(); a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
				t.Fatalf("a request past the access token's life answered %d %q, want 503 auth.unavailable", a.status, a.body)
			}
		}, true},
		{"idle", func(_ *testing.T, p *platform, _ *browser) { p.clock.Advance(2 * time.Hour) }, true},
		{"past its absolute end", func(_ *testing.T, p *platform, _ *browser) { p.clock.Advance(13 * time.Hour) }, true},
		{"its row already deleted", func(_ *testing.T, p *platform, _ *browser) {
			p.asOwner(func(exec func(string, ...any)) { exec("delete from sessions") })
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newPlatform(t, setup{accessTTL: time.Minute})
			b := p.browser()
			b.signedIn(ada.Subject)
			issued := p.provider.Issued()
			idToken := issued[len(issued)-1]
			cookie := b.cookies[authn.CookieName]
			tc.before(t, p, b)
			asked := p.token.refreshes.Load()

			if a := b.do(http.MethodPost, "/auth/logout", nil); a.status != http.StatusForbidden || a.problemCode() != "request.cross-site" {
				t.Errorf("a logout without the custom header answered %d %q, want 403 request.cross-site", a.status, a.body)
			}
			a := b.post("/auth/logout")

			var got struct {
				EndSessionURL string `json:"endSessionUrl"`
			}
			if err := json.Unmarshal([]byte(a.body), &got); err != nil || a.status != http.StatusOK {
				t.Fatalf("POST /auth/logout answered %d %q (%v), want 200 and the end-session URL", a.status, a.body, err)
			}
			end, err := url.Parse(got.EndSessionURL)
			if err != nil || end.Scheme+"://"+end.Host+end.Path != p.issuer+"/logout" || end.Query().Get("post_logout_redirect_uri") != p.url.String()+"/" {
				t.Fatalf("the end-session URL is %q, want the provider's, back to the public URL's root", got.EndSessionURL)
			}
			switch hint := end.Query().Get("id_token_hint"); {
			case tc.hinted && hint != idToken:
				t.Errorf("the end-session URL's query is %v, want the session's ID token as the hint", end.Query())
			case !tc.hinted && (hint != "" || end.Query().Get("client_id") != clientID):
				t.Errorf("the end-session URL's query is %v, want the client's id, with no session left to give a hint", end.Query())
			}
			if cleared := a.cookie(authn.CookieName); cleared == nil || cleared.MaxAge >= 0 {
				t.Errorf("the logout's cookie is %v, want it cleared", cleared)
			}
			if _, found := p.session(&browser{p: p, cookies: map[string]string{authn.CookieName: cookie}}); found {
				t.Error("the session row is still there")
			}
			if got := p.token.refreshes.Load(); got != asked {
				t.Errorf("the sign-out asked the provider for %d refreshes, want none", got-asked)
			}
		})
	}
}

// One refresh at a time for a session, on a server: requests that find its access
// token expired wait for the one refresh under way and hold no database connection
// meanwhile. When the provider does not answer they all fail together, and the next
// ones fail fast for a few seconds, without asking it again.
func TestRequestsWaitingOnARefreshHoldNoConnectionAndFailFast(t *testing.T) {
	p := newPlatform(t, setup{accessTTL: time.Minute})
	b := p.browser()
	b.signedIn(ada.Subject)
	p.clock.Advance(2 * time.Minute)
	release := p.token.hold()

	const waiting = 5
	answers := make([]answer, waiting)
	var wg sync.WaitGroup
	for i := range answers {
		wg.Go(func() {
			answers[i] = (&browser{p: p, cookies: map[string]string{authn.CookieName: b.cookies[authn.CookieName]}}).me()
		})
	}
	deadline := time.Now().Add(5 * time.Second)
	for p.token.refreshes.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	// The others have long arrived by then, and wait.
	time.Sleep(300 * time.Millisecond)
	inTransaction := p.inTransaction()
	refreshes := p.token.refreshes.Load()
	p.token.down.Store(true)
	release()
	wg.Wait()

	if refreshes != 1 || inTransaction != 1 {
		t.Errorf("with %d requests waiting on the refresh, the provider was asked %d times and %d connections were in a transaction, "+
			"want one of each: the one refreshing", waiting, refreshes, inTransaction)
	}
	for i, a := range answers {
		if a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
			t.Errorf("request %d answered %d %q, want 503 auth.unavailable", i, a.status, a.body)
		}
	}
	if got := p.token.refreshes.Load(); got != 1 {
		t.Errorf("the provider was asked %d times, want once for all %d requests", got, waiting)
	}

	if a := b.me(); a.status != http.StatusServiceUnavailable || p.token.refreshes.Load() != 1 {
		t.Errorf("right after, a request answered %d with %d refreshes asked, want 503 at once and the provider not asked again",
			a.status, p.token.refreshes.Load())
	}
	p.token.down.Store(false)
	p.clock.Advance(5 * time.Second)
	if a := b.me(); a.status != http.StatusOK || p.token.refreshes.Load() != 2 {
		t.Errorf("a few seconds on, a request answered %d %q with %d refreshes asked, want 200 and the provider asked again",
			a.status, a.body, p.token.refreshes.Load())
	}
}

// inTransaction is how many of the app's connections to the test's database are in a
// transaction or running a statement.
func (p *platform) inTransaction() int {
	p.t.Helper()
	var n int
	err := p.db.Super(p.t).QueryRow(context.Background(), `
		select count(*) from pg_stat_activity
		where datname = $1 and usename = 'quorum_platform_app' and state <> 'idle'`, p.db.Name).Scan(&n)
	if err != nil {
		p.t.Fatal(err)
	}
	return n
}

func TestHousekeepingDeletesExpiredSessionsAndLogins(t *testing.T) {
	p := newPlatform(t, setup{idle: time.Hour, max: 12 * time.Hour})
	ctx := context.Background()
	idle, old, fresh := p.browser(), p.browser(), p.browser()
	old.signedIn(ada.Subject)
	idle.signedIn(grace.Subject)
	p.browser().login("") // a sign-in begun and never finished
	p.asOwner(func(exec func(string, ...any)) {
		exec("insert into local_codes (code_hash, org_id, created_at, expires_at) values ($1, app_org(), $2, $3)",
			[]byte("a code's hash"), p.clock.Now(), p.clock.Now().Add(10*time.Minute))
	})

	// The old session stays in use until past its absolute end, 12 hours; the idle one
	// is left after the sign-in.
	for range 11 {
		p.clock.Advance(59 * time.Minute)
		if a := old.me(); a.status != http.StatusOK {
			t.Fatalf("the session in use answered %d %q", a.status, a.body)
		}
	}
	p.clock.Advance(72 * time.Minute)
	fresh.signedIn(grace.Subject)
	p.browser().login("")

	if err := p.sessions.Housekeep(ctx); err != nil {
		t.Fatal(err)
	}

	counts := map[string]int{}
	err := p.store.WithOrgRead(ctx, func(q *db.Queries) error {
		for _, b := range []*browser{old, idle, fresh} {
			if _, err := q.GetSession(ctx, idHash(t, b.cookies[authn.CookieName])); err == nil {
				counts["sessions of "+map[*browser]string{old: "old", idle: "idle", fresh: "fresh"}[b]]++
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if counts["sessions of old"] != 0 || counts["sessions of idle"] != 0 || counts["sessions of fresh"] != 1 {
		t.Errorf("sessions left %v, want the fresh one alone", counts)
	}
	conn := p.db.Connect(t, p.db.OwnerConfig)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", p.store.Org().String()); err != nil {
		t.Fatal(err)
	}
	var logins, codes int
	if err := tx.QueryRow(ctx, "select (select count(*) from logins), (select count(*) from local_codes)").Scan(&logins, &codes); err != nil {
		t.Fatal(err)
	}
	if logins != 1 || codes != 0 {
		t.Errorf("%d logins and %d codes left, want the fresh login alone", logins, codes)
	}
}

package authn_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

// ---------------------------------------------------------------------------
// The secrets
// ---------------------------------------------------------------------------

func TestLoadReadsTheSecretFilesTrimmedAndRefusesWhatHoldsNone(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(platformtest.NewKey(t))
	shortKey := base64.StdEncoding.EncodeToString(make([]byte, 31))
	oidc := &config.OIDC{ClientSecretFile: "/secrets/client", SessionKeyFile: "/secrets/key"}

	cases := []struct {
		name          string
		cfg           config.Config
		files         map[string]string
		wantVariables []string
	}{
		{"a secret and a key that end in a line break, as echo writes them", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": fmt.Sprintln("  " + clientSecret), "/secrets/key": fmt.Sprintln(key)}, nil},
		{"a key in base64url with no padding", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": base64.RawURLEncoding.EncodeToString(platformtest.NewKey(t))}, nil},
		{"the local mode reads nothing", config.Config{}, nil, nil},
		{"an empty secret", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": fmt.Sprintln(), "/secrets/key": key}, []string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE"}},
		{"a key of 31 bytes", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": shortKey}, []string{"QUORUM_PLATFORM_SESSION_KEY_FILE"}},
		{"a key that is no base64", config.Config{OIDC: oidc},
			map[string]string{"/secrets/client": clientSecret, "/secrets/key": "not base64, not a key at all!"}, []string{"QUORUM_PLATFORM_SESSION_KEY_FILE"}},
		{"neither file can be read", config.Config{OIDC: oidc}, nil,
			[]string{"QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE", "QUORUM_PLATFORM_SESSION_KEY_FILE"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			secrets, problems := authn.Load(tc.cfg, func(path string) ([]byte, error) {
				if content, found := tc.files[path]; found {
					return []byte(content), nil
				}
				return nil, os.ErrNotExist
			})

			var got []string
			for _, p := range problems {
				got = append(got, p.Variable)
				for _, content := range tc.files {
					if strings.TrimSpace(content) != "" && strings.Contains(p.String(), strings.TrimSpace(content)) {
						t.Errorf("the refusal %q repeats what the file holds", p)
					}
				}
				if p.What == "" || p.Fix == "" {
					t.Errorf("the refusal %q does not say what is wrong and what to do", p)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(tc.wantVariables) {
				t.Fatalf("problems %v, want one for each of %v", problems, tc.wantVariables)
			}
			if len(tc.wantVariables) == 0 && (secrets == nil) != (tc.cfg.OIDC == nil) {
				t.Errorf("secrets %v, want them read in the OIDC mode alone", secrets)
			}
		})
	}
}

// What holds the client's secret or the session key prints neither, however it is
// printed: %v, %+v, %#v, or a log record in either of slog's formats.
func TestTheOIDCClientAndTheSecretsPrintNoSecret(t *testing.T) {
	provider := startProvider(t, setup{}, "http://127.0.0.1:1/auth/callback", nil)
	key := platformtest.NewKey(t)
	secrets := platformtest.LoadSecrets(t, clientSecret, key)
	o, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, secrets)
	if err != nil {
		t.Fatal(err)
	}
	if ready, cause := o.Ready(); !ready {
		t.Fatalf("the provider was not discovered: %v", cause)
	}
	held := map[string]string{
		"the client's secret":             clientSecret,
		"the session key, in base64":      base64.StdEncoding.EncodeToString(key),
		"the session key's bytes, as %v":  fmt.Sprintf("%d", key),
		"the session key's bytes, as %#v": fmt.Sprintf("%#v", key),
	}

	for name, value := range map[string]any{"an *authn.OIDC": o, "an *authn.Secrets": secrets} {
		var asJSON, asText bytes.Buffer
		slog.New(slog.NewJSONHandler(&asJSON, nil)).Info("printed", slog.Any("value", value))
		slog.New(slog.NewTextHandler(&asText, nil)).Info("printed", slog.Any("value", value))
		for how, printed := range map[string]string{
			"%v": fmt.Sprintf("%v", value), "%+v": fmt.Sprintf("%+v", value), "%#v": fmt.Sprintf("%#v", value),
			"slog.Any, as JSON": asJSON.String(), "slog.Any, as text": asText.String(),
		} {
			for secret, word := range held {
				if strings.Contains(printed, word) {
					t.Errorf("%s of %s holds %s: %s", how, name, secret, printed)
				}
			}
		}
	}
}

// ---------------------------------------------------------------------------
// The sign-in
// ---------------------------------------------------------------------------

func TestSignInThroughTheProviderBeginsASessionWithTheHostHttpCookie(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()

	a := b.signIn(ada.Subject, "/runs/3?profile=security")

	if a.status != http.StatusFound || a.location() != "/runs/3?profile=security" {
		t.Fatalf("the callback answered %d to %q (%s), want 302 to the return path", a.status, a.location(), a.body)
	}
	cookie := a.cookie(authn.CookieName)
	if cookie == nil {
		t.Fatalf("the callback set no %s cookie: %v", authn.CookieName, a.header.Values("Set-Cookie"))
	}
	if cookie.Name != "__Host-Http-qp-session" || cookie.Path != "/" || !cookie.Secure || !cookie.HttpOnly ||
		cookie.SameSite != http.SameSiteStrictMode || cookie.Domain != "" || cookie.MaxAge != 43200 {
		t.Errorf("the session cookie is %q, want __Host-Http-qp-session; Path=/; Max-Age=43200; HttpOnly; Secure; SameSite=Strict, and no Domain", cookie.Raw)
	}
	if raw, err := base64.RawURLEncoding.DecodeString(cookie.Value); err != nil || len(raw) != 32 {
		t.Errorf("the cookie's value is %d bytes (%v), want 32 random bytes in base64url", len(raw), err)
	}

	row, found := p.session(b)
	if !found {
		t.Fatal("no session row is keyed by the hash of the cookie's value")
	}
	if row.Mode != "oidc" || row.Issuer != p.issuer || row.Subject != ada.Subject || row.Name != ada.Name || row.Email != ada.Email {
		t.Errorf("the session is %+v, want Ada's, signed in through the provider", row)
	}
	if !row.ExpiresAt.Equal(store.Timestamp(p.clock.Now()).Add(12*time.Hour)) || len(row.Tokens) == 0 || row.KeyID == nil {
		t.Errorf("the session ends at %v with %d bytes of tokens under key %v, want 12h on and sealed tokens", row.ExpiresAt, len(row.Tokens), row.KeyID)
	}
	for _, token := range p.provider.Issued() {
		if bytes.Contains(row.Tokens, []byte(token)) {
			t.Errorf("the session row holds a token of the provider's in clear")
		}
	}

	me := b.me()
	var got struct {
		Name, IssuerHost, Subject, Mode, Role string
		Permissions                           []string
	}
	if err := json.Unmarshal([]byte(me.body), &got); err != nil || me.status != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q (%v)", me.status, me.body, err)
	}
	if got.Name != ada.Name || got.IssuerHost != strings.TrimPrefix(p.issuer, "http://") || got.Subject != ada.Subject ||
		got.Mode != "oidc" || got.Role != "" || got.Permissions == nil || len(got.Permissions) != 0 {
		t.Errorf("GET /v1/me named %+v, want Ada at the provider's host, in the OIDC mode, with no role yet", got)
	}
	for _, token := range p.provider.Issued() {
		if strings.Contains(me.body, token) || strings.Contains(fmt.Sprint(me.header), token) {
			t.Error("GET /v1/me answers with a token of the provider's")
		}
	}

	if anonymous := p.browser().me(); anonymous.status != http.StatusUnauthorized || anonymous.problemCode() != "auth.required" {
		t.Errorf("GET /v1/me with no session answered %d %q, want 401 auth.required", anonymous.status, anonymous.body)
	}
}

func TestTheRedirectURIIsExactlyThePublicURLs(t *testing.T) {
	p := newPlatform(t, setup{})

	authorize, err := url.Parse(p.browser().login(""))
	if err != nil {
		t.Fatal(err)
	}
	query := authorize.Query()
	want := map[string]string{
		"redirect_uri":          p.url.String() + "/auth/callback",
		"client_id":             clientID,
		"response_type":         "code",
		"scope":                 "openid profile email",
		"code_challenge_method": "S256",
	}
	for name, value := range want {
		if got := query.Get(name); got != value {
			t.Errorf("the authorization request's %s is %q, want %q", name, got, value)
		}
	}
	for _, name := range []string{"state", "nonce", "code_challenge"} {
		if len(query.Get(name)) < 43 {
			t.Errorf("the authorization request's %s is %q, want 32 random bytes or more", name, query.Get(name))
		}
	}
	// The provider holds the client to the exact redirect URI, at the authorization and the exchange.
	p.browser().signedIn(ada.Subject)

	// On a deployment's https address, the same rule.
	public := &url.URL{Scheme: "https", Host: "platform.example.com"}
	secrets := platformtest.LoadSecrets(t, clientSecret, platformtest.NewKey(t))
	o, err := authn.NewOIDC(context.Background(), *p.cfg.OIDC, public, secrets)
	if err != nil {
		t.Fatal(err)
	}
	cfg := p.cfg
	cfg.PublicURL = public
	handler := server.Handler(cfg, server.Deps{Store: p.store, Sessions: &authn.Sessions{
		Store: p.store, OIDC: o, Secrets: secrets, Idle: time.Hour, Max: 12 * time.Hour,
	}})
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "https://platform.example.com/auth/login", nil))
	location, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil {
		t.Fatalf("GET /auth/login answered %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if got := location.Query().Get("redirect_uri"); got != "https://platform.example.com/auth/callback" {
		t.Errorf("the redirect URI is %q, want https://platform.example.com/auth/callback", got)
	}
}

func TestACallbackNamingAnotherIssuerIsRefused(t *testing.T) {
	p := newPlatform(t, setup{hostile: oidctest.Hostile{IssParam: "https://other.example.com"}})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "issuer" {
		t.Errorf("failed=%q, want issuer: the answer names another identity provider", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began from an answer of another issuer")
	}
}

func TestAMissingIssParameterIsRefusedWhenTheProviderStatesIt(t *testing.T) {
	p := newPlatform(t, setup{hostile: oidctest.Hostile{OmitIssParam: true}})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "issuer" {
		t.Errorf("failed=%q, want issuer: the provider states it sends iss, and this answer has none", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began from an answer with no iss")
	}
}

func TestAProviderThatNamesAnotherIssuerIsRefusedAtStart(t *testing.T) {
	provider := startProvider(t, setup{hostile: oidctest.Hostile{WrongIssuerInDiscovery: true}}, "http://127.0.0.1:1/auth/callback", nil)

	_, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, platformtest.LoadSecrets(t, clientSecret, platformtest.NewKey(t)))

	var problem config.Problem
	if !errors.As(err, &problem) || problem.Variable != "QUORUM_PLATFORM_OIDC_ISSUER" {
		t.Fatalf("NewOIDC returned %v, want a setting's problem with QUORUM_PLATFORM_OIDC_ISSUER", err)
	}
	if !strings.Contains(problem.What, "https://other.example.com") || !strings.Contains(problem.What, provider.URL()) || problem.Fix == "" {
		t.Errorf("the refusal %q does not name both issuers and the fix", problem)
	}
}

func TestAProviderWithoutS256IsRefusedAtStart(t *testing.T) {
	provider := startProvider(t, setup{hostile: oidctest.Hostile{NoS256: true}}, "http://127.0.0.1:1/auth/callback", nil)

	_, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, platformtest.LoadSecrets(t, clientSecret, platformtest.NewKey(t)))

	const want = "QUORUM_PLATFORM_OIDC_ISSUER: the provider does not state PKCE S256: require it on the client (Keycloak: Advanced, Proof Key for Code Exchange, S256)"
	var problem config.Problem
	if !errors.As(err, &problem) || problem.String() != want {
		t.Errorf("NewOIDC returned %v, want %q", err, want)
	}
}

// The ID token is verified for its issuer, its audience, its expiry and its
// signature, and its nonce compared: a token wrong in any one of them begins no
// session.
func TestAnIDTokenThatDoesNotVerifyIsRefused(t *testing.T) {
	for name, hostile := range map[string]oidctest.Hostile{
		"another issuer in the ID token":                 {WrongIssuerInToken: true},
		"another nonce in the ID token":                  {WrongNonce: true},
		"another client as the ID token's audience":      {WrongAudience: true},
		"an ID token that has expired":                   {ExpiredIDToken: true},
		"an ID token signed by a key not in the key set": {ForeignSigningKey: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlatform(t, setup{hostile: hostile})
			b := p.browser()

			a := b.signIn(ada.Subject, "")

			if failed := signInFailure(t, a).Get("failed"); failed != "token" {
				t.Errorf("failed=%q, want token: the provider's token did not verify", failed)
			}
			if b.cookies[authn.CookieName] != "" {
				t.Error("a session began from a token that did not verify")
			}
		})
	}
}

func TestAFailedExchangeReadsExchange(t *testing.T) {
	p := newPlatform(t, setup{providerSecret: "another-secret-than-the-platforms"})
	b := p.browser()

	a := b.signIn(ada.Subject, "")

	if failed := signInFailure(t, a).Get("failed"); failed != "exchange" {
		t.Errorf("failed=%q, want exchange: the provider did not exchange the code", failed)
	}
	if b.cookies[authn.CookieName] != "" {
		t.Error("a session began with no exchange")
	}
}

func TestAStateIsUsedOnceAndExpiresAfterTenMinutes(t *testing.T) {
	p := newPlatform(t, setup{})

	t.Run("used once", func(t *testing.T) {
		b := p.browser()
		callback := b.authorize(b.login(""), ada.Subject)
		binding := b.cookies
		replayed := map[string]string{}
		for name, value := range binding {
			replayed[name] = value
		}

		if a := b.get(callback); a.status != http.StatusFound || a.location() != "/" {
			t.Fatalf("the first callback answered %d to %q, want the sign-in", a.status, a.location())
		}
		again := &browser{p: p, cookies: replayed}
		a := again.get(callback)
		if failed := signInFailure(t, a).Get("failed"); failed != "expired" {
			t.Errorf("the same callback again: failed=%q, want expired", failed)
		}
		if again.cookies[authn.CookieName] != "" {
			t.Error("the same callback began a second session")
		}
	})

	for _, tc := range []struct {
		name  string
		after time.Duration
		want  string
	}{
		{"answered within ten minutes", 10*time.Minute - time.Second, ""},
		{"answered after ten minutes", 10 * time.Minute, "expired"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := p.browser()
			callback := b.authorize(b.login(""), ada.Subject)
			p.clock.Advance(tc.after)

			a := b.get(callback)

			if tc.want == "" {
				if a.status != http.StatusFound || a.location() != "/" {
					t.Errorf("answered %d to %q, want the sign-in", a.status, a.location())
				}
				return
			}
			if failed := signInFailure(t, a).Get("failed"); failed != tc.want {
				t.Errorf("failed=%q, want %s", failed, tc.want)
			}
		})
	}
}

// A callback is bound to the browser that began the sign-in: a person sent another
// person's callback, a login CSRF, is not signed in as them.
func TestACallbackFromAnotherBrowserIsRefused(t *testing.T) {
	p := newPlatform(t, setup{})
	attacker, victim := p.browser(), p.browser()
	callback := attacker.authorize(attacker.login(""), grace.Subject)

	a := victim.get(callback)

	if failed := signInFailure(t, a).Get("failed"); failed != "expired" {
		t.Errorf("failed=%q, want expired: the callback is not this browser's", failed)
	}
	if victim.cookies[authn.CookieName] != "" {
		t.Error("the victim's browser was signed in as the attacker")
	}
	if a := attacker.get(callback); a.status != http.StatusFound || a.location() != "/" {
		t.Errorf("the browser that began the sign-in answered %d to %q, want the sign-in", a.status, a.location())
	}
}

func TestAProviderErrorIsReadAsItsCodeWordAlone(t *testing.T) {
	p := newPlatform(t, setup{})

	t.Run("a word of RFC 6749's is kept", func(t *testing.T) {
		b := p.browser()
		// The provider knows no such user, and answers access_denied.
		a := b.get(b.authorize(b.login(""), "nobody"))

		got := signInFailure(t, a)
		if got.Get("failed") != "refused" || got.Get("code") != "access_denied" {
			t.Errorf("sent the sign-in page %v, want failed=refused and code=access_denied", got)
		}
		if !strings.HasPrefix(a.location(), "/sign-in?failed=refused&code=") {
			t.Errorf("the redirect is %q, want failed first, then the code", a.location())
		}
	})

	t.Run("anything else is an error", func(t *testing.T) {
		b := p.browser()
		authorize, err := url.Parse(b.login(""))
		if err != nil {
			t.Fatal(err)
		}
		callback := url.URL{Scheme: p.url.Scheme, Host: p.url.Host, Path: "/auth/callback", RawQuery: url.Values{
			"state":             {authorize.Query().Get("state")},
			"iss":               {p.issuer},
			"error":             {"<script>alert(1)</script>"},
			"error_description": {"<img src=x onerror=alert(1)>"},
		}.Encode()}

		a := b.get(callback.String())

		got := signInFailure(t, a)
		if got.Get("failed") != "refused" || got.Get("code") != "an error" {
			t.Errorf("sent the sign-in page %v, want failed=refused and code=an error", got)
		}
		if strings.Contains(a.location(), "script") || strings.Contains(a.location(), "img") {
			t.Errorf("the redirect %q repeats what the provider's answer held", a.location())
		}
	})
}

func TestAReturnPathOffTheOriginBecomesTheRoot(t *testing.T) {
	p := newPlatform(t, setup{})
	for _, returnTo := range []string{
		"//evil.example.com",
		"https://example.com",
		`/\evil`,
		"javascript:alert(1)",
		"/auth/login",
		"evil",
	} {
		t.Run(returnTo, func(t *testing.T) {
			b := p.browser()

			a := b.signIn(ada.Subject, returnTo)

			if a.status != http.StatusFound || a.location() != "/" {
				t.Errorf("the sign-in answered %d to %q, want 302 to /", a.status, a.location())
			}
		})
	}
}

// A provider that still holds a session of the person signs them in with no word of theirs, so a sign-in another site begins would
// be one they never asked for: they are shown the page that asks, with the way they were sent.
func TestAnotherSiteCannotBeginASignIn(t *testing.T) {
	p := newPlatform(t, setup{})
	for _, tc := range []struct {
		site, target, want string
	}{
		{"cross-site", "/auth/login?return=%2Fruns%3Fpage%3D2", "/sign-in?return=%2Fruns%3Fpage%3D2"},
		{"same-site", "/auth/login", "/sign-in?return=%2F"},
		{"cross-site", "/auth/login?return=https%3A%2F%2Fevil.example.com", "/sign-in?return=%2F"},
		{"cross-site", "/auth/login?step-up=true&return=%2Fruns", "/sign-in?return=%2Fruns"},
	} {
		t.Run(tc.site+" "+tc.target, func(t *testing.T) {
			a := p.browser().do(http.MethodGet, tc.target, map[string]string{"Sec-Fetch-Site": tc.site})

			if a.status != http.StatusFound || a.location() != tc.want || a.cookie("__Host-Http-qp-login") != nil {
				t.Errorf("GET %s from a %s page answered %d to %q, want 302 to %s and no sign-in begun", tc.target, tc.site, a.status, a.location(), tc.want)
			}
		})
	}
	if n := p.count("select count(*) from logins"); n != 0 {
		t.Errorf("%d sign-ins wait for their callback, want none", n)
	}

	// The platform's own page, an address the person typed, and a browser that does not say.
	for _, header := range []map[string]string{{"Sec-Fetch-Site": "same-origin"}, {"Sec-Fetch-Site": "none"}, nil} {
		if a := p.browser().do(http.MethodGet, "/auth/login", header); !strings.HasPrefix(a.location(), p.issuer+"/authorize?") {
			t.Errorf("GET /auth/login with %v answered %d to %q, want the provider's authorization endpoint", header, a.status, a.location())
		}
	}
}

// A second sign-in would leave the first session alive behind it, with no browser that holds it.
func TestASignInWithASessionOpenBeginsNoOther(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)

	a := b.get("/auth/login?return=%2Fruns")

	if a.status != http.StatusFound || a.location() != "/runs" {
		t.Errorf("GET /auth/login of a person signed in answered %d to %q, want 302 to where they were going", a.status, a.location())
	}
	if n := p.count("select count(*) from logins"); n != 0 {
		t.Errorf("%d sign-ins wait for their callback, want none", n)
	}

	p.clock.Advance(13 * time.Hour)
	if a := b.get("/auth/login"); !strings.HasPrefix(a.location(), p.issuer+"/authorize?") {
		t.Errorf("once the session ended, GET /auth/login answered %d to %q, want the provider's authorization endpoint", a.status, a.location())
	}
	if n := p.count("select count(*) from sessions"); n != 0 {
		t.Errorf("%d sessions are kept, want the one that ended gone", n)
	}
}

// Whether a session is open could not be read: to begin a sign-in would be to say that there is none.
func TestASignInWhoseSessionCannotBeReadBeginsNothing(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	b.signedIn(ada.Subject)
	p.asOwner(func(exec func(string, ...any)) { exec("revoke select on sessions from quorum_platform_app") })

	if a := b.get("/auth/login"); a.status != http.StatusInternalServerError || a.location() != "" {
		t.Errorf("GET /auth/login answered %d to %q, want 500", a.status, a.location())
	}
	if n := p.count("select count(*) from logins"); n != 0 {
		t.Errorf("%d sign-ins wait for their callback, want none", n)
	}
}

// writeCA makes a throwaway certificate authority and a certificate it signs for
// 127.0.0.1, and returns the authority's PEM file and the server's pair.
func writeCA(t *testing.T) (caFile string, pair tls.Certificate) {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "a throwaway CA"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "127.0.0.1"},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:   time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caFile = filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return caFile, tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: key}
}

func TestAnIssuerOfAPrivateCAIsReachedThroughTheCAFile(t *testing.T) {
	caFile, pair := writeCA(t)
	providerLn := platformtest.ListenOnLoopback(t)
	appLn := platformtest.ListenOnLoopback(t)
	public := &url.URL{Scheme: "http", Host: appLn.Addr().String()}
	// The issuer has a path, as a Keycloak realm's has: discovery and every endpoint are under it.
	provider, err := oidctest.NewProvider("https://"+providerLn.Addr().String()+"/realms/example", oidctest.Options{
		ClientID: clientID, ClientSecret: clientSecret, RedirectURI: public.String() + "/auth/callback", Users: []oidctest.User{ada},
	})
	if err != nil {
		t.Fatal(err)
	}
	platformtest.Serve(t, tls.NewListener(providerLn, &tls.Config{Certificates: []tls.Certificate{pair}, MinVersion: tls.VersionTLS12}), provider.Handler())
	d := dbtest.New(t)
	st := d.Store(t)
	secrets := platformtest.LoadSecrets(t, clientSecret, platformtest.NewKey(t))
	cfg := config.Config{
		Listen: appLn.Addr().String(), InternalListen: "127.0.0.1:0", PublicURL: public, Role: "api",
		OIDC: &config.OIDC{Issuer: provider.URL(), ClientID: clientID}, SessionIdle: time.Hour, SessionMax: 12 * time.Hour,
	}
	var handler atomic.Pointer[http.Handler]
	platformtest.Serve(t, appLn, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { (*handler.Load()).ServeHTTP(w, r) }))
	platformWith := func(o *authn.OIDC) *platform {
		h := server.Handler(cfg, server.Deps{Store: st, Sessions: &authn.Sessions{Store: st, OIDC: o, Secrets: secrets, Idle: time.Hour, Max: 12 * time.Hour}})
		handler.Store(&h)
		return &platform{t: t, url: public, issuer: provider.URL(), provider: provider, store: st, db: d}
	}

	t.Run("without the CA file the issuer is not reached", func(t *testing.T) {
		o, err := authn.NewOIDC(context.Background(), *cfg.OIDC, public, secrets)
		if err != nil {
			t.Fatalf("NewOIDC returned %v, want the issuer left not ready, to be tried again", err)
		}
		ready, cause := o.Ready()
		if ready || cause == nil || !strings.Contains(cause.Error(), "certificate") {
			t.Errorf("ready %v (%v), want not ready, for the issuer's certificate", ready, cause)
		}
		a := platformWith(o).browser().get("/auth/login")
		if a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
			t.Errorf("GET /auth/login answered %d %q, want 503 auth.unavailable", a.status, a.body)
		}

		// A browser's navigation is sent to the page that says it, not shown the raw problem.
		navigation := platformWith(o).browser().do(http.MethodGet, "/auth/login", map[string]string{"Accept": "text/html,application/xhtml+xml,*/*;q=0.8"})
		if navigation.status != http.StatusFound || navigation.location() != "/sign-in?failed=unavailable" {
			t.Errorf("a navigation to /auth/login answered %d to %q (%q), want 302 to /sign-in?failed=unavailable", navigation.status, navigation.location(), navigation.body)
		}
		if navigation.cookie("__Host-Http-qp-login") != nil {
			t.Error("a sign-in that never began set a login cookie")
		}

		// A step-up is told that it was one, with the way back, so that a person still signed in is shown the page: never off the origin.
		for back, want := range map[string]string{"/settings/members?q=a": "%2Fsettings%2Fmembers%3Fq%3Da", "https://evil.example.com/": "%2F"} {
			stepUp := platformWith(o).browser().do(http.MethodGet, "/auth/login?step-up=true&return="+url.QueryEscape(back), map[string]string{"Accept": "text/html"})
			if want := "/sign-in?failed=unavailable&step-up=true&return=" + want; stepUp.status != http.StatusFound || stepUp.location() != want {
				t.Errorf("a step-up from %s answered %d to %q, want 302 to %s", back, stepUp.status, stepUp.location(), want)
			}
		}
	})

	t.Run("with it, a person signs in", func(t *testing.T) {
		withCA := *cfg.OIDC
		withCA.CAFile = caFile
		o, err := authn.NewOIDC(context.Background(), withCA, public, secrets)
		if err != nil {
			t.Fatal(err)
		}
		if ready, cause := o.Ready(); !ready {
			t.Fatalf("not ready with the CA file: %v", cause)
		}
		p := platformWith(o)
		b := p.browser()
		pool := x509.NewCertPool()
		caPEM, _ := os.ReadFile(caFile)
		pool.AppendCertsFromPEM(caPEM)
		trusting := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}}}
		callback, err := provider.Authorize(trusting, b.login(""), ada.Subject)
		if err != nil {
			t.Fatal(err)
		}
		if a := b.get(callback.String()); a.status != http.StatusFound || b.cookies[authn.CookieName] == "" {
			t.Errorf("the callback answered %d to %q (%s), want a session", a.status, a.location(), a.body)
		}
	})
}

// An issuer that does not answer at start is no refusal: the platform starts not
// ready, and looks again until it answers.
func TestAnUnreachableIssuerIsNotReadyAndTriedAgain(t *testing.T) {
	ln := platformtest.ListenOnLoopback(t)
	provider, err := oidctest.NewProvider("http://"+ln.Addr().String(), oidctest.Options{
		ClientID: clientID, ClientSecret: clientSecret, RedirectURI: "http://127.0.0.1:1/auth/callback", Users: []oidctest.User{ada},
	})
	if err != nil {
		t.Fatal(err)
	}
	var up atomic.Bool
	platformtest.Serve(t, ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !up.Load() {
			http.Error(w, "starting", http.StatusServiceUnavailable)
			return
		}
		provider.Handler().ServeHTTP(w, r)
	}))

	o, err := authn.NewOIDC(context.Background(), config.OIDC{Issuer: provider.URL(), ClientID: clientID},
		&url.URL{Scheme: "http", Host: "127.0.0.1:1"}, platformtest.LoadSecrets(t, clientSecret, platformtest.NewKey(t)))
	if err != nil {
		t.Fatalf("NewOIDC returned %v, want no refusal for an issuer that does not answer", err)
	}
	if ready, cause := o.Ready(); ready || cause == nil {
		t.Fatalf("ready %v (%v), want not ready and why", ready, cause)
	}

	reports := make(chan bool, 100)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		o.Watch(ctx, 10*time.Millisecond, func(ready bool, _ error) { reports <- ready })
	}()
	if <-reports {
		t.Fatal("the first look again found it ready while it still does not answer")
	}
	up.Store(true)
	deadline := time.After(5 * time.Second)
	for ready := false; !ready; {
		select {
		case ready = <-reports:
		case <-deadline:
			t.Fatal("the issuer answered and was not found ready within 5 seconds")
		}
	}
	<-done
	if ready, cause := o.Ready(); !ready {
		t.Errorf("not ready once the issuer answered: %v", cause)
	}
}

// A sign-in writes a row before anyone has signed in, so a server begins at most ten
// a second, after a burst of ten: the eleventh within the second is refused, 429
// request.throttled, and the next second begins more.
func TestSignInsBeginAtMostTenASecond(t *testing.T) {
	p := newPlatform(t, setup{})
	b := p.browser()
	for range 10 {
		b.login("")
	}

	a := b.get("/auth/login")

	if a.status != http.StatusTooManyRequests || a.problemCode() != "request.throttled" || a.header.Get("Retry-After") != "1" {
		t.Errorf("the eleventh sign-in within a second answered %d %q with Retry-After %q, want 429 request.throttled and 1",
			a.status, a.body, a.header.Get("Retry-After"))
	}
	p.clock.Advance(time.Second)
	b.login("")
}

// At most 10 000 sign-ins wait for their callback at once, whichever server began
// them: past that a sign-in is refused, 503 auth.unavailable, and the log names the
// cap, until the oldest have ended.
func TestAtMostTenThousandSignInsWaitAtOnce(t *testing.T) {
	p := newPlatform(t, setup{})
	p.asOwner(func(exec func(string, ...any)) {
		exec(`insert into logins (state_hash, org_id, nonce, verifier, return_to, created_at, expires_at)
			select sha256(i::text::bytea), app_org(), 'a nonce', 'a verifier', '/', $1, $2 from generate_series(1, 10000) i`,
			p.clock.Now(), p.clock.Now().Add(10*time.Minute))
	})

	a := p.browser().get("/auth/login")

	if a.status != http.StatusServiceUnavailable || a.problemCode() != "auth.unavailable" {
		t.Errorf("a sign-in past the cap answered %d %q, want 503 auth.unavailable", a.status, a.body)
	}
	if !strings.Contains(p.logs.String(), `"cap":10000`) {
		t.Errorf("the log does not name the cap:\n%s", p.logs.String())
	}
	p.clock.Advance(10 * time.Minute)
	p.browser().login("")
}

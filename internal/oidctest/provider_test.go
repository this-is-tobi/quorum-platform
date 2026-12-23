package oidctest_test

import (
	"context"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // GitHub's x5t is a SHA-1 thumbprint, which the test reads and does not trust
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
)

const (
	clientID     = "quorum-platform"
	clientSecret = "test-client-secret"
	redirectURI  = "https://platform.example.com/auth/callback"
	otherIssuer  = "https://other.example.com"
)

var users = []oidctest.User{
	{Subject: "user-alice", Name: "Alice Example", Email: "alice@example.com"},
	{Subject: "user-bob", Name: "Bob Example", Email: "bob@example.com"},
}

var browser = &http.Client{Timeout: 10 * time.Second}

func start(t *testing.T, change func(*oidctest.Options)) *oidctest.Provider {
	t.Helper()
	options := oidctest.Options{ClientID: clientID, ClientSecret: clientSecret, RedirectURI: redirectURI, Users: users}
	if change != nil {
		change(&options)
	}
	return oidctest.New(t, options)
}

// login is what a client generates before it sends a person to the provider.
type login struct {
	state, nonce, verifier, challenge string
}

func newLogin() login {
	l := login{state: randomWord(), nonce: randomWord(), verifier: randomWord()}
	digest := sha256.Sum256([]byte(l.verifier))
	l.challenge = base64.RawURLEncoding.EncodeToString(digest[:])
	return l
}

func randomWord() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}

func (l login) authorizationQuery() url.Values {
	return url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"scope":                 {"openid profile email"},
		"state":                 {l.state},
		"nonce":                 {l.nonce},
		"code_challenge":        {l.challenge},
		"code_challenge_method": {"S256"},
	}
}

func (l login) codeForm(code string) url.Values {
	return url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {l.verifier},
	}
}

func refreshForm(refreshToken any) url.Values {
	return url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken.(string)}}
}

func getJSON(t *testing.T, address string) map[string]any {
	t.Helper()
	response, err := browser.Get(address)
	if err != nil {
		t.Fatalf("GET %s: %v", address, err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status %d, want 200", address, response.StatusCode)
	}
	var document map[string]any
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		t.Fatalf("GET %s: %v", address, err)
	}
	return document
}

func discovery(t *testing.T, p *oidctest.Provider) map[string]any {
	t.Helper()
	return getJSON(t, p.URL()+"/.well-known/openid-configuration")
}

func stringList(t *testing.T, value any) []string {
	t.Helper()
	items, ok := value.([]any)
	if !ok {
		t.Fatalf("%v is no list", value)
	}
	words := make([]string, 0, len(items))
	for _, item := range items {
		words = append(words, item.(string))
	}
	return words
}

// authorize sends a person to the authorization endpoint the discovery names, as
// the platform's redirect would, and returns where the provider sent them back.
func authorize(t *testing.T, p *oidctest.Provider, query url.Values, subject string) *url.URL {
	t.Helper()
	endpoint := discovery(t, p)["authorization_endpoint"].(string)
	callback, err := p.Authorize(browser, endpoint+"?"+query.Encode(), subject)
	if err != nil {
		t.Fatalf("authorize: %v", err)
	}
	return callback
}

// token calls the token endpoint as the client does, with client_secret_basic.
func token(t *testing.T, p *oidctest.Provider, form url.Values, secret string) (int, map[string]any) {
	t.Helper()
	return tokenAs(t, p, form, basic(clientID, secret))
}

// basic is client_secret_basic for a client's id and secret, each form encoded
// before Base64's, as RFC 6749 (2.3.1) has it.
func basic(id, secret string) func(*http.Request) {
	return func(r *http.Request) { r.SetBasicAuth(url.QueryEscape(id), url.QueryEscape(secret)) }
}

// tokenAs calls the token endpoint with the form, authenticated as authenticate
// sets the request, which may set nothing.
func tokenAs(t *testing.T, p *oidctest.Provider, form url.Values, authenticate func(*http.Request)) (int, map[string]any) {
	t.Helper()
	endpoint := discovery(t, p)["token_endpoint"].(string)
	request, err := http.NewRequest(http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	authenticate(request)
	response, err := browser.Do(request)
	if err != nil {
		t.Fatalf("token endpoint: %v", err)
	}
	defer response.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("token endpoint answered %d with no JSON: %v", response.StatusCode, err)
	}
	return response.StatusCode, body
}

// signIn is the whole code flow for one person, returning what the client holds.
func signIn(t *testing.T, p *oidctest.Provider, subject string) (login, *url.URL, map[string]any) {
	t.Helper()
	l := newLogin()
	callback := authorize(t, p, l.authorizationQuery(), subject)
	code := callback.Query().Get("code")
	if code == "" {
		t.Fatalf("the callback %s holds no code", callback)
	}
	status, tokens := token(t, p, l.codeForm(code), clientSecret)
	if status != http.StatusOK {
		t.Fatalf("the code grant answered %d: %v", status, tokens)
	}
	return l, callback, tokens
}

// claimsOf checks an ID token against the key set the provider serves, as a
// client would, and returns its claims.
func claimsOf(t *testing.T, p *oidctest.Provider, idToken any) map[string]any {
	t.Helper()
	raw, ok := idToken.(string)
	if !ok || raw == "" {
		t.Fatalf("no ID token: %v", idToken)
	}
	keys := jose.JSONWebKeySet{}
	document, err := json.Marshal(getJSON(t, discovery(t, p)["jwks_uri"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(document, &keys); err != nil {
		t.Fatalf("the key set: %v", err)
	}
	parsed, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatalf("the ID token: %v", err)
	}
	found := keys.Key(parsed.Headers[0].KeyID)
	if len(found) != 1 {
		t.Fatalf("the ID token's key %q is not in the key set", parsed.Headers[0].KeyID)
	}
	var claims map[string]any
	if err := parsed.Claims(found[0], &claims); err != nil {
		t.Fatalf("the ID token's signature: %v", err)
	}
	return claims
}

// GitHub's keys carry the certificate of the key (x5c) and its SHA-1 thumbprint (x5t), which go-jose holds to the key when
// it reads a key set. The provider's carry them as well, so that every test that verifies a token meets that shape.
func TestTheKeySetCarriesTheKeysSelfSignedCertificateAndItsThumbprint(t *testing.T) {
	p := start(t, nil)
	document, err := json.Marshal(getJSON(t, discovery(t, p)["jwks_uri"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Keys []struct {
			Certificates []string `json:"x5c"`
			Thumbprint   string   `json:"x5t"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(document, &wire); err != nil || len(wire.Keys) != 1 {
		t.Fatalf("the key set is %s: %v, want one key", document, err)
	}

	if chain := wire.Keys[0].Certificates; len(chain) != 1 {
		t.Fatalf("the key has %d certificates, want 1", len(chain))
	} else if der, err := base64.StdEncoding.DecodeString(chain[0]); err != nil {
		t.Errorf("x5c is not standard base64 of a DER certificate: %v", err)
	} else if sum := sha1.Sum(der); wire.Keys[0].Thumbprint != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Errorf("x5t is %q, want the SHA-1 of the certificate, %q", wire.Keys[0].Thumbprint, base64.RawURLEncoding.EncodeToString(sum[:]))
	}
	var keys jose.JSONWebKeySet
	if err := json.Unmarshal(document, &keys); err != nil {
		t.Fatalf("go-jose does not accept the key set, which holds the certificate and the thumbprint to the key: %v", err)
	}
	if len(keys.Keys) != 1 || len(keys.Keys[0].Certificates) != 1 || len(keys.Keys[0].CertificateThumbprintSHA1) != sha1.Size {
		t.Errorf("go-jose read %+v, want the key with its certificate and thumbprint", keys.Keys)
	}
}

func TestDiscoveryNamesItsEndpointsAndS256(t *testing.T) {
	p := start(t, nil)

	document := discovery(t, p)

	for name, want := range map[string]any{
		"issuer":                 p.URL(),
		"authorization_endpoint": p.URL() + "/authorize",
		"token_endpoint":         p.URL() + "/token",
		"jwks_uri":               p.URL() + "/jwks",
		"end_session_endpoint":   p.URL() + "/logout",
		"authorization_response_iss_parameter_supported": true,
	} {
		if document[name] != want {
			t.Errorf("%s is %v, want %v", name, document[name], want)
		}
	}
	if got := stringList(t, document["code_challenge_methods_supported"]); !slices.Equal(got, []string{"S256"}) {
		t.Errorf("code_challenge_methods_supported is %v, want [S256]", got)
	}
	if got := stringList(t, document["token_endpoint_auth_methods_supported"]); !slices.Equal(got, []string{"client_secret_basic"}) {
		t.Errorf("token_endpoint_auth_methods_supported is %v, want [client_secret_basic]", got)
	}
}

// An issuer with a path, as Keycloak's realms have one, serves its discovery
// document and every endpoint under that path, and nothing at the root.
func TestAnIssuerWithAPathServesEveryEndpointUnderIt(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(listener.Addr().String())
	issuer := "http://localhost:" + port + "/realms/example"
	p, err := oidctest.NewProvider(issuer, oidctest.Options{ClientID: clientID, ClientSecret: clientSecret, RedirectURI: redirectURI, Users: users})
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })

	document := getJSON(t, issuer+"/.well-known/openid-configuration")

	if document["issuer"] != issuer || p.URL() != issuer {
		t.Errorf("the discovery issuer is %v and the provider's URL %s, want both %s", document["issuer"], p.URL(), issuer)
	}
	for _, name := range []string{"authorization_endpoint", "token_endpoint", "jwks_uri", "end_session_endpoint"} {
		if endpoint, _ := document[name].(string); !strings.HasPrefix(endpoint, issuer+"/") {
			t.Errorf("%s is %q, want an endpoint under %s/", name, endpoint, issuer)
		}
	}
	root, err := browser.Get("http://localhost:" + port + "/.well-known/openid-configuration")
	if err != nil {
		t.Fatal(err)
	}
	root.Body.Close()
	if root.StatusCode != http.StatusNotFound {
		t.Errorf("the root's discovery answered %d, want 404: the provider is under its path alone", root.StatusCode)
	}
	// A whole sign-in, and a refresh, go through the endpoints under the path.
	_, _, tokens := signIn(t, p, users[1].Subject)
	if claims := claimsOf(t, p, tokens["id_token"]); claims["iss"] != issuer || claims["sub"] != users[1].Subject {
		t.Errorf("the ID token's claims are %v, want %s's, issued by %s", claims, users[1].Subject, issuer)
	}
	if status, body := token(t, p, refreshForm(tokens["refresh_token"]), clientSecret); status != http.StatusOK {
		t.Errorf("the refresh under the path answered %d %v, want 200", status, body)
	}
}

func TestTheCodeGrantNeedsTheExactRedirectURIAndTheVerifier(t *testing.T) {
	cases := []struct {
		name string
		// authorization and exchange change the request a client sends right.
		authorization func(query url.Values, l login)
		exchange      func(form url.Values, l login)
		// the error the provider answers with, at the authorization endpoint
		// (sent back in the callback) or at the token endpoint.
		wantCallbackError, wantTokenError string
	}{
		{name: "the right redirect URI and verifier"},
		{
			name:           "another redirect URI",
			exchange:       func(form url.Values, _ login) { form.Set("redirect_uri", "https://evil.example.com/auth/callback") },
			wantTokenError: "invalid_grant",
		},
		{
			name:           "the same redirect URI with a trailing slash",
			exchange:       func(form url.Values, _ login) { form.Set("redirect_uri", redirectURI+"/") },
			wantTokenError: "invalid_grant",
		},
		{
			name:           "no redirect URI",
			exchange:       func(form url.Values, _ login) { form.Del("redirect_uri") },
			wantTokenError: "invalid_grant",
		},
		{
			name: "the plain method",
			authorization: func(query url.Values, l login) {
				query.Set("code_challenge_method", "plain")
				query.Set("code_challenge", l.verifier)
			},
			wantCallbackError: "invalid_request",
		},
		{
			name: "no challenge at all",
			authorization: func(query url.Values, _ login) {
				query.Del("code_challenge")
				query.Del("code_challenge_method")
			},
			wantCallbackError: "invalid_request",
		},
		{
			name:           "no verifier after a challenge",
			exchange:       func(form url.Values, _ login) { form.Del("code_verifier") },
			wantTokenError: "invalid_request",
		},
		{
			name:           "a wrong verifier",
			exchange:       func(form url.Values, _ login) { form.Set("code_verifier", strings.Repeat("x", 43)) },
			wantTokenError: "invalid_grant",
		},
		{
			name:           "the challenge sent as the verifier",
			exchange:       func(form url.Values, l login) { form.Set("code_verifier", l.challenge) },
			wantTokenError: "invalid_grant",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := start(t, nil)
			l := newLogin()
			query := l.authorizationQuery()
			if tc.authorization != nil {
				tc.authorization(query, l)
			}

			callback := authorize(t, p, query, "")

			if tc.wantCallbackError != "" {
				if got := callback.Query().Get("error"); got != tc.wantCallbackError {
					t.Fatalf("the callback's error is %q, want %q (%s)", got, tc.wantCallbackError, callback)
				}
				if callback.Query().Has("code") {
					t.Fatalf("the provider issued a code to a request it refused: %s", callback)
				}
				return
			}
			form := l.codeForm(callback.Query().Get("code"))
			if tc.exchange != nil {
				tc.exchange(form, l)
			}
			status, body := token(t, p, form, clientSecret)

			if tc.wantTokenError != "" {
				if status != http.StatusBadRequest || body["error"] != tc.wantTokenError {
					t.Fatalf("answered %d %v, want 400 %s", status, body, tc.wantTokenError)
				}
				if _, ok := body["access_token"]; ok {
					t.Fatalf("a refused exchange carries a token: %v", body)
				}
				return
			}
			if status != http.StatusOK {
				t.Fatalf("answered %d %v, want 200", status, body)
			}
			for _, name := range []string{"access_token", "refresh_token", "id_token"} {
				if word, _ := body[name].(string); word == "" {
					t.Errorf("no %s in %v", name, body)
				}
			}
			if body["token_type"] != "Bearer" {
				t.Errorf("token_type is %v, want Bearer", body["token_type"])
			}
		})
	}
}

// The one client authenticates with client_secret_basic, its id and its secret, and
// in no other way: a client that falls back to the body, or names another, is
// refused at either grant before what it presents is read.
func TestTheTokenEndpointAuthenticatesTheClientByBasicAlone(t *testing.T) {
	cases := []struct {
		name string
		// refresh is the refresh grant, else the code grant.
		refresh      bool
		authenticate func(*http.Request)
		// inBody puts the client's id and secret in the form.
		inBody bool
	}{
		{name: "a wrong secret at the code grant", authenticate: basic(clientID, "another-client-secret")},
		{name: "no Authorization header", authenticate: func(*http.Request) {}},
		{name: "the id and the secret in the body alone", authenticate: func(*http.Request) {}, inBody: true},
		{name: "an unknown client with the right secret", authenticate: basic("another-client", clientSecret)},
		{name: "a wrong secret at the refresh grant", refresh: true, authenticate: basic(clientID, "another-client-secret")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := start(t, nil)
			var form url.Values
			if tc.refresh {
				_, _, tokens := signIn(t, p, "")
				form = refreshForm(tokens["refresh_token"])
			} else {
				l := newLogin()
				form = l.codeForm(authorize(t, p, l.authorizationQuery(), "").Query().Get("code"))
			}
			presented := maps.Clone(form)
			if tc.inBody {
				presented.Set("client_id", clientID)
				presented.Set("client_secret", clientSecret)
			}

			status, body := tokenAs(t, p, presented, tc.authenticate)

			if status != http.StatusUnauthorized || body["error"] != "invalid_client" {
				t.Fatalf("answered %d %v, want 401 invalid_client", status, body)
			}
			if _, ok := body["access_token"]; ok {
				t.Fatalf("a refused client holds a token: %v", body)
			}
			// Whoever cannot authenticate as the client cannot spend the code or the
			// refresh token either.
			if status, body := token(t, p, form, clientSecret); status != http.StatusOK {
				t.Fatalf("after a refused client, the client answered %d %v, want 200", status, body)
			}
		})
	}
}

func TestAuthorizeNeverSendsAnotherRedirectURIOrClientBack(t *testing.T) {
	p := start(t, nil)
	endpoint := discovery(t, p)["authorization_endpoint"].(string)
	cases := []struct {
		name   string
		change func(url.Values)
	}{
		{"another redirect URI", func(q url.Values) { q.Set("redirect_uri", "https://evil.example.com/auth/callback") }},
		{"another client", func(q url.Values) { q.Set("client_id", "another-client") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			query := newLogin().authorizationQuery()
			tc.change(query)

			callback, err := p.Authorize(browser, endpoint+"?"+query.Encode(), "")

			if err == nil {
				t.Fatalf("the provider sent a person back to %s", callback)
			}
			if !strings.Contains(err.Error(), "400") {
				t.Errorf("the error %q does not name the status 400", err)
			}
		})
	}
}

func TestACodeIsUsedOnce(t *testing.T) {
	p := start(t, nil)
	l := newLogin()
	code := authorize(t, p, l.authorizationQuery(), "").Query().Get("code")
	status, first := token(t, p, l.codeForm(code), clientSecret)
	if status != http.StatusOK {
		t.Fatalf("the first use answered %d %v, want 200", status, first)
	}

	status, second := token(t, p, l.codeForm(code), clientSecret)

	if status != http.StatusBadRequest || second["error"] != "invalid_grant" {
		t.Fatalf("the second use answered %d %v, want 400 invalid_grant", status, second)
	}
	// What a code bought is taken back when the code is replayed (RFC 6749, 4.1.2).
	status, refreshed := token(t, p, refreshForm(first["refresh_token"]), clientSecret)
	if status != http.StatusBadRequest || refreshed["error"] != "invalid_grant" {
		t.Fatalf("the refresh token of a replayed code answered %d %v, want 400 invalid_grant", status, refreshed)
	}
}

func TestRefreshRotatesAndAReuseRevokesTheFamily(t *testing.T) {
	p := start(t, nil)
	_, _, first := signIn(t, p, "")
	_, _, another := signIn(t, p, "")

	status, second := token(t, p, refreshForm(first["refresh_token"]), clientSecret)
	if status != http.StatusOK {
		t.Fatalf("the first refresh answered %d %v, want 200", status, second)
	}
	for _, name := range []string{"access_token", "refresh_token"} {
		if second[name] == first[name] {
			t.Errorf("the refresh did not rotate %s", name)
		}
	}
	if claims := claimsOf(t, p, second["id_token"]); claims["sub"] != users[0].Subject || claims["nonce"] != nil {
		t.Errorf("the refreshed ID token's claims are %v, want the person's own and no nonce", claims)
	}
	status, third := token(t, p, refreshForm(second["refresh_token"]), clientSecret)
	if status != http.StatusOK {
		t.Fatalf("the second refresh answered %d %v, want 200", status, third)
	}

	// The first refresh token is spent: presenting it again is a theft's sign, and
	// it takes the family's newest token down with it.
	status, reused := token(t, p, refreshForm(first["refresh_token"]), clientSecret)
	if status != http.StatusBadRequest || reused["error"] != "invalid_grant" {
		t.Fatalf("the reuse answered %d %v, want 400 invalid_grant", status, reused)
	}
	status, newest := token(t, p, refreshForm(third["refresh_token"]), clientSecret)
	if status != http.StatusBadRequest || newest["error"] != "invalid_grant" {
		t.Fatalf("the family's newest token answered %d %v, want 400 invalid_grant", status, newest)
	}
	// Another sign-in is another family.
	if status, body := token(t, p, refreshForm(another["refresh_token"]), clientSecret); status != http.StatusOK {
		t.Fatalf("another family's refresh answered %d %v, want 200", status, body)
	}
}

func TestADisabledUsersRefreshIsRefused(t *testing.T) {
	p := start(t, nil)
	_, _, alice := signIn(t, p, users[0].Subject)
	_, _, bob := signIn(t, p, users[1].Subject)

	p.Disable(users[0].Subject)

	status, body := token(t, p, refreshForm(alice["refresh_token"]), clientSecret)
	if status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Fatalf("a disabled user's refresh answered %d %v, want 400 invalid_grant", status, body)
	}
	if status, body := token(t, p, refreshForm(bob["refresh_token"]), clientSecret); status != http.StatusOK {
		t.Fatalf("another user's refresh answered %d %v, want 200", status, body)
	}
}

func TestAuthorizeSignsInTheUserLoginHintNamesElseTheFirst(t *testing.T) {
	p := start(t, nil)

	t.Run("no hint is the first user", func(t *testing.T) {
		_, _, tokens := signIn(t, p, "")
		if sub := claimsOf(t, p, tokens["id_token"])["sub"]; sub != users[0].Subject {
			t.Errorf("signed in %v, want %s", sub, users[0].Subject)
		}
	})
	t.Run("a hint is that user", func(t *testing.T) {
		_, _, tokens := signIn(t, p, users[1].Subject)
		claims := claimsOf(t, p, tokens["id_token"])
		if claims["sub"] != users[1].Subject || claims["name"] != users[1].Name || claims["email"] != users[1].Email {
			t.Errorf("the claims are %v, want %v", claims, users[1])
		}
	})
	t.Run("an unknown user is refused in the callback", func(t *testing.T) {
		l := newLogin()
		callback := authorize(t, p, l.authorizationQuery(), "user-nobody")
		if got := callback.Query().Get("error"); got != "access_denied" {
			t.Errorf("the callback's error is %q, want access_denied (%s)", got, callback)
		}
		if got := callback.Query().Get("state"); got != l.state {
			t.Errorf("the callback's state is %q, want %q: an error carries it too", got, l.state)
		}
		if callback.Query().Get("iss") != p.URL() {
			t.Errorf("the callback's iss is %q, want %q: an error carries it too", callback.Query().Get("iss"), p.URL())
		}
	})
	t.Run("a disabled user is refused in the callback", func(t *testing.T) {
		p := start(t, nil)
		p.Disable(users[0].Subject)
		callback := authorize(t, p, newLogin().authorizationQuery(), users[0].Subject)
		if got := callback.Query().Get("error"); got != "access_denied" {
			t.Errorf("the callback's error is %q, want access_denied (%s)", got, callback)
		}
	})
}

func TestTheIDTokenIsSignedByTheKeySetAndCarriesTheUsersClaims(t *testing.T) {
	p := start(t, nil)

	l, _, tokens := signIn(t, p, users[1].Subject)

	claims := claimsOf(t, p, tokens["id_token"])
	for name, want := range map[string]any{
		"iss":   p.URL(),
		"sub":   users[1].Subject,
		"aud":   clientID,
		"nonce": l.nonce,
		"name":  users[1].Name,
		"email": users[1].Email,
	} {
		if claims[name] != want {
			t.Errorf("%s is %v, want %v", name, claims[name], want)
		}
	}
	issuedAt, expires := claims["iat"].(float64), claims["exp"].(float64)
	if expires <= issuedAt || time.Unix(int64(expires), 0).Before(time.Now()) {
		t.Errorf("iat %v and exp %v: want an ID token that has not expired", issuedAt, expires)
	}
	for _, name := range []string{"acr", "amr"} {
		if claims[name] == nil {
			t.Errorf("no %s: the platform keeps it on the session", name)
		}
	}
}

func TestTheAccessTokenLivesForAccessTTL(t *testing.T) {
	cases := []struct {
		name string
		ttl  time.Duration
		want float64
	}{
		{"unset is five minutes", 0, 300},
		{"set is what was set", 90 * time.Second, 90},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := start(t, func(o *oidctest.Options) { o.AccessTTL = tc.ttl })

			_, _, tokens := signIn(t, p, "")

			if tokens["expires_in"] != tc.want {
				t.Errorf("expires_in is %v, want %v", tokens["expires_in"], tc.want)
			}
		})
	}
}

func TestIssuedListsEveryTokenAndCode(t *testing.T) {
	p := start(t, nil)
	l := newLogin()
	code := authorize(t, p, l.authorizationQuery(), "").Query().Get("code")
	_, first := token(t, p, l.codeForm(code), clientSecret)
	_, second := token(t, p, refreshForm(first["refresh_token"]), clientSecret)

	issued := p.Issued()

	wanted := []string{code}
	for _, tokens := range []map[string]any{first, second} {
		for _, name := range []string{"access_token", "refresh_token", "id_token"} {
			wanted = append(wanted, tokens[name].(string))
		}
	}
	for _, word := range wanted {
		if !slices.Contains(issued, word) {
			t.Errorf("Issued() lacks %.12s...", word)
		}
	}
	if len(issued) != len(wanted) {
		t.Errorf("Issued() holds %d words, want the %d the test saw", len(issued), len(wanted))
	}
}

func TestEndSessionRevokesTheUsersRefreshTokensAndSendsThemBackToTheirOrigin(t *testing.T) {
	p := start(t, nil)
	_, _, alice := signIn(t, p, users[0].Subject)
	_, _, bob := signIn(t, p, users[1].Subject)
	endpoint := discovery(t, p)["end_session_endpoint"].(string)
	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	logout := func(query url.Values) *http.Response {
		t.Helper()
		response, err := noFollow.Get(endpoint + "?" + query.Encode())
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response
	}

	for name, query := range map[string]url.Values{
		"another origin":    {"id_token_hint": {alice["id_token"].(string)}, "post_logout_redirect_uri": {"https://evil.example.com/"}},
		"no ID token":       {"post_logout_redirect_uri": {"https://platform.example.com/"}},
		"a forged ID token": {"id_token_hint": {"not.a.token"}},
	} {
		if status := logout(query).StatusCode; status != http.StatusBadRequest {
			t.Errorf("%s answered %d, want 400", name, status)
		}
	}
	if status, _ := token(t, p, refreshForm(alice["refresh_token"]), clientSecret); status != http.StatusOK {
		t.Fatalf("a refused logout ended the session: the refresh answered %d", status)
	}

	response := logout(url.Values{
		"id_token_hint":            {alice["id_token"].(string)},
		"post_logout_redirect_uri": {"https://platform.example.com/"},
		"state":                    {"after"},
	})

	if response.StatusCode != http.StatusFound || response.Header.Get("Location") != "https://platform.example.com/?state=after" {
		t.Fatalf("answered %d to %q, want 302 to https://platform.example.com/?state=after", response.StatusCode, response.Header.Get("Location"))
	}
	status, body := token(t, p, refreshForm(alice["refresh_token"]), clientSecret)
	if status != http.StatusBadRequest || body["error"] != "invalid_grant" {
		t.Errorf("a signed-out user's refresh answered %d %v, want 400 invalid_grant", status, body)
	}
	if status, body := token(t, p, refreshForm(bob["refresh_token"]), clientSecret); status != http.StatusOK {
		t.Errorf("another user's refresh answered %d %v, want 200", status, body)
	}
}

// idTokenOf reads an ID token's claims and the key id its header names without
// checking its signature, and checks the signature against the key set the
// provider serves apart: signature is why it does not verify, nil when it does.
func idTokenOf(t *testing.T, p *oidctest.Provider, idToken any) (claims map[string]any, keyID string, signature error) {
	t.Helper()
	raw, ok := idToken.(string)
	if !ok || raw == "" {
		t.Fatalf("no ID token: %v", idToken)
	}
	parsed, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatalf("the ID token: %v", err)
	}
	if err := parsed.UnsafeClaimsWithoutVerification(&claims); err != nil {
		t.Fatalf("the ID token's claims: %v", err)
	}
	keyID = parsed.Headers[0].KeyID
	keys := jose.JSONWebKeySet{}
	document, err := json.Marshal(getJSON(t, discovery(t, p)["jwks_uri"].(string)))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(document, &keys); err != nil {
		t.Fatalf("the key set: %v", err)
	}
	found := keys.Key(keyID)
	if len(found) != 1 {
		return claims, keyID, errors.New("the key set holds no key " + keyID)
	}
	var verified map[string]any
	return claims, keyID, parsed.Claims(found[0], &verified)
}

// keySetIDs is the key ids of the key set the provider serves.
func keySetIDs(t *testing.T, p *oidctest.Provider) []string {
	t.Helper()
	keys := getJSON(t, discovery(t, p)["jwks_uri"].(string))["keys"].([]any)
	ids := make([]string, 0, len(keys))
	for _, key := range keys {
		ids = append(ids, key.(map[string]any)["kid"].(string))
	}
	return ids
}

// expiry is an ID token's exp, as a time.
func expiry(t *testing.T, claims map[string]any) time.Time {
	t.Helper()
	exp, ok := claims["exp"].(float64)
	if !ok {
		t.Fatalf("the ID token has no exp: %v", claims)
	}
	return time.Unix(int64(exp), 0)
}

func TestTheHostileSwitchesDoWhatTheyName(t *testing.T) {
	type observed struct {
		discovery map[string]any
		callback  *url.URL
		tokens    map[string]any
		// claims are read without checking the signature, which signature checks apart.
		claims    map[string]any
		keyID     string
		signature error
		nonce     string
	}
	cases := []struct {
		name    string
		hostile oidctest.Hostile
		check   func(t *testing.T, p *oidctest.Provider, seen observed)
	}{
		{
			name: "no switch answers as a provider should",
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				for name, got := range map[string]any{
					"the discovery issuer": seen.discovery["issuer"],
					"the ID token issuer":  seen.claims["iss"],
					"the callback's iss":   seen.callback.Query().Get("iss"),
				} {
					if got != p.URL() {
						t.Errorf("%s is %v, want %s", name, got, p.URL())
					}
				}
				if seen.claims["nonce"] != seen.nonce {
					t.Errorf("the ID token's nonce is %v, want the %q sent", seen.claims["nonce"], seen.nonce)
				}
				if seen.discovery["authorization_response_iss_parameter_supported"] != true {
					t.Errorf("the iss parameter is not stated")
				}
				if got := stringList(t, seen.discovery["code_challenge_methods_supported"]); !slices.Equal(got, []string{"S256"}) {
					t.Errorf("code_challenge_methods_supported is %v, want [S256]", got)
				}
				if seen.claims["aud"] != clientID {
					t.Errorf("the ID token's audience is %v, want %s", seen.claims["aud"], clientID)
				}
				if exp := expiry(t, seen.claims); !exp.After(time.Now()) {
					t.Errorf("the ID token expired at %v, want it alive", exp)
				}
				if seen.signature != nil || !slices.Equal(keySetIDs(t, p), []string{seen.keyID}) {
					t.Errorf("the ID token names the key %q and verifies with %v, want the key set's one key and no error", seen.keyID, seen.signature)
				}
				if refresh, _ := seen.tokens["refresh_token"].(string); refresh == "" {
					t.Errorf("the token response holds no refresh token: %v", seen.tokens)
				}
			},
		},
		{
			name:    "NoRefreshToken leaves the refresh token out of the token response alone",
			hostile: oidctest.Hostile{NoRefreshToken: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if _, sent := seen.tokens["refresh_token"]; sent {
					t.Errorf("the token response holds a refresh token: %v", seen.tokens)
				}
				if access, _ := seen.tokens["access_token"].(string); access == "" || seen.signature != nil {
					t.Errorf("the response's access token is %q and its ID token verifies with %v, want both as ever", access, seen.signature)
				}
				// Issued lists what was issued: a code, an access token and an ID token.
				if issued := p.Issued(); len(issued) != 3 {
					t.Errorf("Issued() holds %d words, want 3, a code and two tokens", len(issued))
				}
			},
		},
		{
			name:    "WrongAudience issues the ID token to another client alone",
			hostile: oidctest.Hostile{WrongAudience: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if seen.claims["aud"] == clientID || seen.claims["aud"] == nil {
					t.Errorf("the ID token's audience is %v, want another than %s", seen.claims["aud"], clientID)
				}
				if seen.claims["iss"] != p.URL() || seen.signature != nil || !expiry(t, seen.claims).After(time.Now()) {
					t.Errorf("the ID token's issuer is %v, its signature %v, its expiry %v: only the audience may change",
						seen.claims["iss"], seen.signature, expiry(t, seen.claims))
				}
			},
		},
		{
			name:    "ExpiredIDToken issues an ID token whose exp is past, and nothing else changes",
			hostile: oidctest.Hostile{ExpiredIDToken: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if exp := expiry(t, seen.claims); !exp.Before(time.Now()) {
					t.Errorf("the ID token expires at %v, want a time past", exp)
				}
				if seen.claims["aud"] != clientID || seen.claims["iss"] != p.URL() || seen.signature != nil {
					t.Errorf("the ID token's audience is %v, its issuer %v, its signature %v: only the expiry may change",
						seen.claims["aud"], seen.claims["iss"], seen.signature)
				}
			},
		},
		{
			name:    "ForeignSigningKey signs the ID token with a key the key set does not hold, under its kid",
			hostile: oidctest.Hostile{ForeignSigningKey: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if seen.signature == nil {
					t.Error("the ID token verifies against the key set, want a signature of another key")
				}
				if !slices.Equal(keySetIDs(t, p), []string{seen.keyID}) {
					t.Errorf("the ID token names the key %q, want the key set's own %v: only the signature may change", seen.keyID, keySetIDs(t, p))
				}
				if seen.claims["aud"] != clientID || seen.claims["iss"] != p.URL() || !expiry(t, seen.claims).After(time.Now()) {
					t.Errorf("the ID token's claims are %v: only the signature may change", seen.claims)
				}
			},
		},
		{
			name:    "WrongIssuerInDiscovery names another issuer in the discovery document alone",
			hostile: oidctest.Hostile{WrongIssuerInDiscovery: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if seen.discovery["issuer"] == p.URL() || seen.discovery["issuer"] == "" {
					t.Errorf("the discovery issuer is %v, want another than %s", seen.discovery["issuer"], p.URL())
				}
				if seen.claims["iss"] != p.URL() {
					t.Errorf("the ID token's issuer is %v, want %s: only the document lies", seen.claims["iss"], p.URL())
				}
			},
		},
		{
			name:    "WrongIssuerInToken names another issuer in the ID token alone",
			hostile: oidctest.Hostile{WrongIssuerInToken: true},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if seen.claims["iss"] == p.URL() || seen.claims["iss"] == nil {
					t.Errorf("the ID token's issuer is %v, want another than %s", seen.claims["iss"], p.URL())
				}
				if seen.discovery["issuer"] != p.URL() {
					t.Errorf("the discovery issuer is %v, want %s: only the token lies", seen.discovery["issuer"], p.URL())
				}
			},
		},
		{
			name:    "NoS256 states no S256 and still states the iss parameter",
			hostile: oidctest.Hostile{NoS256: true},
			check: func(t *testing.T, _ *oidctest.Provider, seen observed) {
				if got := stringList(t, seen.discovery["code_challenge_methods_supported"]); len(got) == 0 || slices.Contains(got, "S256") {
					t.Errorf("code_challenge_methods_supported is %v, want a list with no S256", got)
				}
				if seen.discovery["authorization_response_iss_parameter_supported"] != true {
					t.Errorf("the iss parameter is no longer stated: only PKCE may change")
				}
			},
		},
		{
			name:    "WrongNonce signs another nonce than the one sent",
			hostile: oidctest.Hostile{WrongNonce: true},
			check: func(t *testing.T, _ *oidctest.Provider, seen observed) {
				if seen.claims["nonce"] == seen.nonce || seen.claims["nonce"] == nil {
					t.Errorf("the ID token's nonce is %v, want another than the %q sent", seen.claims["nonce"], seen.nonce)
				}
			},
		},
		{
			name:    "OmitIssParam sends no iss back and still states it",
			hostile: oidctest.Hostile{OmitIssParam: true},
			check: func(t *testing.T, _ *oidctest.Provider, seen observed) {
				if seen.callback.Query().Has("iss") {
					t.Errorf("the callback %s carries an iss", seen.callback)
				}
				if seen.discovery["authorization_response_iss_parameter_supported"] != true {
					t.Errorf("the iss parameter is no longer stated: the provider must state it and omit it")
				}
			},
		},
		{
			name:    "IssParam sends that issuer back",
			hostile: oidctest.Hostile{IssParam: otherIssuer},
			check: func(t *testing.T, p *oidctest.Provider, seen observed) {
				if got := seen.callback.Query().Get("iss"); got != otherIssuer {
					t.Errorf("the callback's iss is %q, want %q", got, otherIssuer)
				}
				if seen.claims["iss"] != p.URL() {
					t.Errorf("the ID token's issuer is %v, want %s: only the callback lies", seen.claims["iss"], p.URL())
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := start(t, func(o *oidctest.Options) { o.Hostile = tc.hostile })

			l, callback, tokens := signIn(t, p, "")

			claims, keyID, signature := idTokenOf(t, p, tokens["id_token"])
			tc.check(t, p, observed{
				discovery: discovery(t, p), callback: callback, tokens: tokens,
				claims: claims, keyID: keyID, signature: signature, nonce: l.nonce,
			})
		})
	}
}

// stepUp is an authorization request that asks for a new sign-in and, when one is named, for its strength.
func (l login) stepUp(acr string) url.Values {
	query := l.authorizationQuery()
	query.Set("prompt", "login")
	query.Set("max_age", "0")
	if acr != "" {
		query.Set("claims", `{"id_token":{"acr":{"essential":true,"values":["`+acr+`"]}}}`)
	}
	return query
}

// signInWith is the code flow of one authorization request, and the claims of the ID token it ends with.
func signInWith(t *testing.T, p *oidctest.Provider, l login, query url.Values, subject string) (claims, tokens map[string]any) {
	t.Helper()
	callback := authorize(t, p, query, subject)
	status, tokens := token(t, p, l.codeForm(callback.Query().Get("code")), clientSecret)
	if status != http.StatusOK {
		t.Fatalf("the code grant answered %d: %v", status, tokens)
	}
	return claimsOf(t, p, tokens["id_token"]), tokens
}

func TestTheIDTokenSaysWhenAndHowThePersonSignedIn(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	golden := oidctest.User{Subject: "user-gold", Name: "Goldie Example", Email: "goldie@example.com", ACR: "gold"}
	seconds := func(at time.Time) any { return float64(at.Unix()) }
	for _, tc := range []struct {
		name          string
		hostile       oidctest.Hostile
		asks          func(login) url.Values
		acr, authTime any
	}{
		{"an ordinary sign-in is of level 1", oidctest.Hostile{}, login.authorizationQuery, "1", seconds(now)},
		{"a step-up with no strength is too", oidctest.Hostile{}, func(l login) url.Values { return l.stepUp("") }, "1", seconds(now)},
		{"the strength asked for is reached", oidctest.Hostile{}, func(l login) url.Values { return l.stepUp("gold") }, "gold", seconds(now)},
		{"a provider that answers another one", oidctest.Hostile{OtherACR: "silver"}, func(l login) url.Values { return l.stepUp("gold") }, "silver", seconds(now)},
		{"a provider that does not say how", oidctest.Hostile{NoACR: true}, func(l login) url.Values { return l.stepUp("gold") }, nil, seconds(now)},
		{"a provider that does not say when", oidctest.Hostile{NoAuthTime: true}, func(l login) url.Values { return l.stepUp("") }, "1", nil},
		{"a provider that does not ask again", oidctest.Hostile{StaleAuthTime: true}, func(l login) url.Values { return l.stepUp("") }, "1", seconds(now.Add(-time.Hour))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := start(t, func(o *oidctest.Options) {
				o.Users, o.Hostile, o.Now = []oidctest.User{golden}, tc.hostile, func() time.Time { return now }
			})
			l := newLogin()

			claims, _ := signInWith(t, p, l, tc.asks(l), golden.Subject)

			if claims["acr"] != tc.acr || claims["auth_time"] != tc.authTime {
				t.Errorf("acr is %v and auth_time %v, want %v and %v", claims["acr"], claims["auth_time"], tc.acr, tc.authTime)
			}
		})
	}
}

// Keycloak shows a page of its own to a person who cannot reach the level a client says is essential, and sends nobody back.
func TestAStrengthThePersonCannotReachEndsAtTheProvider(t *testing.T) {
	p := start(t, nil)
	endpoint := discovery(t, p)["authorization_endpoint"].(string)

	callback, err := p.Authorize(browser, endpoint+"?"+newLogin().stepUp("gold").Encode(), users[0].Subject)

	if err == nil || !strings.Contains(err.Error(), "answered 400") {
		t.Errorf("a level the person cannot reach sent them back to %v (%v), want a page of the provider's own", callback, err)
	}
}

func TestARefreshedIDTokenKeepsWhenThePersonSignedIn(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hostile oidctest.Hostile
		want    time.Duration
	}{
		{"an honest provider", oidctest.Hostile{}, 0},
		{"one that says the refresh was a sign-in", oidctest.Hostile{FreshAuthTimeOnRefresh: true}, time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			began := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
			var passed time.Duration
			p := start(t, func(o *oidctest.Options) {
				o.Hostile, o.Now = tc.hostile, func() time.Time { return began.Add(passed) }
			})
			l := newLogin()
			_, tokens := signInWith(t, p, l, l.authorizationQuery(), "")
			passed = time.Hour

			status, refreshed := token(t, p, refreshForm(tokens["refresh_token"]), clientSecret)

			if status != http.StatusOK {
				t.Fatalf("the refresh grant answered %d: %v", status, refreshed)
			}
			if got, want := claimsOf(t, p, refreshed["id_token"])["auth_time"], float64(began.Add(tc.want).Unix()); got != want {
				t.Errorf("auth_time is %v, want %v", got, want)
			}
		})
	}
}

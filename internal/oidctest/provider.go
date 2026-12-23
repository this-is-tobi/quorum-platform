// Package oidctest is the platform's own OpenID Connect provider, a helper of its
// tests and of its CI and nothing else: no image a release builds holds it.
//
// It is the provider T2's tests need and no library offers: an authorization
// endpoint that signs in at once the user login_hint names, answering with RFC
// 9207's iss; a token endpoint that holds the code grant to the exact redirect
// URI and PKCE S256 and the refresh grant to rotation, a refresh token presented
// twice revoking its family; an end-session endpoint; and switches that make it
// answer as a mixed-up, a downgraded or a forged provider would, as one that
// issues no refresh token, or as one whose word on a sign-in's time or strength
// is worth nothing (Hostile).
//
// Every visit to the authorization endpoint is a new sign-in, at the moment
// auth_time says and at the level 1, or at the one the claims parameter says is
// essential for a person who reaches it.
//
// With a request token it is also the forge of a CI system, one that issues a job
// the ID token GitHub Actions would (CIToken), signed by the same key set, and that
// answers a bad token as the platform's verifier of CI tokens must refuse it.
//
// It is built to be read, not to be a provider: codes and refresh tokens never
// expire, an access token is an opaque word nothing validates, and the one
// client it knows authenticates with client_secret_basic alone. Every token and
// code it makes is listed by Issued, which a test searches a log and a response
// for.
package oidctest

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // x5t is a SHA-1 thumbprint by the standard, and nothing here is signed or trusted with it
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	defaultAccessTTL = 5 * time.Minute
	// An ID token is read once, when a person signs in, so a short access token
	// that a test uses to force a refresh must not shorten it.
	idTokenTTL = 5 * time.Minute
	// otherIssuer is the issuer the hostile switches name: one the platform is not
	// configured for.
	otherIssuer = "https://other.example.com"
	// otherClient is the audience WrongAudience names: a client that is not the one
	// the token is issued to.
	otherClient = "another-client"
)

var (
	challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	verifierPattern  = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// User is a person the provider signs in.
type User struct {
	Subject, Name, Email string
	// ACR is the strongest way the person can sign in, as the provider names it, which a client gets by asking for it;
	// empty is the level 1 every sign-in is of.
	ACR string
}

// Hostile makes the provider answer as a mixed-up, a downgraded or a forged one
// would, one attack of T2 or T3 at a time, or as one that issues no refresh token. Each
// switch changes one thing and leaves the rest of the provider honest.
type Hostile struct {
	// WrongIssuerInDiscovery makes the discovery document name another issuer
	// than the address it is served from.
	WrongIssuerInDiscovery bool
	// WrongIssuerInToken makes the ID token's iss another issuer.
	WrongIssuerInToken bool
	// NoS256 makes the discovery document list plain alone as its PKCE methods.
	// The endpoints keep refusing plain: only what the document says changes.
	NoS256 bool
	// WrongNonce signs another nonce than the one the authorization request sent.
	WrongNonce bool
	// OmitIssParam leaves iss out of the authorization response while the
	// discovery document still says the provider sends it.
	OmitIssParam bool
	// IssParam, when set, is the iss the authorization response carries, as a
	// provider that mixed up the callback would send it. OmitIssParam wins over it.
	IssParam string
	// NoRefreshToken leaves refresh_token out of every token response, as most
	// providers but Keycloak do for a client that does not ask for offline_access.
	NoRefreshToken bool
	// WrongAudience issues the ID token to another client than the one it is sent to.
	WrongAudience bool
	// ExpiredIDToken makes the ID token's exp a minute past.
	ExpiredIDToken bool
	// ForeignSigningKey signs the ID token with a key the key set does not hold,
	// under the kid of the one it does: only the signature is wrong.
	ForeignSigningKey bool
	// NoAuthTime leaves auth_time out of the ID token, as Keycloak does for a client without its scope basic.
	NoAuthTime bool
	// StaleAuthTime makes auth_time an hour old, as a provider would that answers from its own session whatever
	// prompt and max_age ask.
	StaleAuthTime bool
	// OtherACR is the level every sign-in is of, whatever level the request says is essential.
	OtherACR string
	// NoACR leaves acr out of the ID token.
	NoACR bool
	// FreshAuthTimeOnRefresh makes the auth_time of a refreshed ID token the time of the refresh.
	FreshAuthTimeOnRefresh bool
}

// Options is the one client the provider knows and the people it signs in.
type Options struct {
	ClientID, ClientSecret, RedirectURI string
	Users                               []User
	// AccessTTL is how long an access token lives, as expires_in says; 0 is five
	// minutes.
	AccessTTL time.Duration
	Hostile   Hostile
	// Now is the time the provider says a person signed in at. Default: the real time, which every token is issued
	// and expires by whatever Now says.
	Now func() time.Time
	// CIRequestToken, when set, makes the provider a CI forge as well: GET /actions/token?audience=<a>, with
	// the header Authorization: bearer <CIRequestToken>, answers {"value": <a token of CIDefaults for the
	// audience a>}, as the runner service of GitHub Actions answers a job; any other bearer is refused with 401.
	// A forge is a process of its own, since one process serves one issuer.
	CIRequestToken string
	CIDefaults     CIClaims
}

// Provider is an OpenID Connect provider.
type Provider struct {
	options  Options
	issuer   string
	redirect *url.URL
	users    map[string]User
	key      *rsa.PrivateKey
	keyID    string
	// certificate is the key's self-signed certificate, which the key set carries as GitHub's keys carry theirs.
	certificate *x509.Certificate
	signer      jose.Signer
	// foreign signs the ID tokens in place of signer under ForeignSigningKey.
	foreign jose.Signer
	// ciForeign is the signer a CI token takes under ForeignKey, made when it is first asked for.
	ciForeign func() (jose.Signer, error)
	handler   http.Handler

	mu            sync.Mutex
	codes         map[string]*code
	refreshTokens map[string]*refreshToken
	families      map[string]*family
	disabled      map[string]bool
	issued        []string
}

// code is an authorization code, and what it was issued for.
type code struct {
	subject, redirectURI, challenge, nonce, scope string
	signedIn                                      signedIn
	used                                          bool
	family                                        string
}

// signedIn is when a person signed in and at which level, as the ID tokens of that sign-in say.
type signedIn struct {
	at  time.Time
	acr string
}

// refreshToken belongs to a family, the chain one sign-in's rotation makes.
type refreshToken struct {
	family string
	used   bool
}

type family struct {
	subject, scope string
	signedIn       signedIn
	revoked        bool
}

// New serves a provider on 127.0.0.1 for the test, closed when it ends. Its
// issuer, URL, is the address it listens on.
func New(t testing.TB, options Options) *Provider {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("oidctest: %v", err)
	}
	p, err := NewProvider("http://"+listener.Addr().String(), options)
	if err != nil {
		_ = listener.Close()
		t.Fatalf("oidctest: %v", err)
	}
	server := &http.Server{Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	return p
}

// NewProvider makes a provider for the issuer, which may carry a path, and
// serves nothing: Handler is its endpoints, for a server that is no test's. It
// makes the RSA key that signs its ID tokens.
func NewProvider(issuer string, options Options) (*Provider, error) {
	base, err := parseAddress(issuer)
	if err != nil {
		return nil, fmt.Errorf("the issuer %q is no http or https address", issuer)
	}
	redirect, err := parseAddress(options.RedirectURI)
	if err != nil {
		return nil, fmt.Errorf("the redirect URI %q is no http or https address", options.RedirectURI)
	}
	if options.ClientID == "" || options.ClientSecret == "" {
		return nil, errors.New("the client needs an id and a secret")
	}
	if len(options.Users) == 0 {
		return nil, errors.New("the provider needs a user to sign in")
	}
	if err := options.CIDefaults.Validate(); err != nil {
		return nil, fmt.Errorf("the CI claims: %w", err)
	}
	if options.AccessTTL <= 0 {
		options.AccessTTL = defaultAccessTTL
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	users := make(map[string]User, len(options.Users))
	for _, user := range options.Users {
		if _, again := users[user.Subject]; again || user.Subject == "" {
			return nil, fmt.Errorf("the user subject %q is empty or listed twice", user.Subject)
		}
		users[user.Subject] = user
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("make the signing key: %w", err)
	}
	thumbprint, err := (&jose.JSONWebKey{Key: &key.PublicKey}).Thumbprint(crypto.SHA256)
	if err != nil {
		return nil, fmt.Errorf("name the signing key: %w", err)
	}
	keyID := base64.RawURLEncoding.EncodeToString(thumbprint)
	signer, err := newSigner(key, keyID)
	if err != nil {
		return nil, err
	}
	certificate, err := selfSigned(key)
	if err != nil {
		return nil, err
	}

	p := &Provider{
		options: options, issuer: issuer, redirect: redirect, users: users,
		key: key, keyID: keyID, certificate: certificate, signer: signer, ciForeign: foreignCISigner(keyID),
		codes: map[string]*code{}, refreshTokens: map[string]*refreshToken{},
		families: map[string]*family{}, disabled: map[string]bool{},
	}
	if options.Hostile.ForeignSigningKey {
		foreignKey, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, fmt.Errorf("make the foreign signing key: %w", err)
		}
		// The kid is the key set's own, so a client finds the key and the signature fails.
		if p.foreign, err = newSigner(foreignKey, keyID); err != nil {
			return nil, err
		}
	}
	// The endpoints sit under the issuer's own path, as Keycloak's sit under a realm.
	prefix := strings.TrimSuffix(base.Path, "/")
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET "+prefix+"/jwks", p.keySet)
	mux.HandleFunc("GET "+prefix+"/authorize", p.authorize)
	mux.HandleFunc("POST "+prefix+"/token", p.token)
	mux.HandleFunc("GET "+prefix+"/logout", p.endSession)
	if options.CIRequestToken != "" {
		mux.HandleFunc("GET "+prefix+"/actions/token", p.ciToken)
	}
	p.handler = mux
	return p, nil
}

// selfSigned is a certificate of the key's public half that the key signed itself, which is the shape of the certificates
// in GitHub's key set: its x5c holds one, and its x5t is the SHA-1 of it.
func selfSigned(key *rsa.PrivateKey) (*x509.Certificate, error) {
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, fmt.Errorf("number the signing key's certificate: %w", err)
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "oidctest"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(10 * 365 * 24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("sign the signing key's certificate: %w", err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("read the signing key's certificate: %w", err)
	}
	return certificate, nil
}

// newSigner signs JWTs with RS256 under the key, its header naming keyID.
func newSigner(key *rsa.PrivateKey, keyID string) (jose.Signer, error) {
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: keyID}},
		(&jose.SignerOptions{}).WithType("JWT"),
	)
	if err != nil {
		return nil, fmt.Errorf("make the signer: %w", err)
	}
	return signer, nil
}

// parseAddress reads an absolute http or https address with no query or fragment.
func parseAddress(word string) (*url.URL, error) {
	address, err := url.Parse(word)
	if err != nil {
		return nil, err
	}
	if (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" || address.RawQuery != "" || address.Fragment != "" {
		return nil, errors.New("not an absolute http or https address")
	}
	return address, nil
}

// Handler serves the provider's endpoints.
func (p *Provider) Handler() http.Handler { return p.handler }

// URL is the issuer: what the discovery document names, and the address a client
// is configured with.
func (p *Provider) URL() string { return p.issuer }

// endpoint is the address of one of the provider's endpoints.
func (p *Provider) endpoint(path string) string { return strings.TrimSuffix(p.issuer, "/") + path }

// Disable makes the user's refresh tokens answer invalid_grant, and the
// authorization endpoint refuse them, as a person disabled at the provider.
func (p *Provider) Disable(subject string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.disabled[subject] = true
}

// Issued is every code and token the provider has issued, in order: what a test
// searches a log, a response or a metric for.
func (p *Provider) Issued() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.issued)
}

// Authorize sends a person to authorizeURL as a browser would, signed in as the
// user with that subject (the first user, for ""), and returns the callback URL
// the provider sent them back to, without requesting it. A provider's own
// redirects are followed on the way; the redirect URI's is where it stops.
func (p *Provider) Authorize(client *http.Client, authorizeURL, subject string) (*url.URL, error) {
	target, err := url.Parse(authorizeURL)
	if err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	if subject != "" {
		query := target.Query()
		query.Set("login_hint", subject)
		target.RawQuery = query.Encode()
	}
	browser := http.Client{}
	if client != nil {
		browser = *client
	}
	browser.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if next.URL.Scheme == p.redirect.Scheme && next.URL.Host == p.redirect.Host && next.URL.Path == p.redirect.Path {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	response, err := browser.Do(request)
	if err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 300 || response.StatusCode > 399 {
		body, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return nil, fmt.Errorf("authorize: the provider answered %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
	}
	callback, err := response.Location()
	if err != nil {
		return nil, fmt.Errorf("authorize: %w", err)
	}
	return callback, nil
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	issuer, methods := p.issuer, []string{"S256"}
	if p.options.Hostile.WrongIssuerInDiscovery {
		issuer = otherIssuer
	}
	if p.options.Hostile.NoS256 {
		methods = []string{"plain"}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         issuer,
		"authorization_endpoint":                         p.endpoint("/authorize"),
		"token_endpoint":                                 p.endpoint("/token"),
		"jwks_uri":                                       p.endpoint("/jwks"),
		"end_session_endpoint":                           p.endpoint("/logout"),
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code", "refresh_token"},
		"subject_types_supported":                        []string{"public"},
		"id_token_signing_alg_values_supported":          []string{"RS256"},
		"scopes_supported":                               []string{"openid", "profile", "email"},
		"claims_supported":                               []string{"iss", "sub", "aud", "exp", "iat", "nonce", "name", "email", "acr", "amr", "auth_time"},
		"token_endpoint_auth_methods_supported":          []string{"client_secret_basic"},
		"code_challenge_methods_supported":               methods,
		"authorization_response_iss_parameter_supported": true,
	})
}

func (p *Provider) keySet(w http.ResponseWriter, _ *http.Request) {
	sum := sha1.Sum(p.certificate.Raw) //nolint:gosec // see the import: the thumbprint names the certificate and signs nothing
	public := jose.JSONWebKey{
		Key: &p.key.PublicKey, KeyID: p.keyID, Algorithm: string(jose.RS256), Use: "sig",
		Certificates: []*x509.Certificate{p.certificate}, CertificateThumbprintSHA1: sum[:],
	}
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: []jose.JSONWebKey{public}})
}

// authorize signs in the user login_hint names, the first user without one, and
// sends the person back to the redirect URI with a code. A client or a redirect
// URI it does not know is told so and sent nowhere: the address is untrusted.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	if query.Get("client_id") != p.options.ClientID || query.Get("redirect_uri") != p.options.RedirectURI {
		http.Error(w, "the client or its redirect URI is not one this provider knows", http.StatusBadRequest)
		return
	}
	state := query.Get("state")
	refuse := func(reason, description string) {
		p.sendBack(w, r, state, url.Values{"error": {reason}, "error_description": {description}})
	}
	subject := query.Get("login_hint")
	if subject == "" {
		subject = p.options.Users[0].Subject
	}

	switch {
	case query.Get("response_type") != "code":
		refuse("unsupported_response_type", "only the code flow is served")
	case !slices.Contains(strings.Fields(query.Get("scope")), "openid"):
		refuse("invalid_scope", "the scope names no openid")
	case query.Get("code_challenge_method") != "S256" || !challengePattern.MatchString(query.Get("code_challenge")):
		refuse("invalid_request", "PKCE is required, with the method S256 and a challenge of 43 base64url characters")
	default:
		p.mu.Lock()
		user, known := p.users[subject]
		disabled := p.disabled[subject]
		acr, reached := p.level(user, query.Get("claims"))
		if known && !disabled && !reached {
			p.mu.Unlock()
			// Keycloak shows this on a page of its own, and sends the person nowhere.
			http.Error(w, "this person cannot sign in at the level the client says is essential", http.StatusBadRequest)
			return
		}
		var authorization string
		if known && !disabled {
			authorization = random()
			p.codes[authorization] = &code{
				subject: subject, redirectURI: p.options.RedirectURI, challenge: query.Get("code_challenge"),
				nonce: query.Get("nonce"), scope: query.Get("scope"), signedIn: signedIn{at: p.options.Now(), acr: acr},
			}
			p.issued = append(p.issued, authorization)
		}
		p.mu.Unlock()
		if authorization == "" {
			refuse("access_denied", "the provider signs this user in no more, or knows no such user")
			return
		}
		p.sendBack(w, r, state, url.Values{"code": {authorization}})
	}
}

// level is the acr of the user's sign-in for the claims a request asked for, and whether they reach it: the level 1, or
// the one the request says is essential, when it is the user's.
func (p *Provider) level(user User, claims string) (acr string, reached bool) {
	const first = "1"
	var asked struct {
		IDToken struct {
			ACR struct {
				Essential bool     `json:"essential"`
				Values    []string `json:"values"`
			} `json:"acr"`
		} `json:"id_token"`
	}
	_ = json.Unmarshal([]byte(claims), &asked) // No claims, or none that can be read, ask for nothing.
	wanted := asked.IDToken.ACR
	switch {
	case p.options.Hostile.OtherACR != "":
		return p.options.Hostile.OtherACR, true
	case !wanted.Essential || len(wanted.Values) == 0 || p.options.Hostile.NoACR || slices.Contains(wanted.Values, first):
		return first, true
	case user.ACR != "" && slices.Contains(wanted.Values, user.ACR):
		return user.ACR, true
	}
	return "", false
}

// sendBack redirects the person to the redirect URI with params, the state and,
// as RFC 9207 has it, the issuer, on an error as on a success.
func (p *Provider) sendBack(w http.ResponseWriter, r *http.Request, state string, params url.Values) {
	target := *p.redirect
	query := target.Query()
	for name, values := range params {
		query[name] = values
	}
	if state != "" {
		query.Set("state", state)
	}
	switch hostile := p.options.Hostile; {
	case hostile.OmitIssParam:
	case hostile.IssParam != "":
		query.Set("iss", hostile.IssParam)
	default:
		query.Set("iss", p.issuer)
	}
	target.RawQuery = query.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

// token authenticates the client, then answers the code grant or the refresh grant.
func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if !p.clientAuthenticated(r) {
		w.Header().Set("WWW-Authenticate", `Basic realm="oidctest", charset="UTF-8"`)
		oauthError(w, http.StatusUnauthorized, "invalid_client", "the client is not authenticated: client_secret_basic with the client's id and secret")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		oauthError(w, http.StatusBadRequest, "invalid_request", "the body is no form")
		return
	}
	form := r.PostForm
	p.mu.Lock()
	defer p.mu.Unlock()
	switch form.Get("grant_type") {
	case "authorization_code":
		p.codeGrant(w, form)
	case "refresh_token":
		p.refreshGrant(w, form)
	case "":
		oauthError(w, http.StatusBadRequest, "invalid_request", "grant_type is required")
	default:
		oauthError(w, http.StatusBadRequest, "unsupported_grant_type", "only authorization_code and refresh_token are served")
	}
}

// clientAuthenticated reads client_secret_basic: the id and the secret are form
// encoded before they are Base64's (RFC 6749, 2.3.1).
func (p *Provider) clientAuthenticated(r *http.Request) bool {
	id, secret, ok := r.BasicAuth()
	if !ok {
		return false
	}
	id, idErr := url.QueryUnescape(id)
	secret, secretErr := url.QueryUnescape(secret)
	return idErr == nil && secretErr == nil && id == p.options.ClientID &&
		subtle.ConstantTimeCompare([]byte(secret), []byte(p.options.ClientSecret)) == 1
}

// codeGrant redeems a code once, for the redirect URI it was issued to and the
// verifier of its challenge. The code is spent by the first attempt, right or
// wrong, and a second attempt takes back what the first one bought.
func (p *Provider) codeGrant(w http.ResponseWriter, form url.Values) {
	authorization := p.codes[form.Get("code")]
	if authorization == nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the code is unknown")
		return
	}
	if authorization.used {
		if session := p.families[authorization.family]; session != nil {
			session.revoked = true
		}
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the code was used already")
		return
	}
	authorization.used = true

	verifier := form.Get("code_verifier")
	switch {
	case form.Get("redirect_uri") != authorization.redirectURI:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the redirect URI is not the one the code was issued to")
	case verifier == "":
		oauthError(w, http.StatusBadRequest, "invalid_request", "code_verifier is required: the authorization request sent a challenge")
	case !verifierPattern.MatchString(verifier) || !verifies(verifier, authorization.challenge):
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the code verifier does not match the code challenge")
	case p.disabled[authorization.subject]:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the user is disabled")
	default:
		authorization.family = random()
		p.families[authorization.family] = &family{subject: authorization.subject, scope: authorization.scope, signedIn: authorization.signedIn}
		p.respondWithTokens(w, p.users[authorization.subject], authorization.family, authorization.nonce)
	}
}

// verifies is S256: the challenge is the Base64url of the verifier's SHA-256.
func verifies(verifier, challenge string) bool {
	digest := sha256.Sum256([]byte(verifier))
	return subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(digest[:])), []byte(challenge)) == 1
}

// refreshGrant rotates: the token is spent and a new one issued in its family. A
// token presented a second time was copied, so the family it belongs to ends.
func (p *Provider) refreshGrant(w http.ResponseWriter, form url.Values) {
	presented := p.refreshTokens[form.Get("refresh_token")]
	if presented == nil {
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the refresh token is unknown")
		return
	}
	session := p.families[presented.family]
	if presented.used {
		session.revoked = true
	}
	switch {
	case session.revoked:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the refresh token's family is revoked")
	case p.disabled[session.subject]:
		oauthError(w, http.StatusBadRequest, "invalid_grant", "the user is disabled")
	default:
		presented.used = true
		if p.options.Hostile.FreshAuthTimeOnRefresh {
			session.signedIn.at = p.options.Now()
		}
		p.respondWithTokens(w, p.users[session.subject], presented.family, "")
	}
}

// respondWithTokens issues an access, a refresh and an ID token to the user, in
// the family, and writes them as the token endpoint does; under NoRefreshToken it
// issues no refresh token. Its caller holds the lock.
func (p *Provider) respondWithTokens(w http.ResponseWriter, user User, familyID, nonce string) {
	idToken, err := p.idToken(user, nonce, p.families[familyID].signedIn)
	if err != nil {
		oauthError(w, http.StatusInternalServerError, "server_error", "the ID token could not be signed")
		return
	}
	access := random()
	answer := map[string]any{
		"access_token": access,
		"token_type":   "Bearer",
		"expires_in":   expiresIn(p.options.AccessTTL),
		"id_token":     idToken,
		"scope":        p.families[familyID].scope,
	}
	p.issued = append(p.issued, access)
	if !p.options.Hostile.NoRefreshToken {
		refresh := random()
		p.refreshTokens[refresh] = &refreshToken{family: familyID}
		answer["refresh_token"] = refresh
		p.issued = append(p.issued, refresh)
	}
	p.issued = append(p.issued, idToken)
	writeJSON(w, http.StatusOK, answer)
}

// expiresIn is the lifetime in whole seconds, at least one: a client reads an
// expires_in of 0 as a token that never expires.
func expiresIn(ttl time.Duration) int {
	return max(1, int(math.Ceil(ttl.Seconds())))
}

func (p *Provider) idToken(user User, nonce string, in signedIn) (string, error) {
	issuer := p.issuer
	if p.options.Hostile.WrongIssuerInToken {
		issuer = otherIssuer
	}
	if p.options.Hostile.WrongNonce && nonce != "" {
		nonce = "a-nonce-nobody-sent"
	}
	extra := map[string]any{"name": user.Name, "email": user.Email, "acr": in.acr, "amr": []string{"pwd"}, "auth_time": in.at.Unix()}
	if p.options.Hostile.NoACR {
		delete(extra, "acr")
	}
	switch {
	case p.options.Hostile.NoAuthTime:
		delete(extra, "auth_time")
	case p.options.Hostile.StaleAuthTime:
		extra["auth_time"] = in.at.Add(-time.Hour).Unix()
	}
	if nonce != "" {
		extra["nonce"] = nonce
	}
	audience := p.options.ClientID
	if p.options.Hostile.WrongAudience {
		audience = otherClient
	}
	now := time.Now()
	expiry := now.Add(idTokenTTL)
	if p.options.Hostile.ExpiredIDToken {
		expiry = now.Add(-time.Minute)
	}
	signer := p.signer
	if p.foreign != nil {
		signer = p.foreign
	}
	return jwt.Signed(signer).Claims(jwt.Claims{
		Issuer:   issuer,
		Subject:  user.Subject,
		Audience: jwt.Audience{audience},
		IssuedAt: jwt.NewNumericDate(now),
		Expiry:   jwt.NewNumericDate(expiry),
	}).Claims(extra).Serialize()
}

// endSession ends the sessions of the user the ID token hint names, and sends
// the person back to a post-logout redirect URI on the origin of the client's
// redirect URI, when it is given one (OpenID RP-Initiated Logout).
func (p *Provider) endSession(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	hint, back := query.Get("id_token_hint"), query.Get("post_logout_redirect_uri")
	var subject string
	if hint != "" {
		var err error
		if subject, err = p.hintedSubject(hint); err != nil {
			http.Error(w, "id_token_hint is no ID token of this provider's: "+err.Error(), http.StatusBadRequest)
			return
		}
	}
	target, err := url.Parse(back)
	if back != "" && (hint == "" || err != nil || target.Scheme != p.redirect.Scheme || target.Host != p.redirect.Host) {
		http.Error(w, "post_logout_redirect_uri is allowed on the client's origin, with an id_token_hint", http.StatusBadRequest)
		return
	}

	p.mu.Lock()
	for _, session := range p.families {
		if session.subject == subject {
			session.revoked = true
		}
	}
	p.mu.Unlock()

	if back == "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "signed out\n")
		return
	}
	// Only the path and the query come from the request: the origin is the client's own.
	next := url.URL{Scheme: p.redirect.Scheme, Host: p.redirect.Host, Path: target.Path, RawQuery: target.RawQuery}
	if state := query.Get("state"); state != "" {
		values := next.Query()
		values.Set("state", state)
		next.RawQuery = values.Encode()
	}
	http.Redirect(w, r, next.String(), http.StatusFound)
}

// hintedSubject is the subject of an ID token this provider signed for its
// client. It may have expired: a logout hint is allowed to have.
func (p *Provider) hintedSubject(hint string) (string, error) {
	parsed, err := jwt.ParseSigned(hint, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return "", err
	}
	var claims jwt.Claims
	if err := parsed.Claims(&p.key.PublicKey, &claims); err != nil {
		return "", err
	}
	if !claims.Audience.Contains(p.options.ClientID) {
		return "", errors.New("it is for another client")
	}
	return claims.Subject, nil
}

// random is 32 bytes from the system's source, Base64url encoded.
func random() string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw) // Never fails since Go 1.24: a broken source ends the process.
	return base64.RawURLEncoding.EncodeToString(raw)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func oauthError(w http.ResponseWriter, status int, reason, description string) {
	writeJSON(w, status, map[string]string{"error": reason, "error_description": description})
}

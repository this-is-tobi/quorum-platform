// Package authn signs people in and keeps them signed in. In the OIDC mode the
// platform is a backend-for-frontend: a confidential client of the identity
// provider, with PKCE S256 and an exact redirect URI, which checks the issuer in the
// callback and in the token, and keeps every token on the server, sealed in the
// session's row. The browser holds one cookie, a random id the server knows only by
// its hash.
//
// With no provider, on one machine, a one-time code printed on the console signs the one
// local admin in (local.go), into the same sessions, under a cookie of its own.
//
// It is the one package that reads the client's secret and the session key.
package authn

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

const (
	issuerVariable       = "QUORUM_PLATFORM_OIDC_ISSUER"
	caFileVariable       = "QUORUM_PLATFORM_OIDC_CA_FILE"
	clientSecretVariable = "QUORUM_PLATFORM_OIDC_CLIENT_SECRET_FILE"
	sessionKeyVariable   = "QUORUM_PLATFORM_SESSION_KEY_FILE"

	// callTimeout bounds every call to the issuer: a provider that has gone quiet is
	// reported, not waited for.
	callTimeout = 10 * time.Second
)

// NotReadyReason is what /readyz says while the issuer has not answered.
const NotReadyReason = "the OIDC issuer did not answer"

// Secrets are the client's secret and the session key, read from their files.
// Nothing prints them: their String, GoString and LogValue say only what they are.
type Secrets struct {
	clientSecret string
	sessionKey   []byte
	keyID        string
}

func (*Secrets) String() string { return "authn.Secrets{the client's secret and the session key}" }

// GoString keeps %#v from printing the fields.
func (s *Secrets) GoString() string { return s.String() }

// LogValue keeps a log record from printing the fields.
func (s *Secrets) LogValue() slog.Value { return slog.StringValue(s.String()) }

// Load reads the client's secret and the session key, in the OIDC mode, and checks
// them before a port is bound; what is wrong with them is returned as the
// configuration's problems are, to be listed with them. A file's surrounding white
// space is not part of what it holds: echo and kubectl create secret end a file with
// a line break. The key is 32 bytes in base64, padded or not, in either alphabet.
// In the local mode there is nothing to read, and Load returns nil.
func Load(cfg config.Config, readFile func(string) ([]byte, error)) (*Secrets, []config.Problem) {
	if cfg.OIDC == nil {
		return nil, nil
	}
	var problems []config.Problem
	s := &Secrets{}
	if path := cfg.OIDC.ClientSecretFile; path != "" {
		content, err := readFile(path)
		switch secret := strings.TrimSpace(string(content)); {
		case err != nil:
			problems = append(problems, unreadable(clientSecretVariable, path, err, "the client's secret"))
		case secret == "":
			problems = append(problems, config.Problem{Variable: clientSecretVariable,
				What: "names " + path + ", which holds nothing", Fix: "write the client's secret in it, as the identity provider shows it"})
		default:
			s.clientSecret = secret
		}
	}
	if path := cfg.OIDC.SessionKeyFile; path != "" {
		content, err := readFile(path)
		key := decodeKey(strings.TrimSpace(string(content)))
		switch {
		case err != nil:
			problems = append(problems, unreadable(sessionKeyVariable, path, err, "the session key"))
		case key == nil:
			problems = append(problems, config.Problem{Variable: sessionKeyVariable,
				What: "names " + path + ", which holds no 32 bytes written in base64",
				Fix:  "write 32 random bytes in base64 there, such as the output of openssl rand -base64 32"})
		default:
			s.sessionKey, s.keyID = key, keyID(key)
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return s, nil
}

// unreadable is the problem of a secret's file the platform cannot read. The error
// names the path and the reason, never what the file holds.
func unreadable(variable, path string, err error, what string) config.Problem {
	return config.Problem{Variable: variable, What: fmt.Sprintf("names %s, which could not be read (%v)", path, err),
		Fix: "mount the file that holds " + what + " there, or correct the path"}
}

// decodeKey is the 32 bytes a key file holds, nil when it holds no such thing.
func decodeKey(text string) []byte {
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if key, err := encoding.DecodeString(text); err == nil && len(key) == keySize {
			return key
		}
	}
	return nil
}

// OIDC is the identity provider and the platform's client of it. Discovery may not
// have succeeded yet, when the issuer did not answer at start: Ready says so, and
// Watch looks again until it does.
type OIDC struct {
	issuer, clientID string
	publicURL        *url.URL
	secret           string
	// stepUpACR is the acr a step-up asks for and requires, none when it is empty.
	stepUpACR string
	// client is the one HTTP client of every call to the issuer: discovery, the keys,
	// the exchange, the refresh. It trusts the system's roots and the CA file's.
	client *http.Client

	mu    sync.RWMutex
	found *discovered
	cause error
}

// String names the issuer and the client, and nothing that holds the client's
// secret, which the OIDC keeps and the oauth2 configuration it discovered holds.
func (o *OIDC) String() string {
	if o == nil {
		return "authn.OIDC(nil)"
	}
	return "authn.OIDC{issuer " + o.issuer + ", client " + o.clientID + "}"
}

// GoString keeps %#v from printing the fields.
func (o *OIDC) GoString() string { return o.String() }

// LogValue keeps a log record from printing the fields.
func (o *OIDC) LogValue() slog.Value { return slog.StringValue(o.String()) }

// discovered is what the issuer's discovery document told the client.
type discovered struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	endSession string
	// issParam is the provider's word that it sends RFC 9207's iss in every
	// authorization response, which makes a response without one a refusal.
	issParam bool
}

// NewOIDC makes the platform's client of the identity provider and tries discovery
// once. A provider whose document names another issuer, or does not state PKCE S256,
// is refused as a setting: the server does not start. A provider that does not
// answer is no refusal: the client is returned not ready, with why, and Watch tries
// again.
func NewOIDC(ctx context.Context, cfg config.OIDC, publicURL *url.URL, secrets *Secrets) (*OIDC, error) {
	if secrets == nil || secrets.clientSecret == "" || publicURL == nil {
		return nil, errors.New("authn: the OIDC sign-in needs the secrets authn.Load read and the public URL")
	}
	client, err := HTTPClient(cfg.CAFile)
	if err != nil {
		return nil, err
	}
	o := &OIDC{issuer: cfg.Issuer, clientID: cfg.ClientID, publicURL: publicURL, secret: secrets.clientSecret, stepUpACR: cfg.StepUpACR, client: client}
	var problem config.Problem
	if err := o.discover(ctx); errors.As(err, &problem) {
		return nil, problem
	}
	return o, nil
}

// HTTPClient trusts the system's roots, and the CA file's certificates beside them, which the
// platform's calls to an issuer all use: the sign-in's and CI's. An empty caFile trusts the roots alone.
// It follows no redirect: an issuer's endpoints answer where the document says.
func HTTPClient(caFile string) (*http.Client, error) {
	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}
	if caFile != "" {
		bundle, err := config.ReadFile(caFile)
		if err != nil || !roots.AppendCertsFromPEM(bundle) {
			return nil, config.Problem{Variable: caFileVariable, What: fmt.Sprintf("names %s, which holds no PEM certificate the platform can read", caFile),
				Fix: "point it at a PEM bundle the issuer's certificate chains to"}
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}
	return &http.Client{
		Transport:     transport,
		Timeout:       callTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

// discover reads the issuer's discovery document and keeps what it says, or why it
// could not: a config.Problem when the document is refused, any other error when the
// issuer did not answer.
func (o *OIDC) discover(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	found, err := o.read(ctx)
	o.mu.Lock()
	defer o.mu.Unlock()
	if err != nil {
		o.cause = err
		return err
	}
	o.found, o.cause = found, nil
	return nil
}

func (o *OIDC) read(ctx context.Context) (*discovered, error) {
	// go-oidc refuses a document that names another issuer than the one asked.
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, o.client), o.issuer)
	var mismatch *oidc.IssuerMismatchError
	switch {
	case errors.As(err, &mismatch):
		return nil, config.Problem{Variable: issuerVariable,
			What: fmt.Sprintf("the provider's discovery document names the issuer %s, not %s", mismatch.Discovered, o.issuer),
			Fix:  "set the issuer exactly as the provider names it, a trailing slash included"}
	case err != nil:
		return nil, err
	}
	var document struct {
		Methods    []string `json:"code_challenge_methods_supported"`
		IssParam   bool     `json:"authorization_response_iss_parameter_supported"`
		EndSession string   `json:"end_session_endpoint"`
	}
	if err := provider.Claims(&document); err != nil {
		return nil, err
	}
	if !slices.Contains(document.Methods, "S256") {
		return nil, config.Problem{Variable: issuerVariable, What: "the provider does not state PKCE S256",
			Fix: "require it on the client (Keycloak: Advanced, Proof Key for Code Exchange, S256)"}
	}
	endpoint := provider.Endpoint()
	return &discovered{
		oauth: oauth2.Config{
			ClientID:     o.clientID,
			ClientSecret: o.secret,
			// client_secret_basic, the client's one way: never the body, never a guess.
			Endpoint:    oauth2.Endpoint{AuthURL: endpoint.AuthURL, TokenURL: endpoint.TokenURL, AuthStyle: oauth2.AuthStyleInHeader},
			RedirectURL: (&url.URL{Scheme: o.publicURL.Scheme, Host: o.publicURL.Host, Path: "/auth/callback"}).String(),
			Scopes:      []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail},
		},
		verifier:   provider.Verifier(&oidc.Config{ClientID: o.clientID}),
		endSession: document.EndSession,
		issParam:   document.IssParam,
	}, nil
}

// Ready says whether discovery succeeded and, when it has not, why the last look failed.
func (o *OIDC) Ready() (bool, error) {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.found != nil, o.cause
}

// current is what discovery found, nil until it succeeds.
func (o *OIDC) current() *discovered {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.found
}

// Watch looks at the issuer again every interval until discovery succeeds or ctx
// ends, and reports each look: ready, or not and why. A document refused at a later
// look is reported as its config.Problem, and looked at again, since the provider's
// side may be corrected while the platform runs.
func (o *OIDC) Watch(ctx context.Context, every time.Duration, report func(ready bool, cause error)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if ready, _ := o.Ready(); ready {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		err := o.discover(ctx)
		if ctx.Err() != nil {
			return
		}
		report(err == nil, err)
	}
}

// exchange trades the authorization code for the tokens, with the PKCE verifier.
func (o *OIDC) exchange(ctx context.Context, d *discovered, code, verifier string) (*oauth2.Token, error) {
	return d.oauth.Exchange(oidc.ClientContext(ctx, o.client), code, oauth2.VerifierOption(verifier))
}

// refresh trades a refresh token for new tokens. The provider may rotate the
// refresh token; when it does not, the one given is kept.
func (o *OIDC) refresh(ctx context.Context, refreshToken string) (*oauth2.Token, error) {
	d := o.current()
	if d == nil {
		return nil, errors.New("the issuer was never discovered")
	}
	return d.oauth.TokenSource(oidc.ClientContext(ctx, o.client), &oauth2.Token{RefreshToken: refreshToken}).Token()
}

// verify checks an ID token's signature against the issuer's keys, its issuer, its
// audience and its expiry. The nonce is the caller's to compare.
func (o *OIDC) verify(ctx context.Context, d *discovered, raw string) (*oidc.IDToken, error) {
	return d.verifier.Verify(oidc.ClientContext(ctx, o.client), raw)
}

// endSessionURL is where the browser goes to be signed out at the provider too: its
// end-session endpoint, with the ID token as the hint and the public URL's root to
// come back to. A provider with no such endpoint leaves the root alone.
func (o *OIDC) endSessionURL(idToken string) string {
	back := (&url.URL{Scheme: o.publicURL.Scheme, Host: o.publicURL.Host, Path: "/"}).String()
	d := o.current()
	if d == nil || d.endSession == "" {
		return back
	}
	query := url.Values{"post_logout_redirect_uri": {back}}
	if idToken != "" {
		query.Set("id_token_hint", idToken)
	} else {
		query.Set("client_id", o.clientID)
	}
	separator := "?"
	if strings.Contains(d.endSession, "?") {
		separator = "&"
	}
	return d.endSession + separator + query.Encode()
}

// describe says what failed in a call to the issuer without what it carried: the
// token endpoint's status and error code, never its body, which a provider could
// fill with what it was sent.
func describe(err error) string {
	var refused *oauth2.RetrieveError
	if errors.As(err, &refused) {
		status := "no answer"
		if refused.Response != nil {
			status = refused.Response.Status
		}
		return fmt.Sprintf("the token endpoint answered %s, error %q", status, refused.ErrorCode)
	}
	return err.Error()
}

// randomBytes is n bytes from the system's source of randomness.
func randomBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // Never fails since Go 1.24: a broken source ends the process.
	return b
}

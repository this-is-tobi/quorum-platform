package citrust_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"

	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
)

const (
	audience      = "https://platform.example.com"
	discoveryPath = "/.well-known/openid-configuration"
	keysPath      = "/jwks"
	localKeyID    = "local-key"
)

// defaults is a run of a workflow of example/project, every field the forge writes set.
var defaults = oidctest.CIClaims{
	Repository: "example/project", Owner: "example", Workflow: ".github/workflows/quorum.yml",
	Ref: "refs/heads/main", SHA: strings.Repeat("a", 40), Event: "push", Actor: "octocat",
	RunnerEnvironment: "github-hosted", RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
}

// recorder is the verifier's transport: it keeps every address asked, and holds a request while hold is open.
type recorder struct {
	mu   sync.Mutex
	urls []string
	hold chan struct{}
	// crash is what the next request panics with, once; nil is none.
	crash any
}

func (r *recorder) RoundTrip(request *http.Request) (*http.Response, error) {
	r.mu.Lock()
	r.urls = append(r.urls, request.URL.String())
	hold := r.hold
	r.mu.Unlock()
	if hold != nil {
		select {
		case <-hold:
		case <-request.Context().Done():
			return nil, request.Context().Err()
		}
	}
	r.mu.Lock()
	crash := r.crash
	r.crash = nil
	r.mu.Unlock()
	if crash != nil {
		panic(crash)
	}
	return http.DefaultTransport.RoundTrip(request)
}

// crashNext makes the next request that is let through panic with value, as a fault in what reads an issuer's
// answer would.
func (r *recorder) crashNext(value any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.crash = value
}

// count is the requests whose address is exactly address.
func (r *recorder) count(address string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, asked := range r.urls {
		if asked == address {
			n++
		}
	}
	return n
}

func (r *recorder) total() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.urls)
}

// block holds every request from now on, after it is recorded, until the release it returns is called.
func (r *recorder) block() (release func()) {
	hold := make(chan struct{})
	r.mu.Lock()
	r.hold = hold
	r.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(hold) }) }
}

// env is what a verifier is tried with: a clock a test moves, a record of what the verifier asked and, in most
// tests, a forge the verifier trusts.
type env struct {
	t        *testing.T
	forge    *oidctest.Provider
	server   *httptest.Server
	clock    *platformtest.Clock
	rec      *recorder
	verifier *citrust.Verifier
}

// bare is an env with no forge: the clock and the record, for a test whose issuer is its own.
func bare(t *testing.T) *env {
	t.Helper()
	return &env{t: t, clock: platformtest.NewClock(time.Now().Truncate(time.Second)), rec: &recorder{}}
}

func newEnv(t *testing.T) *env { return newEnvAt(t, 0, nil) }

// newEnvAt serves a forge on 127.0.0.1 whose issuer is the server's address, and a path that makes it exactly
// length bytes when length is not 0, and a verifier that trusts it.
func newEnvAt(t *testing.T, length int, change func(*oidctest.Options)) *env {
	t.Helper()
	e := bare(t)
	e.server = httptest.NewUnstartedServer(nil)
	issuer := "http://" + e.server.Listener.Addr().String()
	if length > 0 {
		issuer += "/" + strings.Repeat("i", length-len(issuer)-1)
	}
	options := oidctest.Options{
		ClientID: "ci-forge", ClientSecret: "ci-forge-secret", RedirectURI: "https://platform.example.com/auth/callback",
		Users:          []oidctest.User{{Subject: "unused", Name: "Unused", Email: "unused@example.com"}},
		CIRequestToken: "ci-request-token", CIDefaults: defaults,
	}
	if change != nil {
		change(&options)
	}
	var err error
	if e.forge, err = oidctest.NewProvider(issuer, options); err != nil {
		e.server.Close()
		t.Fatal(err)
	}
	e.server.Config.Handler = e.forge.Handler()
	e.server.Start()
	t.Cleanup(e.server.Close)
	e.verifier = e.trusting(issuer)
	return e
}

// trusting is a verifier of the issuers with the env's clock and record, and a client with the timeout the
// platform's has.
func (e *env) trusting(issuers ...string) *citrust.Verifier {
	return citrust.New(issuers, &http.Client{Transport: e.rec, Timeout: 10 * time.Second}, e.clock.Now)
}

func (e *env) url(path string) string { return e.forge.URL() + path }

// token is the forge's token for the claims, issued now by the env's clock and for the platform unless the
// claims say otherwise.
func (e *env) token(c oidctest.CIClaims) string {
	e.t.Helper()
	if c.IssuedAt.IsZero() {
		c.IssuedAt = e.clock.Now()
	}
	if c.Audience == "" {
		c.Audience = audience
	}
	raw, err := e.forge.CIToken(c)
	if err != nil {
		e.t.Fatal(err)
	}
	return raw
}

func (e *env) verify(c oidctest.CIClaims) (citrust.Claims, error) {
	e.t.Helper()
	return e.verifier.Verify(e.t.Context(), e.token(c), audience)
}

func reasonOf(err error) citrust.Reason {
	var refused citrust.Refused
	if errors.As(err, &refused) {
		return refused.Reason
	}
	return ""
}

func wantRefused(t *testing.T, err error, want citrust.Reason) {
	t.Helper()
	if got := reasonOf(err); got != want {
		t.Errorf("the token was refused as %q (%v), want %q", got, err, want)
	}
}

func wantUnavailable(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, citrust.ErrUnavailable) {
		t.Errorf("the answer was %v, want ErrUnavailable", err)
	}
}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// signed is a token the test signs itself: under key, with the key ID kid ("" writes none).
func signed(t *testing.T, key *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	var signingKey any = key
	if kid != "" {
		signingKey = jose.JSONWebKey{Key: key, KeyID: kid}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: signingKey}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// signedPayload is a token whose payload is exactly the bytes given, which a map of claims cannot make: json
// writes a string of a map as valid UTF-8 whatever it holds.
func signedPayload(t *testing.T, key *rsa.PrivateKey, kid string, payload []byte) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: kid}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	object, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := object.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// validClaims is what a token the platform accepts holds, written as a map so that a test changes one claim.
func validClaims(issuer string, now time.Time) map[string]any {
	return map[string]any{
		"iss": issuer, "sub": "repo:example/project:ref:refs/heads/main", "aud": audience,
		"iat": now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "jti": "jti-by-hand",
		"repository": "example/project", "repository_id": "74", "repository_owner": "example", "repository_owner_id": "65",
		"job_workflow_ref": "example/project/.github/workflows/quorum.yml@refs/heads/main",
		"workflow_ref":     "example/project/.github/workflows/quorum.yml@refs/heads/main",
		"ref":              "refs/heads/main", "sha": strings.Repeat("a", 40), "event_name": "push", "run_id": "9001", "run_attempt": "1",
	}
}

// publicKey is a key of a key set, as an issuer writes it.
func publicKey(t *testing.T, key *rsa.PrivateKey, kid, use string) json.RawMessage {
	t.Helper()
	body, err := (&jose.JSONWebKey{Key: &key.PublicKey, KeyID: kid, Use: use, Algorithm: "RS256"}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// keySet is a key set document, padded with a member no reader needs to exactly size bytes when size is not 0.
func keySet(t *testing.T, size int, keys ...json.RawMessage) []byte {
	t.Helper()
	build := func(padding string) []byte {
		body, err := json.Marshal(map[string]any{"keys": keys, "padding": padding})
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	body := build("")
	if size > len(body) {
		body = build(strings.Repeat("p", size-len(body)))
	}
	return body
}

// canned is a transport that answers from documents by address, and keeps every address asked: an issuer on
// https with no certificate and no network, so that a test sets the issuer's scheme and host as it likes.
type canned struct {
	mu        sync.Mutex
	documents map[string][]byte
	asked     []string
}

func (c *canned) RoundTrip(request *http.Request) (*http.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	address := request.URL.String()
	c.asked = append(c.asked, address)
	status, body := http.StatusOK, c.documents[address]
	if body == nil {
		status, body = http.StatusNotFound, []byte("{}")
	}
	return &http.Response{
		StatusCode: status, Status: http.StatusText(status), Header: http.Header{"Content-Type": {"application/json"}},
		Body: io.NopCloser(bytes.NewReader(body)), ContentLength: int64(len(body)), Request: request,
	}, nil
}

func (c *canned) count(address string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, asked := range c.asked {
		if asked == address {
			n++
		}
	}
	return n
}

// local is an issuer a test writes by hand, on 127.0.0.1: a key it holds, and the two documents it serves, which
// a test chooses before it starts.
type local struct {
	server *httptest.Server
	key    *rsa.PrivateKey
}

type localDocuments struct {
	// key is the issuer's key; a new 2048-bit one when nil.
	key *rsa.PrivateKey
	// discovery and keys answer with a status and a body; nil serves the honest document, whose key ID is
	// localKeyID.
	discovery func(r *http.Request) (int, []byte)
	keys      func(r *http.Request) (int, []byte)
}

func startLocal(t *testing.T, documents localDocuments) *local {
	t.Helper()
	if documents.key == nil {
		documents.key = rsaKey(t, 2048)
	}
	honestKeys := keySet(t, 0, publicKey(t, documents.key, localKeyID, "sig"))
	answer := func(w http.ResponseWriter, status int, body []byte) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(body)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+discoveryPath, func(w http.ResponseWriter, r *http.Request) {
		if documents.discovery != nil {
			status, body := documents.discovery(r)
			answer(w, status, body)
			return
		}
		answer(w, http.StatusOK, honestDiscovery(r))
	})
	mux.HandleFunc("GET "+keysPath, func(w http.ResponseWriter, r *http.Request) {
		if documents.keys != nil {
			status, body := documents.keys(r)
			answer(w, status, body)
			return
		}
		answer(w, http.StatusOK, honestKeys)
	})
	issuer := &local{server: httptest.NewServer(mux), key: documents.key}
	t.Cleanup(issuer.server.Close)
	return issuer
}

// honestDiscovery is the discovery document of the server a request reached.
func honestDiscovery(r *http.Request) []byte {
	return discoveryNaming(r, "http://"+r.Host+keysPath)
}

func discoveryNaming(r *http.Request, jwksURI string) []byte {
	body, _ := json.Marshal(map[string]string{"issuer": "http://" + r.Host, "jwks_uri": jwksURI})
	return body
}

func (l *local) url() string { return l.server.URL }

// token is a token of the issuer's own key, valid unless change makes it otherwise.
func (l *local) token(t *testing.T, now time.Time, change func(claims map[string]any)) string {
	t.Helper()
	claims := validClaims(l.url(), now)
	if change != nil {
		change(claims)
	}
	return signed(t, l.key, localKeyID, claims)
}

func TestAValidTokenGivesItsClaims(t *testing.T) {
	for name, numeric := range map[string]bool{"ids written as strings": false, "ids written as integers": true} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			c.NumericIDs, c.JTI = numeric, "jti-1"

			got, err := e.verify(c)

			if err != nil {
				t.Fatal(err)
			}
			now := e.clock.Now()
			if !got.IssuedAt.Equal(now) || !got.Expiry.Equal(now.Add(5*time.Minute)) {
				t.Errorf("issued at %v, expires %v, want %v and five minutes after it", got.IssuedAt, got.Expiry, now)
			}
			got.IssuedAt, got.Expiry = time.Time{}, time.Time{}
			want := citrust.Claims{
				Issuer: e.forge.URL(), Subject: "repo:example/project:ref:refs/heads/main", JTI: "jti-1",
				Repository: "example/project", Owner: "example", Ref: "refs/heads/main", RefType: "branch",
				SHA: strings.Repeat("a", 40), Event: "push",
				Workflow:       "example/project/.github/workflows/quorum.yml@refs/heads/main",
				JobWorkflowRef: "example/project/.github/workflows/quorum.yml@refs/heads/main",
				Actor:          "octocat", RunnerEnvironment: "github-hosted",
				RepositoryID: 74, OwnerID: 65, RunID: 9001, RunAttempt: 1,
			}
			if got != want {
				t.Errorf("the claims are\n%+v\nwant\n%+v", got, want)
			}
		})
	}
}

func TestTheOptionalClaimsMayBeAbsent(t *testing.T) {
	e := newEnv(t)
	c := defaults
	c.Omit = []string{"sub", "ref_type", "actor", "runner_environment", "nbf"}

	got, err := e.verify(c)

	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "" || got.RefType != "" || got.Actor != "" || got.RunnerEnvironment != "" {
		t.Errorf("the claims %+v hold what the token never said", got)
	}
}

func TestATokenOfAnIssuerNotTrustedIsRefusedWithNoRequest(t *testing.T) {
	trusted, other := newEnv(t), newEnv(t)

	_, err := trusted.verifier.Verify(t.Context(), other.token(defaults), audience)

	wantRefused(t, err, citrust.ReasonIssuerUnknown)
	if n := trusted.rec.total() + other.rec.total(); n != 0 {
		t.Errorf("the verifier made %d requests for a token of an issuer it does not trust, want none", n)
	}
}

func TestAWrongAudienceIsRefused(t *testing.T) {
	cases := map[string]func(*oidctest.CIClaims){
		"another audience":                 func(c *oidctest.CIClaims) { c.Audience = "https://other.example.com" },
		"two audiences, one of them right": func(c *oidctest.CIClaims) { c.Audience = "https://other.example.com " + audience },
		"the right one twice":              func(c *oidctest.CIClaims) { c.Audience = audience + " " + audience },
		"the audience's prefix":            func(c *oidctest.CIClaims) { c.Audience = audience[:len(audience)-1] },
		"the audience with more":           func(c *oidctest.CIClaims) { c.Audience = audience + "/" },
		"no audience":                      func(c *oidctest.CIClaims) { c.Omit = []string{"aud"} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			change(&c)

			_, err := e.verify(c)

			wantRefused(t, err, citrust.ReasonAudience)
		})
	}
}

// An audience the caller leaves empty is a bug, and a token whose audience is empty must not match it.
func TestAnEmptyAudienceNeverMatches(t *testing.T) {
	issuer := startLocal(t, localDocuments{})
	e := bare(t)
	raw := issuer.token(t, e.clock.Now(), func(claims map[string]any) { claims["aud"] = "" })

	_, err := e.trusting(issuer.url()).Verify(t.Context(), raw, "")

	wantRefused(t, err, citrust.ReasonAudience)
}

func TestTheTimesHoldWithinAMinutesLeeway(t *testing.T) {
	const fifteen = 15 * time.Minute
	cases := []struct {
		name   string
		change func(c *oidctest.CIClaims, now time.Time)
		want   citrust.Reason
	}{
		{"iat 50 seconds ahead", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt = now.Add(50 * time.Second) }, ""},
		{"iat 70 seconds ahead", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt = now.Add(70 * time.Second) }, citrust.ReasonNotYetValid},
		{"exp 50 seconds past", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt = now.Add(-350 * time.Second) }, ""},
		{"exp 70 seconds past", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt = now.Add(-370 * time.Second) }, citrust.ReasonExpired},
		{"iat 9 minutes ago", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt, c.Lifetime = now.Add(-9*time.Minute), fifteen }, ""},
		{"iat 10 minutes ago", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt, c.Lifetime = now.Add(-10*time.Minute), fifteen }, ""},
		{"iat 10 minutes and a second ago", func(c *oidctest.CIClaims, now time.Time) {
			c.IssuedAt, c.Lifetime = now.Add(-10*time.Minute-time.Second), fifteen
		}, citrust.ReasonStale},
		{"iat 11 minutes ago", func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt, c.Lifetime = now.Add(-11*time.Minute), fifteen }, citrust.ReasonStale},
		{"exp omitted", func(c *oidctest.CIClaims, _ time.Time) { c.Omit = []string{"exp"} }, citrust.ReasonClaimsMissing},
		{"iat omitted", func(c *oidctest.CIClaims, _ time.Time) { c.Omit = []string{"iat"} }, citrust.ReasonClaimsMissing},
		{"jti omitted", func(c *oidctest.CIClaims, _ time.Time) { c.Omit = []string{"jti"} }, citrust.ReasonClaimsMissing},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			tc.change(&c, e.clock.Now())

			_, err := e.verify(c)

			if tc.want == "" {
				if err != nil {
					t.Errorf("the token was refused: %v", err)
				}
				return
			}
			wantRefused(t, err, tc.want)
		})
	}
}

func TestAForeignSignatureIsRefused(t *testing.T) {
	e := newEnv(t)
	c := defaults
	c.ForeignKey = true

	_, err := e.verify(c)

	wantRefused(t, err, citrust.ReasonSignature)
}

func TestAPayloadChangedAfterItWasSignedIsRefused(t *testing.T) {
	e := newEnv(t)
	other := defaults
	other.Repository = "example/other"
	signedParts, otherParts := strings.Split(e.token(defaults), "."), strings.Split(e.token(other), ".")

	_, err := e.verifier.Verify(t.Context(), signedParts[0]+"."+otherParts[1]+"."+signedParts[2], audience)

	wantRefused(t, err, citrust.ReasonSignature)
}

func TestAnAlgorithmOtherThanRS256IsRefused(t *testing.T) {
	for _, algorithm := range []string{"HS256", "none"} {
		t.Run(algorithm, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			c.Algorithm = algorithm

			_, err := e.verify(c)

			wantRefused(t, err, citrust.ReasonMalformed)
			if n := e.rec.total(); n != 0 {
				t.Errorf("the verifier made %d requests for a token it cannot read, want none", n)
			}
		})
	}
}

func TestATokenThatIsNoCompactJWTIsMalformed(t *testing.T) {
	e := newEnv(t)
	valid := e.token(defaults)
	parts := strings.Split(valid, ".")
	cases := map[string]string{
		"nothing":                   "",
		"a word":                    "token",
		"two parts":                 parts[0] + "." + parts[1],
		"four parts":                valid + ".x",
		"parts that are no base64":  "!!!.!!!.!!!",
		"a payload that is no JSON": parts[0] + "." + base64.RawURLEncoding.EncodeToString([]byte("no json")) + "." + parts[2],
		"a JSON serialization":      fmt.Sprintf(`{"payload":%q,"signatures":[{"protected":%q,"signature":%q}]}`, parts[1], parts[0], parts[2]),
		"a token over its bound":    valid + strings.Repeat("x", citrust.MaxToken),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := e.verifier.Verify(t.Context(), raw, audience)

			wantRefused(t, err, citrust.ReasonMalformed)
		})
	}
	if n := e.rec.total(); n != 0 {
		t.Errorf("the verifier made %d requests for tokens it cannot read, want none", n)
	}
}

func TestATokenWithNoKeyIDIsMalformed(t *testing.T) {
	e := newEnv(t)
	raw := signed(t, rsaKey(t, 2048), "", validClaims(e.forge.URL(), e.clock.Now()))

	_, err := e.verifier.Verify(t.Context(), raw, audience)

	wantRefused(t, err, citrust.ReasonMalformed)
	if n := e.rec.total(); n != 0 {
		t.Errorf("the verifier made %d requests for a token that names no key, want none", n)
	}
}

func TestEachRequiredClaimIsRequired(t *testing.T) {
	for _, name := range []string{
		"repository", "repository_id", "repository_owner", "repository_owner_id", "job_workflow_ref", "workflow_ref",
		"ref", "sha", "event_name", "run_id", "run_attempt",
	} {
		t.Run(name+" omitted", func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			c.Omit = []string{name}

			_, err := e.verify(c)

			wantRefused(t, err, citrust.ReasonClaimsMissing)
		})
	}
	empty := map[string]func(*oidctest.CIClaims){
		"repository empty":         func(c *oidctest.CIClaims) { c.Repository = "" },
		"repository_owner empty":   func(c *oidctest.CIClaims) { c.Owner = "" },
		"ref empty":                func(c *oidctest.CIClaims) { c.Ref = "" },
		"sha empty":                func(c *oidctest.CIClaims) { c.SHA = "" },
		"event_name empty":         func(c *oidctest.CIClaims) { c.Event = "" },
		"repository_id zero":       func(c *oidctest.CIClaims) { c.RepositoryID = 0 },
		"repository_owner_id zero": func(c *oidctest.CIClaims) { c.OwnerID = 0 },
		"run_id zero":              func(c *oidctest.CIClaims) { c.RunID = 0 },
		"run_attempt zero":         func(c *oidctest.CIClaims) { c.RunAttempt = 0 },
	}
	for name, change := range empty {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			change(&c)
			c.JobWorkflowRef = "example/project/.github/workflows/quorum.yml@refs/heads/main"

			_, err := e.verify(c)

			wantRefused(t, err, citrust.ReasonClaimsMissing)
		})
	}
}

// An id is a decimal string, as GitHub writes it, or a JSON integer; anything else is no id the platform can
// compare, and a missing one is not a zero.
func TestAnIDThatIsNoDecimalIntegerIsMalformed(t *testing.T) {
	issuer := startLocal(t, localDocuments{})
	cases := []struct {
		name  string
		value any
		want  citrust.Reason
	}{
		{"letters", "abc", citrust.ReasonMalformed},
		{"a sign", "-74", citrust.ReasonMalformed},
		{"a plus", "+74", citrust.ReasonMalformed},
		{"a space inside", "7 4", citrust.ReasonMalformed},
		{"a space around", " 74", citrust.ReasonMalformed},
		{"an empty string", "", citrust.ReasonMalformed},
		{"more than an int64", "99999999999999999999", citrust.ReasonMalformed},
		{"a fraction", 74.5, citrust.ReasonMalformed},
		{"an exponent", json.RawMessage("1e2"), citrust.ReasonMalformed},
		{"a boolean", true, citrust.ReasonMalformed},
		{"a list", []int{74}, citrust.ReasonMalformed},
		{"an object", map[string]int{"id": 74}, citrust.ReasonMalformed},
		{"a negative integer", -74, citrust.ReasonMalformed},
		{"zero", 0, citrust.ReasonClaimsMissing},
		{"zero as a string", "0", citrust.ReasonClaimsMissing},
		{"null", nil, citrust.ReasonClaimsMissing},
		{"a string of digits", "74", ""},
		{"an integer", 74, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := bare(t)
			raw := issuer.token(t, e.clock.Now(), func(claims map[string]any) { claims["repository_id"] = tc.value })

			got, err := e.trusting(issuer.url()).Verify(t.Context(), raw, audience)

			if tc.want == "" {
				if err != nil || got.RepositoryID != 74 {
					t.Errorf("the id was refused or misread: %+v, %v", got, err)
				}
				return
			}
			wantRefused(t, err, tc.want)
		})
	}
}

func TestAnOversizedIssuerOrJTIIsRefusedAsMalformed(t *testing.T) {
	const prefix = "http://127.0.0.1:1/"
	t.Run("an issuer of 513 bytes is refused before any request", func(t *testing.T) {
		e := newEnv(t)
		c := defaults
		c.Issuer = prefix + strings.Repeat("i", 513-len(prefix))

		_, err := e.verify(c)

		wantRefused(t, err, citrust.ReasonMalformed)
		if n := e.rec.total(); n != 0 {
			t.Errorf("the verifier made %d requests, want none", n)
		}
	})
	t.Run("an issuer of 512 bytes that is not trusted is only unknown", func(t *testing.T) {
		e := newEnv(t)
		c := defaults
		c.Issuer = prefix + strings.Repeat("i", 512-len(prefix))

		_, err := e.verify(c)

		wantRefused(t, err, citrust.ReasonIssuerUnknown)
	})
	t.Run("an issuer of 512 bytes that is trusted verifies", func(t *testing.T) {
		e := newEnvAt(t, 512, nil)

		got, err := e.verify(defaults)

		if err != nil || len(got.Issuer) != 512 {
			t.Errorf("a token of an issuer of %d bytes: %v", len(got.Issuer), err)
		}
	})
	t.Run("a jti of 257 bytes is refused before any request", func(t *testing.T) {
		e := newEnv(t)
		c := defaults
		c.JTI = strings.Repeat("j", 257)

		_, err := e.verify(c)

		wantRefused(t, err, citrust.ReasonMalformed)
		if n := e.rec.total(); n != 0 {
			t.Errorf("the verifier made %d requests, want none", n)
		}
	})
	t.Run("a jti of 256 bytes verifies", func(t *testing.T) {
		e := newEnv(t)
		c := defaults
		c.JTI = strings.Repeat("j", 256)

		got, err := e.verify(c)

		if err != nil || got.JTI != c.JTI {
			t.Errorf("a token with a jti of 256 bytes: %v", err)
		}
	})
}

// The database stores the issuer and the token ID as text, which holds no NUL byte and nothing that is not UTF-8.
func TestAnIssuerOrJTIThatCannotBeStoredIsRefusedAsMalformed(t *testing.T) {
	const mark = "MARK"
	key := rsaKey(t, 2048)
	// invalid is a token whose payload carries the byte 0xff where the mark is.
	invalid := func(t *testing.T, claims map[string]any) string {
		t.Helper()
		body, err := json.Marshal(claims)
		if err != nil {
			t.Fatal(err)
		}
		return signedPayload(t, key, "k", bytes.Replace(body, []byte(mark), []byte{0xff}, 1))
	}
	cases := []struct {
		name  string
		token func(t *testing.T, e *env) string
	}{
		{"an iss with a NUL byte", func(t *testing.T, e *env) string {
			claims := validClaims(e.forge.URL()+"\x00", e.clock.Now())
			return signed(t, key, "k", claims)
		}},
		{"a jti with a NUL byte", func(t *testing.T, e *env) string {
			claims := validClaims(e.forge.URL(), e.clock.Now())
			claims["jti"] = "jti-\x00-1"
			return signed(t, key, "k", claims)
		}},
		{"an iss that is not UTF-8", func(t *testing.T, e *env) string {
			return invalid(t, validClaims(e.forge.URL()+mark, e.clock.Now()))
		}},
		{"a jti that is not UTF-8", func(t *testing.T, e *env) string {
			claims := validClaims(e.forge.URL(), e.clock.Now())
			claims["jti"] = "jti-" + mark
			return invalid(t, claims)
		}},
		{"a claim of another name that is not UTF-8", func(t *testing.T, e *env) string {
			claims := validClaims(e.forge.URL(), e.clock.Now())
			claims["actor"] = "octo" + mark
			return invalid(t, claims)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)

			_, err := e.verifier.Verify(t.Context(), tc.token(t, e), audience)

			wantRefused(t, err, citrust.ReasonMalformed)
			if n := e.rec.total(); n != 0 {
				t.Errorf("the verifier made %d requests, want none", n)
			}
		})
	}
}

// A NUL byte in any claim the verifier hands on is refused before a key is asked for, as in the issuer and the ID:
// PostgreSQL's text and jsonb refuse it, so a token that carried one would be a 500 at the insert, and no claim of
// a token whose signature is not yet checked is worth a request to its issuer.
func TestAClaimWithANULByteIsRefusedAsMalformedBeforeAnyRequest(t *testing.T) {
	key := rsaKey(t, 2048)
	for _, claim := range []string{
		"repository", "repository_owner", "actor", "ref", "ref_type", "workflow_ref", "job_workflow_ref", "sha", "event_name",
		"runner_environment", "sub",
	} {
		t.Run(claim, func(t *testing.T) {
			e := newEnv(t)
			claims := validClaims(e.forge.URL(), e.clock.Now())
			claims[claim] = "before\x00after"

			_, err := e.verifier.Verify(t.Context(), signed(t, key, "k", claims), audience)

			wantRefused(t, err, citrust.ReasonMalformed)
			if n := e.rec.total(); n != 0 {
				t.Errorf("the verifier made %d requests, want none", n)
			}
		})
	}
}

func TestAnUnknownKeyIDRefreshesTheKeySetAtMostOncePerMinute(t *testing.T) {
	// A key the issuer never published, as a stream of made-up kid headers would name.
	stranger := rsaKey(t, 2048)
	unknown := func(t *testing.T, e *env, i int) error {
		t.Helper()
		raw := signed(t, stranger, fmt.Sprintf("made-up-%d", i), validClaims(e.forge.URL(), e.clock.Now()))
		_, err := e.verifier.Verify(t.Context(), raw, audience)
		return err
	}
	stream := func(t *testing.T, e *env) {
		t.Helper()
		for i := range 50 {
			wantRefused(t, unknown(t, e, i), citrust.ReasonSignature)
			e.clock.Advance(time.Second)
		}
	}
	t.Run("after a first fetch", func(t *testing.T) {
		e := newEnv(t)
		if _, err := e.verify(defaults); err != nil {
			t.Fatal(err)
		}
		if d, k := e.rec.count(e.url(discoveryPath)), e.rec.count(e.url(keysPath)); d != 1 || k != 1 {
			t.Fatalf("the first token made %d discovery and %d key set requests, want 1 and 1", d, k)
		}

		stream(t, e)

		if n := e.rec.count(e.url(keysPath)); n != 2 {
			t.Errorf("50 tokens with made-up key IDs in under a minute made %d key set fetches in all, want the first and one more", n)
		}
		e.clock.Advance(11 * time.Second)
		wantRefused(t, unknown(t, e, 100), citrust.ReasonSignature)
		wantRefused(t, unknown(t, e, 101), citrust.ReasonSignature)
		if n := e.rec.count(e.url(keysPath)); n != 3 {
			t.Errorf("at 61 seconds the key set was fetched %d times in all, want one more, 3", n)
		}
		if n := e.rec.count(e.url(discoveryPath)); n != 1 {
			t.Errorf("the discovery was fetched %d times, want once: a refresh reads the key set alone", n)
		}
		if _, err := e.verify(defaults); err != nil {
			t.Errorf("a token of a key the issuer publishes was refused after the refreshes: %v", err)
		}
	})
	t.Run("from cold", func(t *testing.T) {
		e := newEnv(t)

		stream(t, e)

		if d, k := e.rec.count(e.url(discoveryPath)), e.rec.count(e.url(keysPath)); d != 1 || k != 2 {
			t.Errorf("%d discovery and %d key set fetches, want 1 and 2: the first, and one refresh", d, k)
		}
	})
}

func TestConcurrentExchangesShareOneKeyFetch(t *testing.T) {
	const callers = 20
	e := newEnv(t)
	release := e.rec.block()
	tokens := make([]string, callers)
	for i := range tokens {
		tokens[i] = e.token(defaults)
	}
	errs := make(chan error, callers)
	var group sync.WaitGroup
	for _, raw := range tokens {
		group.Go(func() {
			_, err := e.verifier.Verify(t.Context(), raw, audience)
			errs <- err
		})
	}

	// One fetch is held at the transport, and every caller waits on it.
	waitUntil(t, func() bool { return e.verifier.Waiting(e.forge.URL()) == callers })
	release()
	group.Wait()

	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("a caller was refused: %v", err)
		}
	}
	if d, k := e.rec.count(e.url(discoveryPath)), e.rec.count(e.url(keysPath)); d != 1 || k != 1 {
		t.Errorf("%d callers made %d discovery and %d key set requests, want 1 and 1", callers, d, k)
	}
}

// While a refresh waits on the issuer, a key the platform already holds is served, so that nothing waits on
// the issuer under a lock.
func TestAKnownKeyIsNotHeldUpByARefreshInFlight(t *testing.T) {
	e := newEnv(t)
	if _, err := e.verify(defaults); err != nil {
		t.Fatal(err)
	}
	release := e.rec.block()
	t.Cleanup(release)
	var refresh sync.WaitGroup
	refresh.Go(func() {
		raw := signed(t, rsaKey(t, 2048), "made-up", validClaims(e.forge.URL(), e.clock.Now()))
		_, _ = e.verifier.Verify(t.Context(), raw, audience)
	})
	waitUntil(t, func() bool { return e.rec.count(e.url(keysPath)) == 2 })

	known := make(chan error, 1)
	go func() {
		_, err := e.verify(defaults)
		known <- err
	}()

	select {
	case err := <-known:
		if err != nil {
			t.Errorf("a token of a key the platform holds was refused during a refresh: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("a token of a key the platform holds waited on a refresh of the issuer's keys")
	}
	release()
	refresh.Wait()
}

// A caller that gives up stops waiting at once, and the fetch it started goes on for the callers that stay.
func TestACallerThatLeavesDoesNotSpoilTheFetchForTheOthers(t *testing.T) {
	e := newEnv(t)
	release := e.rec.block()
	t.Cleanup(release)
	firstToken, secondToken := e.token(defaults), e.token(defaults)
	leaving, leave := context.WithCancel(t.Context())
	defer leave()
	first, second := make(chan error, 1), make(chan error, 1)
	go func() {
		_, err := e.verifier.Verify(leaving, firstToken, audience)
		first <- err
	}()
	waitUntil(t, func() bool { return e.verifier.Waiting(e.forge.URL()) == 1 })
	go func() {
		_, err := e.verifier.Verify(t.Context(), secondToken, audience)
		second <- err
	}()
	waitUntil(t, func() bool { return e.verifier.Waiting(e.forge.URL()) == 2 })

	leave()

	if err := <-first; !errors.Is(err, citrust.ErrUnavailable) {
		t.Errorf("the caller that gave up got %v, want ErrUnavailable", err)
	}
	release()
	if err := <-second; err != nil {
		t.Errorf("the caller that stayed was refused after the one that started the fetch left: %v", err)
	}
	if n := e.rec.total(); n != 2 {
		t.Errorf("%d requests in all, want the discovery and the key set once: the fetch outlives the caller that started it", n)
	}
}

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("the condition did not come true within 10 seconds")
		}
		runtime.Gosched()
	}
}

func TestAnIssuerThatDoesNotAnswerFailsClosed(t *testing.T) {
	e := newEnv(t)
	e.server.Close()

	_, err := e.verify(defaults)

	wantUnavailable(t, err)
	if n := e.rec.count(e.url(discoveryPath)); n != 1 {
		t.Fatalf("the first call asked %d times, want once", n)
	}
	e.clock.Advance(59 * time.Second)
	_, err = e.verify(defaults)
	wantUnavailable(t, err)
	if n := e.rec.total(); n != 1 {
		t.Errorf("a second call within 60 seconds made %d requests in all, want no new one", n)
	}
	e.clock.Advance(2 * time.Second)
	_, err = e.verify(defaults)
	wantUnavailable(t, err)
	if n := e.rec.total(); n != 2 {
		t.Errorf("a call at 61 seconds made %d requests in all, want one more attempt, 2", n)
	}
}

// A fetch runs in a goroutine of its own, which the server's recovery of a panic does not cover: a fault in what
// reads an issuer's answer must end that fetch as an unavailable issuer, wake everyone waiting on it, and not be
// told to the caller in the words of the panic.
func TestAPanicInAFetchIsAnUnavailableIssuerAndNotACrash(t *testing.T) {
	const callers, leak = 5, "panic-value-that-must-not-leak"
	e := newEnv(t)
	release := e.rec.block()
	t.Cleanup(release)
	e.rec.crashNext(leak)
	errs := make(chan error, callers)
	for range callers {
		raw := e.token(defaults)
		go func() {
			_, err := e.verifier.Verify(t.Context(), raw, audience)
			errs <- err
		}()
	}
	waitUntil(t, func() bool { return e.verifier.Waiting(e.forge.URL()) == callers })

	release()

	for range callers {
		select {
		case err := <-errs:
			wantUnavailable(t, err)
			if err != nil && strings.Contains(err.Error(), leak) {
				t.Errorf("the error %q holds the value of the panic", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("a caller was not woken by a fetch that panicked")
		}
	}
	if n := e.rec.total(); n != 1 {
		t.Fatalf("%d requests, want the one that panicked", n)
	}
	e.clock.Advance(59 * time.Second)
	_, err := e.verify(defaults)
	wantUnavailable(t, err)
	if n := e.rec.total(); n != 1 {
		t.Errorf("a call within 60 seconds of the failed fetch made %d requests in all, want no new one", n)
	}
	e.clock.Advance(2 * time.Second)
	if _, err := e.verify(defaults); err != nil {
		t.Errorf("the issuer answers and its token was refused at 61 seconds: %v", err)
	}
	if n := e.rec.total(); n != 3 {
		t.Errorf("%d requests in all, want the one that panicked and a discovery and a key set at 61 seconds", n)
	}
}

// An issuer that takes a request and says nothing is given up on at the fetch's own timeout, whatever the client
// the platform hands the verifier says, and nobody is left waiting on it.
func TestAnIssuerThatHoldsTheRequestIsGivenUpOnAtTheFetchTimeout(t *testing.T) {
	const callers = 5
	citrust.SetFetchTimeout(t, 250*time.Millisecond)
	e := newEnv(t)
	// The client has no timeout of its own, so that only the fetch's can end the held request.
	e.verifier = citrust.New([]string{e.forge.URL()}, &http.Client{Transport: e.rec}, e.clock.Now)
	release := e.rec.block()
	t.Cleanup(release)
	errs := make(chan error, callers)
	for range callers {
		raw := e.token(defaults)
		go func() {
			_, err := e.verifier.Verify(t.Context(), raw, audience)
			errs <- err
		}()
	}

	timedOut := 0
	for range callers {
		select {
		case err := <-errs:
			wantUnavailable(t, err)
			if errors.Is(err, context.DeadlineExceeded) {
				timedOut++
			}
		case <-time.After(10 * time.Second):
			t.Fatal("a caller was still waiting on an issuer that holds the request, long after the fetch's timeout")
		}
	}
	if timedOut == 0 {
		t.Error("no caller was told the fetch ran out of time")
	}
	if n := e.rec.total(); n != 1 {
		t.Fatalf("%d requests, want the one that was held", n)
	}

	// The fetch is over and nothing is in flight: the retry rule applies, and an answer after it is taken.
	e.clock.Advance(59 * time.Second)
	_, err := e.verify(defaults)
	wantUnavailable(t, err)
	if n := e.rec.total(); n != 1 {
		t.Errorf("a call within 60 seconds made %d requests in all, want no new one", n)
	}
	release()
	e.clock.Advance(2 * time.Second)
	if _, err := e.verify(defaults); err != nil {
		t.Errorf("the issuer answers and its token was refused at 61 seconds: %v", err)
	}
}

func TestAnIssuerThatAnswersAgainIsTrustedAgain(t *testing.T) {
	var discoveryDown, keysDown atomic.Bool
	discoveryDown.Store(true)
	key := rsaKey(t, 2048)
	keys := keySet(t, 0, publicKey(t, key, localKeyID, "sig"))
	issuer := startLocal(t, localDocuments{
		key: key,
		discovery: func(r *http.Request) (int, []byte) {
			if discoveryDown.Load() {
				return http.StatusInternalServerError, []byte("down")
			}
			return http.StatusOK, honestDiscovery(r)
		},
		keys: func(*http.Request) (int, []byte) {
			if keysDown.Load() {
				return http.StatusServiceUnavailable, []byte("down")
			}
			return http.StatusOK, keys
		},
	})
	e := bare(t)
	verifier := e.trusting(issuer.url())
	exchange := func(kid string) error {
		raw := signed(t, key, kid, validClaims(issuer.url(), e.clock.Now()))
		_, err := verifier.Verify(t.Context(), raw, audience)
		return err
	}

	wantUnavailable(t, exchange(localKeyID))
	e.clock.Advance(30 * time.Second)
	wantUnavailable(t, exchange(localKeyID))
	if n := e.rec.total(); n != 1 {
		t.Fatalf("%d requests while the issuer was down for half a minute, want the one", n)
	}

	discoveryDown.Store(false)
	e.clock.Advance(31 * time.Second)
	if err := exchange(localKeyID); err != nil {
		t.Fatalf("the issuer answers again at 61 seconds and its token was refused: %v", err)
	}

	// The key set fails on a refresh: a key already known still serves, an unknown one cannot be told.
	keysDown.Store(true)
	e.clock.Advance(2 * time.Minute)
	wantUnavailable(t, exchange("a-key-published-since"))
	requests := e.rec.total()
	if err := exchange(localKeyID); err != nil {
		t.Errorf("a key the platform already knows was refused after a failed refresh: %v", err)
	}
	wantUnavailable(t, exchange("another-key-published-since"))
	if n := e.rec.total(); n != requests {
		t.Errorf("a refresh that failed was tried again within the minute: %d requests, want %d", n, requests)
	}
	keysDown.Store(false)
	e.clock.Advance(61 * time.Second)
	wantRefused(t, exchange("a-key-the-issuer-never-published"), citrust.ReasonSignature)
}

func TestADocumentThatIsNotWhatItShouldBeIsUnavailable(t *testing.T) {
	cases := map[string]localDocuments{
		"a discovery that answers 500": {discovery: func(*http.Request) (int, []byte) { return http.StatusInternalServerError, []byte("{}") }},
		"a discovery that answers 404": {discovery: func(*http.Request) (int, []byte) { return http.StatusNotFound, []byte("{}") }},
		"a discovery that is no JSON":  {discovery: func(*http.Request) (int, []byte) { return http.StatusOK, []byte("<html>") }},
		"a discovery with no jwks_uri": {discovery: func(r *http.Request) (int, []byte) {
			return http.StatusOK, []byte(`{"issuer":"http://` + r.Host + `"}`)
		}},
		"a discovery with no issuer": {discovery: func(r *http.Request) (int, []byte) {
			return http.StatusOK, []byte(`{"jwks_uri":"http://` + r.Host + keysPath + `"}`)
		}},
		"a discovery over its bound": {discovery: func(r *http.Request) (int, []byte) {
			body := honestDiscovery(r)
			return http.StatusOK, append(body[:len(body)-1], []byte(`,"padding":"`+strings.Repeat("p", citrust.MaxDocument)+`"}`)...)
		}},
		"a key set that answers 500": {keys: func(*http.Request) (int, []byte) { return http.StatusInternalServerError, []byte("{}") }},
		"a key set that is no JSON":  {keys: func(*http.Request) (int, []byte) { return http.StatusOK, []byte("<html>") }},
		"a key set whose keys is no list": {keys: func(*http.Request) (int, []byte) {
			return http.StatusOK, []byte(`{"keys":"none"}`)
		}},
	}
	for name, documents := range cases {
		t.Run(name, func(t *testing.T) {
			issuer := startLocal(t, documents)
			e := bare(t)

			_, err := e.trusting(issuer.url()).Verify(t.Context(), issuer.token(t, e.clock.Now(), nil), audience)

			wantUnavailable(t, err)
		})
	}
}

func TestADiscoveryThatNamesAnotherIssuerIsRefused(t *testing.T) {
	e := newEnvAt(t, 0, func(o *oidctest.Options) { o.Hostile.WrongIssuerInDiscovery = true })

	_, err := e.verify(defaults)

	wantUnavailable(t, err)
	if n := e.rec.count(e.url(keysPath)); n != 0 {
		t.Errorf("the key set of a discovery that names another issuer was fetched %d times, want never", n)
	}
}

func TestAKeySetOnAnotherHostIsRefused(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	t.Cleanup(other.Close)
	cases := map[string]func(r *http.Request) string{
		"another port of the loopback": func(*http.Request) string { return other.URL + keysPath },
		"another name":                 func(*http.Request) string { return "http://keys.example.com" + keysPath },
		"another scheme":               func(r *http.Request) string { return "ftp://" + r.Host + keysPath },
		"credentials":                  func(r *http.Request) string { return "http://user:secret@" + r.Host + keysPath },
		"a relative address":           func(*http.Request) string { return keysPath },
		"no address":                   func(*http.Request) string { return "" },
	}
	for name, jwksURI := range cases {
		t.Run(name, func(t *testing.T) {
			issuer := startLocal(t, localDocuments{discovery: func(r *http.Request) (int, []byte) {
				return http.StatusOK, discoveryNaming(r, jwksURI(r))
			}})
			e := bare(t)

			_, err := e.trusting(issuer.url()).Verify(t.Context(), issuer.token(t, e.clock.Now(), nil), audience)

			wantUnavailable(t, err)
			if n := reached.Load(); n != 0 {
				t.Errorf("%d requests reached the other host, want none", n)
			}
			if n := e.rec.total(); n != 1 {
				t.Errorf("the verifier made %d requests, want the discovery alone", n)
			}
		})
	}
}

// The platform's own issuers are https, and the key set of one must be too, on the issuer's own host: a downgrade
// to http, another host or another port is refused with no request made to it. The one exception, http on a loopback
// host, is the tests' forge's alone, so it holds only for an issuer that is itself http.
func TestTheKeySetAddressOfAnIssuerOnHTTPSIsHeldToHTTPSOnItsHost(t *testing.T) {
	key := rsaKey(t, 2048)
	cases := []struct {
		name, issuer, jwksURI string
		verifies              bool
	}{
		{"https on the issuer's host", "https://ci.example.com", "https://ci.example.com/jwks", true},
		{"https on the issuer's host and port, under a path", "https://ci.example.com:8443/oidc", "https://ci.example.com:8443/oidc/jwks", true},
		{"https on a loopback address", "https://127.0.0.1:8443", "https://127.0.0.1:8443/jwks", true},
		{"http on the issuer's host", "https://ci.example.com", "http://ci.example.com/jwks", false},
		{"https on another host", "https://ci.example.com", "https://keys.example.com/jwks", false},
		{"https on another port", "https://ci.example.com", "https://ci.example.com:8443/jwks", false},
		{"http on the loopback host of an issuer on https", "https://127.0.0.1:8443", "http://127.0.0.1:8443/jwks", false},
		{"http on the host of an issuer on http that is no loopback", "http://ci.example.com", "http://ci.example.com/jwks", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			discovery, err := json.Marshal(map[string]string{"issuer": tc.issuer, "jwks_uri": tc.jwksURI})
			if err != nil {
				t.Fatal(err)
			}
			network := &canned{documents: map[string][]byte{
				tc.issuer + discoveryPath: discovery,
				tc.jwksURI:                keySet(t, 0, publicKey(t, key, localKeyID, "sig")),
			}}
			e := bare(t)
			verifier := citrust.New([]string{tc.issuer}, &http.Client{Transport: network}, e.clock.Now)
			raw := signed(t, key, localKeyID, validClaims(tc.issuer, e.clock.Now()))

			_, err = verifier.Verify(t.Context(), raw, audience)

			if tc.verifies {
				if err != nil {
					t.Errorf("the token was refused: %v", err)
				}
				return
			}
			wantUnavailable(t, err)
			if n := network.count(tc.jwksURI); n != 0 {
				t.Errorf("the key set at the address the discovery named was asked for %d times, want never", n)
			}
		})
	}
}

// A client that follows redirects, as http.DefaultClient does, is given to the verifier, which must not follow
// one: the issuer's endpoints answer where its document says.
func TestARedirectFromTheIssuerIsNotFollowed(t *testing.T) {
	var reached atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached.Add(1) }))
	t.Cleanup(other.Close)
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	t.Cleanup(redirecting.Close)
	e := bare(t)
	verifier := citrust.New([]string{redirecting.URL}, &http.Client{Transport: e.rec}, e.clock.Now)
	raw := signed(t, rsaKey(t, 2048), localKeyID, validClaims(redirecting.URL, e.clock.Now()))

	_, err := verifier.Verify(t.Context(), raw, audience)

	wantUnavailable(t, err)
	if n := reached.Load(); n != 0 {
		t.Errorf("a redirect was followed to another host %d times, want never", n)
	}
}

// oversized is a key of a key set whose modulus is bits wide: 2^(bits-1)+1, which is odd and nothing else a key
// needs, since a key set holding it is read and never used to verify. Making a prime this large would take a minute.
func oversized(t *testing.T, bits int, kid string) json.RawMessage {
	t.Helper()
	modulus := new(big.Int).Lsh(big.NewInt(1), uint(bits-1))
	modulus.SetBit(modulus, 0, 1)
	body, err := json.Marshal(map[string]string{
		"kty": "RSA", "kid": kid, "use": "sig", "alg": "RS256", "e": "AQAB",
		"n": base64.RawURLEncoding.EncodeToString(modulus.Bytes()),
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestAKeySetOverItsBoundsIsRefused(t *testing.T) {
	// The bound is 4096 bits, which go-jose holds as it reads a key and the platform's own code holds again after it: a key
	// over it never reaches the key set, whichever of the two drops it.
	copies := func(t *testing.T, key *rsa.PrivateKey, count int) []json.RawMessage {
		t.Helper()
		var all []json.RawMessage
		for i := range count {
			all = append(all, publicKey(t, key, fmt.Sprintf("k%d", i), "sig"))
		}
		return all
	}
	const unavailable citrust.Reason = "unavailable"
	small, large := rsaKey(t, 1024), rsaKey(t, 2048)
	cases := []struct {
		name string
		// key is the issuer's key, and kid the key ID its token names.
		key  *rsa.PrivateKey
		kid  string
		body func(t *testing.T, key *rsa.PrivateKey) []byte
		// want is the reason the token is refused for, "" when it verifies, or unavailable when the key set is.
		want citrust.Reason
	}{
		{"64 keys", large, "k63", func(t *testing.T, key *rsa.PrivateKey) []byte { return keySet(t, 0, copies(t, key, 64)...) }, ""},
		{"65 keys", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte { return keySet(t, 0, copies(t, key, 65)...) }, unavailable},
		{"a 1024-bit key alone", small, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, publicKey(t, key, "k0", "sig"))
		}, citrust.ReasonSignature},
		{"a key of 9216 bits alone", large, "k0", func(t *testing.T, _ *rsa.PrivateKey) []byte {
			return keySet(t, 0, oversized(t, 9216, "k0"))
		}, citrust.ReasonSignature},
		// A key that is skipped does not count among the key IDs, which a key of the same ID beside it shows.
		{"a key of 4097 bits alone", large, "k0", func(t *testing.T, _ *rsa.PrivateKey) []byte {
			return keySet(t, 0, oversized(t, 4097, "k0"))
		}, citrust.ReasonSignature},
		{"a key of 4097 bits beside one of the same ID", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, oversized(t, 4097, "k0"), publicKey(t, key, "k0", "sig"))
		}, ""},
		{"a key of 4096 bits beside one of the same ID", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, oversized(t, 4096, "k0"), publicKey(t, key, "k0", "sig"))
		}, unavailable},
		{"a key meant for encryption", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, publicKey(t, key, "k0", "enc"))
		}, citrust.ReasonSignature},
		{"a key with no use", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, publicKey(t, key, "k0", ""))
		}, ""},
		{"no key at all", large, "k0", func(t *testing.T, _ *rsa.PrivateKey) []byte { return keySet(t, 0) }, citrust.ReasonSignature},
		{"a kid listed twice", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 0, publicKey(t, key, "k0", "sig"), publicKey(t, key, "k0", "sig"))
		}, unavailable},
		{"a document of exactly 256 KiB", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, citrust.MaxDocument, publicKey(t, key, "k0", "sig"))
		}, ""},
		{"a document of 256 KiB and a byte", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, citrust.MaxDocument+1, publicKey(t, key, "k0", "sig"))
		}, unavailable},
		{"a document of 300 KiB", large, "k0", func(t *testing.T, key *rsa.PrivateKey) []byte {
			return keySet(t, 300<<10, publicKey(t, key, "k0", "sig"))
		}, unavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body(t, tc.key)
			issuer := startLocal(t, localDocuments{key: tc.key, keys: func(*http.Request) (int, []byte) { return http.StatusOK, body }})
			e := bare(t)
			raw := signed(t, tc.key, tc.kid, validClaims(issuer.url(), e.clock.Now()))

			_, err := e.trusting(issuer.url()).Verify(t.Context(), raw, audience)

			switch tc.want {
			case "":
				if err != nil {
					t.Errorf("the token was refused: %v", err)
				}
			case unavailable:
				wantUnavailable(t, err)
			default:
				wantRefused(t, err, tc.want)
			}
		})
	}

	t.Run("a small key beside a large one: the large serves, the small is skipped", func(t *testing.T) {
		body := keySet(t, 0, publicKey(t, small, "small", "sig"), publicKey(t, large, "large", "sig"))
		issuer := startLocal(t, localDocuments{keys: func(*http.Request) (int, []byte) { return http.StatusOK, body }})
		e := bare(t)
		verifier := e.trusting(issuer.url())

		_, err := verifier.Verify(t.Context(), signed(t, large, "large", validClaims(issuer.url(), e.clock.Now())), audience)
		if err != nil {
			t.Errorf("the 2048-bit key's token was refused: %v", err)
		}
		_, err = verifier.Verify(t.Context(), signed(t, small, "small", validClaims(issuer.url(), e.clock.Now())), audience)
		wantRefused(t, err, citrust.ReasonSignature)
	})
}

func TestTheDiscoveryIsKeptADay(t *testing.T) {
	e := newEnv(t)
	if _, err := e.verify(defaults); err != nil {
		t.Fatal(err)
	}

	e.clock.Advance(citrust.KeepDiscovery - time.Second)
	if _, err := e.verify(defaults); err != nil {
		t.Fatal(err)
	}
	if d, k := e.rec.count(e.url(discoveryPath)), e.rec.count(e.url(keysPath)); d != 1 || k != 1 {
		t.Errorf("a second call within a day made %d discovery and %d key set requests in all, want 1 and 1", d, k)
	}

	e.clock.Advance(2 * time.Second)
	if _, err := e.verify(defaults); err != nil {
		t.Fatal(err)
	}
	if d, k := e.rec.count(e.url(discoveryPath)), e.rec.count(e.url(keysPath)); d != 2 || k != 2 {
		t.Errorf("a call after a day made %d discovery and %d key set requests in all, want 2 and 2: it reads both again", d, k)
	}
}

func TestARefusalNeverCarriesAValueOfTheToken(t *testing.T) {
	const jti, repository = "jti-that-must-not-leak", "example/repository-that-must-not-leak"
	sha := strings.Repeat("c", 40)
	cases := map[string]func(c *oidctest.CIClaims, now time.Time){
		"a wrong audience": func(c *oidctest.CIClaims, _ time.Time) { c.Audience = "https://other.example.com" },
		"an expired token": func(c *oidctest.CIClaims, now time.Time) { c.IssuedAt = now.Add(-time.Hour) },
		"a missing claim":  func(c *oidctest.CIClaims, _ time.Time) { c.Omit = []string{"event_name"} },
		"a foreign key":    func(c *oidctest.CIClaims, _ time.Time) { c.ForeignKey = true },
		"a long jti":       func(c *oidctest.CIClaims, _ time.Time) { c.JTI = strings.Repeat("j", 300) + jti },
	}
	leaks := func(t *testing.T, err error, raw string) {
		t.Helper()
		for _, word := range append(strings.Split(raw, "."), jti, repository, sha) {
			if strings.Contains(err.Error(), word) {
				t.Errorf("the error %q holds a value of the token: %.20s...", err, word)
			}
		}
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			c := defaults
			c.JTI, c.Repository, c.SHA = jti, repository, sha
			change(&c, e.clock.Now())
			raw := e.token(c)

			_, err := e.verifier.Verify(t.Context(), raw, audience)

			if err == nil {
				t.Fatal("the token was accepted")
			}
			leaks(t, err, raw)
		})
	}
	t.Run("an issuer that does not answer", func(t *testing.T) {
		e := newEnv(t)
		e.server.Close()
		c := defaults
		c.JTI, c.Repository, c.SHA = jti, repository, sha
		raw := e.token(c)

		_, err := e.verifier.Verify(t.Context(), raw, audience)

		wantUnavailable(t, err)
		leaks(t, err, raw)
	})
}

// The client carries the platform's CA settings, so that a verifier made with none is a wiring fault to be seen at
// start, never a verifier that quietly trusts the system's roots alone.
func TestNewRefusesNoClientAtStart(t *testing.T) {
	defer func() {
		if got, _ := recover().(string); !strings.Contains(got, "HTTP client") {
			t.Errorf("New panicked with %q, want words that name the HTTP client", got)
		}
	}()

	citrust.New([]string{"https://ci.example.com"}, nil, time.Now)

	t.Error("New took a nil client")
}

func TestIssuersAreTheOnesConfigured(t *testing.T) {
	verifier := citrust.New([]string{"https://ci.example.com", "http://127.0.0.1:5556"}, http.DefaultClient, time.Now)

	got := verifier.Issuers()

	if len(got) != 2 || got[0] != "https://ci.example.com" || got[1] != "http://127.0.0.1:5556" {
		t.Errorf("the issuers are %v, want the two configured, in order", got)
	}
	got[0] = "https://changed.example.com"
	if verifier.Issuers()[0] != "https://ci.example.com" {
		t.Error("a caller changed the verifier's issuers through the list it was given")
	}
}

// Package citrust verifies the OpenID Connect ID token a CI job presents, GitHub Actions' for the first forge,
// against the keys its issuer publishes. It answers with the claims the platform matches a trust binding on, or
// with the reason the token is refused, which never holds a value of the token; and it fails closed: a token
// whose issuer's keys cannot be had is not verified, never trusted.
//
// The platform fetches from an address a setting names, never from one a token names. The token's unverified
// issuer only picks one of the configured issuers, a token naming any other is refused with no request made, and
// the key set must be on the host of the issuer's own discovery document.
//
// It does not use go-oidc: that verifier gives exp no leeway, nbf a fixed five minutes and iat nothing, and its
// remote key set fetches again on every key ID it does not know, so a stream of tokens with made-up key IDs would
// make the platform fetch the issuer's keys once for each of them. Here a key set is fetched again at most once a
// minute, and the callers that wait for a fetch share it.
package citrust

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	// Leeway is how far a token's clock may be from the platform's: a token is valid from a minute before its iat
	// and nbf, and until a minute after its exp.
	Leeway = time.Minute
	// MaxAge is how old a token's iat may be, however long the token says it lives.
	MaxAge = 10 * time.Minute
	// RefreshEvery is the least time between two fetches of an issuer's keys for a key ID it does not know, and
	// between a fetch that failed and the next try.
	RefreshEvery = time.Minute
	// KeepDiscovery is how long an issuer's discovery document, and the key set read with it, is kept.
	KeepDiscovery = 24 * time.Hour
	// MaxDocument is the most a discovery document or a key set may hold, in bytes, and MaxKeys the most keys a key
	// set may list.
	MaxDocument = 256 << 10
	MaxKeys     = 64
	// MaxToken is the longest token that is read, in bytes.
	MaxToken = 8 << 10
	// MaxIssuer and MaxJTI are the longest issuer and token ID that are read, in bytes: the bounds the database
	// holds a submit token's issuer and subject to, so that a token the verifier accepts can always be stored.
	MaxIssuer = 512
	MaxJTI    = 256

	// minRSABits is the size under which an RSA key is not trusted to verify anything, and maxRSABits the size over
	// which a key costs more to check a signature with than a token is worth. It is the size go-jose stops at as well
	// (its MaxRSAModulusBits), so that a key over it is dropped as it is read, and the bound here holds if that moves.
	minRSABits = 2048
	maxRSABits = 4096
)

// Reason is why a token is refused. It is a fixed word, never a value of the token.
type Reason string

const (
	ReasonIssuerUnknown Reason = "issuer-unknown"
	ReasonMalformed     Reason = "malformed"
	ReasonSignature     Reason = "signature"
	ReasonAudience      Reason = "audience"
	ReasonExpired       Reason = "expired"
	ReasonNotYetValid   Reason = "not-yet-valid"
	ReasonStale         Reason = "stale"
	ReasonClaimsMissing Reason = "claims-missing"
)

// Refused is the answer for a token the platform does not accept.
type Refused struct{ Reason Reason }

func (r Refused) Error() string { return "the CI token is refused: " + string(r.Reason) }

// ErrUnavailable is the answer when the token could not be judged because its issuer's keys could not be had: the
// issuer did not answer, or answered a document the platform refuses. The error wraps it with what happened, for
// a log, and never with a value of the token.
var ErrUnavailable = errors.New("the CI issuer's keys are unavailable")

// Claims are what a verified token says: the registered claims and GitHub Actions' own. Workflow is the
// workflow_ref claim as written, <owner>/<repository>/<path>@<ref>, and Ref is the ref the workflow ran on.
type Claims struct {
	Issuer, Subject, JTI, Repository, Owner, Ref, RefType, SHA, Event, Workflow, JobWorkflowRef, Actor, RunnerEnvironment string
	RepositoryID, OwnerID, RunID, RunAttempt                                                                              int64
	IssuedAt, Expiry                                                                                                      time.Time
}

// Verifier verifies the tokens of the issuers it is made for.
type Verifier struct {
	issuers []string
	keys    map[string]*issuerKeys
	clock   func() time.Time
}

// New is a verifier of the tokens of issuers, which fetches their documents with client, and reads the time from
// clock. It follows no redirect, whatever the client does: an issuer's endpoints answer where its document says.
//
// The client is the caller's to build, since it holds the CA settings the platform was configured with: New panics on
// a nil one, a wiring fault to be seen when the platform starts, never a verifier that trusts the system's roots alone.
func New(issuers []string, client *http.Client, clock func() time.Time) *Verifier {
	if client == nil {
		panic("citrust.New: the HTTP client is nil: build it with the platform's CA settings and pass it in")
	}
	own := *client
	own.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	v := &Verifier{issuers: slices.Clone(issuers), keys: make(map[string]*issuerKeys, len(issuers)), clock: clock}
	for _, issuer := range issuers {
		v.keys[issuer] = newIssuerKeys(issuer, &own, clock)
	}
	return v
}

// Issuers are the issuers the verifier trusts, in the order given.
func (v *Verifier) Issuers() []string { return slices.Clone(v.issuers) }

// githubClaims are the claims a GitHub Actions token carries that the registered ones are not.
type githubClaims struct {
	Repository        string `json:"repository"`
	RepositoryID      id     `json:"repository_id"`
	Owner             string `json:"repository_owner"`
	OwnerID           id     `json:"repository_owner_id"`
	JobWorkflowRef    string `json:"job_workflow_ref"`
	WorkflowRef       string `json:"workflow_ref"`
	Ref               string `json:"ref"`
	RefType           string `json:"ref_type"`
	SHA               string `json:"sha"`
	Event             string `json:"event_name"`
	RunID             id     `json:"run_id"`
	RunAttempt        id     `json:"run_attempt"`
	Actor             string `json:"actor"`
	RunnerEnvironment string `json:"runner_environment"`
}

// Verify judges a token for the platform's audience. The checks run in this order, and the first to fail answers:
// the token is read (its size, its form, RS256 alone, a payload that is UTF-8, an issuer of at most MaxIssuer
// bytes with no NUL in it), its unverified issuer must be one the verifier trusts, its ID must be at most MaxJTI
// bytes, no claim may hold a NUL and its header must name a key, the issuer's keys are had and the signature is checked
// with the key of that name, the registered claims are validated, and then the platform's own and GitHub's are
// required. It answers a Refused for a token it does not accept, ErrUnavailable when the issuer's keys could not
// be had, and the token's claims otherwise.
//
// The claims are kept by the database, as text or as JSON, so what the text type cannot hold is refused here as
// malformed, before any key is asked for: a NUL byte in any claim Claims carries as text, and bytes that are not
// UTF-8, which JSON text may not hold either (RFC 8259). The decoder would turn such bytes into U+FFFD, so it is
// the payload that is read, not the strings.
func (v *Verifier) Verify(ctx context.Context, raw, audience string) (Claims, error) {
	now := v.clock()
	if len(raw) > MaxToken {
		return Claims{}, Refused{ReasonMalformed}
	}
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil || len(token.Headers) != 1 || !payloadIsUTF8(raw) {
		return Claims{}, Refused{ReasonMalformed}
	}

	// What the token says before its signature is checked only picks the issuer whose keys are read, and bounds
	// what is stored of it: it is never believed.
	var unverified struct {
		Issuer string `json:"iss"`
		ID     string `json:"jti"`
	}
	var every map[string]any
	if token.UnsafeClaimsWithoutVerification(&unverified, &every) != nil || len(unverified.Issuer) > MaxIssuer || hasNUL(unverified.Issuer) {
		return Claims{}, Refused{ReasonMalformed}
	}
	keys, trusted := v.keys[unverified.Issuer]
	if !trusted {
		return Claims{}, Refused{ReasonIssuerUnknown}
	}
	kid := token.Headers[0].KeyID
	if len(unverified.ID) > MaxJTI || kid == "" || holdsNUL(every) {
		return Claims{}, Refused{ReasonMalformed}
	}
	key, err := keys.key(ctx, kid)
	if err != nil {
		return Claims{}, err
	}
	if key == nil {
		return Claims{}, Refused{ReasonSignature}
	}

	var registered jwt.Claims
	var github githubClaims
	if err := token.Claims(key, &registered, &github); err != nil {
		if errors.Is(err, jose.ErrCryptoFailure) {
			return Claims{}, Refused{ReasonSignature}
		}
		return Claims{}, Refused{ReasonMalformed}
	}
	return check(registered, github, unverified.Issuer, audience, now)
}

// payloadIsUTF8 says whether the payload of a compact token, which ParseSigned has found to have three parts of
// base64url, is valid UTF-8.
func payloadIsUTF8(raw string) bool {
	_, rest, _ := strings.Cut(raw, ".")
	encoded, _, _ := strings.Cut(rest, ".")
	payload, err := base64.RawURLEncoding.DecodeString(encoded)
	return err == nil && utf8.Valid(payload)
}

func hasNUL(text string) bool { return strings.IndexByte(text, 0) >= 0 }

// textClaims are the claims Claims carries as text, which the database stores as text or as JSON: neither holds a NUL
// byte, so a token that carried one would be a failure at the insert and not a refusal.
var textClaims = []string{
	"iss", "sub", "jti", "repository", "repository_owner", "ref", "ref_type", "sha", "event_name", "workflow_ref",
	"job_workflow_ref", "actor", "runner_environment",
}

// holdsNUL says whether any of the text claims of an unverified payload holds a NUL byte.
func holdsNUL(payload map[string]any) bool {
	for _, name := range textClaims {
		if text, isText := payload[name].(string); isText && hasNUL(text) {
			return true
		}
	}
	return false
}

// check is the claims of a token whose signature holds, or the reason they are refused.
func check(registered jwt.Claims, github githubClaims, issuer, audience string, now time.Time) (Claims, error) {
	if audience == "" {
		return Claims{}, Refused{ReasonAudience}
	}
	expected := jwt.Expected{Issuer: issuer, AnyAudience: jwt.Audience{audience}, Time: now}
	if err := registered.ValidateWithLeeway(expected, Leeway); err != nil {
		return Claims{}, Refused{reasonOf(err)}
	}
	if registered.Expiry == nil || registered.IssuedAt == nil || registered.ID == "" {
		return Claims{}, Refused{ReasonClaimsMissing}
	}
	if len(registered.Audience) != 1 {
		return Claims{}, Refused{ReasonAudience}
	}
	if issuedAt := registered.IssuedAt.Time(); now.Sub(issuedAt) > MaxAge {
		return Claims{}, Refused{ReasonStale}
	}
	if github.Repository == "" || github.Owner == "" || github.JobWorkflowRef == "" || github.WorkflowRef == "" ||
		github.Ref == "" || github.SHA == "" || github.Event == "" ||
		github.RepositoryID <= 0 || github.OwnerID <= 0 || github.RunID <= 0 || github.RunAttempt <= 0 {
		return Claims{}, Refused{ReasonClaimsMissing}
	}
	return Claims{
		Issuer: registered.Issuer, Subject: registered.Subject, JTI: registered.ID,
		Repository: github.Repository, Owner: github.Owner, Ref: github.Ref, RefType: github.RefType, SHA: github.SHA,
		Event: github.Event, Workflow: github.WorkflowRef, JobWorkflowRef: github.JobWorkflowRef,
		Actor: github.Actor, RunnerEnvironment: github.RunnerEnvironment,
		RepositoryID: int64(github.RepositoryID), OwnerID: int64(github.OwnerID),
		RunID: int64(github.RunID), RunAttempt: int64(github.RunAttempt),
		IssuedAt: registered.IssuedAt.Time(), Expiry: registered.Expiry.Time(),
	}, nil
}

// reasonOf is the reason a registered claim is refused for.
func reasonOf(err error) Reason {
	switch {
	case errors.Is(err, jwt.ErrInvalidAudience):
		return ReasonAudience
	case errors.Is(err, jwt.ErrExpired):
		return ReasonExpired
	case errors.Is(err, jwt.ErrNotValidYet), errors.Is(err, jwt.ErrIssuedInTheFuture):
		return ReasonNotYetValid
	case errors.Is(err, jwt.ErrInvalidIssuer):
		return ReasonIssuerUnknown
	default:
		return ReasonMalformed
	}
}

// id is an identifier GitHub writes as a decimal string, and may write as a JSON integer. An absent one, or a null,
// is 0, which no id is.
type id int64

var errNotAnID = errors.New("not a decimal integer")

func (i *id) UnmarshalJSON(data []byte) error {
	text := string(data)
	if text == "null" {
		*i = 0
		return nil
	}
	if strings.HasPrefix(text, `"`) {
		if err := json.Unmarshal(data, &text); err != nil {
			return errNotAnID
		}
	}
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return r < '0' || r > '9' }) {
		return errNotAnID
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return errNotAnID
	}
	*i = id(n)
	return nil
}

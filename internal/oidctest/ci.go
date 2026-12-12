package oidctest

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/subtle"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// defaultCILifetime is how long a GitHub Actions ID token lives.
const defaultCILifetime = 5 * time.Minute

// CIClaims is a token a CI forge issues to a job, as GitHub Actions writes one: what the job is, and the switches
// that make the token the platform must refuse. A zero value is the usual one: JTI random, IssuedAt now, Lifetime
// five minutes, JobWorkflowRef <Repository>/<Workflow>@<Ref>, Issuer the provider's, Algorithm RS256, and for
// Audience the repository owner's URL, which is what GitHub's endpoint answers with when none is asked for.
type CIClaims struct {
	// Repository is owner/name, Owner the account it belongs to, Workflow the path of the workflow's file
	// (.github/workflows/<file>), Ref the full ref (refs/heads/main), SHA the commit, Event the event's name,
	// Actor the person or app that started the run, and RunnerEnvironment github-hosted or self-hosted.
	Repository, Owner, Workflow, Ref, SHA, Event, Actor, RunnerEnvironment string
	// RepositoryID, OwnerID, RunID and RunAttempt are written as decimal strings, as GitHub writes them, or as
	// integers under NumericIDs.
	RepositoryID, OwnerID, RunID, RunAttempt int64
	// Audience is the token's aud: one audience, or several separated by a space, since an audience is a URL and
	// holds none. JobWorkflowRef overrides the claim the platform matches a trust binding's workflow on.
	Audience, JTI, JobWorkflowRef, Issuer string
	IssuedAt                              time.Time
	Lifetime                              time.Duration
	// Omit names claims the token does not carry: jti, exp, repository_id and so on.
	Omit []string
	// NumericIDs writes the ids as JSON integers. ForeignKey signs with a key the key set does not hold, under
	// the kid of the one it does: only the signature is wrong.
	NumericIDs, ForeignKey bool
	// Algorithm is RS256 (or empty), HS256, which signs with the PEM of the public key as the secret, the
	// confusion attack on a verifier that takes its algorithm from the token, or none, which writes an unsigned
	// token.
	Algorithm string
}

// CIToken is a token of the claims, signed by the provider's key, listed by Issued. It is the token a forge
// answers a job with, and the one a test builds by hand to change a claim the job could not.
func (p *Provider) CIToken(c CIClaims) (string, error) {
	if c.IssuedAt.IsZero() {
		c.IssuedAt = time.Now()
	}
	if c.Lifetime == 0 {
		c.Lifetime = defaultCILifetime
	}
	if c.JTI == "" {
		c.JTI = random()
	}
	if c.Issuer == "" {
		c.Issuer = p.issuer
	}
	if c.Audience == "" {
		c.Audience = "https://github.com/" + c.Owner
	}
	workflowRef := c.Repository + "/" + c.Workflow + "@" + c.Ref
	if c.JobWorkflowRef == "" {
		c.JobWorkflowRef = workflowRef
	}
	claims, err := ciClaimsMap(c, workflowRef)
	if err != nil {
		return "", err
	}
	token, err := p.signCI(c, claims)
	if err != nil {
		return "", err
	}
	p.mu.Lock()
	p.issued = append(p.issued, token)
	p.mu.Unlock()
	return token, nil
}

// Validate says whether the forge can write a token of the claims: an algorithm it signs with, and only claims
// that a token carries named to omit.
func (c CIClaims) Validate() error {
	switch c.Algorithm {
	case "", string(jose.RS256), string(jose.HS256), "none":
	default:
		return fmt.Errorf("the algorithm %q is none the forge signs with: RS256, HS256 or none", c.Algorithm)
	}
	_, err := ciClaimsMap(c, "")
	return err
}

// ciClaimsMap is the claims as the token carries them, GitHub's names, minus the ones c omits.
func ciClaimsMap(c CIClaims, workflowRef string) (map[string]any, error) {
	number := func(n int64) any {
		if c.NumericIDs {
			return n
		}
		return fmt.Sprint(n)
	}
	audiences := strings.Fields(c.Audience)
	var audience any = audiences
	if len(audiences) == 1 {
		audience = audiences[0]
	}
	refType := "branch"
	if strings.HasPrefix(c.Ref, "refs/tags/") {
		refType = "tag"
	}
	issuedAt := c.IssuedAt.Unix()
	claims := map[string]any{
		"iss": c.Issuer, "sub": "repo:" + c.Repository + ":ref:" + c.Ref, "aud": audience,
		"iat": issuedAt, "nbf": issuedAt, "exp": c.IssuedAt.Add(c.Lifetime).Unix(), "jti": c.JTI,
		"repository": c.Repository, "repository_id": number(c.RepositoryID),
		"repository_owner": c.Owner, "repository_owner_id": number(c.OwnerID),
		"job_workflow_ref": c.JobWorkflowRef, "workflow_ref": workflowRef,
		"ref": c.Ref, "ref_type": refType, "sha": c.SHA, "event_name": c.Event,
		"run_id": number(c.RunID), "run_attempt": number(c.RunAttempt),
		"actor": c.Actor, "runner_environment": c.RunnerEnvironment,
	}
	for _, name := range c.Omit {
		if _, written := claims[name]; !written {
			return nil, fmt.Errorf("%q is no claim a CI token carries, so it cannot be omitted", name)
		}
		delete(claims, name)
	}
	return claims, nil
}

// signCI writes the claims as a compact token signed as c.Algorithm says.
func (p *Provider) signCI(c CIClaims, claims map[string]any) (string, error) {
	switch c.Algorithm {
	case "", string(jose.RS256):
		signer := p.signer
		if c.ForeignKey {
			var err error
			if signer, err = p.ciForeign(); err != nil {
				return "", err
			}
		}
		return jwt.Signed(signer).Claims(claims).Serialize()
	case string(jose.HS256):
		der, err := x509.MarshalPKIXPublicKey(&p.key.PublicKey)
		if err != nil {
			return "", fmt.Errorf("oidctest: write the public key: %w", err)
		}
		secret := pemOf(der)
		signer, err := jose.NewSigner(
			jose.SigningKey{Algorithm: jose.HS256, Key: jose.JSONWebKey{Key: secret, KeyID: p.keyID}},
			(&jose.SignerOptions{}).WithType("JWT"),
		)
		if err != nil {
			return "", fmt.Errorf("oidctest: make the HS256 signer: %w", err)
		}
		return jwt.Signed(signer).Claims(claims).Serialize()
	case "none":
		header, err := json.Marshal(map[string]string{"alg": "none", "typ": "JWT", "kid": p.keyID})
		if err != nil {
			return "", err
		}
		payload, err := json.Marshal(claims)
		if err != nil {
			return "", err
		}
		encode := base64.RawURLEncoding.EncodeToString
		return encode(header) + "." + encode(payload) + ".", nil
	default:
		return "", fmt.Errorf("the algorithm %q is none the forge signs with: RS256, HS256 or none", c.Algorithm)
	}
}

// pemOf is the PEM text of a DER public key, the bytes an attacker takes as the HMAC secret of a verifier that
// reads the algorithm from the token and the key from its key set.
func pemOf(der []byte) []byte {
	body := base64.StdEncoding.EncodeToString(der)
	var out strings.Builder
	out.WriteString("-----BEGIN PUBLIC KEY-----\n")
	for chunk := range slices.Chunk([]byte(body), 64) {
		out.Write(chunk)
		out.WriteByte('\n')
	}
	out.WriteString("-----END PUBLIC KEY-----\n")
	return []byte(out.String())
}

// foreignCISigner makes the signer ForeignKey signs with: a key the key set does not hold, under the key set's kid.
func foreignCISigner(keyID string) func() (jose.Signer, error) {
	return sync.OnceValues(func() (jose.Signer, error) {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return nil, fmt.Errorf("oidctest: make the foreign signing key: %w", err)
		}
		return newSigner(key, keyID)
	})
}

// ciToken answers a job's request for its ID token, as GitHub's runner service does: the bearer is the job's
// request token, the audience a query parameter, and the answer a JSON object with the token as its value.
func (p *Provider) ciToken(w http.ResponseWriter, r *http.Request) {
	if !p.requestTokenPresented(r) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="oidctest"`)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"message": "the request token is missing or is not the forge's"})
		return
	}
	claims := p.options.CIDefaults
	claims.Audience = r.URL.Query().Get("audience")
	token, err := p.CIToken(claims)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"value": token})
}

func (p *Provider) requestTokenPresented(r *http.Request) bool {
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	return found && strings.EqualFold(scheme, "bearer") &&
		subtle.ConstantTimeCompare([]byte(token), []byte(p.options.CIRequestToken)) == 1
}

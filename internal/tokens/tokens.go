// Package tokens is the token service: a CI job proves who it is with the OpenID Connect token its forge gives it,
// and the platform exchanges that token, once, for a submit token that may upload a result to one project for ten
// minutes. The exchange is RFC 8693's, and the token it gives is opaque, kept as its hash, and ends by itself or when
// the trust binding that gave it changes.
//
// The CI's token is verified by citrust against the keys of the issuers the platform was told to trust, and held to
// the project's trust bindings by trust.Match; this package decides nothing of either, it orders them, writes what
// they allow and refuses everything else.
package tokens

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
)

const (
	// Lifetime is how long a submit token lives, from its exchange, or from the allow of the person whose device sign-in gave it.
	// It is never renewed: the CI asks for a new one.
	Lifetime = 10 * time.Minute

	// keepEnded is how long a submit token that ended is kept. A binding that is changed ends its tokens at once and
	// keeps their records, so that the CI tokens they were exchanged for cannot be exchanged again while they could
	// still verify, which is ten minutes after they were issued at most: the hour is that and a wide margin.
	keepEnded = time.Hour
)

// Answer is what a CI is given for its token, as RFC 8693 section 2.2.1 writes it.
type Answer struct {
	AccessToken     string `json:"access_token" doc:"The submit token: qps_ and 43 characters, kept by the platform as its hash. It uploads a result to the project the request named, as a bearer."`
	IssuedTokenType string `json:"issued_token_type" enum:"urn:ietf:params:oauth:token-type:access_token" doc:"Always urn:ietf:params:oauth:token-type:access_token."`
	TokenType       string `json:"token_type" enum:"Bearer" doc:"Always Bearer: the token is sent as Authorization: Bearer <access_token>."`
	ExpiresIn       int    `json:"expires_in" doc:"Seconds the token lives: 600 for a CI's token, and for a device token the seconds left of the ten that began when the person allowed the code. There is no refresh token: the CI asks for a new CI token and exchanges it again."`
}

// StoredClaims are what a submit token keeps of the CI token it was exchanged for: the job's identity, in the shape
// the API shows a run's CI claims, so that the run an upload writes copies them as they are. Neither the subject, the
// token's id nor its times are kept: they are no part of who ran the job, and the id is held in a column of its own.
type StoredClaims struct {
	Forge             string `json:"forge"`
	Host              string `json:"host"`
	Repository        string `json:"repository"`
	RepositoryID      int64  `json:"repositoryId"`
	Workflow          string `json:"workflow"`
	Ref               string `json:"ref"`
	Event             string `json:"event"`
	PullRequest       int    `json:"pullRequest,omitempty"`
	Commit            string `json:"commit"`
	RunID             int64  `json:"runId"`
	RunAttempt        int64  `json:"runAttempt"`
	Actor             string `json:"actor,omitempty"`
	RunnerEnvironment string `json:"runnerEnvironment,omitempty"`
}

// Mint makes a submit token and the hash the database keeps of it: authn's prefix and 256 random bits in unpadded
// base64url, 43 characters. The raw token is shown to the CI once and kept nowhere.
func Mint() (raw string, hash []byte, err error) {
	secret := make([]byte, authn.SubmitTokenSecretBytes)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, fmt.Errorf("making a submit token: %w", err)
	}
	raw = authn.SubmitTokenPrefix + base64.RawURLEncoding.EncodeToString(secret)
	return raw, authn.HashSubmitToken(raw), nil
}

// Sweep deletes the submit tokens that ended more than an hour before now, in the caller's transaction. A token that
// ended is never found, so this only keeps the table small, and forgets the CI tokens' ids that nothing needs now.
func Sweep(ctx context.Context, q *db.Queries, now time.Time) error {
	_, err := q.DeleteExpiredSubmitTokens(ctx, now.Add(-keepEnded))
	return err
}

// claimsOf is what a submit token stores of verified claims, and false when the claims are not ones the platform can
// store: a workflow_ref that is no <repository>/<path>@<ref>.
func claimsOf(c citrust.Claims) (StoredClaims, bool) {
	path, ok := workflowPath(c)
	if !ok {
		return StoredClaims{}, false
	}
	forge, host := trust.ForgeOf(c.Issuer)
	return StoredClaims{
		Forge: forge, Host: host, Repository: c.Repository, RepositoryID: c.RepositoryID, Workflow: path,
		Ref: c.Ref, Event: c.Event, PullRequest: pullRequestOf(c.Ref), Commit: c.SHA, RunID: c.RunID,
		RunAttempt: c.RunAttempt, Actor: c.Actor, RunnerEnvironment: c.RunnerEnvironment,
	}, true
}

// workflowPath is the workflow's file within its repository, from the workflow_ref claim, which reads
// <repository>/<path>@<ref>. A claim of another repository's, or with no path or no ref, is none.
func workflowPath(c citrust.Claims) (string, bool) {
	rest, found := strings.CutPrefix(c.Workflow, c.Repository+"/")
	if !found {
		return "", false
	}
	path, ref, found := strings.Cut(rest, "@")
	if !found || path == "" || ref == "" {
		return "", false
	}
	return path, true
}

// pullRequestOf is the number of the pull request a ref names, refs/pull/<n>/merge or refs/pull/<n>/head, and 0 for
// any other ref.
func pullRequestOf(ref string) int {
	rest, found := strings.CutPrefix(ref, "refs/pull/")
	if !found {
		return 0
	}
	number, side, found := strings.Cut(rest, "/")
	if !found || (side != "merge" && side != "head") || number == "" || strings.ContainsFunc(number, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0
	}
	n, err := strconv.Atoi(number)
	if err != nil {
		return 0
	}
	return n
}

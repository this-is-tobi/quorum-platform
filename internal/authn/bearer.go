package authn

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	// SubmitTokenPermission is the one permission a submit token holds. It is authz's runs.upload, which authn cannot
	// import, and a test of authz holds the two to the same word.
	SubmitTokenPermission routes.Permission = "runs.upload"

	codeTokenNotAccepted = "auth.token-not-accepted"
	codeTokenInvalid     = "auth.token-invalid"
)

// Scope is what a submit token holds, which no session does: one permission, over one project. A principal with a scope
// is held to it before anything else is read of them.
type Scope struct {
	Project    uuid.UUID
	Permission routes.Permission
	// TokenID is the row of the token, which a person who reads a log finds the token by without holding the token.
	TokenID uuid.UUID
	// Binding is the trust binding that issued a CI job's token, none for a person's.
	Binding uuid.UUID
	// Claims are what the CI's token said of the job, as the API shows them, which the token service kept with the
	// token and a run it submits keeps as they are.
	Claims json.RawMessage
}

func tokenNotAccepted() *problem.Problem {
	return problem.New(http.StatusUnauthorized, codeTokenNotAccepted, "This address takes a signed-in session, not a token.")
}

// TokenInvalid is the answer for any Authorization header that is no submit token that holds, and for a token that
// ended while its request was read: RFC 6750 section 3 asks the challenge of it, so that a client knows the token is the
// fault.
func TokenInvalid() *problem.Problem {
	return problem.New(http.StatusUnauthorized, codeTokenInvalid, "The submit token is unknown or has expired: exchange a new one.").
		WithHeader("WWW-Authenticate", `Bearer error="invalid_token"`)
}

// authorized says whether the request carries an Authorization header, whatever it holds. A request that does is
// authenticated by it alone, never by a cookie beside it.
func authorized(r *http.Request) bool { return len(r.Header.Values("Authorization")) > 0 }

// bearerToken is the submit token an Authorization header carries: one header, the Bearer scheme, whatever its case, and
// a token of the shape the token service makes. Anything else is none, and is refused before the database is asked.
func bearerToken(r *http.Request) (string, bool) {
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", false
	}
	scheme, token, found := strings.Cut(values[0], " ")
	if !found || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	secret, found := strings.CutPrefix(token, SubmitTokenPrefix)
	if !found {
		return "", false
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(secret)
	if err != nil || len(raw) != SubmitTokenSecretBytes {
		return "", false
	}
	return token, true
}

// resolveBearer is the principal a submit token stands for: the token is found by its hash while it lasts, and a token
// that is unknown, that ended, or that is neither a trust binding's with its claims nor a person's is refused alike. A token
// that a binding's replacement or deletion ended is one that ended, which the lookup does not find, so no check of the binding
// is made here.
//
// A person's token, which the device grant gives to the terminal that a person allowed, stands for that person: they are read
// as they are known now, and the principal holds the token's scope and their id, so that every check of what it may do reads
// their role at the time of the request, and a person who lost the role loses the token's use with it.
func (s *Sessions) resolveBearer(ctx context.Context, r *http.Request) (Principal, error) {
	raw, ok := bearerToken(r)
	if !ok {
		return Principal{}, TokenInvalid()
	}
	var row db.SubmitToken
	var person db.GetPrincipalRow
	err := s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		if row, err = q.SubmitTokenByHash(ctx, HashSubmitToken(raw)); err != nil {
			return err
		}
		if row.BindingID == nil && row.PersonID != nil {
			person, err = q.GetPrincipal(ctx, *row.PersonID)
		}
		return err
	})
	if errors.Is(err, store.ErrNoRows) {
		return Principal{}, TokenInvalid()
	}
	if err != nil {
		return Principal{}, err
	}
	// The query holds the database's clock to the token's end, and the platform's own is held to it here, as a session's
	// ends are: the token lives for the shorter of the two.
	if !s.now().Before(row.ExpiresAt) {
		return Principal{}, TokenInvalid()
	}
	scope := &Scope{Project: row.ProjectID, Permission: SubmitTokenPermission, TokenID: row.ID}
	if row.BindingID == nil {
		if row.PersonID == nil {
			return Principal{}, TokenInvalid()
		}
		return Principal{ID: person.ID, Issuer: person.Issuer, Subject: person.Subject, Name: person.Name, Email: person.Email, Scope: scope}, nil
	}
	repository := repositoryOf(row.Claims)
	if row.Issuer == nil || repository == "" {
		return Principal{}, TokenInvalid()
	}
	scope.Binding, scope.Claims = *row.BindingID, row.Claims
	return Principal{Issuer: *row.Issuer, Subject: repository, Name: "CI of " + repository, Scope: scope}, nil
}

// repositoryOf is the repository a submit token's claims name, empty for claims that name none.
func repositoryOf(claims []byte) string {
	var named struct {
		Repository string `json:"repository"`
	}
	if json.Unmarshal(claims, &named) != nil {
		return ""
	}
	return named.Repository
}

package tokens

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/citrust"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/trust"
)

const (
	// maxForm is the most a token request may hold, in bytes: a CI token is at most 8 KiB, and the rest of the form is
	// a few hundred bytes. The platform reads one byte more, to tell a body that is the cap from one that is over it.
	maxForm = 16 << 10

	formType        = "application/x-www-form-urlencoded"
	grantExchange   = "urn:ietf:params:oauth:grant-type:token-exchange"
	tokenTypeID     = "urn:ietf:params:oauth:token-type:id_token"
	tokenTypeAccess = "urn:ietf:params:oauth:token-type:access_token"

	// formReadTimeout is how long the form may take to arrive: a few hundred bytes from a runner.
	formReadTimeout = 10 * time.Second

	// replayKey is the constraint a CI token's id is held to once, which a second exchange of the token breaks.
	replayKey = "submit_tokens_replay_key"
)

// slugShape is the shape of a project's slug, which the project's own routes hold it to when they add one. It is a copy
// of the pattern of projects' own, which a struct tag cannot share, and a test holds the two to the same slugs.
var slugShape = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]{0,62}[a-z0-9])?$`)

// Deps is what the token service is given: the database, the verifier of the CI's tokens, the platform's own address,
// which is the audience of a token and the origin of the project it names, the limit per source, a clock, and a log.
// FormTimeout is how long the form may take to arrive, 10 seconds when it is left out.
type Deps struct {
	Store       *store.Store
	Verifier    *citrust.Verifier
	PublicURL   string
	Limiter     *api.SourceLimiter
	Clock       func() time.Time
	Log         *slog.Logger
	FormTimeout time.Duration
}

type service struct{ Deps }

type exchangeInput struct {
	RawBody []byte `contentType:"application/x-www-form-urlencoded"`
}

type exchangeOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store, as RFC 6749 section 5.1 asks of an answer that holds a token."`
	Pragma       string `header:"Pragma" doc:"no-cache, as RFC 6749 section 5.1 asks."`
	Body         Answer
}

// Register adds the token service's one route, POST /v1/token: public, since the CI's token is what proves who is
// asking, and bounded before anything is read by the limit per source and the size of the form.
func Register(a huma.API, reg *routes.Registry, d Deps) {
	if d.Verifier == nil || d.Limiter == nil {
		panic("tokens.Register: the token service needs a verifier of the CI's tokens and a limit per source")
	}
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	if d.FormTimeout <= 0 {
		d.FormTimeout = formReadTimeout
	}
	s := &service{d}
	schemas := a.OpenAPI().Components.Schemas
	failure := func(description, retryAfter string) *huma.Response {
		response := &huma.Response{
			Description: description,
			Content:     map[string]*huma.MediaType{"application/problem+json": {Schema: schemas.Schema(reflect.TypeFor[problem.Problem](), true, "")}},
		}
		if retryAfter != "" {
			response.Headers = map[string]*huma.Param{"Retry-After": {Description: retryAfter, Schema: &huma.Schema{Type: "integer"}}}
		}
		return response
	}
	requestBody := &huma.RequestBody{Description: "The token exchange of RFC 8693, as a form: each parameter once, at most 16 KiB in all."}
	api.Register(a, reg, huma.Operation{
		OperationID: "exchange-token",
		Method:      http.MethodPost,
		Path:        "/v1/token",
		Summary:     "Exchange a CI's token for a submit token",
		Description: "RFC 8693's token exchange, for a CI job that holds the OpenID Connect token its forge gave it: the token is verified " +
			"against the keys of the issuer, held to a trust binding of the project that `resource` names, and, once, exchanged for a " +
			"submit token that uploads a result to that project for ten minutes, with no refresh token. The request carries X-Quorum-Platform: 1, " +
			"as every request that changes something does. Every refusal is a problem with RFC 6749's `error` and `error_description`, 400 for a " +
			"request or a token the platform does not accept, 429 for a source over its limit and 503 when the token's issuer did not answer: " +
			"a project that does not exist and a binding that refuses are answered alike, so that the service tells nobody which projects exist.",
		Tags:            []string{"tokens"},
		DefaultStatus:   http.StatusOK,
		MaxBodyBytes:    maxForm + 1,
		BodyReadTimeout: d.FormTimeout,
		Middlewares:     huma.Middlewares{s.gate},
		// The form is read as bytes and parsed by the service, which holds it to RFC 6749's rules in its own words: Huma
		// would refuse what it does not take in its own.
		SkipValidateBody: true,
		RequestBody:      requestBody,
		Responses: map[string]*huma.Response{
			"400":     failure("The request or the CI's token is not accepted: token.invalid-request, token.unsupported-grant, token.audience, token.untrusted-issuer, token.invalid, token.stale, token.replayed, token.event-refused or token.no-binding.", ""),
			"429":     failure("The source has sent more requests than it may: request.throttled.", "Whole seconds until the source may try again."),
			"503":     failure("The CI token's issuer did not answer, so the token cannot be verified: token.issuer-unavailable.", "30: the seconds to wait before trying again."),
			"default": failure("Any other problem: request.cross-site, request.wrong-host, request.timeout, request.abandoned or internal.", ""),
		},
	}, routes.Public, s.exchange)
	// Huma describes a raw body as bytes. This one is a form of five parameters, and an empty body is the platform's own
	// refusal, token.invalid-request, and not Huma's.
	requestBody.Required = false
	requestBody.Content[formType] = &huma.MediaType{Schema: formSchema()}
}

// formSchema describes the form by hand: Huma reads the body as bytes and the service parses it.
func formSchema() *huma.Schema {
	maxToken := citrust.MaxToken
	return &huma.Schema{
		Type:     "object",
		Required: []string{"grant_type", "subject_token", "subject_token_type", "audience", "resource"},
		Properties: map[string]*huma.Schema{
			"grant_type":         {Type: "string", Enum: []any{grantExchange}, Description: "Always the token exchange: any other grant is 400 token.unsupported-grant."},
			"subject_token":      {Type: "string", MaxLength: &maxToken, Description: "The OpenID Connect token the CI's forge gave the job, at most 8 KiB."},
			"subject_token_type": {Type: "string", Enum: []any{tokenTypeID}, Description: "Always an ID token."},
			"audience":           {Type: "string", Description: "The platform's public URL exactly, with no trailing slash: the audience the token was asked for."},
			"resource":           {Type: "string", Description: "The project to submit to, <public URL>/v1/projects/<slug>."},
		},
	}
}

// gate is what runs before the form is read: it says the answer is never cached, lets a source through only within its
// limit, and reads the form under its cap, so that a source over its limit costs no body and a body over the cap is
// the service's own 400 and not Huma's 413.
func (s *service) gate(ctx huma.Context, next func(huma.Context)) {
	r, w := humago.Unwrap(ctx)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if ok, wait := s.Limiter.Allow(r); !ok {
		problem.Write(w, api.Throttled(wait).WithHeader("Retry-After", strconv.Itoa(int(wait/time.Second))))
		return
	}
	body, refusal := s.readForm(ctx, r, w)
	if refusal != nil {
		s.record(r.Context(), &attempt{}, refusal)
		problem.Write(w, refusal)
		return
	}
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	next(ctx)
}

// readForm is the request's body, once it is known to be a form that is not over the cap. A body that is over it, or
// that cannot be read, is the service's own 400. One that did not arrive in time is 408 request.timeout and one whose
// client went away is 499 request.abandoned, as on every route that reads its body. A deadline that cannot be set is a
// limit that cannot be held, so the request is refused as a failure of the platform's and not read without it.
func (s *service) readForm(ctx huma.Context, r *http.Request, w http.ResponseWriter) ([]byte, *problem.Problem) {
	if media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || media != formType {
		return nil, invalidRequest()
	}
	if err := ctx.SetReadDeadline(time.Now().Add(s.FormTimeout)); err != nil {
		return nil, obs.InternalError(r.Context(), fmt.Errorf("the form's read deadline cannot be set: %w", err))
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxForm))
	switch {
	case err == nil:
		return body, nil
	case errors.Is(err, os.ErrDeadlineExceeded):
		return nil, api.RequestTimeout(s.FormTimeout)
	case r.Context().Err() != nil:
		return nil, obs.Failure(r.Context(), r.Context().Err())
	}
	return nil, invalidRequest()
}

// attempt is what an exchange learned as it went, for the line the log keeps of it.
type attempt struct {
	// project is the slug the form's resource named, once it is read.
	project string
	// claims are the token's, once they verified.
	claims *citrust.Claims
	// reason is which claim failed, in the words of Decision 8, and issuerHost the host of the trusted issuer a refused
	// token names, and cause what an unavailable issuer left: what the platform met.
	reason, issuerHost string
	cause              error
}

func (s *service) exchange(ctx context.Context, in *exchangeInput) (*exchangeOutput, error) {
	var a attempt
	answer, err := s.exchangeToken(ctx, in.RawBody, &a)
	s.record(ctx, &a, err)
	if err != nil {
		return nil, err
	}
	return &exchangeOutput{CacheControl: "no-store", Pragma: "no-cache", Body: answer}, nil
}

// form is the five parameters of a token exchange.
type form struct{ grantType, subjectToken, subjectTokenType, audience, resource string }

// parseForm reads the body as the form RFC 6749 section 3.2 describes: each parameter at most once, and any it does
// not know ignored.
func parseForm(body []byte) (form, bool) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return form{}, false
	}
	for _, held := range values {
		if len(held) != 1 {
			return form{}, false
		}
	}
	return form{
		grantType: values.Get("grant_type"), subjectToken: values.Get("subject_token"),
		subjectTokenType: values.Get("subject_token_type"), audience: values.Get("audience"), resource: values.Get("resource"),
	}, true
}

// projectOf is the slug of the project a resource names, which is <public URL>/v1/projects/<slug> exactly.
func (s *service) projectOf(resource string) (string, bool) {
	slug, found := strings.CutPrefix(resource, s.PublicURL+"/v1/projects/")
	return slug, found && slugShape.MatchString(slug)
}

// errNoBinding is what the transaction says when no binding of the project accepts the token, whether the project
// exists or not.
var errNoBinding = errors.New("no binding accepts the token")

// exchangeToken runs the checks in their order: the form, then the CI's token, then the project's bindings, then the
// token it gives. The first to fail answers, and nothing is written before the last.
func (s *service) exchangeToken(ctx context.Context, body []byte, a *attempt) (Answer, error) {
	f, ok := parseForm(body)
	switch {
	case !ok || f.grantType == "":
		return Answer{}, invalidRequest()
	case f.grantType != grantExchange:
		return Answer{}, unsupportedGrant()
	case f.subjectToken == "" || f.subjectTokenType != tokenTypeID || f.audience == "":
		return Answer{}, invalidRequest()
	case f.audience != s.PublicURL:
		return Answer{}, wrongAudience()
	}
	slug, ok := s.projectOf(f.resource)
	if !ok {
		return Answer{}, invalidRequest()
	}
	a.project = slug

	claims, err := s.Verifier.Verify(ctx, f.subjectToken, s.PublicURL)
	if err != nil {
		return Answer{}, s.unverified(f.subjectToken, a, err)
	}
	a.claims = &claims
	if claims.Event == trust.EventPullRequestTarget {
		a.reason = "event"
		return Answer{}, eventRefused()
	}
	stored, ok := claimsOf(claims)
	if !ok {
		a.reason = string(citrust.ReasonMalformed)
		return Answer{}, invalidToken()
	}
	kept, err := json.Marshal(stored)
	if err != nil {
		return Answer{}, err
	}
	raw, hash, err := Mint()
	if err != nil {
		return Answer{}, err
	}

	expires := store.Timestamp(s.Clock().Add(Lifetime))
	err = s.Store.WithOrg(ctx, func(q *db.Queries) error {
		project, err := q.ProjectIDBySlug(ctx, slug)
		if errors.Is(err, store.ErrNoRows) {
			return errNoBinding
		}
		if err != nil {
			return err
		}
		// A token no binding accepts is refused on the bindings as they stand, with no lock: whoever holds a token of an
		// issuer reaches this far, and none of them waits on an upload's hold of the project's row or keeps a connection
		// of the pool for it.
		if _, err := acceptingBinding(ctx, q, project, claims); err != nil {
			return err
		}
		// A token a binding accepts takes the project's row for share, which a binding being changed holds, so the change
		// is waited for and its result is the one read again: a binding that was narrowed never gives a token that
		// outlives the change. The row is also what an archive holds. The token is issued for an archived project all the
		// same, and the upload refuses it, as it refuses any, so the state is not read.
		if _, err := archive.IsArchived(ctx, q, project); err != nil {
			return err
		}
		binding, err := acceptingBinding(ctx, q, project, claims)
		if err != nil {
			return err
		}
		_, err = q.InsertSubmitToken(ctx, db.InsertSubmitTokenParams{
			ProjectID: project, TokenHash: hash, BindingID: &binding, Issuer: &claims.Issuer, SubjectID: &claims.JTI,
			Claims: kept, ExpiresAt: expires,
		})
		return err
	})
	switch {
	case errors.Is(err, errNoBinding):
		a.reason = "binding"
		return Answer{}, noBinding()
	case store.IsUniqueViolation(err, replayKey):
		a.reason = "replayed"
		return Answer{}, replayedToken()
	case err != nil:
		return Answer{}, err
	}
	return Answer{AccessToken: raw, IssuedTokenType: tokenTypeAccess, TokenType: "Bearer", ExpiresIn: int(Lifetime / time.Second)}, nil
}

// acceptingBinding is the id of the first binding of the project, for the token's issuer, that accepts the token's
// claims, and errNoBinding when none does.
func acceptingBinding(ctx context.Context, q *db.Queries, project uuid.UUID, claims citrust.Claims) (uuid.UUID, error) {
	rows, err := q.TrustBindingsOfIssuer(ctx, db.TrustBindingsOfIssuerParams{ProjectID: project, Issuer: claims.Issuer})
	if err != nil {
		return uuid.Nil, err
	}
	index := slices.IndexFunc(rows, func(row db.TrustBinding) bool { return trust.Match(trust.BindingOf(row), claims) })
	if index < 0 {
		return uuid.Nil, errNoBinding
	}
	return rows[index].ID, nil
}

// unverified is the answer for a token the verifier did not accept: 503 when its issuer's keys could not be had, and
// else the problem of the reason it gave, which the log names in the words of Decision 8. The host of the issuer the
// token names goes to the log with either, when the platform trusts that issuer: with two or more, it says whose tokens
// fail.
func (s *service) unverified(subject string, a *attempt, err error) error {
	a.issuerHost = s.configuredHost(subject)
	var refused citrust.Refused
	switch {
	case errors.Is(err, citrust.ErrUnavailable):
		a.cause = err
		return issuerUnavailable()
	case !errors.As(err, &refused):
		return err
	}
	a.reason = string(refused.Reason)
	switch refused.Reason {
	case citrust.ReasonIssuerUnknown:
		return untrustedIssuer()
	case citrust.ReasonStale:
		return staleToken()
	default:
		return invalidToken()
	}
}

// configuredHost is the host of the issuer a token names, when the platform trusts it, and nothing otherwise: an issuer
// the platform does not trust is the token's word, which no line of the log repeats.
func (s *service) configuredHost(subject string) string {
	token, err := jwt.ParseSigned(subject, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		return ""
	}
	var unverified struct {
		Issuer string `json:"iss"`
	}
	if token.UnsafeClaimsWithoutVerification(&unverified) != nil || !slices.Contains(s.Verifier.Issuers(), unverified.Issuer) {
		return ""
	}
	return hostOf(unverified.Issuer)
}

func hostOf(issuer string) string {
	parsed, err := url.Parse(issuer)
	if err != nil {
		return ""
	}
	return parsed.Host
}

// record writes the one line an exchange leaves in the log: what it came to, and what a person who fixes a workflow
// needs to know of why, which the answer withholds for a binding that refuses. Never the CI's token, the submit
// token, a hash of either or the token's subject.
func (s *service) record(ctx context.Context, a *attempt, err error) {
	outcome := "issued"
	var refused *problem.Problem
	switch {
	case errors.As(err, &refused):
		outcome = refused.Code
	case err != nil:
		outcome = "internal"
	}
	fields := []any{"outcome", outcome, "id", obs.RequestID(ctx)}
	if a.claims != nil {
		fields = append(fields,
			"issuer_host", hostOf(a.claims.Issuer), "repository", a.claims.Repository, "repository_id", a.claims.RepositoryID,
			"event", a.claims.Event, "ref", a.claims.Ref, "run_id", a.claims.RunID)
	}
	if a.issuerHost != "" {
		fields = append(fields, "issuer_host", a.issuerHost)
	}
	if a.project != "" {
		fields = append(fields, "project", a.project)
	}
	if a.reason != "" {
		fields = append(fields, "reason", a.reason)
	}
	if a.cause != nil {
		fields = append(fields, "cause", a.cause.Error())
	}
	s.Log.InfoContext(ctx, "token exchange", fields...)
}

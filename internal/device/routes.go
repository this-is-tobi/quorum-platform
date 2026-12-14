package device

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/tokens"
)

const (
	// maxStartForm is the most the start of a sign-in may send, in bytes: two parameters of a few dozen characters.
	maxStartForm = 4 << 10

	// formReadTimeout is how long the form may take to arrive.
	formReadTimeout = 10 * time.Second

	formType = "application/x-www-form-urlencoded"

	// userCodeDraws is how many user codes the start draws before it gives up: the one a project already holds waiting is
	// drawn again, and with twenty to the eighth codes and a few sign-ins that wait at a time, a second draw is a rarity.
	userCodeDraws = 3

	// unknownCode is the problem a code is wrong by, which the count of a person's wrong codes keeps.
	unknownCode = "device.unknown-code"
)

// Deps is what the device sign-in is given: the database, the platform's own address, which the resource of a sign-in is
// written against and the page that allows it is under, the limit per source that the token service shares, a clock and a log.
type Deps struct {
	Store     *store.Store
	PublicURL string
	Limiter   *api.SourceLimiter
	Clock     func() time.Time
	Log       *slog.Logger
}

type service struct {
	Deps
	wrong *wrongCodes
}

// Started is what the start of a sign-in answers, as RFC 8628 section 3.2 writes it, with no verification_uri_complete: the
// person types the code, so that a link that carries it cannot be phished.
type Started struct {
	DeviceCode      string `json:"device_code" doc:"What the terminal polls the token service with: 32 random bytes in 43 characters of base64url, secret to the terminal."`
	UserCode        string `json:"user_code" doc:"What the person types on the project's page: eight letters of BCDFGHJKLMNPQRSTVWXZ, in two groups of four."`
	VerificationURI string `json:"verification_uri" doc:"The page of the project where the person types the code: the platform's address, then /projects/<slug>/device."`
	ExpiresIn       int    `json:"expires_in" doc:"Seconds the sign-in waits for a person: 600."`
	Interval        int    `json:"interval" doc:"Seconds the terminal waits between two polls: 5."`
}

// DeviceDecision is a person's choice for a code they typed on the project's page. The API's document holds a Decision
// already, a finding's, and names no two schemas alike.
type DeviceDecision struct {
	UserCode string `json:"userCode" minLength:"1" maxLength:"64" doc:"The code as the person typed it: upper or lower case, with or without the dash or a space between the groups."`
	Decision string `json:"decision" enum:"allow,deny" doc:"allow gives the terminal that began the sign-in a submit token of the person's, for ten minutes and for this project; deny refuses it."`
}

// Decided is what a decision answers: what the sign-in is now, and until when the terminal that waits may take what was allowed.
type Decided struct {
	Decision  string    `json:"decision" enum:"allowed,denied" doc:"What the sign-in is now."`
	ExpiresAt time.Time `json:"expiresAt" doc:"When the sign-in ends, ten minutes after the terminal began it: a token that was allowed and is not taken by then is never given."`
}

type startInput struct {
	RawBody []byte `contentType:"application/x-www-form-urlencoded"`
}

type startOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer holds the device code."`
	Pragma       string `header:"Pragma" doc:"no-cache."`
	Body         Started
}

type decideInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    DeviceDecision
}

type decideOutput struct{ Body Decided }

// Register adds the two routes of the device sign-in: the terminal's start, which is public, and the person's decision,
// which needs runs.upload on the project, the permission of the token the decision gives.
func Register(a huma.API, reg *routes.Registry, d Deps) {
	if d.Limiter == nil {
		panic("device.Register: the device sign-in needs the limit per source that the token service shares")
	}
	if d.Clock == nil {
		d.Clock = time.Now
	}
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	s := &service{Deps: d, wrong: newWrongCodes()}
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
	gate := tokens.Gate{Limiter: d.Limiter, Timeout: formReadTimeout, Limit: maxStartForm, Malformed: invalidStart}
	requestBody := &huma.RequestBody{Description: "The start of RFC 8628's device sign-in, as a form: each parameter once, at most 4 KiB in all."}
	api.Register(a, reg, huma.Operation{
		OperationID: "start-device-sign-in",
		Method:      http.MethodPost,
		Path:        "/auth/device",
		Summary:     "Begin a sign-in from a terminal",
		Description: "RFC 8628's device authorization request, for quorum-runner (`client_id=quorum-runner`) on a machine with no browser: " +
			"`resource` names the project, <public URL>/v1/projects/<slug>. The answer is a device code, which the terminal keeps, and a " +
			"user code of eight letters, which it shows with the address of the project's page: a person signed in at the platform types " +
			"the code there and allows it, within ten minutes. The terminal polls POST /v1/token with the device code, no faster than the " +
			"interval, for the submit token of the person who allowed it. There is no verification_uri_complete: the person types the code, " +
			"so that a link that carries it cannot be phished. The request carries X-Quorum-Platform: 1, as every request that changes " +
			"something does, and shares the limit per source of the token service. A client other than quorum-runner, and a resource that " +
			"is no project of this platform, are 400 token.invalid-request.",
		Tags:            []string{"tokens"},
		DefaultStatus:   http.StatusOK,
		MaxBodyBytes:    maxStartForm + 1,
		BodyReadTimeout: formReadTimeout,
		Middlewares:     huma.Middlewares{gate.Middleware},
		// The form is read as bytes and parsed here, which holds it to RFC 6749's rules in its own words.
		SkipValidateBody: true,
		RequestBody:      requestBody,
		Responses: map[string]*huma.Response{
			"400":     failure("The request is not accepted: token.invalid-request.", ""),
			"429":     failure("The source has sent more requests than it may: request.throttled.", "Whole seconds until the source may try again."),
			"default": failure("Any other problem: request.cross-site, request.wrong-host, request.timeout, request.abandoned or internal.", ""),
		},
	}, routes.Public, s.start)
	requestBody.Required = false
	requestBody.Content[formType] = &huma.MediaType{Schema: startSchema()}

	api.Register(a, reg, huma.Operation{
		OperationID: "decide-device-sign-in",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/device-sign-ins",
		Summary:     "Allow or deny the sign-in of a terminal, by the code it shows",
		Description: "A person who may upload to the project (`runs.upload`) types the code a terminal shows and chooses allow or deny. " +
			"Allowed, the terminal that began the sign-in is given, once, a submit token for this project that is the person's: it uploads " +
			"as them for ten minutes while their role holds runs.upload, and it takes no other permission. A code that no sign-in of this " +
			"project waits under, because it is wrong, was decided already or ended, is 404 device.unknown-code. A person's fifth wrong code in " +
			"ten minutes is the last the platform reads: the next, whatever it is, is 429 request.throttled until the oldest is ten minutes " +
			"old. The count is of the person, not their session, and of the server that read it. An archived project allows none: " +
			"409 project.archived.",
		Tags: []string{"projects"},
		Responses: map[string]*huma.Response{
			"default": failure("Any problem: authz.denied, project.not-found, device.unknown-code, project.archived, request.throttled or request.invalid.", ""),
		},
	}, authz.RunsUpload, s.decide)
}

// startSchema describes the start's form by hand: Huma reads the body as bytes and the service parses it.
func startSchema() *huma.Schema {
	return &huma.Schema{
		Type:     "object",
		Required: []string{"client_id", "resource"},
		Properties: map[string]*huma.Schema{
			"client_id": {Type: "string", Enum: []any{tokens.DeviceClientID}, Description: "Always the platform's own runner."},
			"resource":  {Type: "string", Description: "The project to submit to, <public URL>/v1/projects/<slug>."},
		},
	}
}

// invalidStart is the one refusal of the start, whatever is wrong with the form or the resource, since the person who fixes
// it is a developer of a terminal's program and the title says what the form takes.
func invalidStart() *problem.Problem {
	return tokens.OAuthProblem(http.StatusBadRequest, "token.invalid-request", "invalid_request", "The device sign-in request is malformed: it needs client_id quorum-runner and the resource of a project of this platform, each once, as RFC 8628 writes them.")
}

func unknownCodeProblem() *problem.Problem {
	return problem.New(http.StatusNotFound, unknownCode, "No sign-in waits for this code at this project: check the code on your terminal, or start again.")
}

func projectNotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "project.not-found", "No such project.")
}

// tooManyWrongCodes is the answer for a person who typed MaxWrongCodes wrong codes in ten minutes, with the time that the
// oldest of them has left.
func tooManyWrongCodes(wait time.Duration) *problem.Problem {
	seconds := max(1, int(math.Ceil(wait.Seconds())))
	p := problem.New(http.StatusTooManyRequests, "request.throttled", "Too many wrong codes: try again after the time Retry-After gives.").
		WithHeader("Retry-After", strconv.Itoa(seconds))
	p.Detail = fmt.Sprintf("Try again in %d seconds.", seconds)
	return p
}

// start begins a sign-in: the form is read, the project it names must exist, and the two codes are drawn and kept as their
// hashes. A user code that a sign-in of the project that waits holds already is drawn again.
func (s *service) start(ctx context.Context, in *startInput) (*startOutput, error) {
	slug, err := s.slugOf(in.RawBody)
	if err != nil {
		return nil, err
	}
	deviceCode, deviceHash, err := tokens.MintDeviceCode()
	if err != nil {
		return nil, err
	}
	now := store.Timestamp(s.Clock())
	for range userCodeDraws {
		display, normalized, err := NewUserCode()
		if err != nil {
			return nil, err
		}
		var stored bool
		err = s.Store.WithOrg(ctx, func(q *db.Queries) error {
			project, err := q.ProjectIDBySlug(ctx, slug)
			if errors.Is(err, store.ErrNoRows) {
				return invalidStart()
			}
			if err != nil {
				return err
			}
			_, err = q.InsertDeviceLogin(ctx, db.InsertDeviceLoginParams{
				ProjectID: project, DeviceHash: deviceHash, UserHash: hashOf(normalized), CreatedAt: now, ExpiresAt: now.Add(CodeLifetime),
			})
			stored = err == nil
			if errors.Is(err, store.ErrNoRows) {
				return nil
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		if !stored {
			continue
		}
		uri, err := VerificationURI(s.PublicURL, slug)
		if err != nil {
			return nil, err
		}
		s.Log.InfoContext(ctx, "device sign-in started", "project", slug, "id", obs.RequestID(ctx))
		return &startOutput{
			CacheControl: "no-store", Pragma: "no-cache",
			Body: Started{
				DeviceCode: deviceCode, UserCode: display, VerificationURI: uri, ExpiresIn: int(CodeLifetime / time.Second), Interval: Interval,
			},
		}, nil
	}
	return nil, fmt.Errorf("no user code was free in %d draws", userCodeDraws)
}

// slugOf is the slug the start's form names: the client is quorum-runner and the resource a project's, each once.
func (s *service) slugOf(body []byte) (string, error) {
	values, err := url.ParseQuery(string(body))
	if err != nil {
		return "", invalidStart()
	}
	for _, held := range values {
		if len(held) != 1 {
			return "", invalidStart()
		}
	}
	slug, ok := tokens.ProjectOf(s.PublicURL, values.Get("resource"))
	if !ok || values.Get("client_id") != tokens.DeviceClientID {
		return "", invalidStart()
	}
	return slug, nil
}

// decide is a person's choice for a code: the code is looked for among the sign-ins of the project that wait, and the first
// choice is the only one. A try is counted against the person before the code is read, and given back unless the code was
// wrong, so that a burst of tries reads no more than five and a right code, or a request that names no code, costs nothing.
func (s *service) decide(ctx context.Context, in *decideInput) (*decideOutput, error) {
	person, err := authn.Require(ctx)
	if err != nil {
		return nil, err
	}
	now := store.Timestamp(s.Clock())
	ok, wait := s.wrong.try(person.ID, now)
	if !ok {
		s.Log.WarnContext(ctx, "wrong codes were typed too often: the platform reads no more of them for ten minutes", "project", in.Project, "id", obs.RequestID(ctx))
		return nil, tooManyWrongCodes(wait)
	}
	wrong := false
	defer func() {
		if !wrong {
			s.wrong.refund(person.ID, now)
		}
	}()

	state := map[string]string{"allow": "allowed", "deny": "denied"}[in.Body.Decision]
	typed, shaped := Normalize(in.Body.UserCode)
	var decided Decided
	err = s.Store.WithOrg(ctx, func(q *db.Queries) error {
		// The project's row is held, as for any change to a project, so that an archive that commits first is seen and one that
		// comes after waits.
		held, err := q.LockProjectForChange(ctx, in.Project)
		switch {
		case errors.Is(err, store.ErrNoRows):
			return projectNotFound()
		case err != nil:
			return err
		case held.Archived:
			return archive.Problem(in.Project)
		case !shaped:
			return unknownCodeProblem()
		}
		expires, err := q.DecideDeviceLogin(ctx, db.DecideDeviceLoginParams{
			State: state, PersonID: person.ID, Now: now, ProjectID: held.ID, UserHash: hashOf(typed),
		})
		if errors.Is(err, store.ErrNoRows) {
			return unknownCodeProblem()
		}
		if err != nil {
			return err
		}
		decided = Decided{Decision: state, ExpiresAt: expires}
		return nil
	})
	var refused *problem.Problem
	wrong = errors.As(err, &refused) && refused.Code == unknownCode
	if err != nil {
		return nil, err
	}
	s.Log.InfoContext(ctx, "device sign-in decided", "decision", state, "project", in.Project, "id", obs.RequestID(ctx))
	return &decideOutput{Body: decided}, nil
}

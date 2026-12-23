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
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/archive"
	"github.com/this-is-tobi/quorum-platform/internal/audit"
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

// DeviceSignInStarted is what the start of a sign-in answers, as RFC 8628 section 3.2 writes it, with no
// verification_uri_complete: the person types the code, so that a link that carries it cannot be phished.
type DeviceSignInStarted struct {
	DeviceCode      string `json:"device_code" doc:"What the terminal polls the token service with: 32 random bytes in 43 characters of base64url, secret to the terminal."`
	UserCode        string `json:"user_code" doc:"What the person types on the project's page: eight letters of BCDFGHJKLMNPQRSTVWXZ, in two groups of four."`
	VerificationURI string `json:"verification_uri" doc:"The page of the project where the person types the code: the platform's address, then /projects/<slug>/device."`
	ExpiresIn       int    `json:"expires_in" doc:"Seconds the sign-in waits for a person: 600."`
	Interval        int    `json:"interval" doc:"Seconds the terminal waits between two polls: 5."`
}

// DeviceSignInCheck is the code a person typed on the project's page, which the first step of the page asks after and the
// second decides: one field, so that the two read it alike.
type DeviceSignInCheck struct {
	UserCode string `json:"userCode" minLength:"1" maxLength:"64" doc:"The code as the person typed it: upper or lower case, with or without the dash or a space between the groups."`
}

// DeviceSignInDecision is a person's choice for a code they typed on the project's page. The API's document holds a Decision
// already, a finding's, and names no two schemas alike.
type DeviceSignInDecision struct {
	DeviceSignInCheck
	Decision string `json:"decision" enum:"allow,deny" doc:"allow gives the terminal that began the sign-in a submit token of the person's, for this project and for ten minutes from the allow, whenever the terminal takes it; deny refuses it."`
}

// DeviceSignInChecked is what a check of a code answers, and nothing besides: when the terminal began the sign-in, which
// the page tells the person before they allow it. No code, no person and no decision is in it.
type DeviceSignInChecked struct {
	StartedAt time.Time `json:"startedAt" doc:"When the terminal began the sign-in, which the code's ten minutes are counted from."`
}

// DeviceSignInDecided is what a decision answers: what the sign-in is now, and when the token that an allowed one gives
// ends.
type DeviceSignInDecided struct {
	Decision  string    `json:"decision" enum:"allowed,denied" doc:"What the sign-in is now."`
	ExpiresAt time.Time `json:"expiresAt" doc:"When the token the terminal is given ends, whenever it takes it: ten minutes after this decision. A denial gives no token, and the time is the same."`
}

type startInput struct {
	RawBody []byte `contentType:"application/x-www-form-urlencoded"`
}

type startOutput struct {
	CacheControl string `header:"Cache-Control" doc:"no-store: the answer holds the device code."`
	Pragma       string `header:"Pragma" doc:"no-cache."`
	Body         DeviceSignInStarted
}

type decideInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    DeviceSignInDecision
}

type decideOutput struct{ Body DeviceSignInDecided }

type checkInput struct {
	Project string `path:"project" doc:"The project's slug."`
	Body    DeviceSignInCheck
}

type checkOutput struct{ Body DeviceSignInChecked }

// Register adds the routes of the device sign-in: the terminal's start, which is public, and the person's check of a code and
// decision for it, which need runs.upload on the project, the permission of the token the decision gives.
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
			"is not written as a project's of this platform, are 400 token.invalid-request. A project that does not exist or is archived " +
			"is answered as any other, so that the answer tells no one which projects there are: its code is one no person can allow.",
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
			"as them for ten minutes from this allow while their role holds runs.upload, and it takes no other permission. A code that no sign-in of this " +
			"project waits under, because it is wrong, was decided already or ended, is 404 device.unknown-code. A person's fifth wrong code in " +
			"ten minutes is the last the platform reads: the next, whatever it is, is 429 request.throttled until the oldest is ten minutes " +
			"old. The count is of the person, not their session, and of the server that read it, and the check of a code counts in it " +
			"as well. An archived project allows none: 409 project.archived.",
		Tags: []string{"projects"},
		Responses: map[string]*huma.Response{
			"default": failure("Any problem: authz.denied, project.not-found, device.unknown-code, project.archived, request.throttled or request.invalid.", ""),
		},
	}, authz.RunsUpload, s.decide)

	api.Register(a, reg, huma.Operation{
		OperationID: "check-device-sign-in",
		Method:      http.MethodPost,
		Path:        "/v1/projects/{project}/device-sign-ins/check",
		Summary:     "Ask when the terminal that shows a code began its sign-in",
		Description: "The first step of the project's page: a person who may upload to the project (`runs.upload`) types the code a terminal " +
			"shows, and the page tells them when that terminal began, before it asks them to allow or deny. It answers when and nothing " +
			"else, and changes nothing: the sign-in waits for a decision still. The code is in the body and in no address, so that no " +
			"gateway's access log holds it. A code that no sign-in of this project waits under, because it is wrong, was decided already " +
			"or ended, is 404 device.unknown-code, and counts as a wrong code as it does for the decision: the person's fifth in ten " +
			"minutes over both routes is the last the platform reads, and the next is 429 request.throttled. An archived project is " +
			"409 project.archived.",
		Tags: []string{"projects"},
		Responses: map[string]*huma.Response{
			"default": failure("Any problem: authz.denied, project.not-found, device.unknown-code, project.archived, request.throttled or request.invalid.", ""),
		},
	}, authz.RunsUpload, s.check)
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

// tooManyWrongCodes is the answer for a person who typed MaxWrongCodes wrong codes in ten minutes, with the time that the
// oldest of them has left.
func tooManyWrongCodes(wait time.Duration) *problem.Problem {
	seconds := max(1, int(math.Ceil(wait.Seconds())))
	p := problem.New(http.StatusTooManyRequests, "request.throttled", "Too many wrong codes: try again after the time Retry-After gives.").
		WithHeader("Retry-After", strconv.Itoa(seconds))
	p.Detail = fmt.Sprintf("Try again in %d seconds.", seconds)
	return p
}

// start begins a sign-in: the form is read, and the two codes are drawn and kept as their hashes. A user code that a sign-in
// of the project that waits holds already is drawn again.
//
// Anyone may ask, so the answer is the same whether the slug names a project, an archived one or none: a sign-in that is for
// no project that takes results is kept with no project, so that its polls answer as any other's do and no person can allow
// it. The project's page says what is wrong to the person who opens it, by what they may see.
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
		var projectID *uuid.UUID
		err = s.Store.WithOrg(ctx, func(q *db.Queries) error {
			project, err := q.ProjectToUpload(ctx, slug)
			switch {
			case err == nil && !project.Archived:
				projectID = &project.ID
			case err != nil && !errors.Is(err, store.ErrNoRows):
				return err
			}
			_, err = q.InsertDeviceLogin(ctx, db.InsertDeviceLoginParams{
				ProjectID: projectID, DeviceHash: deviceHash, UserHash: hashOf(normalized), CreatedAt: now, ExpiresAt: now.Add(CodeLifetime),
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
		attrs := []any{"id", obs.RequestID(ctx)}
		if projectID != nil {
			attrs = append([]any{"project", slug}, attrs...)
		}
		s.Log.InfoContext(ctx, "device sign-in started", attrs...)
		return &startOutput{
			CacheControl: "no-store", Pragma: "no-cache",
			Body: DeviceSignInStarted{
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

// counted runs what reads a code a person typed. The try is counted against the person before the code is read, and given
// back unless the code was wrong, so that a burst of tries reads no more than five and a right code, or a request that names no
// code, costs nothing. The check and the decision both read through it, so that the count is one and the person's.
func (s *service) counted(ctx context.Context, project string, read func(person authn.Principal, now time.Time) error) error {
	person, err := authn.Require(ctx)
	if err != nil {
		return err
	}
	now := store.Timestamp(s.Clock())
	ok, wait := s.wrong.try(person.ID, now)
	if !ok {
		s.Log.WarnContext(ctx, "wrong codes were typed too often: the platform reads no more of them for ten minutes", "project", project, "id", obs.RequestID(ctx))
		return tooManyWrongCodes(wait)
	}
	wrong := false
	defer func() {
		if !wrong {
			s.wrong.refund(person.ID, now)
		}
	}()

	err = read(person, now)
	var refused *problem.Problem
	wrong = errors.As(err, &refused) && refused.Code == unknownCode
	return err
}

// decide is a person's choice for a code: the code is looked for among the sign-ins of the project that wait, and the first
// choice is the only one.
func (s *service) decide(ctx context.Context, in *decideInput) (*decideOutput, error) {
	state, action := "denied", audit.DeviceSignInDenied
	if in.Body.Decision == "allow" {
		state, action = "allowed", audit.DeviceSignInAllowed
	}
	typed, shaped := Normalize(in.Body.UserCode)
	var decided DeviceSignInDecided
	err := s.counted(ctx, in.Project, func(person authn.Principal, now time.Time) error {
		return s.Store.WithOrg(ctx, func(q *db.Queries) error {
			// The project's row is held, as for any change to a project, so that an archive that commits first is seen and one that
			// comes after waits.
			held, err := q.LockProjectForChange(ctx, in.Project)
			switch {
			case errors.Is(err, store.ErrNoRows):
				return authz.ProjectNotFound()
			case err != nil:
				return err
			case held.Archived:
				return archive.Problem(in.Project)
			case !shaped:
				return unknownCodeProblem()
			}
			login, err := q.DecideDeviceLogin(ctx, db.DecideDeviceLoginParams{
				State: state, PersonID: person.ID, Now: now, ProjectID: held.ID, UserHash: hashOf(typed),
			})
			if errors.Is(err, store.ErrNoRows) {
				return unknownCodeProblem()
			}
			if err != nil {
				return err
			}
			decided = DeviceSignInDecided{Decision: state, ExpiresAt: login.DecidedAt.Add(tokens.Lifetime)}
			return audit.Append(ctx, q, now, audit.Entry{
				Actor: person.Actor(), Action: action, ObjectType: audit.ObjectDeviceSignIn, ObjectID: login.ID.String(), Project: held.ID,
			})
		})
	})
	if err != nil {
		return nil, err
	}
	s.Log.InfoContext(ctx, "device sign-in decided", "decision", state, "project", in.Project, "id", obs.RequestID(ctx))
	return &decideOutput{Body: decided}, nil
}

// check is what the first step of the page asks: when the terminal began the sign-in that waits under a code. It reads in a
// transaction that writes nothing, and finds what decide would decide, so that a code the second step would refuse is refused
// at the first, in the same words.
func (s *service) check(ctx context.Context, in *checkInput) (*checkOutput, error) {
	typed, shaped := Normalize(in.Body.UserCode)
	var checked DeviceSignInChecked
	err := s.counted(ctx, in.Project, func(_ authn.Principal, now time.Time) error {
		return s.Store.WithOrgRead(ctx, func(q *db.Queries) error {
			held, err := q.ProjectToUpload(ctx, in.Project)
			switch {
			case errors.Is(err, store.ErrNoRows):
				return authz.ProjectNotFound()
			case err != nil:
				return err
			case held.Archived:
				return archive.Problem(in.Project)
			case !shaped:
				return unknownCodeProblem()
			}
			began, err := q.DeviceLoginStartedAt(ctx, db.DeviceLoginStartedAtParams{ProjectID: held.ID, UserHash: hashOf(typed), Now: now})
			if errors.Is(err, store.ErrNoRows) {
				return unknownCodeProblem()
			}
			if err != nil {
				return err
			}
			checked = DeviceSignInChecked{StartedAt: began}
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return &checkOutput{Body: checked}, nil
}

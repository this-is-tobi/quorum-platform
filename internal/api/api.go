// Package api is the platform's API: Huma operations, whose Go types are the one
// source of the OpenAPI document, registered into the routes.Registry with the
// permission each needs. Huma's own conveniences that reach beyond what the
// platform serves, the docs page, the document's route and the schema links, are off.
package api

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

// Version is the API's version in its document: the document describes /v1,
// whichever release of the platform serves it, so that releasing never makes
// the committed document stale.
const Version = "v1"

// The two ways into the platform the document names, which an operation that takes a submit token lists as the
// alternatives it has: a person's session, whose cookie the sign-in sets, and a bearer, the submit token a CI job was
// given.
const (
	CookieAuth = "cookieAuth"
	BearerAuth = "bearerAuth"
)

// SessionCookie is the session's cookie in the OIDC mode, which the document names and authn sets. It is named here
// because authn imports this package and this one cannot import authn.
const SessionCookie = "__Host-Http-qp-session"

// UploadOperation, set to true in an operation's Metadata, marks the route whose
// body is a quorum result, where a body over the cap is upload.too-large and not
// request.too-large.
const UploadOperation = "upload"

var installErrorModel sync.Once

// New makes the API a registry's operations are added to with Register.
//
// A Huma operation reaches a request only through the Route Register adds to
// the registry, so one registered with huma.Register directly is in the
// document and answers nothing, which the registry's tests find. The API needs
// nothing of the registry itself: the parameter keeps the one pairing, an API
// for a registry, in a single place at the call site. version is the one the
// document names.
func New(_ *routes.Registry, version string) huma.API {
	installErrorModel.Do(func() {
		huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
			return errorFor(context.Background(), nil, status, msg, errs)
		}
		huma.NewErrorWithContext = func(ctx huma.Context, status int, msg string, errs ...error) huma.StatusError {
			return errorFor(ctx.Context(), ctx.Operation(), status, msg, errs)
		}
	})

	config := huma.DefaultConfig("quorum-platform", version)
	config.OpenAPIPath, config.DocsPath, config.SchemasPath = "", "", ""
	config.CreateHooks = nil
	config.Transformers = nil
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		CookieAuth: {
			Type: "apiKey", In: "cookie", Name: SessionCookie,
			Description: "A person's session, which the sign-in sets. The platform in its local mode names the cookie qp-session.",
		},
		BearerAuth: {
			Type: "http", Scheme: "bearer", BearerFormat: "qps_ and 43 characters",
			Description: "A submit token, which a CI job exchanges its forge's token for at POST /v1/token. It is good for ten minutes, for one " +
				"project and for submitting a result alone.",
		},
	}
	return humago.New(http.NewServeMux(), config)
}

// Register adds an operation to the API and its route to the registry, under the
// permission that decides who may call it. The permission is also in the
// document, as the operation's x-permission, with what it is asked of as its
// x-permission-of: the organization, or the project the path names.
func Register[I, O any](a huma.API, reg *routes.Registry, op huma.Operation, perm routes.Permission, handler func(context.Context, *I) (*O, error)) {
	register(a, reg, op, routes.Route{Permission: perm}, handler)
}

// RegisterHeld is Register for an operation that spans projects, which a person may call who holds the permission on
// one of them alone. The handler answers of the projects the person holds it on, which an authz.Reach says.
func RegisterHeld[I, O any](a huma.API, reg *routes.Registry, op huma.Operation, perm routes.Permission, handler func(context.Context, *I) (*O, error)) {
	register(a, reg, op, routes.Route{Permission: perm, Held: true}, handler)
}

// RegisterStepUp is Register for an operation that changes who can do what, which a person may call who signed in a short
// time ago. The document says so, as the operation's x-step-up, so that a client can ask the person to sign in again first.
func RegisterStepUp[I, O any](a huma.API, reg *routes.Registry, op huma.Operation, perm routes.Permission, handler func(context.Context, *I) (*O, error)) {
	register(a, reg, op, routes.Route{Permission: perm, StepUp: true}, handler)
}

// RegisterBearer is Register for an operation that takes a submit token beside a session: the route is marked as one
// that does, and the document says so, with the two ways in (`cookieAuth` and `bearerAuth`) as the alternatives the
// operation has. The permission is an atom of the roles' table, which the token holds one of; the registry refuses a
// public route or a session's.
func RegisterBearer[I, O any](a huma.API, reg *routes.Registry, op huma.Operation, perm routes.Permission, handler func(context.Context, *I) (*O, error)) {
	op.Security = []map[string][]string{{CookieAuth: {}}, {BearerAuth: {}}}
	register(a, reg, op, routes.Route{Permission: perm, Bearer: true}, handler)
}

func register[I, O any](a huma.API, reg *routes.Registry, op huma.Operation, route routes.Route, handler func(context.Context, *I) (*O, error)) {
	op.Extensions = maps.Clone(op.Extensions)
	if op.Extensions == nil {
		op.Extensions = map[string]any{}
	}
	route.Method, route.Pattern, route.Handler = op.Method, op.Path, http.HandlerFunc(a.Adapter().ServeHTTP)
	op.Extensions["x-permission"] = string(route.Permission)
	if of := route.Of(); of != "" {
		op.Extensions["x-permission-of"] = string(of)
	}
	if route.StepUp {
		op.Extensions["x-step-up"] = true
	}
	huma.Register(a, op, handler)
	reg.Add(route)
}

// errorFor is the error model: every error Huma raises on its own, and every
// plain error a handler returns, becomes a problem with a dotted code.
//
// ctx and op are nil where Huma gives no request, which only a helper such as
// huma.Error404NotFound does: the platform's handlers return problems instead.
func errorFor(ctx context.Context, op *huma.Operation, status int, msg string, errs []error) huma.StatusError {
	switch {
	case status >= http.StatusInternalServerError:
		cause := errors.New(msg)
		if len(errs) > 0 {
			cause = fmt.Errorf("%s: %w", msg, errs[0])
		}
		return obs.Failure(ctx, cause)
	case status == http.StatusRequestEntityTooLarge:
		return tooLarge(op)
	case status == http.StatusRequestTimeout:
		return requestTimeout(op)
	case status == 0:
		// Huma builds one with no status to learn the error's type for the document.
		return problem.New(0, "request.invalid", "")
	default:
		return invalid(status, msg, errs)
	}
}

func tooLarge(op *huma.Operation) *problem.Problem {
	limit := int64(1 << 20)
	if op != nil && op.MaxBodyBytes > 0 {
		limit = op.MaxBodyBytes
	}
	if op != nil && op.Metadata[UploadOperation] == true {
		// An upload's operation allows one byte more than the cap, so that a body
		// of exactly the cap is read whole and one over it stops the read.
		return problem.New(http.StatusRequestEntityTooLarge, "upload.too-large",
			"The result is over the platform's cap of "+Size(limit-1)+".")
	}
	return problem.New(http.StatusRequestEntityTooLarge, "request.too-large",
		"The request is over the platform's cap of "+Size(limit)+".")
}

func requestTimeout(op *huma.Operation) *problem.Problem {
	timeout := 5 * time.Second
	if op != nil && op.BodyReadTimeout > 0 {
		timeout = op.BodyReadTimeout
	}
	return RequestTimeout(timeout)
}

// RequestTimeout is the problem a body that did not arrive within timeout is answered with, for a route that reads its
// own body and so is not the one Huma answers for.
func RequestTimeout(timeout time.Duration) *problem.Problem {
	return problem.New(http.StatusRequestTimeout, "request.timeout",
		"The request did not arrive within "+timeout.String()+": try again.")
}

// invalid is a request Huma refused: its first error, with where it was found,
// and never the value, which the client sent and the title should not echo.
func invalid(status int, msg string, errs []error) *problem.Problem {
	first := msg
	if len(errs) > 0 && errs[0] != nil {
		first = errs[0].Error()
		if detail, ok := errs[0].(huma.ErrorDetailer); ok {
			d := detail.ErrorDetail()
			first = d.Message
			if d.Location != "" {
				first = d.Location + ": " + d.Message
			}
		}
	}
	return problem.New(status, "request.invalid", "The request is not valid: "+first+".")
}

// Size writes a byte count as Decision 34 does: bytes under a KiB, then KiB
// and MiB with one decimal.
func Size(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

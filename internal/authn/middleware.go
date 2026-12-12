package authn

import (
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
)

type requestKey struct{}

// request is a request's session, resolved the first time a route asks for it: a
// public route never costs a look at the database.
type request struct {
	sessions *Sessions
	w        http.ResponseWriter
	r        *http.Request

	// bearer says whether the route the request reached takes a submit token, which Authenticate sets before anything asks
	// for the principal: a request that carries an Authorization header to a route that does not is refused.
	bearer bool

	once      sync.Once
	principal Principal
	err       error
}

// Middleware gives each request a way to its session, which Require and FromContext
// resolve when asked. With no sessions, every request is anonymous.
func Middleware(s *Sessions) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if s == nil {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			req := &request{sessions: s, w: w}
			r = r.WithContext(context.WithValue(r.Context(), requestKey{}, req))
			req.r = r
			next.ServeHTTP(w, r)
		})
	}
}

// Require is the principal of the request ctx belongs to, or the problem a request
// that needs one is answered with: auth.required with no session, auth.session-ended,
// whose answer clears the cookie, or auth.unavailable while the provider does not
// answer a refresh.
//
// A request that carries an Authorization header is authenticated by it alone, and a cookie beside it is never read:
// auth.token-not-accepted on a route that takes no token, and on one that does, auth.token-invalid for anything that
// is no submit token that holds. A bearer's principal has a Scope.
func Require(ctx context.Context) (Principal, error) {
	req, ok := ctx.Value(requestKey{}).(*request)
	if !ok {
		return Principal{}, required()
	}
	req.once.Do(func() {
		switch {
		case authorized(req.r) && !req.bearer:
			req.err = tokenNotAccepted()
		case authorized(req.r):
			req.principal, req.err = req.sessions.resolveBearer(req.r.Context(), req.r)
		default:
			req.principal, req.err = req.sessions.Resolve(req.r.Context(), req.r)
			var p *problem.Problem
			if errors.As(req.err, &p) && p.Code == codeEnded {
				http.SetCookie(req.w, req.sessions.clearedCookie())
			}
		}
	})
	return req.principal, req.err
}

// FromContext is the principal of the request ctx belongs to, when it has a session.
func FromContext(ctx context.Context) (Principal, bool) {
	p, err := Require(ctx)
	return p, err == nil
}

// Authenticate is the session's part of a route's permission, which the check of
// every route asks before the role's: nothing for a public route; for a request that
// carries an Authorization header, the submit token alone on a route that takes one,
// and a refusal on any other; for the sign-out, the session's cookie alone, whatever
// state its session is in, so that a person can always sign out, here and at the
// provider, while the provider does not answer or once the session has ended; for any
// other route, a session that holds, its access token refreshed when it expired.
func Authenticate(r *http.Request, route routes.Route) error {
	if route.Permission == routes.Public {
		return nil
	}
	if authorized(r) && !route.Bearer {
		return tokenNotAccepted()
	}
	req, ok := r.Context().Value(requestKey{}).(*request)
	if ok {
		req.bearer = route.Bearer
	}
	switch {
	case route.Method == http.MethodPost && route.Pattern == signOutPath:
		// The cookie it asks for is the one of the mode the request's sessions are of.
		if !ok {
			return required()
		}
		if _, present := req.sessions.sessionID(r); !present {
			return required()
		}
		return nil
	}
	_, err := Require(r.Context())
	return err
}

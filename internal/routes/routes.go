// Package routes is the one place a route of the platform exists. Every route,
// a Huma operation or a plain handler, is added to a Registry with the
// permission it needs, and the server's mux is built from the Registry alone:
// a handler that was never added answers nothing, and a route that names no
// permission cannot be added.
package routes

import (
	"errors"
	"net/http"
	"sync"

	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
)

// Permission is what a route asks of the person calling it: nothing, a session,
// or one atom of the roles' table, which the packages that define the atoms
// register with Atoms.
type Permission string

const (
	// Public routes are answered to anyone.
	Public Permission = "public"
	// Session routes are answered to anyone signed in, with a role or without.
	Session Permission = "session"
)

var (
	atomsMu sync.RWMutex
	atoms   = map[Permission]bool{}
)

// Atoms registers permissions a route may name beyond Public and Session.
func Atoms(permissions ...Permission) {
	atomsMu.Lock()
	defer atomsMu.Unlock()
	for _, p := range permissions {
		atoms[p] = true
	}
}

// KnownPermission says whether a route may name p.
func KnownPermission(p Permission) bool {
	if p == Public || p == Session {
		return true
	}
	atomsMu.RLock()
	defer atomsMu.RUnlock()
	return atoms[p]
}

// Route is one method and pattern of the app's port, the permission it needs
// and what answers it.
type Route struct {
	Method, Pattern string
	Permission      Permission
	Handler         http.Handler
}

// Registry holds the routes. Its zero value is empty and ready.
type Registry struct {
	routes []Route
}

// Add registers a route. A route that names no permission, or one nothing
// defines, panics: it is a mistake in the code, found when the server starts
// and never by a request, and a route nobody decided the access of must not be served.
func (r *Registry) Add(route Route) {
	if !KnownPermission(route.Permission) {
		panic("route " + route.Method + " " + route.Pattern + " names no permission")
	}
	r.routes = append(r.routes, route)
}

// Routes is every route added, in the order they were.
func (r *Registry) Routes() []Route {
	return append([]Route(nil), r.routes...)
}

// Mux builds the handler of the app's port from the registered routes alone.
// check is called before every handler with the route that matched, and a
// non-nil error answers the request in the handler's place: a problem as it is,
// anything else as an internal error that names no cause. A nil check allows
// every route, which only a test should want.
func (r *Registry) Mux(check func(*http.Request, Route) error) *http.ServeMux {
	mux := http.NewServeMux()
	for _, route := range r.routes {
		mux.Handle(route.Method+" "+route.Pattern, checked(route, check))
	}
	return mux
}

func checked(route Route, check func(*http.Request, Route) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if check != nil {
			if err := check(req, route); err != nil {
				var p *problem.Problem
				if !errors.As(err, &p) {
					p = obs.InternalError(req.Context(), err)
				}
				problem.Write(w, p)
				return
			}
		}
		route.Handler.ServeHTTP(w, req)
	})
}

// Package routes is the one place a route of the platform exists. Every route,
// a Huma operation or a plain handler, is added to a Registry with the
// permission it needs, and the server's mux is built from the Registry alone:
// a handler that was never added answers nothing, and a route that names no
// permission cannot be added.
package routes

import (
	"errors"
	"net/http"
	"strings"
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

// Of is what a route asks its permission of.
type Of string

const (
	// Organization is the organization: the person's role in it, and in no project, counts.
	Organization Of = "organization"
	// Project is the project the path names as {project}.
	Project Of = "project"
	// Held is any project the person holds the permission on.
	Held Of = "held"
)

// Route is one method and pattern of the app's port, the permission it needs
// and what answers it. A route takes a submit token as its bearer when it says
// so, and a request that carries an Authorization header to a route that does
// not is refused: a route opts in, and a token never reaches one that did not.
//
// A route is held when a person may call it who holds the permission on one
// project and not in the organization: its handler answers of the projects the
// person holds and of no other. A route that spans projects and does not say so
// is the organization's, which only refuses more people.
//
// A route that changes who can do what asks for a step-up: the person who holds its
// permission signed in a short time ago, or signs in again before it is served.
type Route struct {
	Method, Pattern      string
	Permission           Permission
	Bearer, Held, StepUp bool
	Handler              http.Handler
}

// Of is what the route asks its permission of, nothing for a public route and a session's.
func (r Route) Of() Of {
	switch {
	case r.Permission == Public || r.Permission == Session:
		return ""
	case r.Held:
		return Held
	case strings.Contains(r.Pattern, "{project}"):
		return Project
	default:
		return Organization
	}
}

// Registry holds the routes. Its zero value is empty and ready.
type Registry struct {
	routes []Route
}

// Add registers a route. A route that names no permission, or one nothing
// defines, panics: it is a mistake in the code, found when the server starts
// and never by a request, and a route nobody decided the access of must not be served.
// A route that takes a bearer names an atom: a token holds one permission of the roles'
// table, and a public route or a session's is answered with no look at what the token holds.
// A held route names an atom too, no project in its path, and takes no bearer, whose one
// project it would not be told. A route that asks for a step-up names an atom and takes no
// bearer: the question is for a person who may do the act and can sign in again.
func (r *Registry) Add(route Route) {
	if !KnownPermission(route.Permission) {
		panic("route " + route.Method + " " + route.Pattern + " names no permission")
	}
	if route.Bearer && (route.Permission == Public || route.Permission == Session) {
		panic("route " + route.Method + " " + route.Pattern + " takes a bearer and names no atom of the roles' table")
	}
	if route.Held && (route.Of() != Held || route.Bearer || strings.Contains(route.Pattern, "{project}")) {
		panic("route " + route.Method + " " + route.Pattern + " cannot be held on any project")
	}
	if route.StepUp && (route.Of() == "" || route.Bearer) {
		panic("route " + route.Method + " " + route.Pattern + " cannot ask for a step-up")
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
//
// What the mux itself refuses, a path no route holds and a method a path does not
// take, is answered as every other refusal is, a problem with a dotted code. A
// handler's own 404 or 405 is the handler's.
func (r *Registry) Mux(check func(*http.Request, Route) error) http.Handler {
	mux := http.NewServeMux()
	for _, route := range r.routes {
		mux.Handle(route.Method+" "+route.Pattern, checked(route, check))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		// A request the mux holds no route for has no pattern: what it would answer,
		// run against a writer that keeps its status and headers, says which refusal it is.
		if handler, pattern := mux.Handler(req); pattern == "" {
			refusal := &refusal{header: http.Header{}}
			handler.ServeHTTP(refusal, req)
			refusal.answer(w, req)
			return
		}
		mux.ServeHTTP(w, req)
	})
}

// NotFound is the answer for a path no route holds. A route that exists in one mode of
// the platform alone, as the local sign-in's, gives it in the other, so that it is no
// more there than a path that was never registered.
func NotFound() *problem.Problem {
	return problem.New(http.StatusNotFound, "route.not-found", "No such route.")
}

// refusal is the answer the mux gives a request it holds no route for, kept.
type refusal struct {
	header http.Header
	status int
}

func (f *refusal) Header() http.Header { return f.header }

func (f *refusal) Write(p []byte) (int, error) { return len(p), nil }

func (f *refusal) WriteHeader(status int) {
	if f.status == 0 {
		f.status = status
	}
}

// answer writes the refusal as a problem: no route for 404, and for 405 the methods the
// path does take, as the mux names them. Any other answer of the mux, a redirect to the
// path cleaned, is written as it is.
func (f *refusal) answer(w http.ResponseWriter, req *http.Request) {
	switch f.status {
	case http.StatusNotFound:
		problem.Write(w, NotFound())
	case http.StatusMethodNotAllowed:
		w.Header().Set("Allow", f.header.Get("Allow"))
		problem.Write(w, problem.New(http.StatusMethodNotAllowed, "route.method-not-allowed",
			"This route does not take "+methodWords(req.Method)+"."))
	default:
		for name, values := range f.header {
			w.Header()[name] = values
		}
		if f.status != 0 {
			w.WriteHeader(f.status)
		}
	}
}

// methodWords is a request's method as a title may hold it: HTTP's own, and not
// whatever a client chose to send, which a title would then repeat.
func methodWords(method string) string {
	if obs.Method(method) == method {
		return method
	}
	return "that method"
}

func checked(route Route, check func(*http.Request, Route) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if check != nil {
			if err := check(req, route); err != nil {
				var p *problem.Problem
				if !errors.As(err, &p) {
					p = obs.Failure(req.Context(), err)
				}
				problem.Write(w, p)
				return
			}
		}
		route.Handler.ServeHTTP(w, req)
	})
}

package routes_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ok") })

// refusal is what Add panicked with, or the empty string when it did not.
func refusal(add func()) (message string) {
	defer func() {
		if r := recover(); r != nil {
			message = fmt.Sprint(r)
		}
	}()
	add()
	return ""
}

// A route that takes a submit token names an atom: a token holds one permission of the roles' table, and a public route or a
// session's is answered with no look at what it holds.
func TestAddRefusesABearerOnARouteThatNamesNoAtom(t *testing.T) {
	routes.Atoms("things.read")

	for _, tc := range []struct {
		name       string
		permission routes.Permission
		refused    bool
	}{
		{"public", routes.Public, true},
		{"session", routes.Session, true},
		{"an atom", "things.read", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reg routes.Registry

			got := refusal(func() {
				reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: tc.permission, Bearer: true, Handler: ok})
			})

			if want := "route GET /x takes a bearer and names no atom of the roles' table"; tc.refused && got != want {
				t.Errorf("Add panicked with %q, want %q", got, want)
			}
			if !tc.refused && got != "" {
				t.Errorf("Add panicked with %q, want it to take the route", got)
			}
		})
	}
}

func TestARouteSaysWhatItAsksItsPermissionOf(t *testing.T) {
	routes.Atoms("things.read")

	for _, tc := range []struct {
		name  string
		route routes.Route
		want  routes.Of
	}{
		{"an atom, with no project in the path", routes.Route{Pattern: "/v1/things", Permission: "things.read"}, routes.Organization},
		{"an atom, with a project in the path", routes.Route{Pattern: "/v1/projects/{project}/things", Permission: "things.read"}, routes.Project},
		{"an atom held on any project", routes.Route{Pattern: "/v1/things", Permission: "things.read", Held: true}, routes.Held},
		{"another wildcard is no project", routes.Route{Pattern: "/v1/things/{projects}", Permission: "things.read"}, routes.Organization},
		{"a public route", routes.Route{Pattern: "/v1/things", Permission: routes.Public}, ""},
		{"a session's", routes.Route{Pattern: "/v1/things", Permission: routes.Session}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.route.Of(); got != tc.want {
				t.Errorf("the route asks its permission of %q, want %q", got, tc.want)
			}
		})
	}
}

// A step-up is asked of a person who may do the act, once their permission is held: a public route and a session's have none to
// hold, and a token is of no person who could sign in again.
func TestAddRefusesAStepUpOnARouteThatCannotAskForOne(t *testing.T) {
	routes.Atoms("things.read")

	for _, tc := range []struct {
		name    string
		route   routes.Route
		refused bool
	}{
		{"public", routes.Route{Permission: routes.Public}, true},
		{"session", routes.Route{Permission: routes.Session}, true},
		{"one that takes a bearer", routes.Route{Permission: "things.read", Bearer: true}, true},
		{"an atom", routes.Route{Permission: "things.read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reg routes.Registry
			tc.route.Method, tc.route.Pattern, tc.route.StepUp, tc.route.Handler = "PUT", "/x", true, ok

			got := refusal(func() { reg.Add(tc.route) })

			want := ""
			if tc.refused {
				want = "route PUT /x cannot ask for a step-up"
			}
			if got != want {
				t.Errorf("Add panicked with %q, want %q", got, want)
			}
		})
	}
}

// A route held on any project lets a person through on one project's role, so it can be none that asks for less, nor one
// that is already of a single project, nor one a submit token, which holds one project, is sent to.
func TestAddRefusesAHeldRouteThatCannotBeOne(t *testing.T) {
	routes.Atoms("things.read")

	for _, tc := range []struct {
		name    string
		route   routes.Route
		refused bool
	}{
		{"public", routes.Route{Pattern: "/x", Permission: routes.Public}, true},
		{"session", routes.Route{Pattern: "/x", Permission: routes.Session}, true},
		{"a project's", routes.Route{Pattern: "/v1/projects/{project}/x", Permission: "things.read"}, true},
		{"one that takes a bearer", routes.Route{Pattern: "/x", Permission: "things.read", Bearer: true}, true},
		{"an atom", routes.Route{Pattern: "/x", Permission: "things.read"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var reg routes.Registry
			tc.route.Method, tc.route.Held, tc.route.Handler = "GET", true, ok

			got := refusal(func() { reg.Add(tc.route) })

			want := ""
			if tc.refused {
				want = "route GET " + tc.route.Pattern + " cannot be held on any project"
			}
			if got != want {
				t.Errorf("Add panicked with %q, want %q", got, want)
			}
		})
	}
}

func TestAddRefusesARouteWithNoPermission(t *testing.T) {
	routes.Atoms("things.read")

	cases := []struct {
		name       string
		permission routes.Permission
		refused    bool
	}{
		{"an empty permission", "", true},
		{"an unknown permission", "nonsense.write", true},
		{"public", routes.Public, false},
		{"session", routes.Session, false},
		{"an atom registered with Atoms", "things.read", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reg routes.Registry

			got := refusal(func() {
				reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: tc.permission, Handler: ok})
			})

			if tc.refused && !strings.HasPrefix(got, "route GET /x names no permission") {
				t.Errorf("Add panicked with %q, want %q", got, "route GET /x names no permission")
			}
			if !tc.refused && got != "" {
				t.Errorf("Add refused a known permission: %q", got)
			}
			wantRoutes := 1
			if tc.refused {
				wantRoutes = 0
			}
			if got := len(reg.Routes()); got != wantRoutes {
				t.Errorf("registry holds %d routes after Add, want %d", got, wantRoutes)
			}
		})
	}

	if routes.KnownPermission("") || routes.KnownPermission("nonsense.write") {
		t.Error("KnownPermission accepts what no route may name")
	}
}

func TestARouteOutsideTheRegistryDoesNotExist(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/in", Permission: routes.Public, Handler: ok})
	// A Huma operation registered without going through the registry is in its
	// API and the document, and a route of nothing.
	huma.Register(api.New(&reg, "test"), huma.Operation{Method: "GET", Path: "/operation"},
		func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	mux := reg.Mux(nil)

	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{"GET", "/in", 200},
		{"GET", "/operation", 404},
		{"GET", "/nowhere", 404},
		{"POST", "/in", 405},
	} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code != tc.want {
			t.Errorf("%s %s answered %d, want %d", tc.method, tc.path, rec.Code, tc.want)
		}
	}
}

// The mux's own 404 and 405 are answered as every other refusal is, a problem with a
// dotted code, and a handler's own 404 or 405 is left as the handler wrote it.
func TestTheMuxsOwnRefusalsAreProblems(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/in", Permission: routes.Public, Handler: ok})
	reg.Add(routes.Route{Method: "PUT", Pattern: "/in", Permission: routes.Public, Handler: ok})
	reg.Add(routes.Route{Method: "GET", Pattern: "/things/{id}", Permission: routes.Public, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "thing "+r.PathValue("id"))
	})})
	reg.Add(routes.Route{Method: "GET", Pattern: "/mine", Permission: routes.Public, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})})
	reg.Add(routes.Route{Method: "POST", Pattern: "/mine", Permission: routes.Public, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Allow", "GET")
		http.Error(w, "the handler's own", http.StatusMethodNotAllowed)
	})})
	mux := reg.Mux(nil)

	cases := []struct {
		name, method, path string
		status             int
		code, title, allow string
	}{
		{"a path no route holds", "GET", "/nowhere", 404, "route.not-found", "No such route.", ""},
		{"a path under /v1/ no route holds", "GET", "/v1/nowhere", 404, "route.not-found", "No such route.", ""},
		{"a method the path does not take", "POST", "/in", 405, "route.method-not-allowed", "This route does not take POST.", "GET, HEAD, PUT"},
		{"DELETE at a path of others", "DELETE", "/things/7", 405, "route.method-not-allowed", "This route does not take DELETE.", "GET, HEAD"},
		{"a method of nobody's", "PURGE", "/in", 405, "route.method-not-allowed", "This route does not take that method.", "GET, HEAD, PUT"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))

			if rec.Code != tc.status {
				t.Fatalf("answered %d %q, want %d", rec.Code, rec.Body, tc.status)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
				t.Fatalf("content type %q, want application/problem+json", got)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body %q is no JSON: %v", rec.Body, err)
			}
			want := map[string]any{"type": "about:blank", "title": tc.title, "status": float64(tc.status), "code": tc.code}
			if len(body) != len(want) || body["type"] != want["type"] || body["title"] != want["title"] || body["status"] != want["status"] || body["code"] != want["code"] {
				t.Errorf("problem %v, want %v", body, want)
			}
			if got := rec.Header().Get("Allow"); got != tc.allow {
				t.Errorf("Allow %q, want %q", got, tc.allow)
			}
		})
	}

	t.Run("a route that matched is the handler's, whatever it answers", func(t *testing.T) {
		for _, tc := range []struct {
			method, path string
			status       int
			body         string
		}{
			{"GET", "/things/42", 200, "thing 42"},
			{"GET", "/mine", 404, "404 page not found\n"},
			{"POST", "/mine", 405, "the handler's own\n"},
		} {
			rec := httptest.NewRecorder()

			mux.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))

			if rec.Code != tc.status || rec.Body.String() != tc.body || strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") {
				t.Errorf("%s %s answered %d %q as %q, want %d %q as the handler wrote it", tc.method, tc.path, rec.Code, rec.Body,
					rec.Header().Get("Content-Type"), tc.status, tc.body)
			}
		}
	})

	t.Run("a path the mux cleans is redirected as it is", func(t *testing.T) {
		rec := httptest.NewRecorder()

		mux.ServeHTTP(rec, httptest.NewRequest("GET", "/x/../in", nil))

		if rec.Code < 300 || rec.Code > 399 || rec.Header().Get("Location") != "/in" {
			t.Errorf("answered %d to %q, want a redirect to /in", rec.Code, rec.Header().Get("Location"))
		}
	})
}

func TestMuxRunsTheCheckBeforeEveryHandler(t *testing.T) {
	var reg routes.Registry
	called := false
	reg.Add(routes.Route{Method: "GET", Pattern: "/guarded", Permission: routes.Session, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})})
	var checked []string
	check := func(_ *http.Request, route routes.Route) error {
		checked = append(checked, route.Method+" "+route.Pattern+" "+string(route.Permission))
		if route.Permission != routes.Public {
			return problem.New(http.StatusUnauthorized, "auth.required", "Sign in first.")
		}
		return nil
	}

	rec := httptest.NewRecorder()
	reg.Mux(check).ServeHTTP(rec, httptest.NewRequest("GET", "/guarded", nil))

	if called {
		t.Error("the handler ran although the check refused")
	}
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("answered %d as %q, want a 401 problem", rec.Code, rec.Header().Get("Content-Type"))
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "auth.required" {
		t.Errorf("body %q, want the problem with its code (err %v)", rec.Body.String(), err)
	}
	if want := []string{"GET /guarded session"}; !slices.Equal(checked, want) {
		t.Errorf("the check saw %v, want %v", checked, want)
	}
}

// A refusal of the check may carry a header a client reads, such as the WWW-Authenticate of RFC 6750 section 3: the
// registry sends the problem's headers, since it writes the problem itself.
func TestMuxSendsTheHeadersOfAProblemTheCheckRefusesWith(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: routes.Session, Handler: ok})
	check := func(*http.Request, routes.Route) error {
		return problem.New(http.StatusUnauthorized, "auth.token-invalid", "The submit token is unknown.").WithHeader("WWW-Authenticate", `Bearer error="invalid_token"`)
	}

	rec := httptest.NewRecorder()
	reg.Mux(check).ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))

	if got := rec.Header().Get("WWW-Authenticate"); got != `Bearer error="invalid_token"` {
		t.Errorf("WWW-Authenticate is %q, want the header the problem carries", got)
	}
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("answered %d as %q, want a 401 problem", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestMuxAnswersACheckThatFailedForNoReasonWeSayWithAnInternalProblem(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: routes.Public, Handler: ok})
	check := func(*http.Request, routes.Route) error { return errors.New("the database said password=hunter2") }

	rec := httptest.NewRecorder()
	reg.Mux(check).ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))

	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "hunter2") {
		t.Errorf("answered %d with %q, want a 500 that names no cause", rec.Code, rec.Body.String())
	}
}

func TestMuxAnswersACheckThatItsClientAbandonedWith499(t *testing.T) {
	var reg routes.Registry
	reg.Add(routes.Route{Method: "GET", Pattern: "/x", Permission: routes.Public, Handler: ok})
	check := func(*http.Request, routes.Route) error {
		return fmt.Errorf("reading the session: %w", context.Canceled)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rec := httptest.NewRecorder()
	reg.Mux(check).ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil).WithContext(ctx))

	if rec.Code != 499 || !strings.Contains(rec.Body.String(), `"code":"request.abandoned"`) {
		t.Errorf("answered %d with %q, want 499 request.abandoned", rec.Code, rec.Body.String())
	}
}

// undescribed names each operation of the document that the registry has no
// route for: a path the document promises and the server does not answer.
func undescribed(a huma.API, reg *routes.Registry) []string {
	registered := map[string]bool{}
	for _, route := range reg.Routes() {
		registered[route.Method+" "+route.Pattern] = true
	}
	var missing []string
	for path, item := range a.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{
			http.MethodGet: item.Get, http.MethodPut: item.Put, http.MethodPost: item.Post, http.MethodDelete: item.Delete,
			http.MethodOptions: item.Options, http.MethodHead: item.Head, http.MethodPatch: item.Patch, http.MethodTrace: item.Trace,
		} {
			if op != nil && !registered[method+" "+path] {
				missing = append(missing, method+" "+path)
			}
		}
	}
	slices.Sort(missing)
	return missing
}

func TestEveryOperationOfTheDocumentIsInTheRegistry(t *testing.T) {
	t.Run("the platform's own", func(t *testing.T) {
		reg, a := server.Build(config.Config{}, server.Deps{})

		if missing := undescribed(a, reg); len(missing) != 0 {
			t.Errorf("the document describes %v, which the registry does not route", missing)
		}
		if len(a.OpenAPI().Paths) == 0 {
			t.Error("the document describes no operation, which cannot be right")
		}
	})

	t.Run("an operation registered around the registry is found", func(t *testing.T) {
		var reg routes.Registry
		a := api.New(&reg, "test")
		huma.Register(a, huma.Operation{Method: "GET", Path: "/around"},
			func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })

		if missing := undescribed(a, &reg); !slices.Equal(missing, []string{"GET /around"}) {
			t.Errorf("found %v, want the one operation registered around the registry", missing)
		}
	})
}

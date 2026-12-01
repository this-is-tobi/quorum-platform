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

package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/problem"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
)

type okBody struct {
	OK bool `json:"ok"`
}

type okOutput struct{ Body okBody }

func newAPI() (huma.API, *routes.Registry) {
	reg := &routes.Registry{}
	return api.New(reg, "test"), reg
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("body %q is no JSON object: %v", body, err)
	}
	return decoded
}

func TestTheOpenAPIDocumentIsWhatTheCodeDescribes(t *testing.T) {
	want, err := server.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile("../../api/openapi.json")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(got, want) {
		t.Fatal("api/openapi.json differs from the code: run make generate")
	}
}

func TestHumaServesNoDocsPageAndNoSchemaLinks(t *testing.T) {
	cfg := config.Config{}
	reg, _ := server.Build(cfg, server.Deps{})
	mux := reg.Mux(nil)

	for _, path := range []string{"/docs", "/openapi.json", "/openapi.yaml", "/schemas/Config.json"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("GET %s answered %d, want 404: Huma serves nothing the registry does not hold", path, rec.Code)
		}
	}

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/config", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/config answered %d", rec.Code)
	}
	for _, link := range rec.Header().Values("Link") {
		if strings.Contains(link, "describedBy") {
			t.Errorf("Link header %q points at a schema", link)
		}
	}
	if _, found := decode(t, rec.Body.Bytes())["$schema"]; found {
		t.Errorf("body %q holds a $schema key", rec.Body.String())
	}
	if strings.Contains(string(mustOpenAPI(t)), "$schema") {
		t.Error("the document describes a $schema property")
	}
}

func mustOpenAPI(t *testing.T) []byte {
	t.Helper()
	document, err := server.OpenAPI()
	if err != nil {
		t.Fatal(err)
	}
	return document
}

// A generated client names its types after the document's schemas. Two bodies of one name are told apart by a number, given in
// the order the routes are registered, so that a new route would rename the type of one that stood before it.
func TestNoTwoBodiesOfTheDocumentShareAName(t *testing.T) {
	var document struct {
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(mustOpenAPI(t), &document); err != nil {
		t.Fatal(err)
	}

	if len(document.Components.Schemas) == 0 {
		t.Fatal("the document holds no schema, which cannot be right")
	}
	for name := range document.Components.Schemas {
		if first := strings.TrimRight(name, "0123456789"); first != name && document.Components.Schemas[first] != nil {
			t.Errorf("%s is another body named %s: name one of them", name, first)
		}
	}
}

// A generated client reads what an operation can answer from its document, so each says that any other answer is a
// problem: the refusals every route may give, the wrong host, the missing header and the failure the platform will not
// describe, are in no operation's own list.
func TestEveryOperationOfTheDocumentSaysThatAnyOtherAnswerIsAProblem(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			Responses   map[string]struct {
				Content map[string]json.RawMessage `json:"content"`
			} `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(mustOpenAPI(t), &document); err != nil {
		t.Fatal(err)
	}

	operations := 0
	for path, methods := range document.Paths {
		for method, operation := range methods {
			operations++
			if _, found := operation.Responses["default"].Content["application/problem+json"]; !found {
				t.Errorf("%s %s (%s) has no default response of application/problem+json", strings.ToUpper(method), path, operation.OperationID)
			}
		}
	}
	if operations == 0 {
		t.Fatal("the document holds no operation, which cannot be right")
	}
}

// An operation that takes a submit token is marked in the registry, which the check reads, and in the document, which a client
// reads: it lists the session and the bearer as the two ways in. Every other operation names neither, and the document defines
// both once.
func TestAnOperationThatTakesABearerSaysSoInTheRegistryAndTheDocument(t *testing.T) {
	routes.Atoms("things.write")
	a, reg := newAPI()
	handler := func(context.Context, *struct{}) (*okOutput, error) { return &okOutput{}, nil }
	api.RegisterBearer(a, reg, huma.Operation{OperationID: "submit", Method: http.MethodPost, Path: "/submit"}, "things.write", handler)
	api.Register(a, reg, huma.Operation{OperationID: "read", Method: http.MethodGet, Path: "/read"}, "things.write", handler)

	for _, route := range reg.Routes() {
		if want := route.Pattern == "/submit"; route.Bearer != want {
			t.Errorf("%s %s takes a bearer: %v, want %v", route.Method, route.Pattern, route.Bearer, want)
		}
	}
	paths := a.OpenAPI().Paths
	want := []map[string][]string{{api.CookieAuth: {}}, {api.BearerAuth: {}}}
	if got := paths["/submit"].Post.Security; !reflect.DeepEqual(got, want) {
		t.Errorf("the bearer operation's security is %v, want %v", got, want)
	}
	if got := paths["/read"].Get.Security; got != nil {
		t.Errorf("an operation that takes no token names the security %v", got)
	}
	schemes := a.OpenAPI().Components.SecuritySchemes
	if cookie := schemes[api.CookieAuth]; cookie == nil || cookie.Type != "apiKey" || cookie.In != "cookie" || cookie.Name != authn.CookieName {
		t.Errorf("the cookie scheme is %+v, want the session cookie %s", cookie, authn.CookieName)
	}
	if bearer := schemes[api.BearerAuth]; bearer == nil || bearer.Type != "http" || bearer.Scheme != "bearer" {
		t.Errorf("the bearer scheme is %+v, want http bearer", bearer)
	}
}

func TestAProblemCarriesItsDottedCode(t *testing.T) {
	a, reg := newAPI()
	api.Register(a, reg, huma.Operation{OperationID: "refuse", Method: http.MethodGet, Path: "/refuse"}, routes.Public,
		func(context.Context, *struct{}) (*okOutput, error) {
			return nil, problem.New(http.StatusNotFound, "project.not-found", "No such project.")
		})

	rec := httptest.NewRecorder()
	reg.Mux(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/refuse", nil))

	if rec.Code != http.StatusNotFound {
		t.Fatalf("answered %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("content type %q, want application/problem+json", got)
	}
	body := decode(t, rec.Body.Bytes())
	want := map[string]any{"type": "about:blank", "title": "No such project.", "status": float64(404), "code": "project.not-found"}
	if len(body) != len(want) {
		t.Errorf("body %v, want exactly %v: no detail, no errors", body, want)
	}
	for key, value := range want {
		if body[key] != value {
			t.Errorf("body[%q] = %v, want %v", key, body[key], value)
		}
	}
}

// The token service answers with the members RFC 6749 section 5.2 writes, and with the headers a client reads: both
// go out through Huma's error path as they do through the registry's.
func TestAProblemCarriesItsOAuthMembersAndItsHeadersOutOfAnOperation(t *testing.T) {
	a, reg := newAPI()
	api.Register(a, reg, huma.Operation{OperationID: "unavailable", Method: http.MethodGet, Path: "/unavailable"}, routes.Public,
		func(context.Context, *struct{}) (*okOutput, error) {
			p := problem.New(http.StatusServiceUnavailable, "token.issuer-unavailable", "Try again.").WithHeader("Retry-After", "30")
			p.OAuthError, p.ErrorDescription = "temporarily_unavailable", p.Title
			return nil, p
		})

	rec := httptest.NewRecorder()
	reg.Mux(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/unavailable", nil))

	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "30" {
		t.Errorf("answered %d with Retry-After %q, want 503 and 30", rec.Code, rec.Header().Get("Retry-After"))
	}
	if body := decode(t, rec.Body.Bytes()); body["error"] != "temporarily_unavailable" || body["error_description"] != "Try again." {
		t.Errorf("body %v, want error and error_description", body)
	}
}

func TestAnOperationItsClientAbandonedAnswers499(t *testing.T) {
	a, reg := newAPI()
	api.Register(a, reg, huma.Operation{OperationID: "abandoned", Method: http.MethodGet, Path: "/abandoned"}, routes.Public,
		func(context.Context, *struct{}) (*okOutput, error) {
			return nil, fmt.Errorf("reading the queue: %w", context.Canceled)
		})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	rec := httptest.NewRecorder()
	reg.Mux(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/abandoned", nil).WithContext(ctx))

	if rec.Code != 499 {
		t.Fatalf("answered %d %q, want 499", rec.Code, rec.Body.String())
	}
	if body := decode(t, rec.Body.Bytes()); body["code"] != "request.abandoned" || body["title"] != "The request was abandoned by its client." {
		t.Errorf("body %v, want the problem request.abandoned", body)
	}
}

func TestAProblemWithADetailCarriesIt(t *testing.T) {
	p := problem.New(http.StatusUnprocessableEntity, "decision.invalid", "locations: checked-elsewhere needs 1 to 16, each path:start-end")
	p.Detail = "3 given"
	encoded, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}

	if got := decode(t, encoded); got["detail"] != "3 given" || got["type"] != "about:blank" {
		t.Errorf("encoded %s, want the detail and the type", encoded)
	}
}

func TestHumasOwnRefusalsCarryDottedCodes(t *testing.T) {
	a, reg := newAPI()
	type rawInput struct{ RawBody []byte }
	type namedInput struct {
		Body struct {
			Name string `json:"name"`
		}
	}
	echo := func(context.Context, *rawInput) (*okOutput, error) { return &okOutput{}, nil }
	register := func(id, path string, op huma.Operation) {
		op.OperationID, op.Method, op.Path = id, http.MethodPost, path
		api.Register(a, reg, op, routes.Public, echo)
	}
	register("small", "/small", huma.Operation{MaxBodyBytes: 16})
	register("default-cap", "/default-cap", huma.Operation{})
	register("upload", "/upload", huma.Operation{
		MaxBodyBytes: 17,
		Metadata:     map[string]any{api.UploadOperation: true},
	})
	register("slow", "/slow", huma.Operation{BodyReadTimeout: 200 * time.Millisecond})
	api.Register(a, reg, huma.Operation{OperationID: "named", Method: http.MethodPost, Path: "/named"}, routes.Public,
		func(context.Context, *namedInput) (*okOutput, error) { return &okOutput{}, nil })
	srv := httptest.NewServer(reg.Mux(nil))
	t.Cleanup(srv.Close)

	post := func(t *testing.T, path, body string) (int, map[string]any) {
		t.Helper()
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(resp.Body); err != nil {
			t.Fatal(err)
		}
		if got := resp.Header.Get("Content-Type"); got != "application/problem+json" {
			t.Errorf("content type %q, want application/problem+json", got)
		}
		return resp.StatusCode, decode(t, buf.Bytes())
	}

	cases := []struct {
		name       string
		path, body string
		status     int
		code       string
		title      string
	}{
		{"a body over the operation's cap", "/small", strings.Repeat("x", 100), 413,
			"request.too-large", "The request is over the platform's cap of 16 bytes."},
		{"a body over Huma's default cap", "/default-cap", strings.Repeat("x", 2<<20), 413,
			"request.too-large", "The request is over the platform's cap of 1.0 MiB."},
		{"a body over an upload's cap", "/upload", strings.Repeat("x", 100), 413,
			"upload.too-large", "The result is over the platform's cap of 16 bytes."},
		{"a body Huma finds invalid", "/named", `{}`, 422,
			"request.invalid", "The request is not valid: body: expected required property name to be present."},
		{"a body that is no JSON", "/named", `{"name": `, 400,
			"request.invalid", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			status, body := post(t, tc.path, tc.body)

			if status != tc.status || body["status"] != float64(tc.status) {
				t.Errorf("status %d (body %v), want %d", status, body["status"], tc.status)
			}
			if body["code"] != tc.code {
				t.Errorf("code %v, want %s", body["code"], tc.code)
			}
			title, _ := body["title"].(string)
			if tc.title != "" && title != tc.title {
				t.Errorf("title %q, want %q", title, tc.title)
			}
			if tc.title == "" && !strings.HasPrefix(title, "The request is not valid: ") {
				t.Errorf("title %q, want Decision 34's request.invalid words", title)
			}
		})
	}

	t.Run("a body slower than its read timeout", func(t *testing.T) {
		conn, err := net.Dial("tcp", strings.TrimPrefix(srv.URL, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			t.Fatal(err)
		}
		// The headers promise 100 bytes, ten arrive, and the rest never does.
		if _, err := conn.Write([]byte("POST /slow HTTP/1.1\r\nHost: example.com\r\nContent-Type: application/json\r\nContent-Length: 100\r\n\r\n0123456789")); err != nil {
			t.Fatal(err)
		}

		resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var buf bytes.Buffer
		if _, err := buf.ReadFrom(resp.Body); err != nil {
			t.Fatal(err)
		}
		body := decode(t, buf.Bytes())

		if resp.StatusCode != http.StatusRequestTimeout || body["code"] != "request.timeout" {
			t.Fatalf("answered %d with %v, want 408 request.timeout", resp.StatusCode, body)
		}
		if want := "The request did not arrive within 200ms: try again."; body["title"] != want {
			t.Errorf("title %q, want %q", body["title"], want)
		}
	})
}

func TestRegisterNamesThePermissionInTheDocumentAndTheRegistry(t *testing.T) {
	a, reg := newAPI()
	api.Register(a, reg, huma.Operation{OperationID: "read", Method: http.MethodGet, Path: "/things"}, routes.Session,
		func(context.Context, *struct{}) (*okOutput, error) { return &okOutput{}, nil })

	operation := a.OpenAPI().Paths["/things"].Get
	if operation == nil || operation.Extensions["x-permission"] != "session" {
		t.Fatalf("the document's operation is %+v, want the extension x-permission: session", operation)
	}
	found := reg.Routes()
	if len(found) != 1 || found[0].Method != "GET" || found[0].Pattern != "/things" || found[0].Permission != routes.Session {
		t.Errorf("registry holds %+v, want GET /things with the permission session", found)
	}
}

func TestRegisterStepUpSaysSoInTheDocumentAndTheRegistry(t *testing.T) {
	routes.Atoms("things.read")
	a, reg := newAPI()
	handler := func(context.Context, *struct{}) (*okOutput, error) { return &okOutput{}, nil }
	api.RegisterStepUp(a, reg, huma.Operation{OperationID: "change", Method: http.MethodPut, Path: "/things"}, "things.read", handler)
	api.Register(a, reg, huma.Operation{OperationID: "read", Method: http.MethodGet, Path: "/things"}, "things.read", handler)

	item := a.OpenAPI().Paths["/things"]
	if got := item.Put.Extensions["x-step-up"]; got != true {
		t.Errorf("the document says x-step-up %v of the operation that asks for one, want true", got)
	}
	if got, said := item.Get.Extensions["x-step-up"]; said {
		t.Errorf("the document says x-step-up %v of an operation that asks for none, want nothing", got)
	}
	if found := reg.Routes(); len(found) != 2 || !found[0].StepUp || found[1].StepUp || found[0].Permission != "things.read" {
		t.Errorf("registry holds %+v, want the first to ask for a step-up and the second not", found)
	}
}

func TestRegisterHeldSaysSoInTheDocumentAndTheRegistry(t *testing.T) {
	routes.Atoms("things.read")
	a, reg := newAPI()
	handler := func(context.Context, *struct{}) (*okOutput, error) { return &okOutput{}, nil }
	api.RegisterHeld(a, reg, huma.Operation{OperationID: "held", Method: http.MethodGet, Path: "/things"}, "things.read", handler)
	api.Register(a, reg, huma.Operation{OperationID: "organization", Method: http.MethodPut, Path: "/things"}, "things.read", handler)
	api.Register(a, reg, huma.Operation{OperationID: "public", Method: http.MethodPost, Path: "/things"}, routes.Public, handler)

	item := a.OpenAPI().Paths["/things"]
	for name, tc := range map[string]struct {
		operation *huma.Operation
		want      any
	}{"held": {item.Get, "held"}, "organization": {item.Put, "organization"}, "public": {item.Post, nil}} {
		if got := tc.operation.Extensions["x-permission-of"]; got != tc.want {
			t.Errorf("the %s operation's x-permission-of is %v, want %v", name, got, tc.want)
		}
	}
	if found := reg.Routes(); len(found) != 3 || found[0].Of() != routes.Held || found[1].Of() != routes.Organization {
		t.Errorf("registry holds %+v, want the first held and the second the organization's", found)
	}
}

func TestConfigNamesTheModeAndTheVersion(t *testing.T) {
	get := func(t *testing.T, cfg config.Config) (map[string]any, *huma.Operation) {
		t.Helper()
		a, reg := newAPI()
		api.RegisterConfig(a, reg, cfg, "1.2.3", api.QuorumRange{}, nil)
		rec := httptest.NewRecorder()
		reg.Mux(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/config", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("answered %d: %s", rec.Code, rec.Body)
		}
		return decode(t, rec.Body.Bytes()), a.OpenAPI().Paths["/v1/config"].Get
	}

	t.Run("the local mode", func(t *testing.T) {
		body, operation := get(t, config.Config{CSPReportOnly: true})

		want := map[string]any{
			"version":       "1.2.3",
			"mode":          "local",
			"quorum":        map[string]any{"first": "", "last": ""},
			"cspReportOnly": true,
			"roles":         []any{},
		}
		if len(body) != len(want) {
			t.Errorf("body %v, want exactly %v: no issuer host in the local mode", body, want)
		}
		for key, value := range want {
			if got, _ := json.Marshal(body[key]); string(got) != mustJSON(t, value) {
				t.Errorf("body[%q] = %s, want %s", key, got, mustJSON(t, value))
			}
		}
		if operation.Extensions["x-permission"] != "public" {
			t.Errorf("the operation's permission is %v, want public", operation.Extensions["x-permission"])
		}
	})

	t.Run("the OIDC mode", func(t *testing.T) {
		body, _ := get(t, config.Config{OIDC: &config.OIDC{Issuer: "https://keycloak.example.com/realms/example"}})

		if body["mode"] != "oidc" || body["issuerHost"] != "keycloak.example.com" || body["cspReportOnly"] != false {
			t.Errorf("body %v, want mode oidc, the issuer's host and report-only false", body)
		}
	})

	t.Run("a configuration the issuer is not a URL of", func(t *testing.T) {
		body, _ := get(t, config.Config{OIDC: &config.OIDC{Issuer: "://"}})

		if _, found := body["issuerHost"]; found || body["mode"] != "oidc" {
			t.Errorf("body %v, want the mode and no host", body)
		}
	})
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	encoded, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

func TestConfigNamesTheReleasesOfQuorumTheServerReads(t *testing.T) {
	a, reg := newAPI()
	api.RegisterConfig(a, reg, config.Config{}, "1.2.3", api.QuorumRange{First: "0.18.0", Last: "0.21.1"}, nil)
	rec := httptest.NewRecorder()

	reg.Mux(nil).ServeHTTP(rec, httptest.NewRequest("GET", "/v1/config", nil))

	body := decode(t, rec.Body.Bytes())
	if got, want := mustJSON(t, body["quorum"]), `{"first":"0.18.0","last":"0.21.1"}`; got != want {
		t.Errorf("quorum = %s, want %s", got, want)
	}
}

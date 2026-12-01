package authz_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	publicHost = "localhost:8080"
	issuer     = "https://keycloak.example.com/realms/example"
)

func localConfig() config.Config {
	return config.Config{
		Listen:         "127.0.0.1:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "http", Host: publicHost},
		Role:           "api",
		CSPReportOnly:  true,
	}
}

// shell stands for the web app, so that the registry holds its routes too.
var shell = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "the shell") })

// platform is the server as it runs behind its port: the database, the sessions it
// begins and every route of the registry, with the checks of every request.
type platform struct {
	t        *testing.T
	db       *dbtest.DB
	store    *store.Store
	sessions *authn.Sessions
	handler  http.Handler
	registry *routes.Registry
	api      huma.API
}

// start makes a platform on a database of its own. extra holds routes the platform does not
// have yet, which a test adds to the registry to run its checks on them.
func start(t *testing.T, extra *routes.Registry) *platform {
	t.Helper()
	d := dbtest.New(t)
	st := d.Store(t)
	sessions := &authn.Sessions{Store: st, Idle: time.Hour, Max: 12 * time.Hour}
	deps := server.Deps{Store: st, Sessions: sessions, Registry: extra, Web: shell}
	registry, api := server.Build(localConfig(), deps)
	return &platform{t: t, db: d, store: st, sessions: sessions, handler: server.Handler(localConfig(), deps), registry: registry, api: api}
}

// signIn is a person who signs in as the OIDC mode lets them, and holds the role given,
// or none when it is empty. It returns the cookie their session is kept by, and who the
// platform knows them as.
func (p *platform) signIn(subject string, role authz.Role) (*http.Cookie, authn.Principal) {
	p.t.Helper()
	ctx := context.Background()
	rec := httptest.NewRecorder()
	person := authn.Principal{Issuer: issuer, Subject: subject, Name: subject}
	if err := p.sessions.Begin(ctx, rec, person, "oidc", nil, "", "", nil); err != nil {
		p.t.Fatalf("signing %s in: %v", subject, err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		p.t.Fatalf("signing %s in set %d cookies, want the session's", subject, len(cookies))
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookies[0])
	person, err := p.sessions.Resolve(ctx, req)
	if err != nil {
		p.t.Fatalf("resolving %s's session: %v", subject, err)
	}
	if role != "" {
		err := p.store.WithOrg(ctx, func(q *db.Queries) error {
			return q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: person.ID, Relation: string(role)})
		})
		if err != nil {
			p.t.Fatalf("giving %s the role %s: %v", subject, role, err)
		}
	}
	return cookies[0], person
}

// do sends a request to the app's port as the platform's own page would, with the cookie
// and the JSON body given, either of which may be empty.
func (p *platform) do(method, target string, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	p.t.Helper()
	req := httptest.NewRequest(method, "http://"+publicHost+target, strings.NewReader(body))
	req.Header.Set("X-Quorum-Platform", "1")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	p.handler.ServeHTTP(rec, req)
	return rec
}

// problemOf is the problem a response is, which it must be as the API answers it.
func problemOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("content type %q, want application/problem+json (status %d, body %q)", got, rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %q is no JSON: %v", rec.Body, err)
	}
	return body
}

var placeholder = regexp.MustCompile(`\{[^}]*\}`)

// concrete is a route's pattern as a request would name it: the project a slug, the
// principal an id, every other wildcard a word.
func concrete(pattern string) string {
	named := strings.NewReplacer("{project}", "alpha", "{principal}", uuid.NewString(), "{run}", "1", "{finding}", "1", "{$}", "").Replace(pattern)
	return placeholder.ReplaceAllString(named, "x")
}

func TestEveryRouteNamesAPermissionTheTableKnows(t *testing.T) {
	p := start(t, nil)

	// What the roles' table grants to anyone: the admin holds every permission of it.
	granted := authz.PermissionsOf(authz.Admin)
	atoms := 0
	for _, route := range p.registry.Routes() {
		name := route.Method + " " + route.Pattern
		if !routes.KnownPermission(route.Permission) {
			t.Errorf("%s names %q, which no route may name", name, route.Permission)
			continue
		}
		if route.Permission == routes.Public || route.Permission == routes.Session {
			continue
		}
		atoms++
		if !slices.Contains(granted, route.Permission) {
			t.Errorf("%s names %q, which no role of the table holds: nobody could reach it", name, route.Permission)
		}
	}
	if atoms < 2 {
		t.Errorf("the registry holds %d routes that need a role, want at least the two of the members", atoms)
	}

	// The document says what the registry says: each operation's x-permission is its route's.
	registered := map[string]routes.Permission{}
	for _, route := range p.registry.Routes() {
		registered[route.Method+" "+route.Pattern] = route.Permission
	}
	operations := 0
	for path, item := range p.api.OpenAPI().Paths {
		for method, op := range map[string]*huma.Operation{
			http.MethodGet: item.Get, http.MethodPut: item.Put, http.MethodPost: item.Post, http.MethodDelete: item.Delete,
		} {
			if op == nil {
				continue
			}
			operations++
			if got := op.Extensions["x-permission"]; got != string(registered[method+" "+path]) {
				t.Errorf("%s %s: the document says x-permission %v, the registry %q", method, path, got, registered[method+" "+path])
			}
		}
	}
	if operations == 0 {
		t.Error("the document describes no operation, which cannot be right")
	}

	for _, reserved := range []routes.Permission{"findings.export", "proofs.view", "keys.manage", "audit.read"} {
		if routes.KnownPermission(reserved) {
			t.Errorf("%s is known, but it is reserved for a later version: a route naming it would be served to nobody", reserved)
		}
	}
}

func TestEveryRouteButThePublicOnesRefusesAnAnonymousRequest(t *testing.T) {
	p := start(t, nil)

	refused := 0
	for _, route := range p.registry.Routes() {
		if route.Permission == routes.Public {
			continue
		}
		refused++
		t.Run(route.Method+" "+route.Pattern, func(t *testing.T) {
			rec := p.do(route.Method, concrete(route.Pattern), nil, "")

			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("answered %d %q, want 401", rec.Code, rec.Body)
			}
			if body := problemOf(t, rec); body["code"] != "auth.required" || body["title"] != "Sign in first." {
				t.Errorf("problem %v, want auth.required with Decision 34's title", body)
			}
		})
	}
	if refused < 4 {
		t.Errorf("checked %d routes, want at least the sign-out, /v1/me and the two of the members", refused)
	}
}

func TestAPersonWithNoRoleReachesTheSessionRoutesAlone(t *testing.T) {
	p := start(t, nil)

	checked := map[routes.Permission]int{}
	for _, route := range p.registry.Routes() {
		if route.Permission == routes.Public {
			continue
		}
		t.Run(route.Method+" "+route.Pattern, func(t *testing.T) {
			cookie, _ := p.signIn("nobody", "")
			checked[route.Permission]++

			rec := p.do(route.Method, concrete(route.Pattern), cookie, "")

			if route.Permission == routes.Session {
				if rec.Code != http.StatusOK {
					t.Fatalf("a session route answered %d %q to a person with no role, want 200", rec.Code, rec.Body)
				}
				return
			}
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s answered %d %q to a person with no role, want 403", route.Permission, rec.Code, rec.Body)
			}
			if body := problemOf(t, rec); body["code"] != "authz.denied" || body["title"] != "Your role cannot do this." {
				t.Errorf("problem %v, want authz.denied with Decision 34's title", body)
			}
		})
	}
	if checked[routes.Session] < 2 || len(checked) < 3 {
		t.Errorf("checked %v, want the sign-out and /v1/me and at least two atoms", checked)
	}
}

func TestPermissionsOfEachRoleAreDecision21s(t *testing.T) {
	viewer := []routes.Permission{"projects.read", "runs.read", "findings.read"}
	triager := append(slices.Clone(viewer), "runs.upload", "decisions.write")
	admin := append(slices.Clone(triager), "projects.write", "members.read", "members.write", "settings.read")

	for _, tc := range []struct {
		role authz.Role
		want []routes.Permission
	}{
		{authz.Viewer, viewer},
		{authz.Triager, triager},
		{authz.Admin, admin},
		{"", nil},
		{"owner", nil},
		{"ADMIN", nil},
	} {
		t.Run("role "+string(tc.role), func(t *testing.T) {
			got := authz.PermissionsOf(tc.role)

			if len(got) != len(tc.want) || !slices.Equal(sorted(got), sorted(tc.want)) {
				t.Errorf("PermissionsOf(%q) = %v, want %v", tc.role, got, tc.want)
			}
		})
	}

	t.Run("the list is the caller's to change", func(t *testing.T) {
		first := authz.PermissionsOf(authz.Viewer)
		first[0] = "members.write"

		if second := authz.PermissionsOf(authz.Viewer); slices.Contains(second, "members.write") {
			t.Errorf("a caller's change to the list reached the next: %v", second)
		}
	})

	t.Run("a reserved name is granted to no role", func(t *testing.T) {
		for _, role := range []authz.Role{authz.Viewer, authz.Triager, authz.Admin} {
			for _, reserved := range []routes.Permission{"findings.export", "proofs.view", "keys.manage", "audit.read"} {
				if slices.Contains(authz.PermissionsOf(role), reserved) {
					t.Errorf("%s holds %s, which is reserved for a later version", role, reserved)
				}
			}
		}
	})

	t.Run("every atom is known to the routes", func(t *testing.T) {
		for _, permission := range admin {
			if !routes.KnownPermission(permission) {
				t.Errorf("%s is in the table and no route may name it", permission)
			}
		}
	})
}

func sorted(permissions []routes.Permission) []routes.Permission {
	out := slices.Clone(permissions)
	slices.Sort(out)
	return out
}

func TestCheckDecidesEachPermissionAsItsNamesItAndFailsClosed(t *testing.T) {
	p := start(t, nil)
	ctx := context.Background()
	checker := authz.New(p.store)
	_, viewer := p.signIn("viewer", authz.Viewer)
	_, admin := p.signIn("admin", authz.Admin)
	_, nobody := p.signIn("nobody", "")
	organization := authz.Object{Kind: authz.KindOrganization, ID: p.store.Org()}
	project := authz.Object{Kind: authz.KindProject, ID: uuid.New()}

	cases := []struct {
		name       string
		checker    *authz.Checker
		principal  authn.Principal
		permission routes.Permission
		object     authz.Object
		status     int
		code       string
	}{
		{"public, to anyone", checker, authn.Principal{}, routes.Public, organization, 0, ""},
		{"session, to a person with no role", checker, nobody, routes.Session, organization, 0, ""},
		{"session, with no one", checker, authn.Principal{}, routes.Session, organization, 401, "auth.required"},
		{"an atom, with no one", checker, authn.Principal{}, authz.ProjectsRead, organization, 401, "auth.required"},
		{"an atom a viewer holds", checker, viewer, authz.ProjectsRead, organization, 0, ""},
		{"an atom a viewer holds, of a project", checker, viewer, authz.ProjectsRead, project, 0, ""},
		{"an atom a viewer does not hold", checker, viewer, authz.MembersWrite, organization, 403, "authz.denied"},
		{"an atom a viewer does not hold, of a project", checker, viewer, authz.RunsUpload, project, 403, "authz.denied"},
		{"an atom, to a person with no role", checker, nobody, authz.ProjectsRead, organization, 403, "authz.denied"},
		{"an atom an admin holds", checker, admin, authz.MembersWrite, organization, 0, ""},
		{"a permission no route may name", checker, admin, "findings.export", organization, 403, "authz.denied"},
		{"an empty permission", checker, admin, "", organization, 403, "authz.denied"},
		{"an object of no known kind", checker, admin, authz.ProjectsRead, authz.Object{Kind: "team", ID: uuid.New()}, 403, "authz.denied"},
		{"an object of no kind", checker, admin, authz.ProjectsRead, authz.Object{}, 403, "authz.denied"},
		{"an atom, with no database to read the role from", authz.New(nil), admin, authz.ProjectsRead, organization, 403, "authz.denied"},
		{"public, with no database", authz.New(nil), authn.Principal{}, routes.Public, organization, 0, ""},
		{"session, with no database", authz.New(nil), nobody, routes.Session, organization, 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.checker.Check(ctx, tc.principal, tc.permission, tc.object)

			if tc.status == 0 {
				if err != nil {
					t.Fatalf("Check refused: %v", err)
				}
				return
			}
			var refusal interface{ GetStatus() int }
			if err == nil || !asStatus(err, &refusal) || refusal.GetStatus() != tc.status {
				t.Fatalf("Check = %v, want a %d problem", err, tc.status)
			}
			if got := fmt.Sprint(err); !strings.HasPrefix(got, tc.code+": ") {
				t.Errorf("Check = %q, want the code %s", got, tc.code)
			}
		})
	}
}

// asStatus finds the status of the problem an error is.
func asStatus(err error, target *interface{ GetStatus() int }) bool {
	status, ok := err.(interface{ GetStatus() int })
	if ok {
		*target = status
	}
	return ok
}

func TestARoleThatCannotBeReadIsNeverAnOpenDoor(t *testing.T) {
	p := start(t, nil)
	_, admin := p.signIn("admin", authz.Admin)
	checker := authz.New(p.store)
	organization := authz.Object{Kind: authz.KindOrganization, ID: p.store.Org()}
	if err := checker.Check(context.Background(), admin, authz.MembersRead, organization); err != nil {
		t.Fatalf("an admin was refused: %v", err)
	}

	// The database goes away between the sign-in and the next request.
	p.store.Close()
	err := checker.Check(context.Background(), admin, authz.MembersRead, organization)

	var refusal interface{ GetStatus() int }
	if err == nil {
		t.Fatal("Check allowed a request whose role it could not read")
	}
	if asStatus(err, &refusal) {
		t.Errorf("Check answered %v, a problem of status %d, where the platform's own failure is no refusal of the person's", err, refusal.GetStatus())
	}
}

func TestARoleReadIsAsCurrentAsTheRequest(t *testing.T) {
	p := start(t, nil)
	cookie, person := p.signIn("ada", authz.Admin)
	if rec := p.do("GET", "/v1/admin/members", cookie, ""); rec.Code != http.StatusOK {
		t.Fatalf("an admin's GET /v1/admin/members answered %d %q, want 200", rec.Code, rec.Body)
	}

	ctx := context.Background()
	err := p.store.WithOrg(ctx, func(q *db.Queries) error {
		return q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: person.ID, Relation: "viewer"})
	})
	if err != nil {
		t.Fatal(err)
	}

	rec := p.do("GET", "/v1/admin/members", cookie, "")
	if rec.Code != http.StatusForbidden {
		t.Errorf("the same session answered %d %q after the role was lowered, want 403 at once", rec.Code, rec.Body)
	}
}

func TestTheObjectOfARouteIsTheOrganizationOrTheProjectItsPathNames(t *testing.T) {
	p := start(t, nil)
	ctx := context.Background()
	checker := authz.New(p.store)
	project := addProject(t, p, "alpha")

	cases := []struct {
		name    string
		pattern string
		values  map[string]string
		want    authz.Object
	}{
		{"a route of the organization", "/v1/projects", nil, authz.Object{Kind: authz.KindOrganization, ID: p.store.Org()}},
		{"a route of the admin", "/v1/admin/members/{principal}", map[string]string{"principal": uuid.NewString()}, authz.Object{Kind: authz.KindOrganization, ID: p.store.Org()}},
		{"a route of a project", "/v1/projects/{project}/runs", map[string]string{"project": "alpha"}, authz.Object{Kind: authz.KindProject, ID: project}},
		{"a route of a project that does not exist", "/v1/projects/{project}", map[string]string{"project": "nowhere"}, authz.Object{Kind: authz.KindProject}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://"+publicHost+"/", nil)
			for name, value := range tc.values {
				req.SetPathValue(name, value)
			}

			got, err := checker.ObjectOf(req.WithContext(ctx), routes.Route{Method: "GET", Pattern: tc.pattern})

			if err != nil || got != tc.want {
				t.Errorf("ObjectOf = %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}

// addProject writes a project of the organization, as the owner does, and returns its id.
// Nothing of the platform writes one yet.
func addProject(t *testing.T, p *platform, slug string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	owner := p.db.Connect(t, p.db.OwnerConfig)
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Forced row-level security binds the owner too.
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", p.store.Org().String()); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, "insert into projects (org_id, slug, name) values ($1, $2, $2) returning id", p.store.Org(), slug).Scan(&id)
	if err != nil {
		t.Fatalf("writing the project %s: %v", slug, err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return id
}

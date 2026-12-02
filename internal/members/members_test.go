package members_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

const (
	publicHost = "platform.example.com"
	issuer     = "https://keycloak.example.com/realms/example"
)

// lockedBuffer is a log destination the server's goroutines and a test can both use.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// platform is the server in the OIDC mode as it runs behind its port: the database, the
// sessions it begins, and the hooks the server wires into them.
type platform struct {
	t        *testing.T
	db       *dbtest.DB
	store    *store.Store
	sessions *authn.Sessions
	handler  http.Handler
	logs     *lockedBuffer
}

// start makes a platform on a database of its own, whose first admin is named by bootstrap.
func start(t *testing.T, bootstrap string) *platform {
	t.Helper()
	d := dbtest.New(t)
	st := d.Store(t)
	logs := &lockedBuffer{}
	cfg := config.Config{
		Listen:         "0.0.0.0:8080",
		InternalListen: "127.0.0.1:9090",
		PublicURL:      &url.URL{Scheme: "https", Host: publicHost},
		Role:           "api",
		OIDC:           &config.OIDC{Issuer: issuer},
		BootstrapAdmin: bootstrap,
		CSPReportOnly:  true,
	}
	sessions := &authn.Sessions{Store: st, Idle: time.Hour, Max: 12 * time.Hour}
	deps := server.Deps{
		Store: st, Sessions: sessions, Web: http.NotFoundHandler(),
		Logger: slog.New(slog.NewJSONHandler(logs, nil)),
	}
	return &platform{t: t, db: d, store: st, sessions: sessions, handler: server.Handler(cfg, deps), logs: logs}
}

// signInAt is a person who signs in at an issuer, with the role given or none when it is
// empty: the cookie their session is kept by, and who the platform knows them as.
func (p *platform) signInAt(at, subject string, role authz.Role) (*http.Cookie, authn.Principal) {
	p.t.Helper()
	ctx := context.Background()
	rec := httptest.NewRecorder()
	person := authn.Principal{Issuer: at, Subject: subject, Name: strings.ToUpper(subject[:1]) + subject[1:]}
	if err := p.sessions.Begin(ctx, rec, person, "oidc", nil, "", "", nil); err != nil {
		p.t.Fatalf("signing %s in: %v", subject, err)
	}
	cookie := rec.Result().Cookies()[0]
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(cookie)
	person, err := p.sessions.Resolve(ctx, req)
	if err != nil {
		p.t.Fatalf("resolving %s's session: %v", subject, err)
	}
	if role != "" {
		p.setRole(person.ID, role)
	}
	return cookie, person
}

func (p *platform) signIn(subject string, role authz.Role) (*http.Cookie, authn.Principal) {
	p.t.Helper()
	return p.signInAt(issuer, subject, role)
}

// setRole gives a principal a role as the store holds it, round the API.
func (p *platform) setRole(principal uuid.UUID, role authz.Role) {
	p.t.Helper()
	ctx := context.Background()
	err := p.store.WithOrg(ctx, func(q *db.Queries) error {
		return q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: principal, Relation: string(role)})
	})
	if err != nil {
		p.t.Fatalf("giving %s the role %s: %v", principal, role, err)
	}
}

func (p *platform) do(method, target string, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	p.t.Helper()
	req := httptest.NewRequest(method, "https://"+publicHost+target, strings.NewReader(body))
	req.Header.Set("X-Quorum-Platform", "1")
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	p.handler.ServeHTTP(rec, req)
	return rec
}

// setRoleThroughTheAPI is an admin's PUT of a member's role.
func (p *platform) setRoleThroughTheAPI(admin *http.Cookie, principal uuid.UUID, role string) *httptest.ResponseRecorder {
	p.t.Helper()
	return p.do(http.MethodPut, "/v1/admin/members/"+principal.String(), admin, fmt.Sprintf(`{"role":%q}`, role))
}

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

// memberOf is a member as the API wrote it, read strictly: a field it does not name is a
// field the document does not promise.
type memberOf struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	IssuerHost string `json:"issuerHost"`
	Subject    string `json:"subject"`
	Role       string `json:"role"`
	LastSeenAt string `json:"lastSeenAt"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	decoder := json.NewDecoder(rec.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&out); err != nil {
		t.Fatalf("body %q is not what the document promises: %v", rec.Body, err)
	}
	return out
}

func meOf(t *testing.T, p *platform, cookie *http.Cookie) (role string, permissions []string) {
	t.Helper()
	rec := p.do(http.MethodGet, "/v1/me", cookie, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/me answered %d %q", rec.Code, rec.Body)
	}
	var me struct {
		Role        string   `json:"role"`
		Permissions []string `json:"permissions"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil {
		t.Fatal(err)
	}
	return me.Role, me.Permissions
}

func TestAnAdminSetsAndRemovesARole(t *testing.T) {
	p := start(t, "")
	admin, adminPerson := p.signIn("grace", authz.Admin)
	ada, adaPerson := p.signIn("ada", "")

	t.Run("the list names each person with their role, and none with no role", func(t *testing.T) {
		rec := p.do(http.MethodGet, "/v1/admin/members", admin, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q, want 200", rec.Code, rec.Body)
		}
		listed := decode[[]memberOf](t, rec)

		if len(listed) != 2 {
			t.Fatalf("listed %d members, want the 2 who signed in: %+v", len(listed), listed)
		}
		// By name: Ada before Grace.
		want := []memberOf{
			{ID: adaPerson.ID.String(), Name: "Ada", IssuerHost: "keycloak.example.com", Subject: "ada", Role: "none"},
			{ID: adminPerson.ID.String(), Name: "Grace", IssuerHost: "keycloak.example.com", Subject: "grace", Role: "admin"},
		}
		for i := range want {
			if _, err := time.Parse(time.RFC3339, listed[i].LastSeenAt); err != nil {
				t.Errorf("member %d's lastSeenAt %q is no time: %v", i, listed[i].LastSeenAt, err)
			}
			listed[i].LastSeenAt = ""
			if listed[i] != want[i] {
				t.Errorf("member %d is %+v, want %+v", i, listed[i], want[i])
			}
		}
	})

	t.Run("a role is given, shown to its holder at once, changed and removed", func(t *testing.T) {
		for _, role := range []string{"viewer", "triager", "admin", "viewer"} {
			rec := p.setRoleThroughTheAPI(admin, adaPerson.ID, role)
			if rec.Code != http.StatusOK {
				t.Fatalf("setting %s answered %d %q, want 200", role, rec.Code, rec.Body)
			}
			if got := decode[memberOf](t, rec); got.ID != adaPerson.ID.String() || got.Role != role || got.Subject != "ada" {
				t.Errorf("setting %s answered %+v, want Ada with the role", role, got)
			}

			shown, permissions := meOf(t, p, ada)
			var want []string
			for _, permission := range authz.PermissionsOf(authz.Role(role)) {
				want = append(want, string(permission))
			}
			if shown != role || strings.Join(sortedCopy(permissions), " ") != strings.Join(sortedCopy(want), " ") {
				t.Errorf("after %s, /v1/me shows %q with %v, want the role and %v", role, shown, permissions, want)
			}
		}

		rec := p.setRoleThroughTheAPI(admin, adaPerson.ID, "none")
		if rec.Code != http.StatusOK || decode[memberOf](t, rec).Role != "none" {
			t.Fatalf("removing the role answered %d %q, want 200 and none", rec.Code, rec.Body)
		}
		if role, permissions := meOf(t, p, ada); role != "" || len(permissions) != 0 {
			t.Errorf("after the role was removed, /v1/me shows %q with %v, want none", role, permissions)
		}
		if rec := p.do(http.MethodGet, "/v1/admin/members", ada, ""); rec.Code != http.StatusForbidden {
			t.Errorf("a person whose role was removed read the members: %d", rec.Code)
		}
	})

	t.Run("the membership names who gave it", func(t *testing.T) {
		if rec := p.setRoleThroughTheAPI(admin, adaPerson.ID, "triager"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}
		ctx := context.Background()
		owner := p.db.Connect(t, p.db.OwnerConfig)
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", p.store.Org().String()); err != nil {
			t.Fatal(err)
		}
		var by uuid.UUID
		err = tx.QueryRow(ctx, "select created_by from memberships where subject_id = $1", adaPerson.ID).Scan(&by)
		if err != nil || by != adminPerson.ID {
			t.Errorf("the membership was given by %v (%v), want %v", by, err, adminPerson.ID)
		}
	})

	t.Run("only an admin sets a role", func(t *testing.T) {
		p.setRole(adaPerson.ID, authz.Triager)
		for _, role := range []authz.Role{"", authz.Viewer, authz.Triager} {
			cookie, _ := p.signIn("other-"+string(role), role)

			rec := p.setRoleThroughTheAPI(cookie, adaPerson.ID, "admin")
			if rec.Code != http.StatusForbidden {
				t.Errorf("a person holding %q set a role: %d %q, want 403", role, rec.Code, rec.Body)
			}
			if rec := p.do(http.MethodGet, "/v1/admin/members", cookie, ""); rec.Code != http.StatusForbidden {
				t.Errorf("a person holding %q read the members: %d, want 403", role, rec.Code)
			}
		}
		if got := roleOf(t, p, adaPerson.ID); got != "triager" {
			t.Errorf("Ada holds %q after the refused requests, want triager as it was", got)
		}
	})

	t.Run("a request that is wrong is refused with its words", func(t *testing.T) {
		for _, tc := range []struct {
			name, target, body string
			status             int
			code, title        string
		}{
			{"a role that does not exist", adaPerson.ID.String(), `{"role":"owner"}`, 422, "request.invalid", ""},
			{"no role", adaPerson.ID.String(), `{}`, 422, "request.invalid", ""},
			{"a principal that is no id", "ada", `{"role":"viewer"}`, 422, "request.invalid", ""},
			{"a principal nobody knows", uuid.NewString(), `{"role":"viewer"}`, 404, "member.not-found", "No such member."},
		} {
			t.Run(tc.name, func(t *testing.T) {
				rec := p.do(http.MethodPut, "/v1/admin/members/"+tc.target, admin, tc.body)

				if rec.Code != tc.status {
					t.Fatalf("answered %d %q, want %d", rec.Code, rec.Body, tc.status)
				}
				body := problemOf(t, rec)
				if body["code"] != tc.code || (tc.title != "" && body["title"] != tc.title) {
					t.Errorf("problem %v, want %s %q", body, tc.code, tc.title)
				}
			})
		}
	})

	t.Run("a person of another organization is no one's to give a role", func(t *testing.T) {
		other := p.db.SecondOrg(t)
		// Another organization's principal has an id this one's admin can name, and the
		// policy shows this organization's rows alone.
		ctx := context.Background()
		owner := p.db.Connect(t, p.db.OwnerConfig)
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", other.String()); err != nil {
			t.Fatal(err)
		}
		var stranger uuid.UUID
		if err := tx.QueryRow(ctx, "insert into principals (org_id, issuer, subject) values ($1, $2, 'ada') returning id", other, issuer).Scan(&stranger); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}

		rec := p.setRoleThroughTheAPI(admin, stranger, "admin")

		if rec.Code != http.StatusNotFound || problemOf(t, rec)["code"] != "member.not-found" {
			t.Errorf("answered %d %q, want 404 member.not-found", rec.Code, rec.Body)
		}
	})
}

func sortedCopy(in []string) []string {
	out := slices.Clone(in)
	slices.Sort(out)
	return out
}

// roleOf is the role a principal holds, as the store says.
func roleOf(t *testing.T, p *platform, principal uuid.UUID) string {
	t.Helper()
	ctx := context.Background()
	var role string
	err := p.store.WithOrgRead(ctx, func(q *db.Queries) error {
		got, err := q.GetOrganizationRole(ctx, principal)
		if err != nil && !errors.Is(err, store.ErrNoRows) {
			return err
		}
		role = got
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return role
}

func TestTheLastAdminCannotBeRemovedOrLowered(t *testing.T) {
	p := start(t, "")
	grace, graceP := p.signIn("grace", authz.Admin)

	t.Run("the only admin keeps the role against being lowered or removed", func(t *testing.T) {
		for _, role := range []string{"triager", "viewer", "none"} {
			rec := p.setRoleThroughTheAPI(grace, graceP.ID, role)

			if rec.Code != http.StatusConflict {
				t.Fatalf("lowering the last admin to %s answered %d %q, want 409", role, rec.Code, rec.Body)
			}
			body := problemOf(t, rec)
			if body["code"] != "member.last-admin" || body["title"] != "The organization keeps at least one admin." {
				t.Errorf("problem %v, want member.last-admin with Decision 34's title", body)
			}
			if got := roleOf(t, p, graceP.ID); got != "admin" {
				t.Fatalf("the role is %q after the refusal, want admin", got)
			}
		}
		if rec := p.setRoleThroughTheAPI(grace, graceP.ID, "admin"); rec.Code != http.StatusOK {
			t.Errorf("setting the last admin to admin answered %d %q, want 200: nothing is lowered", rec.Code, rec.Body)
		}
	})

	t.Run("a second admin lets the first step down, and the second is then the last", func(t *testing.T) {
		ada, adaP := p.signIn("ada", "")
		if rec := p.setRoleThroughTheAPI(grace, adaP.ID, "admin"); rec.Code != http.StatusOK {
			t.Fatalf("promoting a second admin answered %d %q", rec.Code, rec.Body)
		}
		if rec := p.setRoleThroughTheAPI(grace, graceP.ID, "viewer"); rec.Code != http.StatusOK {
			t.Fatalf("an admin stepping down with another in place answered %d %q, want 200", rec.Code, rec.Body)
		}
		for _, role := range []string{"viewer", "none"} {
			if rec := p.setRoleThroughTheAPI(ada, adaP.ID, role); rec.Code != http.StatusConflict {
				t.Errorf("the second admin, now the last, lowered to %s: %d %q, want 409", role, rec.Code, rec.Body)
			}
		}
		// The first admin is a viewer now, and cannot lower anyone.
		if rec := p.setRoleThroughTheAPI(grace, adaP.ID, "viewer"); rec.Code != http.StatusForbidden {
			t.Errorf("a person who stepped down lowered the last admin: %d %q, want 403", rec.Code, rec.Body)
		}
	})

	// Two admins lowering each other at once: whichever the platform serves first, the second
	// finds the first's change. Through the whole server, the second is refused as no admin any
	// more (403) or as the last (409); with the check taken out, so that both reach the handler
	// whatever the order, the second is always the last, and refused with 409.
	race := func(t *testing.T, p *platform, answer func(by *http.Cookie, target uuid.UUID) int, allowed ...int) {
		t.Helper()
		a, aP := p.signIn("alice", authz.Admin)
		b, bP := p.signIn("bruno", authz.Admin)

		for round := 0; round < 20; round++ {
			p.setRole(aP.ID, authz.Admin)
			p.setRole(bP.ID, authz.Admin)
			var wg sync.WaitGroup
			var codes [2]int
			begin := make(chan struct{})
			for i, attempt := range []struct {
				by     *http.Cookie
				target uuid.UUID
			}{{a, bP.ID}, {b, aP.ID}} {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-begin
					codes[i] = answer(attempt.by, attempt.target)
				}()
			}
			close(begin)
			wg.Wait()

			ok := 0
			for _, code := range codes {
				if code == http.StatusOK {
					ok++
				} else if !slices.Contains(allowed, code) {
					t.Fatalf("round %d: the two answered %v, want one 200 and the other of %v", round, codes, allowed)
				}
			}
			admins := 0
			for _, id := range []uuid.UUID{aP.ID, bP.ID} {
				if roleOf(t, p, id) == "admin" {
					admins++
				}
			}
			if ok != 1 || admins != 1 {
				t.Fatalf("round %d: the two answered %v and %d admins are left, want one 200 and one admin", round, codes, admins)
			}
		}
	}

	t.Run("two admins lowering each other at once leave one, through the whole server", func(t *testing.T) {
		p := start(t, "")
		race(t, p, func(by *http.Cookie, target uuid.UUID) int {
			return p.setRoleThroughTheAPI(by, target, "viewer").Code
		}, http.StatusForbidden, http.StatusConflict)
	})

	t.Run("two admins lowering each other at once leave one, whichever the handler serves first", func(t *testing.T) {
		p := start(t, "")
		reg := &routes.Registry{}
		members.Register(api.New(reg, "test"), reg, p.store, issuer)
		handler := authn.Middleware(p.sessions)(reg.Mux(nil))
		race(t, p, func(by *http.Cookie, target uuid.UUID) int {
			req := httptest.NewRequest(http.MethodPut, "/v1/admin/members/"+target.String(), strings.NewReader(`{"role":"viewer"}`))
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(by)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			return rec.Code
		}, http.StatusConflict)
	})
}

func TestTheBootstrapAdminIsWrittenOnceWhileNoAdminExists(t *testing.T) {
	const line = "the first admin is ada, from QUORUM_PLATFORM_BOOTSTRAP_ADMIN"
	announced := func(p *platform) int { return strings.Count(p.logs.String(), line) }

	t.Run("it is written at that subject's sign-in and logged once", func(t *testing.T) {
		p := start(t, "ada")

		cookie, person := p.signIn("ada", "")

		if got := roleOf(t, p, person.ID); got != "admin" {
			t.Fatalf("the bootstrap admin holds %q after signing in, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
		if got := announced(p); got != 1 {
			t.Fatalf("the log says it %d times, want once: %s", got, p.logs)
		}
		var record map[string]any
		for _, raw := range strings.Split(strings.TrimSpace(p.logs.String()), "\n") {
			var r map[string]any
			if json.Unmarshal([]byte(raw), &r) == nil && strings.HasPrefix(fmt.Sprint(r["msg"]), "the first admin") {
				record = r
			}
		}
		if record == nil || record["msg"] != line || record["level"] != "INFO" {
			t.Errorf("the record is %v, want the line at info", record)
		}

		// Signing in again: an admin exists, so nothing is written or said again.
		p.signIn("ada", "")
		if got := announced(p); got != 1 {
			t.Errorf("a second sign-in said it again: %d times", got)
		}
	})

	t.Run("it is ignored at another subject's sign-in", func(t *testing.T) {
		p := start(t, "ada")

		_, bob := p.signIn("bob", "")

		if got := roleOf(t, p, bob.ID); got != "" {
			t.Errorf("another person holds %q, want no role", got)
		}
		if got := announced(p); got != 0 {
			t.Errorf("the log names a first admin: %s", p.logs)
		}
	})

	t.Run("it is ignored at the same subject of another issuer", func(t *testing.T) {
		p := start(t, "ada")

		_, local := p.signInAt("local", "ada", "")

		if got := roleOf(t, p, local.ID); got != "" {
			t.Errorf("a person of another issuer with the subject holds %q, want no role", got)
		}
	})

	t.Run("it is ignored once an admin exists", func(t *testing.T) {
		p := start(t, "ada")
		p.signIn("grace", authz.Admin)

		_, ada := p.signIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "" {
			t.Errorf("the named subject holds %q although an admin existed, want no role", got)
		}
		if got := announced(p); got != 0 {
			t.Errorf("the log names a first admin: %s", p.logs)
		}
	})

	t.Run("it does not bring back an admin who was lowered", func(t *testing.T) {
		p := start(t, "ada")
		adaCookie, ada := p.signIn("ada", "")
		_, grace := p.signIn("grace", "")
		if rec := p.setRoleThroughTheAPI(adaCookie, grace.ID, "admin"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}
		if rec := p.setRoleThroughTheAPI(adaCookie, ada.ID, "viewer"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}

		p.signIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "viewer" {
			t.Errorf("the named subject holds %q after signing in again, want viewer", got)
		}
		if got := announced(p); got != 1 {
			t.Errorf("the log says it %d times, want the first sign-in's alone", got)
		}
	})

	t.Run("it is written over a lower role while no admin exists", func(t *testing.T) {
		p := start(t, "ada")
		_, grace := p.signIn("grace", authz.Admin)
		_, ada := p.signIn("ada", authz.Viewer)
		// The only admin is taken away round the API, which refuses it.
		p.setRole(grace.ID, authz.Viewer)

		cookie, _ := p.signIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "admin" {
			t.Errorf("a viewer named as the first admin holds %q at their sign-in, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
	})

	t.Run("it names no one when the setting is empty", func(t *testing.T) {
		p := start(t, "")

		_, ada := p.signIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "" {
			t.Errorf("a person holds %q with no bootstrap admin named, want no role", got)
		}
	})

	t.Run("Bootstrap itself writes for the subject alone", func(t *testing.T) {
		p := start(t, "")
		ctx := context.Background()
		logs := &lockedBuffer{}
		log := slog.New(slog.NewJSONHandler(logs, nil))
		_, ada := p.signIn("ada", "")
		_, bob := p.signIn("bob", "")

		for _, tc := range []struct {
			name    string
			who     authn.Principal
			subject string
			want    string
		}{
			{"no subject named", ada, "", ""},
			{"another subject named", bob, "ada", ""},
			{"the subject named", ada, "ada", "admin"},
			{"the subject named again", ada, "ada", "admin"},
			{"another, with an admin in place", bob, "bob", ""},
		} {
			err := p.store.WithOrg(ctx, func(q *db.Queries) error { return members.Bootstrap(ctx, q, tc.who, tc.subject, log) })
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got := roleOf(t, p, tc.who.ID); got != tc.want {
				t.Errorf("%s: %s holds %q, want %q", tc.name, tc.who.Subject, got, tc.want)
			}
		}
		if got := strings.Count(logs.String(), "the first admin is"); got != 1 {
			t.Errorf("Bootstrap said it %d times, want once: %s", got, logs)
		}
	})
}

// A database that held the local mode keeps the local admin as an admin row, whom no one can
// sign in as under an issuer. Such an admin is no admin of the issuer: it neither blocks the
// first admin the deployment names nor stands in for the last one (PF52).
func TestAnAdminNoOneCanSignInAsIsNoAdminOfTheIssuer(t *testing.T) {
	t.Run("it does not block the first admin the deployment names", func(t *testing.T) {
		p := start(t, "ada")
		p.signInAt("local", "admin", authz.Admin)

		cookie, ada := p.signIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "admin" {
			t.Fatalf("the named subject holds %q beside an admin of the local mode, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
		if got := strings.Count(p.logs.String(), "the first admin is ada, from QUORUM_PLATFORM_BOOTSTRAP_ADMIN"); got != 1 {
			t.Errorf("the log says it %d times, want once: %s", got, p.logs)
		}
	})

	t.Run("it does not stand in for the last admin", func(t *testing.T) {
		p := start(t, "")
		grace, graceP := p.signIn("grace", authz.Admin)
		_, local := p.signInAt("local", "admin", authz.Admin)

		for _, role := range []string{"triager", "viewer", "none"} {
			rec := p.setRoleThroughTheAPI(grace, graceP.ID, role)
			if rec.Code != http.StatusConflict || problemOf(t, rec)["code"] != "member.last-admin" {
				t.Fatalf("lowering the issuer's one admin to %s beside the local admin answered %d %q, want 409 member.last-admin", role, rec.Code, rec.Body)
			}
		}
		if got := roleOf(t, p, graceP.ID); got != "admin" {
			t.Errorf("the issuer's admin holds %q after the refusals, want admin", got)
		}

		// The admin no one can sign in as is no one's to keep: the issuer's admin lowers it.
		if rec := p.setRoleThroughTheAPI(grace, local.ID, "none"); rec.Code != http.StatusOK {
			t.Errorf("taking the role of an admin no one can sign in as answered %d %q, want 200", rec.Code, rec.Body)
		}
		if got := roleOf(t, p, local.ID); got != "" {
			t.Errorf("the local admin holds %q after it was taken away, want none", got)
		}
	})
}

// The local admin holds the admin role at every local sign-in, whatever admins exist (PF51),
// and it is written for that principal alone.
func TestGrantLocalAdminWritesForTheLocalAdminAlone(t *testing.T) {
	p := start(t, "")
	ctx := context.Background()
	p.signIn("grace", authz.Admin)
	_, ada := p.signIn("ada", "")
	_, other := p.signInAt("local", "someone", "")
	_, impostor := p.signInAt(issuer, "admin", "")
	_, local := p.signInAt("local", "admin", authz.Viewer)

	for _, tc := range []struct {
		name string
		who  authn.Principal
		want string
	}{
		{"a person of the issuer", ada, ""},
		{"a subject of the local issuer that is not the admin", other, ""},
		{"the subject admin at the issuer", impostor, ""},
		{"the local admin, over a lower role, beside another admin", local, "admin"},
		{"the local admin again", local, "admin"},
	} {
		if err := p.store.WithOrg(ctx, func(q *db.Queries) error { return members.GrantLocalAdmin(ctx, q, tc.who) }); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := roleOf(t, p, tc.who.ID); got != tc.want {
			t.Errorf("%s: %s holds %q, want %q", tc.name, tc.who.Subject, got, tc.want)
		}
	}
}

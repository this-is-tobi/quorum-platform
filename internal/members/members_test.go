package members_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/members"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// setRoleThroughTheAPI is an admin's PUT of a member's role.
func setRoleThroughTheAPI(p *platformtest.Platform, admin *http.Cookie, principal uuid.UUID, role string) *httptest.ResponseRecorder {
	p.T.Helper()
	return p.Do(http.MethodPut, "/v1/admin/members/"+principal.String(), admin, fmt.Sprintf(`{"role":%q}`, role))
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

func meOf(t *testing.T, p *platformtest.Platform, cookie *http.Cookie) (role string, permissions []string) {
	t.Helper()
	rec := p.Do(http.MethodGet, "/v1/me", cookie, "")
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
	p := platformtest.New(t, platformtest.Options{})
	admin, adminPerson := p.SignIn("grace", authz.Admin)
	ada, adaPerson := p.SignIn("ada", "")

	t.Run("the list names each person with their role, and none with no role", func(t *testing.T) {
		rec := p.Do(http.MethodGet, "/v1/admin/members", admin, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q, want 200", rec.Code, rec.Body)
		}
		listed := decode[[]memberOf](t, rec)

		if len(listed) != 2 {
			t.Fatalf("listed %d members, want the 2 who signed in: %+v", len(listed), listed)
		}
		// By name: Ada before Grace.
		want := []memberOf{
			{ID: adaPerson.ID.String(), Name: "Ada", IssuerHost: p.IssuerHost, Subject: "ada", Role: "none"},
			{ID: adminPerson.ID.String(), Name: "Grace", IssuerHost: p.IssuerHost, Subject: "grace", Role: "admin"},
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
			rec := setRoleThroughTheAPI(p, admin, adaPerson.ID, role)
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

		rec := setRoleThroughTheAPI(p, admin, adaPerson.ID, "none")
		if rec.Code != http.StatusOK || decode[memberOf](t, rec).Role != "none" {
			t.Fatalf("removing the role answered %d %q, want 200 and none", rec.Code, rec.Body)
		}
		if role, permissions := meOf(t, p, ada); role != "" || len(permissions) != 0 {
			t.Errorf("after the role was removed, /v1/me shows %q with %v, want none", role, permissions)
		}
		if rec := p.Do(http.MethodGet, "/v1/admin/members", ada, ""); rec.Code != http.StatusForbidden {
			t.Errorf("a person whose role was removed read the members: %d", rec.Code)
		}
	})

	t.Run("the membership names who gave it", func(t *testing.T) {
		if rec := setRoleThroughTheAPI(p, admin, adaPerson.ID, "triager"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}
		var by uuid.UUID
		p.AsOwner(func(o platformtest.Owner) {
			o.Scan([]any{&by}, "select created_by from memberships where subject_id = $1", adaPerson.ID)
		})
		if by != adminPerson.ID {
			t.Errorf("the membership was given by %v, want %v", by, adminPerson.ID)
		}
	})

	t.Run("only an admin sets a role", func(t *testing.T) {
		p.SetRole(adaPerson.ID, authz.Triager)
		for _, role := range []authz.Role{"", authz.Viewer, authz.Triager} {
			cookie, _ := p.SignIn("other-"+string(role), role)

			rec := setRoleThroughTheAPI(p, cookie, adaPerson.ID, "admin")
			if rec.Code != http.StatusForbidden {
				t.Errorf("a person holding %q set a role: %d %q, want 403", role, rec.Code, rec.Body)
			}
			if rec := p.Do(http.MethodGet, "/v1/admin/members", cookie, ""); rec.Code != http.StatusForbidden {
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
				rec := p.Do(http.MethodPut, "/v1/admin/members/"+tc.target, admin, tc.body)

				if rec.Code != tc.status {
					t.Fatalf("answered %d %q, want %d", rec.Code, rec.Body, tc.status)
				}
				body := platformtest.ProblemOf(t, rec)
				if body["code"] != tc.code || (tc.title != "" && body["title"] != tc.title) {
					t.Errorf("problem %v, want %s %q", body, tc.code, tc.title)
				}
			})
		}
	})

	t.Run("a person of another organization is no one's to give a role", func(t *testing.T) {
		other := p.DB.SecondOrg(t)
		// Another organization's principal has an id this one's admin can name, and the
		// policy shows this organization's rows alone.
		ctx := context.Background()
		owner := p.DB.Connect(t, p.DB.OwnerConfig)
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", other.String()); err != nil {
			t.Fatal(err)
		}
		var stranger uuid.UUID
		if err := tx.QueryRow(ctx, "insert into principals (org_id, issuer, subject) values ($1, $2, 'ada') returning id", other, p.Issuer).Scan(&stranger); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}

		rec := setRoleThroughTheAPI(p, admin, stranger, "admin")

		if rec.Code != http.StatusNotFound || platformtest.ProblemOf(t, rec)["code"] != "member.not-found" {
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
func roleOf(t *testing.T, p *platformtest.Platform, principal uuid.UUID) string {
	t.Helper()
	ctx := context.Background()
	var role string
	err := p.Store.WithOrgRead(ctx, func(q *db.Queries) error {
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
	p := platformtest.New(t, platformtest.Options{})
	grace, graceP := p.SignIn("grace", authz.Admin)

	t.Run("the only admin keeps the role against being lowered or removed", func(t *testing.T) {
		for _, role := range []string{"triager", "viewer", "none"} {
			rec := setRoleThroughTheAPI(p, grace, graceP.ID, role)

			if rec.Code != http.StatusConflict {
				t.Fatalf("lowering the last admin to %s answered %d %q, want 409", role, rec.Code, rec.Body)
			}
			body := platformtest.ProblemOf(t, rec)
			if body["code"] != "member.last-admin" || body["title"] != "The organization keeps at least one admin." {
				t.Errorf("problem %v, want member.last-admin with Decision 34's title", body)
			}
			if got := roleOf(t, p, graceP.ID); got != "admin" {
				t.Fatalf("the role is %q after the refusal, want admin", got)
			}
		}
		if rec := setRoleThroughTheAPI(p, grace, graceP.ID, "admin"); rec.Code != http.StatusOK {
			t.Errorf("setting the last admin to admin answered %d %q, want 200: nothing is lowered", rec.Code, rec.Body)
		}
	})

	t.Run("a second admin lets the first step down, and the second is then the last", func(t *testing.T) {
		ada, adaP := p.SignIn("ada", "")
		if rec := setRoleThroughTheAPI(p, grace, adaP.ID, "admin"); rec.Code != http.StatusOK {
			t.Fatalf("promoting a second admin answered %d %q", rec.Code, rec.Body)
		}
		if rec := setRoleThroughTheAPI(p, grace, graceP.ID, "viewer"); rec.Code != http.StatusOK {
			t.Fatalf("an admin stepping down with another in place answered %d %q, want 200", rec.Code, rec.Body)
		}
		for _, role := range []string{"viewer", "none"} {
			if rec := setRoleThroughTheAPI(p, ada, adaP.ID, role); rec.Code != http.StatusConflict {
				t.Errorf("the second admin, now the last, lowered to %s: %d %q, want 409", role, rec.Code, rec.Body)
			}
		}
		// The first admin is a viewer now, and cannot lower anyone.
		if rec := setRoleThroughTheAPI(p, grace, adaP.ID, "viewer"); rec.Code != http.StatusForbidden {
			t.Errorf("a person who stepped down lowered the last admin: %d %q, want 403", rec.Code, rec.Body)
		}
	})

	// Two admins lowering each other at once: whichever the platform serves first, the second
	// finds the first's change. Through the whole server, the second is refused as no admin any
	// more (403) or as the last (409); with the check taken out, so that both reach the handler
	// whatever the order, the second is always the last, and refused with 409.
	race := func(t *testing.T, p *platformtest.Platform, answer func(by *http.Cookie, target uuid.UUID) int, allowed ...int) {
		t.Helper()
		a, aP := p.SignIn("alice", authz.Admin)
		b, bP := p.SignIn("bruno", authz.Admin)

		for round := 0; round < 20; round++ {
			p.SetRole(aP.ID, authz.Admin)
			p.SetRole(bP.ID, authz.Admin)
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
		p := platformtest.New(t, platformtest.Options{})
		race(t, p, func(by *http.Cookie, target uuid.UUID) int {
			return setRoleThroughTheAPI(p, by, target, "viewer").Code
		}, http.StatusForbidden, http.StatusConflict)
	})

	t.Run("two admins lowering each other at once leave one, whichever the handler serves first", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		reg := &routes.Registry{}
		members.Register(api.New(reg, "test"), reg, p.Store, p.Issuer, time.Now)
		handler := authn.Middleware(p.Sessions)(reg.Mux(nil))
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
	const line = "the first admin was made from QUORUM_PLATFORM_BOOTSTRAP_ADMIN"
	announced := func(p *platformtest.Platform) int { return strings.Count(p.Logs.String(), line) }

	t.Run("it is written at that subject's sign-in and logged once", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})

		cookie, person := p.SignIn("ada", "")

		if got := roleOf(t, p, person.ID); got != "admin" {
			t.Fatalf("the bootstrap admin holds %q after signing in, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
		var record map[string]any
		for _, raw := range strings.Split(strings.TrimSpace(p.Logs.String()), "\n") {
			var r map[string]any
			if json.Unmarshal([]byte(raw), &r) == nil && strings.HasPrefix(fmt.Sprint(r["msg"]), "the first admin") {
				record = r
			}
		}
		// The deployer wrote the subject in the variable, and the log does not repeat it (PF120).
		for key, value := range record {
			if strings.Contains(fmt.Sprint(value), "ada") {
				t.Errorf("the record's %s is %q, which names the subject: the log names no person", key, value)
			}
		}
		if got := announced(p); got != 1 {
			t.Fatalf("the log says it %d times, want once: %s", got, p.Logs)
		}
		if record == nil || record["msg"] != line || record["level"] != "INFO" {
			t.Errorf("the record is %v, want the line at info", record)
		}

		// Signing in again: an admin exists, so nothing is written or said again.
		p.SignIn("ada", "")
		if got := announced(p); got != 1 {
			t.Errorf("a second sign-in said it again: %d times", got)
		}
	})

	t.Run("it is ignored at another subject's sign-in", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})

		_, bob := p.SignIn("bob", "")

		if got := roleOf(t, p, bob.ID); got != "" {
			t.Errorf("another person holds %q, want no role", got)
		}
		if got := announced(p); got != 0 {
			t.Errorf("the log names a first admin: %s", p.Logs)
		}
	})

	t.Run("it is ignored at the same subject of another issuer", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})

		_, local := p.SignInAt("local", "ada", "")

		if got := roleOf(t, p, local.ID); got != "" {
			t.Errorf("a person of another issuer with the subject holds %q, want no role", got)
		}
	})

	t.Run("it is ignored once an admin exists", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})
		p.SignIn("grace", authz.Admin)

		_, ada := p.SignIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "" {
			t.Errorf("the named subject holds %q although an admin existed, want no role", got)
		}
		if got := announced(p); got != 0 {
			t.Errorf("the log names a first admin: %s", p.Logs)
		}
	})

	t.Run("it does not bring back an admin who was lowered", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})
		adaCookie, ada := p.SignIn("ada", "")
		_, grace := p.SignIn("grace", "")
		if rec := setRoleThroughTheAPI(p, adaCookie, grace.ID, "admin"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}
		if rec := setRoleThroughTheAPI(p, adaCookie, ada.ID, "viewer"); rec.Code != http.StatusOK {
			t.Fatalf("answered %d %q", rec.Code, rec.Body)
		}

		p.SignIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "viewer" {
			t.Errorf("the named subject holds %q after signing in again, want viewer", got)
		}
		if got := announced(p); got != 1 {
			t.Errorf("the log says it %d times, want the first sign-in's alone", got)
		}
	})

	t.Run("it is written over a lower role while no admin exists", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})
		_, grace := p.SignIn("grace", authz.Admin)
		_, ada := p.SignIn("ada", authz.Viewer)
		// The only admin is taken away round the API, which refuses it.
		p.SetRole(grace.ID, authz.Viewer)

		cookie, _ := p.SignIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "admin" {
			t.Errorf("a viewer named as the first admin holds %q at their sign-in, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
	})

	t.Run("it names no one when the setting is empty", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})

		_, ada := p.SignIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "" {
			t.Errorf("a person holds %q with no bootstrap admin named, want no role", got)
		}
	})

	t.Run("Bootstrap itself writes for the subject alone", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		ctx := context.Background()
		logs := &platformtest.LockedBuffer{}
		log := slog.New(slog.NewJSONHandler(logs, nil))
		_, ada := p.SignIn("ada", "")
		_, bob := p.SignIn("bob", "")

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
			err := p.Store.WithOrg(ctx, func(q *db.Queries) error { return members.Bootstrap(ctx, q, tc.who, tc.subject, time.Now(), log) })
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if got := roleOf(t, p, tc.who.ID); got != tc.want {
				t.Errorf("%s: %s holds %q, want %q", tc.name, tc.who.Subject, got, tc.want)
			}
		}
		if got := strings.Count(logs.String(), "the first admin was made"); got != 1 {
			t.Errorf("Bootstrap said it %d times, want once: %s", got, logs)
		}
	})
}

// A database that held the local mode keeps the local admin as an admin row, whom no one can
// sign in as under an issuer. Such an admin is no admin of the issuer: it neither blocks the
// first admin the deployment names nor stands in for the last one (PF52).
func TestAnAdminNoOneCanSignInAsIsNoAdminOfTheIssuer(t *testing.T) {
	t.Run("it does not block the first admin the deployment names", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{BootstrapAdmin: "ada"})
		p.SignInAt("local", "admin", authz.Admin)

		cookie, ada := p.SignIn("ada", "")

		if got := roleOf(t, p, ada.ID); got != "admin" {
			t.Fatalf("the named subject holds %q beside an admin of the local mode, want admin", got)
		}
		if role, _ := meOf(t, p, cookie); role != "admin" {
			t.Errorf("/v1/me shows %q, want admin", role)
		}
		if got := strings.Count(p.Logs.String(), "the first admin was made from QUORUM_PLATFORM_BOOTSTRAP_ADMIN"); got != 1 {
			t.Errorf("the log says it %d times, want once: %s", got, p.Logs)
		}
	})

	t.Run("it does not stand in for the last admin", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		grace, graceP := p.SignIn("grace", authz.Admin)
		_, local := p.SignInAt("local", "admin", authz.Admin)

		for _, role := range []string{"triager", "viewer", "none"} {
			rec := setRoleThroughTheAPI(p, grace, graceP.ID, role)
			if rec.Code != http.StatusConflict || platformtest.ProblemOf(t, rec)["code"] != "member.last-admin" {
				t.Fatalf("lowering the issuer's one admin to %s beside the local admin answered %d %q, want 409 member.last-admin", role, rec.Code, rec.Body)
			}
		}
		if got := roleOf(t, p, graceP.ID); got != "admin" {
			t.Errorf("the issuer's admin holds %q after the refusals, want admin", got)
		}

		// The admin no one can sign in as is no one's to keep: the issuer's admin lowers it.
		if rec := setRoleThroughTheAPI(p, grace, local.ID, "none"); rec.Code != http.StatusOK {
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
	p := platformtest.New(t, platformtest.Options{})
	ctx := context.Background()
	p.SignIn("grace", authz.Admin)
	_, ada := p.SignIn("ada", "")
	_, other := p.SignInAt("local", "someone", "")
	_, impostor := p.SignInAt(p.Issuer, "admin", "")
	_, local := p.SignInAt("local", "admin", authz.Viewer)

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
		if err := p.Store.WithOrg(ctx, func(q *db.Queries) error { return members.GrantLocalAdmin(ctx, q, tc.who, time.Now()) }); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := roleOf(t, p, tc.who.ID); got != tc.want {
			t.Errorf("%s: %s holds %q, want %q", tc.name, tc.who.Subject, got, tc.want)
		}
	}
}

func TestMeTellsAPersonWithNoRoleWhetherTheFirstAdminIsStillToBeNamed(t *testing.T) {
	noAdminOf := func(t *testing.T, p *platformtest.Platform, cookie *http.Cookie) bool {
		t.Helper()
		rec := p.Do(http.MethodGet, "/v1/me", cookie, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/me answered %d %q", rec.Code, rec.Body)
		}
		var me struct {
			Role    string `json:"role"`
			NoAdmin *bool  `json:"noAdmin"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &me); err != nil || me.NoAdmin == nil {
			t.Fatalf("body %q holds no noAdmin: %v", rec.Body, err)
		}
		return *me.NoAdmin
	}

	t.Run("it is true while the organization has no admin who can sign in", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		ada, _ := p.SignIn("ada", "")

		if !noAdminOf(t, p, ada) {
			t.Error("/v1/me says an admin exists, want noAdmin")
		}
	})

	t.Run("it is false once an admin exists, and for the admin themselves", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		ada, _ := p.SignIn("ada", "")
		grace, _ := p.SignIn("grace", authz.Admin)

		if noAdminOf(t, p, ada) {
			t.Error("/v1/me says no admin exists although grace is one")
		}
		if noAdminOf(t, p, grace) {
			t.Error("/v1/me says no admin exists to the admin")
		}
	})

	t.Run("an admin of another issuer is no admin who can sign in", func(t *testing.T) {
		p := platformtest.New(t, platformtest.Options{})
		ada, _ := p.SignIn("ada", "")
		p.SignInAt("local", "admin", authz.Admin)

		if !noAdminOf(t, p, ada) {
			t.Error("/v1/me counts an admin whom no one can sign in as")
		}
	})
}

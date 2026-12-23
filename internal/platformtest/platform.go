// Package platformtest is the platform as its packages' tests build it: one harness, so
// that no package's tests write their own copy of the server, the sign-in and the checks of
// a request. It is a package of test helpers only, which no package's code imports and no
// release links (the layers test says so).
package platformtest

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/this-is-tobi/quorum-platform/internal/api"
	"github.com/this-is-tobi/quorum-platform/internal/authn"
	"github.com/this-is-tobi/quorum-platform/internal/authz"
	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/contracts"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/obs"
	"github.com/this-is-tobi/quorum-platform/internal/oidctest"
	"github.com/this-is-tobi/quorum-platform/internal/routes"
	"github.com/this-is-tobi/quorum-platform/internal/server"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/triage"
)

// Options is what a test changes of a Platform.
type Options struct {
	// BootstrapAdmin is the subject QUORUM_PLATFORM_BOOTSTRAP_ADMIN names.
	BootstrapAdmin string
	// Routes holds routes the platform does not have yet, which a test adds to the
	// registry to run its checks on them.
	Routes *routes.Registry
	// Contracts are the quorum releases the platform holds. Default: the vendored ones.
	Contracts *contracts.Contracts
	// MaxResultBytes is the most a result may hold. Default: the platform's own, 16 MiB.
	MaxResultBytes int64
	// Clock is the platform's time, which decisions are dated and expire by, and which submit tokens end by: hand it a
	// Clock's Now to move it. Sessions follow it and last a year of it, so that moving it by days ends none. Default: the
	// real time, and sessions of the one hour and the twelve a server has by default.
	Clock func() time.Time
	// Limiter is the limit per source of the routes anyone may call. Default: the platform's own, which follows Clock, so
	// that a test that moves the clock refills it: hand one with a clock of its own to count requests the clock does not
	// give back.
	Limiter *api.SourceLimiter
	// Checker is what a batch of decisions asks of each project it names: hand it one that refuses a project, which
	// the roles of an organization never do. Default: the real one.
	Checker triage.Checker
	// CI is what the platform trusts of CI: the issuers a trust binding may name. Default: none, as a platform
	// whose settings name none.
	CI config.CI
	// PublicHost is the host the platform's public URL is written with, as an operator may write it: Platform.Example.com:443
	// is the same address as platform.example.com. Default: PublicHost, in lower case and with no port.
	PublicHost string
}

// Platform is the server in the OIDC mode as it runs behind its port: the database, the
// sessions it begins at an identity provider that is the test's own, and every route of the
// registry, with the checks of every request. The tests call its handler and begin the
// sessions themselves; nobody signs in through the provider.
type Platform struct {
	T        testing.TB
	DB       *dbtest.DB
	Store    *store.Store
	Sessions *authn.Sessions
	// Config is the settings the platform runs with; its public URL is where Do sends.
	Config   config.Config
	Handler  http.Handler
	Registry *routes.Registry
	API      huma.API
	// Contracts are the quorum releases the platform holds.
	Contracts *contracts.Contracts
	// Metrics are the counters the platform keeps, as its internal port serves them.
	Metrics *obs.Metrics
	// Logs holds the server's records, as JSON lines.
	Logs *LockedBuffer
	// Issuer is the identity provider the sessions are of, and IssuerHost its host, read from its
	// address apart from the platform's code, which a test compares it with.
	Issuer, IssuerHost string
}

// New makes a Platform on a database of its own, with the sign-in's sessions kept at an
// identity provider on the loopback, which it discovers as serve does.
func New(t testing.TB, opts Options) *Platform {
	t.Helper()
	cfg := OIDCConfig()
	cfg.BootstrapAdmin = opts.BootstrapAdmin
	cfg.MaxResultBytes = opts.MaxResultBytes
	cfg.CI = opts.CI
	if opts.PublicHost != "" {
		cfg.PublicURL = &url.URL{Scheme: cfg.PublicURL.Scheme, Host: opts.PublicHost}
	}
	held := opts.Contracts
	if held == nil {
		var err error
		if held, err = contracts.Load(); err != nil {
			t.Fatalf("loading the vendored contracts: %v", err)
		}
	}
	// The provider needs a person it could sign in: none ever does.
	provider := oidctest.New(t, oidctest.Options{
		ClientID: ClientID, ClientSecret: ClientSecret, RedirectURI: cfg.PublicURL.String() + "/auth/callback",
		Users: []oidctest.User{{Subject: "no-one", Name: "No one"}},
	})
	cfg.OIDC = &config.OIDC{Issuer: provider.URL(), ClientID: ClientID}
	secrets := LoadSecrets(t, ClientSecret, NewKey(t))
	oidc, err := authn.NewOIDC(context.Background(), *cfg.OIDC, cfg.PublicURL, secrets)
	if err != nil {
		t.Fatalf("NewOIDC: %v", err)
	}
	if ready, cause := oidc.Ready(); !ready {
		t.Fatalf("the provider was not discovered: %v", cause)
	}

	d := dbtest.New(t)
	st := d.Store(t)
	logs := &LockedBuffer{}
	// The sessions are of the platform's time, as they are of a server's, so that what a test does by moving it is seen by
	// what reads a submit token's end. A test that moves it by days, for what ages, is not testing when a sign-in ends, and
	// its sessions last the year that moving it never passes.
	idle, most := time.Hour, 12*time.Hour
	if opts.Clock != nil {
		idle, most = 365*24*time.Hour, 365*24*time.Hour
	}
	sessions := &authn.Sessions{Store: st, OIDC: oidc, Secrets: secrets, Idle: idle, Max: most, Clock: opts.Clock}
	deps := server.Deps{
		Store: st, Sessions: sessions, Registry: opts.Routes, Web: http.NotFoundHandler(),
		Logger: slog.New(slog.NewJSONHandler(logs, nil)), Contracts: held, Clock: opts.Clock,
		Checker: opts.Checker, Limiter: opts.Limiter,
	}
	deps.Metrics = obs.NewMetrics()
	registry, api := server.Build(cfg, deps)
	return &Platform{
		T: t, DB: d, Store: st, Sessions: sessions, Config: cfg, Handler: server.Handler(cfg, deps),
		Registry: registry, API: api, Contracts: held, Metrics: deps.Metrics, Logs: logs,
		Issuer: provider.URL(), IssuerHost: hostOf(t, provider.URL()),
	}
}

// hostOf is the host of an address, as url.Parse reads it.
func hostOf(t testing.TB, address string) string {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}
	return u.Host
}

// now is the platform's time.
func (p *Platform) now() time.Time {
	if p.Sessions.Clock != nil {
		return p.Sessions.Clock()
	}
	return time.Now()
}

// SignIn is a person who signs in at the platform's issuer, at the platform's time, and holds the role given, or
// none when it is empty. It returns the cookie their session is kept by, and who the
// platform knows them as.
func (p *Platform) SignIn(subject string, role authz.Role) (*http.Cookie, authn.Principal) {
	p.T.Helper()
	return p.SignInAt(p.Issuer, subject, role)
}

// SignInAt is a person who signs in at an issuer, with the role given or none when it is
// empty: the cookie their session is kept by, and who the platform knows them as. A person of
// another issuer than the platform's is a row the platform keeps and no session of it holds,
// so that the cookie is of no use, and the person is read from the database.
func (p *Platform) SignInAt(issuer, subject string, role authz.Role) (*http.Cookie, authn.Principal) {
	p.T.Helper()
	ctx := context.Background()
	rec := httptest.NewRecorder()
	person := authn.Principal{Issuer: issuer, Subject: subject, Name: strings.ToUpper(subject[:1]) + subject[1:], AuthAt: p.now()}
	if err := p.Sessions.Begin(ctx, rec, person, authn.Arrival{Mode: "oidc"}); err != nil {
		p.T.Fatalf("signing %s in: %v", subject, err)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		p.T.Fatalf("signing %s in set %d cookies, want the session's", subject, len(cookies))
	}
	if issuer == p.Issuer {
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil)
		req.AddCookie(cookies[0])
		var err error
		if person, err = p.Sessions.Resolve(ctx, req); err != nil {
			p.T.Fatalf("resolving %s's session: %v", subject, err)
		}
	} else {
		AsOwner(p.T, p.DB, p.Store, func(o Owner) {
			o.Scan([]any{&person.ID}, "select id from principals where issuer = $1 and subject = $2", issuer, subject)
		})
	}
	if role != "" {
		p.SetRole(person.ID, role)
	}
	return cookies[0], person
}

// SetRole gives a principal a role as the store holds it, round the API.
func (p *Platform) SetRole(principal uuid.UUID, role authz.Role) {
	p.T.Helper()
	ctx := context.Background()
	err := p.Store.WithOrg(ctx, func(q *db.Queries) error {
		return q.SetOrganizationRole(ctx, db.SetOrganizationRoleParams{SubjectID: principal, Relation: string(role)})
	})
	if err != nil {
		p.T.Fatalf("giving %s the role %s: %v", principal, role, err)
	}
}

// SignInOn is a person who signs in and holds a role on one project alone, and none in the organization.
func (p *Platform) SignInOn(subject string, role authz.Role, project string) (*http.Cookie, authn.Principal) {
	p.T.Helper()
	cookie, person := p.SignIn(subject, "")
	p.SetRoleOn(person.ID, role, project)
	return cookie, person
}

// SignInThroughTeam is SignInOn for a person whose role on the project is their team's, which is made when there is
// none of the slug.
func (p *Platform) SignInThroughTeam(subject, team string, role authz.Role, project string) (*http.Cookie, authn.Principal) {
	p.T.Helper()
	cookie, person := p.SignIn(subject, "")
	p.JoinTeam(person.ID, team)
	p.SetTeamRoleOn(team, role, project)
	return cookie, person
}

// SetRoleOn gives a person a role of their own on a project, round the API, or takes it away when it is empty.
func (p *Platform) SetRoleOn(person uuid.UUID, role authz.Role, project string) {
	p.T.Helper()
	p.AsOwner(func(o Owner) {
		o.Exec(`delete from memberships where subject_id = $1 and object_type = 'project' and object_id = (select id from projects where slug = $2)`, person, project)
		if role != "" {
			o.Exec(`insert into memberships (org_id, subject_id, relation, object_type, object_id)
				select app_org(), $1, $2, 'project', id from projects where slug = $3`, person, string(role), project)
		}
	})
}

// JoinTeam puts a person in a team, round the API, which is made when there is none of the slug.
func (p *Platform) JoinTeam(person uuid.UUID, team string) {
	p.T.Helper()
	p.AsOwner(func(o Owner) {
		o.Exec(`insert into teams (org_id, slug, name) values (app_org(), $1, $1) on conflict do nothing`, team)
		o.Exec(`insert into memberships (org_id, subject_id, relation, object_type, object_id)
			select app_org(), $1, 'member', 'team', id from teams where slug = $2 on conflict do nothing`, person, team)
	})
}

// LeaveTeam takes a person out of a team, round the API.
func (p *Platform) LeaveTeam(person uuid.UUID, team string) {
	p.T.Helper()
	p.AsOwner(func(o Owner) {
		o.Exec(`delete from memberships where subject_id = $1 and object_type = 'team' and object_id = (select id from teams where slug = $2)`, person, team)
	})
}

// SetTeamRoleOn gives a team a role on a project, round the API, or takes it away when it is empty.
func (p *Platform) SetTeamRoleOn(team string, role authz.Role, project string) {
	p.T.Helper()
	p.AsOwner(func(o Owner) {
		o.Exec(`delete from team_projects where team_id = (select id from teams where slug = $1) and project_id = (select id from projects where slug = $2)`, team, project)
		if role != "" {
			o.Exec(`insert into team_projects (org_id, team_id, project_id, relation)
				select app_org(), t.id, p.id, $2 from teams t, projects p where t.slug = $1 and p.slug = $3`, team, string(role), project)
		}
	})
}

// Do sends a request to the app's port as the platform's own page would, with the cookie
// and the JSON body given, either of which may be empty.
func (p *Platform) Do(method, target string, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	p.T.Helper()
	return p.DoWith(method, target, cookie, body, nil)
}

// DoWith is Do with headers the page would send besides, such as a precondition or an Authorization, and a Content-Type of its
// own: a body with none is JSON.
func (p *Platform) DoWith(method, target string, cookie *http.Cookie, body string, header http.Header) *httptest.ResponseRecorder {
	p.T.Helper()
	if body != "" && header.Get("Content-Type") == "" {
		header = header.Clone()
		if header == nil {
			header = http.Header{}
		}
		header.Set("Content-Type", "application/json")
	}
	return p.DoBody(method, target, cookie, strings.NewReader(body), header)
}

// DoBody is DoWith for a body that is read as it arrives: a test that gives it a pipe holds the request between the
// bytes it writes, as a slow client does, and does what it must in the time between. A Content-Type is the header's.
func (p *Platform) DoBody(method, target string, cookie *http.Cookie, body io.Reader, header http.Header) *httptest.ResponseRecorder {
	p.T.Helper()
	req := httptest.NewRequestWithContext(context.Background(), method, p.Config.PublicURL.String()+target, body)
	req.Header.Set("X-Quorum-Platform", "1")
	for name, values := range header {
		for _, value := range values {
			req.Header.Add(name, value)
		}
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rec := httptest.NewRecorder()
	p.Handler.ServeHTTP(&connection{ResponseRecorder: rec}, req)
	return rec
}

// connection is the writer a request is served through: a recorder that takes the deadlines a handler sets, as the
// connection of a server does, so that a request made in the process behaves as one that came over a socket. A handler
// that cannot set its read deadline refuses the request, and no recorder has one of its own. The deadlines are kept and
// never held: a test of what a deadline does serves over a real listener.
type connection struct {
	*httptest.ResponseRecorder
	mu                          sync.Mutex
	readDeadline, writeDeadline time.Time
}

func (c *connection) SetReadDeadline(deadline time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.readDeadline = deadline
	return nil
}

func (c *connection) SetWriteDeadline(deadline time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writeDeadline = deadline
	return nil
}

// AddProject writes a project of the organization, as the owner does, and returns its id.
// Nothing of the platform writes one yet.
func (p *Platform) AddProject(slug string) uuid.UUID {
	p.T.Helper()
	var id uuid.UUID
	AsOwner(p.T, p.DB, p.Store, func(o Owner) {
		o.Scan([]any{&id}, "insert into projects (org_id, slug, name) values ($1, $2, $2) returning id", p.Store.Org(), slug)
	})
	return id
}

// LockProject holds the row of a project as the owner does, in a transaction it keeps open, so
// that what writes to the project, a result taking the project's next number, waits. It returns
// the function that ends the transaction, which the test's end calls too.
func (p *Platform) LockProject(slug string) (release func()) {
	p.T.Helper()
	ctx := context.Background()
	tx, err := p.DB.Connect(p.T, p.DB.OwnerConfig).Begin(ctx)
	if err != nil {
		p.T.Fatal(err)
	}
	var once sync.Once
	release = func() { once.Do(func() { _ = tx.Rollback(ctx) }) }
	p.T.Cleanup(release)
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", p.Store.Org().String()); err != nil {
		p.T.Fatal(err)
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, "select id from projects where slug = $1 for update", slug).Scan(&id); err != nil {
		p.T.Fatalf("locking the project %s: %v", slug, err)
	}
	return release
}

// AsOwner runs the owner's statements for a test.
func (p *Platform) AsOwner(statements func(o Owner)) {
	p.T.Helper()
	AsOwner(p.T, p.DB, p.Store, statements)
}

// Owner is what a test does as the database's owner, in one transaction: each fails the
// test when its statement fails.
type Owner struct {
	// Exec runs a statement.
	Exec func(sql string, args ...any)
	// Scan runs a query that returns one row, into dest.
	Scan func(dest []any, sql string, args ...any)
}

// AsOwner runs statements as the database's owner, with the store's organization bound,
// for what a test does behind the platform's back: forced row-level security binds the
// owner too. They are one transaction, committed when they have all run.
func AsOwner(t testing.TB, d *dbtest.DB, s *store.Store, statements func(o Owner)) {
	t.Helper()
	ctx := context.Background()
	conn := d.Connect(t, d.OwnerConfig)
	// Closed here and not at the test's end: a test that calls this many times would hold every connection the server has.
	defer func() { _ = conn.Close(ctx) }()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	o := Owner{
		Exec: func(sql string, args ...any) {
			t.Helper()
			if _, err := tx.Exec(ctx, sql, args...); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		},
		Scan: func(dest []any, sql string, args ...any) {
			t.Helper()
			if err := tx.QueryRow(ctx, sql, args...).Scan(dest...); err != nil {
				t.Fatalf("%s: %v", sql, err)
			}
		},
	}
	o.Exec("select set_config('app.org', $1, true)", s.Org().String())
	statements(o)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
}

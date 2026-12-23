package store_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

func TestServeRefusesAConnectionThatOwnsTheTables(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	t.Run("the app's role is served", func(t *testing.T) {
		if err := d.Store(t).CheckRole(ctx); err != nil {
			t.Errorf("CheckRole refused the app's role: %v", err)
		}
	})

	t.Run("the owner owns its tables", func(t *testing.T) {
		s, err := store.Open(ctx, d.OwnerConfig)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		err = s.CheckRole(ctx)

		var problem config.Problem
		if !errors.As(err, &problem) {
			t.Fatalf("CheckRole returned %v, want a config.Problem, which serve prints and exits 2 on", err)
		}
		const want = "QUORUM_PLATFORM_DATABASE_URL: the platform connects as quorum_platform, which owns its tables, " +
			"so row-level security does not bind it: serve with a role that owns none (the chart's database.app)"
		if problem.String() != want {
			t.Errorf("the refusal is\n%s\nwant\n%s", problem, want)
		}
	})

	t.Run("a role with BYPASSRLS", func(t *testing.T) {
		s, err := store.Open(ctx, d.Role(t, "bypassrls"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		err = s.CheckRole(ctx)

		if err == nil || !strings.Contains(err.Error(), "has BYPASSRLS, so row-level security does not bind it") {
			t.Errorf("CheckRole returned %v, want the refusal that the role has BYPASSRLS", err)
		}
	})

	t.Run("a superuser", func(t *testing.T) {
		s, err := store.Open(ctx, d.Role(t, "superuser"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)

		err = s.CheckRole(ctx)

		if err == nil || !strings.Contains(err.Error(), "is a superuser, so row-level security does not bind it") {
			t.Errorf("CheckRole returned %v, want the refusal that the role is a superuser", err)
		}
	})

	// A role that can become one of those with SET ROLE is no more bound than it: its
	// policies would stand, and it would set aside every one of them.
	cases := []struct {
		name string
		// make returns how to connect as the role, and the role it can become.
		make func(t *testing.T) (cfg config.Database, becomes string)
		want string
	}{
		{
			// Nothing but the owner's rights are withheld: the membership is there, and
			// SET ROLE uses it. The role reads the one row the store opens with, and no more.
			name: "a member of the owner that does not inherit its rights",
			make: func(t *testing.T) (config.Database, string) {
				cfg, name := d.RoleIn(t, "noinherit", "quorum_platform")
				grant := "grant select on deployment to " + pgx.Identifier{name}.Sanitize()
				if _, err := d.Connect(t, d.OwnerConfig).Exec(context.Background(), grant); err != nil {
					t.Fatal(err)
				}
				return cfg, "quorum_platform"
			},
			want: "which can become a role that owns its tables, so row-level security does not bind it: " +
				"serve with a role that is a member of none that owns them (the chart's database.app)",
		},
		{
			name: "a member of a role with BYPASSRLS",
			make: func(t *testing.T) (config.Database, string) {
				_, parent := d.RoleIn(t, "bypassrls", "quorum_platform_app")
				cfg, _ := d.RoleIn(t, "", parent, "quorum_platform_app")
				return cfg, parent
			},
			want: "which can become a superuser or a role with BYPASSRLS, so row-level security does not bind it: " +
				"serve with a role that is a member of none that is a superuser or has BYPASSRLS (the chart's database.app)",
		},
		{
			name: "a member of a superuser",
			make: func(t *testing.T) (config.Database, string) {
				_, parent := d.RoleIn(t, "superuser", "quorum_platform_app")
				cfg, _ := d.RoleIn(t, "", parent, "quorum_platform_app")
				return cfg, parent
			},
			want: "which can become a superuser or a role with BYPASSRLS, so row-level security does not bind it: " +
				"serve with a role that is a member of none that is a superuser or has BYPASSRLS (the chart's database.app)",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, becomes := tc.make(t)
			mustBeAbleToBecome(t, d, cfg, becomes)

			err := checkRoleAs(t, cfg)

			var problem config.Problem
			if !errors.As(err, &problem) {
				t.Fatalf("CheckRole returned %v, want a config.Problem, which serve prints and exits 2 on", err)
			}
			if problem.Variable != "QUORUM_PLATFORM_DATABASE_URL" || !strings.Contains(problem.String(), tc.want) {
				t.Errorf("the refusal is\n%s\nwant it to hold\n%s", problem, tc.want)
			}
		})
	}
}

// checkRoleAs is what serve does with a connection, opening the store as cfg and
// checking the role. It gives up after 30 seconds, so that a check that is
// missing fails the test, and a connection that waits does not end it.
func checkRoleAs(t *testing.T, cfg config.Database) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := store.Open(ctx, cfg)
	if err != nil {
		t.Fatalf("opening the store as the role: %v", err)
	}
	t.Cleanup(s.Close)
	return s.CheckRole(ctx)
}

// mustBeAbleToBecome shows that a role can do what the check is for: change to
// another role, whose rights it does not hold on its own, with SET ROLE.
func mustBeAbleToBecome(t *testing.T, d *dbtest.DB, cfg config.Database, role string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := d.Connect(t, cfg).Exec(ctx, "set role "+pgx.Identifier{role}.Sanitize()); err != nil {
		t.Fatalf("the role cannot become %s, so what follows proves nothing: %v", role, err)
	}
}

func TestOpenReadsTheOrganizationTheMigrationNamed(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	s := d.Store(t)

	var name, named string
	owner := d.Connect(t, d.OwnerConfig)
	if err := owner.QueryRow(ctx, "select org_id::text from deployment").Scan(&named); err != nil {
		t.Fatal(err)
	}
	if s.Org().String() != named {
		t.Errorf("Org() is %s, but the deployment names %s", s.Org(), named)
	}

	err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		organization, err := q.GetOrganization(ctx)
		name = organization.Name
		return err
	})
	if err != nil || name != "default" {
		t.Errorf("the bound organization is %q (%v), want default", name, err)
	}
}

// A time with nanoseconds, as Linux's clock gives one, reads back from PostgreSQL as
// another, since the database keeps microseconds: pgx drops the rest, in its binary
// form and in the text form a connection may ask for (default_query_exec_mode=
// simple_protocol, as behind PgBouncer) alike. Taken through Timestamp first, a time
// reads back as it was written in either.
func TestATimeAtTheDatabasesPrecisionReadsBackAsItWasWritten(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	written := time.Date(2026, 12, 2, 1, 19, 34, 243436789, time.UTC)
	at := store.Timestamp(written)
	if at.Nanosecond()%1000 != 0 || written.Sub(at) >= time.Microsecond || at.After(written) {
		t.Fatalf("Timestamp(%v) is %v, want it truncated to the microsecond", written, at)
	}

	for _, tc := range []struct{ name, mode string }{
		{"the binary form", ""},
		{"the text form", "simple_protocol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := d.AppConfig
			if tc.mode != "" {
				named, err := url.Parse(cfg.URL)
				if err != nil {
					t.Fatal(err)
				}
				query := named.Query()
				query.Set("default_query_exec_mode", tc.mode)
				named.RawQuery = query.Encode()
				cfg.URL = named.String()
			}
			conn := d.Connect(t, cfg)
			roundTrip := func(sent time.Time) time.Time {
				t.Helper()
				var read time.Time
				if err := conn.QueryRow(ctx, "select $1::timestamptz", sent).Scan(&read); err != nil {
					t.Fatal(err)
				}
				return read
			}

			if read := roundTrip(written); read.Equal(written) {
				t.Errorf("%v read back whole: the database keeps finer than a microsecond, and Precision is wrong", written)
			}
			if read := roundTrip(at); !read.Equal(at) {
				t.Errorf("%v read back as %v: a time at the database's precision must read back as it was written", at, read)
			}
		})
	}
}

// The pool is bounded by the platform, not by the machine's processors, so that two
// servers and the migrator fit in a database's connections; an operator who knows
// better says so in the connection, as pgx reads it.
func TestThePoolHoldsSixteenConnectionsUnlessTheConnectionSaysOtherwise(t *testing.T) {
	d := dbtest.New(t)
	if got := store.MaxConns(d.Store(t)); got != 16 {
		t.Errorf("the pool holds %d connections at most, want 16", got)
	}

	named, err := url.Parse(d.AppConfig.URL)
	if err != nil {
		t.Fatal(err)
	}
	query := named.Query()
	query.Set("pool_max_conns", "3")
	named.RawQuery = query.Encode()
	cfg := d.AppConfig
	cfg.URL = named.String()
	s, err := store.Open(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := store.MaxConns(s); got != 3 {
		t.Errorf("with pool_max_conns=3 the pool holds %d connections at most, want 3", got)
	}
}

func TestOpenRefusesADatabaseNobodyMigratedWithItsFix(t *testing.T) {
	d := dbtest.Unmigrated(t)

	_, err := store.Open(context.Background(), d.AppConfig)

	if err == nil || !strings.Contains(err.Error(), "run quorum-platform migrate") {
		t.Errorf("Open on an empty database returned %v, want the refusal that names migrate", err)
	}
}

func TestOpenNeverRepeatsThePasswordItWasGiven(t *testing.T) {
	d := dbtest.New(t)
	const wrong = "not-the-password-4f2a"
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte(wrong+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Database{URL: d.AppConfig.URL, PasswordFile: file}

	_, err := store.Open(context.Background(), cfg)

	if err == nil {
		t.Fatal("Open accepted a wrong password")
	}
	if strings.Contains(err.Error(), wrong) {
		t.Errorf("the refusal repeats the password: %v", err)
	}
	if !strings.Contains(err.Error(), "the database refused the platform") {
		t.Errorf("the refusal is %v, want it to say that the database refused the platform", err)
	}
}

func TestWithOrgBindsTheOrganizationForItsTransactionAlone(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	// One connection, so that the transaction after the first runs on the one the
	// first ended on, where a binding that leaked would still be set.
	s, err := store.OpenOneConnection(ctx, d.AppConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)

	var inside string
	err = s.WithOrg(ctx, func(q *db.Queries) error {
		organization, err := q.GetOrganization(ctx)
		inside = organization.ID.String()
		return err
	})
	if err != nil || inside != s.Org().String() {
		t.Fatalf("inside WithOrg the organization read is %q (%v), want %s", inside, err, s.Org())
	}

	var after int
	err = store.WithoutOrganization(ctx, s, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, "select count(*) from organizations").Scan(&after)
	})
	if err != nil || after != 0 {
		t.Errorf("a second transaction on the same connection read %d organizations (%v), want none", after, err)
	}
}

func TestWithOrgReadRefusesAWrite(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	s := d.Store(t)

	err := s.WithOrgRead(ctx, func(q *db.Queries) error { return q.RenameOrganization(ctx, "renamed") })

	if err == nil || !strings.Contains(err.Error(), "read-only transaction") {
		t.Errorf("a write in WithOrgRead returned %v, want the refusal of a read-only transaction", err)
	}
}

func TestWithOrgReturnsItsFunctionsErrorAndStaysUsable(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	s := d.Store(t)
	boom := errors.New("boom")

	err := s.WithOrg(ctx, func(*db.Queries) error { return boom })

	if !errors.Is(err, boom) {
		t.Errorf("WithOrg returned %v, want the function's error", err)
	}
	if err := s.WithOrg(ctx, func(q *db.Queries) error { _, err := q.GetOrganization(ctx); return err }); err != nil {
		t.Errorf("the store is unusable after a failed function: %v", err)
	}
}

func TestReadyzRefusesASchemaNewerThanTheBinarys(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	s := d.Store(t)
	owner := d.Connect(t, d.OwnerConfig)

	if ready, reason, cause := s.Ready(ctx); !ready || reason != "" || cause != nil {
		t.Fatalf("a migrated database is %v with %q and %v, want ready", ready, reason, cause)
	}

	if _, err := owner.Exec(ctx, "insert into goose_db_version (version_id, is_applied) values (21, true)"); err != nil {
		t.Fatal(err)
	}
	ready, reason, cause := s.Ready(ctx)
	if ready || reason != "the database's schema 0021 is newer than this binary's 0020: roll the platform forward" || cause != nil {
		t.Errorf("a schema 21 database is %v with %q and %v, want it not ready, with no cause: nothing failed", ready, reason, cause)
	}
	current, wanted, err := s.SchemaState(ctx)
	if err != nil || current != 21 || wanted != 20 {
		t.Errorf("SchemaState is %d, %d (%v), want 21, 20", current, wanted, err)
	}

	if _, err := owner.Exec(ctx, "delete from goose_db_version where version_id in (20, 21)"); err != nil {
		t.Fatal(err)
	}
	ready, reason, _ = s.Ready(ctx)
	if ready || reason != "the database's schema 0019 is older than this binary's 0020: run quorum-platform migrate" {
		t.Errorf("a schema 19 database is %v with %q", ready, reason)
	}
}

func TestReadyKeepsTheCauseThePublicReasonLeavesOut(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	s := d.Store(t)
	owner := d.Connect(t, d.OwnerConfig)
	if _, err := owner.Exec(ctx, "revoke select on goose_db_version from quorum_platform_app"); err != nil {
		t.Fatal(err)
	}

	ready, reason, cause := s.Ready(ctx)

	if ready || reason != "the database did not answer" {
		t.Errorf("with the version table unreadable Ready says %v and %q, want the same words as for a refused connection", ready, reason)
	}
	if cause == nil || !strings.Contains(cause.Error(), "permission denied for table goose_db_version") {
		t.Errorf("the cause is %v, want the permission that was revoked, which the reason does not say", cause)
	}
}

func TestADatabaseThatStartsOrStopsDidNotAnswerAndOneThatRefusesDid(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"nothing listens":         {errors.New("dial tcp 127.0.0.1:5432: connect: connection refused"), true},
		"the server is starting":  {&pgconn.PgError{Code: "57P03"}, true},
		"the server is stopping":  {fmt.Errorf("connecting: %w", &pgconn.PgError{Code: "57P01"}), true},
		"the password is wrong":   {fmt.Errorf("connecting: %w", &pgconn.PgError{Code: "28P01"}), false},
		"there is no such base":   {&pgconn.PgError{Code: "3D000"}, false},
		"the role may not log in": {&pgconn.PgError{Code: "28000"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := store.NoAnswer(tc.err); got != tc.want {
				t.Errorf("%v is taken for a database that did not answer: %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestReadyzWaitsForTheDatabase(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	target, err := url.Parse(d.AppConfig.URL)
	if err != nil {
		t.Fatal(err)
	}
	front := newProxy(t, target.Host)
	through := *target
	through.Host = front.Address()
	s, err := store.Open(ctx, config.Database{URL: through.String(), PasswordFile: d.AppConfig.PasswordFile})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if ready, reason, _ := s.Ready(ctx); !ready {
		t.Fatalf("the database is up and Ready says %q", reason)
	}

	front.Stop()
	ready, reason, cause := s.Ready(ctx)
	if ready || reason != "the database did not answer" {
		t.Errorf("with the database gone Ready says %v and %q, want not ready and that it did not answer", ready, reason)
	}
	if cause == nil {
		t.Error("with the database gone Ready names no cause, which an operator reading the log needs")
	}

	front.Start()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if ready, _, _ := s.Ready(ctx); ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the store did not become ready within 10 seconds of the database coming back")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestTheAppReadsGoosesVersionTableAndCannotWriteIt(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	app := d.Connect(t, d.AppConfig)

	var version int64
	if err := app.QueryRow(ctx, "select max(version_id) from goose_db_version where is_applied").Scan(&version); err != nil || version != 20 {
		t.Errorf("the app read version %d (%v) from goose's table, want 20", version, err)
	}
	for _, statement := range []string{
		"insert into goose_db_version (version_id, is_applied) values (9, true)",
		"update goose_db_version set version_id = 10",
		"delete from goose_db_version",
	} {
		if _, err := app.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "permission denied for table goose_db_version") {
			t.Errorf("%q: %v, want permission denied", statement, err)
		}
	}
}

func TestTheDatabaseFactsSayWhatTheServerChose(t *testing.T) {
	d := dbtest.New(t)

	facts, err := d.Store(t).DatabaseFacts(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(facts.Version, "1") || strings.Contains(facts.Version, " ") {
		t.Errorf("the version is %q, want the server's number alone", facts.Version)
	}
	want := store.DatabaseFacts{Version: facts.Version, Tables: 26, Role: "quorum_platform_app", OwnsNone: true, TLS: store.TLSNone}
	if facts != want {
		t.Errorf("the facts are %+v, want %+v", facts, want)
	}
}

func TestAnOwnerIsNotSaidToOwnNone(t *testing.T) {
	d := dbtest.New(t)
	owner, err := store.Open(context.Background(), d.OwnerConfig)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(owner.Close)

	facts, err := owner.DatabaseFacts(context.Background())

	if err != nil {
		t.Fatal(err)
	}
	if facts.OwnsNone {
		t.Errorf("the owner of the tables is said to own none: %+v", facts)
	}
}

func TestASnapshotReadsOneStateWhateverIsCommittedMeanwhile(t *testing.T) {
	d := dbtest.New(t)
	s := d.Store(t)
	owner := d.Connect(t, d.OwnerConfig)
	ctx := context.Background()
	count := func(q *db.Queries) (int, error) {
		projects, err := q.ListProjects(ctx, db.ListProjectsParams{Archived: "include", AllProjects: true})
		return len(projects), err
	}

	var before, after int
	err := s.WithOrgSnapshot(ctx, func(q *db.Queries) error {
		var err error
		if before, err = count(q); err != nil {
			return err
		}
		tx, err := owner.Begin(ctx)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "select set_config('app.org', $1, true)", s.Org().String()); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "insert into projects (org_id, slug, name) values ($1, 'late', 'late')", s.Org()); err != nil {
			return err
		}
		if err = tx.Commit(ctx); err != nil {
			return err
		}
		after, err = count(q)
		return err
	})

	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Errorf("the snapshot read %d projects, then %d after another transaction committed one", before, after)
	}
	var now int
	if err := s.WithOrgRead(ctx, func(q *db.Queries) error {
		var err error
		now, err = count(q)
		return err
	}); err != nil || now != before+1 {
		t.Errorf("a read after it sees %d projects (%v), want %d", now, err, before+1)
	}
}

// proxy forwards a TCP port to another, so that a test can take the database away
// and give it back at the same address.
type proxy struct {
	t       *testing.T
	target  string
	address string

	mu       sync.Mutex
	listener net.Listener
	conns    []net.Conn
}

func newProxy(t *testing.T, target string) *proxy {
	t.Helper()
	p := &proxy{t: t, target: target}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p.address = listener.Addr().String()
	_ = listener.Close()
	p.Start()
	t.Cleanup(p.Stop)
	return p
}

func (p *proxy) Address() string { return p.address }

func (p *proxy) Start() {
	p.t.Helper()
	listener, err := net.Listen("tcp", p.address)
	if err != nil {
		p.t.Fatal(err)
	}
	p.mu.Lock()
	p.listener = listener
	p.mu.Unlock()
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			server, err := net.Dial("tcp", p.target)
			if err != nil {
				_ = client.Close()
				continue
			}
			p.mu.Lock()
			p.conns = append(p.conns, client, server)
			p.mu.Unlock()
			go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
			go func() { _, _ = io.Copy(client, server); _ = client.Close() }()
		}
	}()
}

func (p *proxy) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.listener != nil {
		_ = p.listener.Close()
		p.listener = nil
	}
	for _, conn := range p.conns {
		_ = conn.Close()
	}
	p.conns = nil
}

func TestAUniqueViolationIsKnownByItsConstraint(t *testing.T) {
	const constraint = "submit_tokens_replay_key"
	repeat := &pgconn.PgError{Code: "23505", ConstraintName: constraint}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"the constraint's own violation", repeat, true},
		{"the same, wrapped as a caller wraps it", fmt.Errorf("inserting: %w", repeat), true},
		{"another constraint's violation", &pgconn.PgError{Code: "23505", ConstraintName: "submit_tokens_token_hash_key"}, false},
		{"another error of the same constraint", &pgconn.PgError{Code: "23514", ConstraintName: constraint}, false},
		{"an error of no database", errors.New("unique"), false},
		{"no error", nil, false},
	} {
		if got := store.IsUniqueViolation(tc.err, constraint); got != tc.want {
			t.Errorf("%s: IsUniqueViolation is %v, want %v", tc.name, got, tc.want)
		}
	}
}

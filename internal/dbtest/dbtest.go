// Package dbtest gives each test a PostgreSQL database of its own.
//
// The server it uses is the one in QUORUM_PLATFORM_TEST_DATABASE_URL, which `make
// test` starts from compose.test.yaml. The URL names a superuser, which only creates
// the roles and the databases here, as a cluster's superuser does: what the tests
// connect as is the owner, `quorum_platform`, which is no superuser and has no
// BYPASSRLS, so forced row-level security binds it as it binds the owner a
// CloudNativePG cluster creates, and the app's role, `quorum_platform_app`, which
// owns nothing.
//
// A database is made by copying a template, which is migrated once, under a lock,
// by whichever test binary needs it first, and is named by what its migrations say:
// a migration changed in development is a new template, and the old one is left
// for the server to drop with the rest.
package dbtest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/store/migrations"
)

const (
	urlVariable = "QUORUM_PLATFORM_TEST_DATABASE_URL"
	ownerRole   = "quorum_platform"
	appRole     = "quorum_platform_app"
	// lockKey is the advisory lock the test binaries hold in turn to make the roles
	// and the template: the bytes of "dbtest".
	lockKey = 0x646274657374
)

// DB is a database made for one test, and the ways to reach it.
type DB struct {
	// Name is the database's name on the server.
	Name string
	// AppConfig connects as quorum_platform_app, the role the server runs as: it
	// owns nothing, and the policies bind it.
	AppConfig config.Database
	// OwnerConfig connects as quorum_platform, which owns the schema and migrates it.
	OwnerConfig config.Database

	super    *url.URL
	password string
	appFile  string
}

// New is a database with the schema migrated and the organization written, named
// default, the way `quorum-platform migrate` leaves one. It is dropped when the
// test ends.
func New(t testing.TB) *DB { return create(t, true) }

// Unmigrated is a database with no schema, for the tests of the migration itself.
func Unmigrated(t testing.TB) *DB { return create(t, false) }

func create(t testing.TB, migrated bool) *DB {
	t.Helper()
	raw := os.Getenv(urlVariable)
	if raw == "" {
		t.Fatal("set " + urlVariable + ", or run make test, which starts one")
		return nil
	}
	super, err := url.Parse(raw)
	if err != nil || (super.Scheme != "postgres" && super.Scheme != "postgresql") || super.User == nil {
		t.Fatalf("%s is no postgres:// URL of a superuser", urlVariable)
		return nil
	}
	password, _ := super.User.Password()
	ctx := context.Background()

	// A database is owned by the owner role, which a server given nothing but a
	// superuser's URL does not have yet: whichever test comes first makes the roles,
	// whatever it asks for.
	if err := ensureCluster(ctx, super, password); err != nil {
		t.Fatalf("the test database's roles: %v", err)
		return nil
	}
	source := "template1"
	if migrated {
		if source, err = sharedTemplate(ctx, super, password); err != nil {
			t.Fatalf("the test database's template: %v", err)
			return nil
		}
	}
	name := "qp_" + randomHex(5)
	admin, err := connectSuper(ctx, super)
	if err != nil {
		t.Fatalf("connecting to the test database server: %v", err)
		return nil
	}
	defer func() { _ = admin.Close(ctx) }()
	_, err = admin.Exec(ctx, fmt.Sprintf("create database %s template %s owner %s", ident(name), ident(source), ident(ownerRole)))
	if err != nil {
		t.Fatalf("creating a database for the test: %v", err)
		return nil
	}
	t.Cleanup(func() { dropDatabase(super, name) })

	dir := t.TempDir()
	ownerFile, appFile := filepath.Join(dir, "owner.password"), filepath.Join(dir, "app.password")
	for _, file := range []string{ownerFile, appFile} {
		if err := os.WriteFile(file, []byte(password), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return &DB{
		Name:        name,
		AppConfig:   config.Database{URL: urlFor(super, appRole, name), PasswordFile: appFile},
		OwnerConfig: config.Database{URL: urlFor(super, ownerRole, name), PasswordFile: ownerFile},
		super:       super,
		password:    password,
		appFile:     appFile,
	}
}

// Store opens the server's store on the database, as the app's role.
func (d *DB) Store(t testing.TB) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), d.AppConfig)
	if err != nil {
		t.Fatalf("opening the store: %v", err)
		return nil
	}
	t.Cleanup(s.Close)
	return s
}

// Connect is a connection to the database as cfg names it, closed when the test ends.
func (d *DB) Connect(t testing.TB, cfg config.Database) *pgx.Conn {
	t.Helper()
	cc, err := store.ConnConfig(cfg)
	if err != nil {
		t.Fatal(err)
		return nil
	}
	conn, err := pgx.ConnectConfig(context.Background(), cc)
	if err != nil {
		t.Fatalf("connecting: %v", err)
		return nil
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// Super is a connection of the server's superuser, to its maintenance database,
// for what only a superuser sees or does: the roles and the list of databases.
func (d *DB) Super(t testing.TB) *pgx.Conn {
	t.Helper()
	conn, err := connectSuper(context.Background(), d.super)
	if err != nil {
		t.Fatalf("connecting as the superuser: %v", err)
		return nil
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// Role makes a role that may log in to this database as the app's role may, which
// it is a member of, with the attributes named besides, such as "bypassrls", and
// returns how to connect as it. The role is dropped when the test ends.
func (d *DB) Role(t testing.TB, attributes string) config.Database {
	t.Helper()
	cfg, _ := d.RoleIn(t, attributes, appRole)
	return cfg
}

// RoleIn is Role for a role that is a member of the roles named, at least one, in
// place of the app's, and returns the new role's name as well: what the tests of the
// role check make members of, and what they grant to.
func (d *DB) RoleIn(t testing.TB, attributes string, memberOf ...string) (config.Database, string) {
	t.Helper()
	name := "qp_role_" + randomHex(5)
	parents := make([]string, len(memberOf))
	for i, parent := range memberOf {
		parents[i] = ident(parent)
	}
	_, err := d.Super(t).Exec(context.Background(),
		fmt.Sprintf("create role %s login %s password %s in role %s", ident(name), attributes, literal(d.password), strings.Join(parents, ", ")))
	if err != nil {
		t.Fatalf("creating a role: %v", err)
		return config.Database{}, ""
	}
	t.Cleanup(func() {
		if admin, err := connectSuper(context.Background(), d.super); err == nil {
			_, _ = admin.Exec(context.Background(), "drop role if exists "+ident(name))
			_ = admin.Close(context.Background())
		}
	})
	return config.Database{URL: urlFor(d.super, name, d.Name), PasswordFile: d.appFile}, name
}

// SecondOrg writes another organization, as the owner, with its id bound in the
// transaction that writes it, since forced row-level security binds the owner too.
// It is what the tests of tenancy read across.
func (d *DB) SecondOrg(t testing.TB) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	owner := d.Connect(t, d.OwnerConfig)
	id := uuid.New()
	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
		return id
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", id.String()); err != nil {
		t.Fatal(err)
		return id
	}
	if err := db.New(tx).CreateOrganization(ctx, db.CreateOrganizationParams{ID: id, Name: "second"}); err != nil {
		t.Fatalf("writing a second organization: %v", err)
		return id
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return id
}

var (
	clusterOnce  sync.Once
	clusterErr   error
	templateOnce sync.Once
	templateName string
	templateErr  error
)

// withLock runs fn on a superuser's connection holding the advisory lock the test
// binaries take in turn, since two of them start at once under `go test -p 2`. The
// lock is the session's: it ends with the connection, and with it a crash.
func withLock(ctx context.Context, super *url.URL, fn func(admin *pgx.Conn) error) error {
	admin, err := connectSuper(ctx, super)
	if err != nil {
		return err
	}
	defer func() { _ = admin.Close(ctx) }()
	if _, err := admin.Exec(ctx, fmt.Sprintf("select pg_advisory_lock(%d)", int64(lockKey))); err != nil {
		return err
	}
	return fn(admin)
}

// ensureCluster makes the two roles of a deployment on the server, once per test
// binary, or sets them right when they exist.
func ensureCluster(ctx context.Context, super *url.URL, password string) error {
	clusterOnce.Do(func() {
		clusterErr = withLock(ctx, super, func(admin *pgx.Conn) error { return ensureRoles(ctx, admin, password) })
	})
	return clusterErr
}

// sharedTemplate is the migrated database every test's is copied from, made once
// per test binary.
func sharedTemplate(ctx context.Context, super *url.URL, password string) (string, error) {
	templateOnce.Do(func() { templateName, templateErr = buildTemplate(ctx, super, password) })
	return templateName, templateErr
}

func buildTemplate(ctx context.Context, super *url.URL, password string) (name string, err error) {
	err = withLock(ctx, super, func(admin *pgx.Conn) error {
		digest, err := migrationsDigest()
		if err != nil {
			return err
		}
		name = "qp_tpl_" + digest
		var built bool
		if err := admin.QueryRow(ctx, "select exists (select 1 from pg_database where datname = $1)", name).Scan(&built); err != nil {
			return err
		}
		if built {
			return nil
		}

		// It is made under another name and renamed when done, so that a template is
		// never seen half migrated.
		building := name + "_build"
		if _, err := admin.Exec(ctx, "drop database if exists "+ident(building)+" with (force)"); err != nil {
			return err
		}
		if _, err := admin.Exec(ctx, fmt.Sprintf("create database %s owner %s", ident(building), ident(ownerRole))); err != nil {
			return err
		}
		dir, err := os.MkdirTemp("", "quorum-platform-dbtest-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		file := filepath.Join(dir, "owner.password")
		if err := os.WriteFile(file, []byte(password), 0o600); err != nil {
			return err
		}
		owner := config.Database{URL: urlFor(super, ownerRole, building), PasswordFile: file}
		if err := store.Migrate(ctx, owner, "default", io.Discard); err != nil {
			return fmt.Errorf("migrating the template: %w", err)
		}
		_, err = admin.Exec(ctx, fmt.Sprintf("alter database %s rename to %s", ident(building), ident(name)))
		return err
	})
	return name, err
}

// ensureRoles makes the two roles of a deployment, or sets them right when they
// exist: the owner may create databases and is no superuser, as CloudNativePG's
// is, and neither bypasses row-level security. Both log in with the password of the
// superuser's URL, one word for a throwaway server.
func ensureRoles(ctx context.Context, admin *pgx.Conn, password string) error {
	statements := fmt.Sprintf(`
		do $$ begin
		  if not exists (select from pg_roles where rolname = %[1]s) then create role %[2]s; end if;
		  if not exists (select from pg_roles where rolname = %[3]s) then create role %[4]s; end if;
		end $$;
		alter role %[2]s login nosuperuser nobypassrls createdb password %[5]s;
		alter role %[4]s login nosuperuser nobypassrls nocreatedb password %[5]s;`,
		literal(ownerRole), ident(ownerRole), literal(appRole), ident(appRole), literal(password))
	_, err := admin.Exec(ctx, statements)
	return err
}

// migrationsDigest names the schema the migrations make: the same files, the same
// template.
func migrationsDigest() (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(migrations.FS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(migrations.FS, path)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintf(hash, "%s\x00%d\x00", path, len(content))
		_, _ = hash.Write(content)
		return nil
	})
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil))[:16], nil
}

func connectSuper(ctx context.Context, super *url.URL) (*pgx.Conn, error) {
	maintenance := *super
	maintenance.Path = "/postgres"
	return pgx.Connect(ctx, maintenance.String())
}

func dropDatabase(super *url.URL, name string) {
	ctx := context.Background()
	admin, err := connectSuper(ctx, super)
	if err != nil {
		return
	}
	defer func() { _ = admin.Close(ctx) }()
	_, _ = admin.Exec(ctx, "drop database if exists "+ident(name)+" with (force)")
}

// urlFor is the superuser's URL for another user and database: the same server,
// with no password, which the file the config names holds.
func urlFor(super *url.URL, user, database string) string {
	other := *super
	other.User = url.User(user)
	other.Path = "/" + database
	return other.String()
}

func randomHex(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf) // never fails: if the system's randomness is gone, the process ends
	return hex.EncodeToString(buf)
}

func ident(name string) string { return pgx.Identifier{name}.Sanitize() }

// literal quotes a string for SQL where a parameter cannot stand, in a role's
// password: quotes doubled, which standard_conforming_strings, on by default,
// makes enough.
func literal(value string) string { return "'" + strings.ReplaceAll(value, "'", "''") + "'" }

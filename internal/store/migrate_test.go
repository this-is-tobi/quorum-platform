package store_test

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

func migrateAs(t *testing.T, cfg config.Database, organization string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := store.Migrate(context.Background(), cfg, organization, &out)
	return out.String(), err
}

func TestMigrateSaysWhatItDid(t *testing.T) {
	d := dbtest.Unmigrated(t)

	first, err := migrateAs(t, d.OwnerConfig, "default")
	if err != nil {
		t.Fatal(err)
	}
	second, err := migrateAs(t, d.OwnerConfig, "default")
	if err != nil {
		t.Fatal(err)
	}

	if want := "migrated the database from 0 to 20; organization default\n"; first != want {
		t.Errorf("the first run printed %q, want %q", first, want)
	}
	if want := "the database is already at 20; organization default\n"; second != want {
		t.Errorf("the second run printed %q, want %q", second, want)
	}
}

func TestMigrateTwiceAtOnceRunsEachMigrationOnce(t *testing.T) {
	d := dbtest.Unmigrated(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = migrateAs(t, d.OwnerConfig, "default")
		}()
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Errorf("migrator %d: %v", i, err)
		}
	}
	owner := d.Connect(t, d.OwnerConfig)
	rows, err := owner.Query(ctx, "select version_id, count(*) from goose_db_version where is_applied group by version_id order by version_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	versions := map[int64]int{}
	for rows.Next() {
		var version int64
		var n int
		if err := rows.Scan(&version, &n); err != nil {
			t.Fatal(err)
		}
		versions[version] = n
	}
	for version := int64(0); version <= 5; version++ {
		if versions[version] != 1 {
			t.Errorf("goose recorded version %d %d times, want once: %v", version, versions[version], versions)
		}
	}
	var organizations int
	if err := owner.QueryRow(ctx, "select count(*) from deployment").Scan(&organizations); err != nil || organizations != 1 {
		t.Errorf("the database holds %d deployment rows (%v), want one", organizations, err)
	}
}

func TestMigrateWritesTheOrganizationOnceAndRenamesIt(t *testing.T) {
	d := dbtest.Unmigrated(t)
	ctx := context.Background()
	organization := func() (name, id string) {
		t.Helper()
		s := d.Store(t)
		err := s.WithOrgRead(ctx, func(q *db.Queries) error {
			found, err := q.GetOrganization(ctx)
			name, id = found.Name, found.ID.String()
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return name, id
	}

	if _, err := migrateAs(t, d.OwnerConfig, "default"); err != nil {
		t.Fatal(err)
	}
	name, id := organization()
	if name != "default" {
		t.Errorf("the organization is %q, want default", name)
	}

	if _, err := migrateAs(t, d.OwnerConfig, "default"); err != nil {
		t.Fatal(err)
	}
	if again, sameID := organization(); again != "default" || sameID != id {
		t.Errorf("a second run left the organization %q (%s), want it untouched (%s)", again, sameID, id)
	}

	out, err := migrateAs(t, d.OwnerConfig, "Example Inc")
	if err != nil {
		t.Fatal(err)
	}
	if want := "the database is already at 20; organization Example Inc (renamed from default)\n"; out != want {
		t.Errorf("the renaming run printed %q, want %q", out, want)
	}
	if renamed, sameID := organization(); renamed != "Example Inc" || sameID != id {
		t.Errorf("the organization is %q (%s), want it renamed and the same (%s)", renamed, sameID, id)
	}

	var deployments int
	owner := d.Connect(t, d.OwnerConfig)
	if err := owner.QueryRow(ctx, "select count(*) from deployment").Scan(&deployments); err != nil || deployments != 1 {
		t.Errorf("the database holds %d deployment rows (%v), want one", deployments, err)
	}
}

func TestMigrateRefusesAMissingAppRoleWithItsFix(t *testing.T) {
	d := dbtest.Unmigrated(t)
	t.Cleanup(store.SetAppRole("quorum_platform_app_missing"))

	_, err := migrateAs(t, d.OwnerConfig, "default")

	const want = "the role quorum_platform_app_missing does not exist yet: create it (the chart's CloudNativePG values do), then the migration runs again"
	if err == nil || err.Error() != want {
		t.Errorf("Migrate returned %v, want\n%s", err, want)
	}
	var tables int
	owner := d.Connect(t, d.OwnerConfig)
	if err := owner.QueryRow(context.Background(), "select count(*) from pg_class where relkind = 'r' and relnamespace = 'public'::regnamespace").Scan(&tables); err != nil || tables != 0 {
		t.Errorf("a refused migration left %d tables behind (%v), want none", tables, err)
	}
}

func TestMigrateRefusesARoleThatCannotCreateInTheSchema(t *testing.T) {
	d := dbtest.Unmigrated(t)

	_, err := migrateAs(t, d.AppConfig, "default")

	const want = "the role quorum_platform_app cannot create in the schema public: run migrate as the database's owner (the chart's database.owner)"
	if err == nil || err.Error() != want {
		t.Errorf("Migrate as the app's role returned %v, want\n%s", err, want)
	}
}

func TestMigrateWaitsForTheDatabaseThenGivesUpWithItsFix(t *testing.T) {
	d := dbtest.Unmigrated(t)
	t.Cleanup(store.SetMigrateWait(100 * time.Millisecond))
	// A port nothing listens on: the proxy took one, and let it go.
	closed := newProxy(t, "127.0.0.1:1")
	address := closed.Address()
	closed.Stop()
	cfg := config.Database{URL: strings.Replace(d.OwnerConfig.URL, hostOf(t, d.OwnerConfig.URL), address, 1), PasswordFile: d.OwnerConfig.PasswordFile}
	start := time.Now()

	_, err := migrateAs(t, cfg, "default")

	want := "the database at " + address + " did not answer for 100ms: check database.* in the chart's values"
	if err == nil || err.Error() != want {
		t.Errorf("Migrate returned %v, want\n%s", err, want)
	}
	if elapsed := time.Since(start); elapsed < 100*time.Millisecond || elapsed > 5*time.Second {
		t.Errorf("Migrate gave up after %s, want about the 100ms it was told to wait", elapsed)
	}
}

func TestMigrateDoesNotWaitForADatabaseThatRefusesIt(t *testing.T) {
	d := dbtest.Unmigrated(t)
	t.Cleanup(store.SetMigrateWait(time.Minute))
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("not-the-password"), 0o600); err != nil {
		t.Fatal(err)
	}
	start := time.Now()

	_, err := migrateAs(t, config.Database{URL: d.OwnerConfig.URL, PasswordFile: file}, "default")

	if err == nil || !strings.HasPrefix(err.Error(), "the database refused the migrator: ") {
		t.Errorf("Migrate with a wrong password returned %v, want the refusal", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("Migrate waited %s for a database that had answered no", elapsed)
	}
}

func TestMigrateStopsWaitingWhenItsContextEnds(t *testing.T) {
	d := dbtest.Unmigrated(t)
	closed := newProxy(t, "127.0.0.1:1")
	address := closed.Address()
	closed.Stop()
	cfg := config.Database{URL: strings.Replace(d.OwnerConfig.URL, hostOf(t, d.OwnerConfig.URL), address, 1), PasswordFile: d.OwnerConfig.PasswordFile}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()

	err := store.Migrate(ctx, cfg, "default", &bytes.Buffer{})

	if err == nil || !strings.Contains(err.Error(), "context deadline exceeded") {
		t.Errorf("Migrate with an ended context returned %v, want the context's error", err)
	}
}

func TestMigrateDownRollsBackToTheVersionAskedAndUpRestoresIt(t *testing.T) {
	d := dbtest.Unmigrated(t)
	ctx := context.Background()
	if _, err := migrateAs(t, d.OwnerConfig, "default"); err != nil {
		t.Fatal(err)
	}
	owner := d.Connect(t, d.OwnerConfig)
	tableCount := func() int {
		t.Helper()
		var n int
		if err := owner.QueryRow(ctx, "select count(*) from pg_class where relkind = 'r' and relnamespace = 'public'::regnamespace and relname <> 'goose_db_version'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := tableCount(); n != 26 {
		t.Fatalf("a migrated database holds %d tables, want 26", n)
	}

	var out bytes.Buffer
	if err := store.MigrateDown(ctx, d.OwnerConfig, 2, &out); err != nil {
		t.Fatal(err)
	}

	if want := "migrated the database down from 20 to 2\n"; out.String() != want {
		t.Errorf("MigrateDown printed %q, want %q", out.String(), want)
	}
	if n := tableCount(); n != 10 {
		t.Errorf("after down to 2 the database holds %d tables, want the 10 of the first two migrations", n)
	}
	if err := store.MigrateDown(ctx, d.OwnerConfig, 0, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if n := tableCount(); n != 0 {
		t.Errorf("after down to 0 the database holds %d tables, want none", n)
	}

	if _, err := migrateAs(t, d.OwnerConfig, "default"); err != nil {
		t.Fatalf("migrating up again after a rollback: %v", err)
	}
	if n := tableCount(); n != 26 {
		t.Errorf("after migrating up again the database holds %d tables, want 26", n)
	}
	if err := store.MigrateDown(ctx, d.OwnerConfig, 21, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "is above the database's version 20") {
		t.Errorf("MigrateDown to a version above the database's returned %v, want a refusal", err)
	}
}

// A rollback past the migration that lets a sign-in name no project deletes the sign-ins that name none, which the schema
// before it cannot hold, and keeps the others.
func TestMigrateDownDeletesTheSignInsOfNoProject(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	owner := d.Connect(t, d.OwnerConfig)
	var kept int
	inTheOrg := func(sql string, dest ...any) {
		t.Helper()
		tx, err := owner.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if _, err := tx.Exec(ctx, "select set_config('app.org', (select org_id::text from deployment), true)"); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRow(ctx, sql).Scan(dest...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	inTheOrg(`with project as (insert into projects (org_id, slug, name) values (app_org(), 'example-project', 'example-project') returning id),
		begun as (insert into device_logins (org_id, project_id, device_hash, user_hash, expires_at)
			select app_org(), p, sha256(n::text::bytea), sha256(n::text::bytea), now() + interval '10 minutes'
			from (select 1 as n, id as p from project union all select 2, null) as projects_of returning 1)
		select count(*) from begun`, &kept)
	if kept != 2 {
		t.Fatalf("%d sign-ins were written, want 2", kept)
	}

	if err := store.MigrateDown(ctx, d.OwnerConfig, 15, &bytes.Buffer{}); err != nil {
		t.Fatalf("rolling back with a sign-in of no project: %v", err)
	}

	inTheOrg("select count(*) from device_logins", &kept)
	if kept != 1 {
		t.Errorf("%d sign-ins are left, want the project's one", kept)
	}
	var forced bool
	if err := owner.QueryRow(ctx, "select relforcerowsecurity from pg_class where relname = 'device_logins'").Scan(&forced); err != nil || !forced {
		t.Errorf("row-level security is forced: %v (%v), want it as it was", forced, err)
	}
}

// A file's coverage is keyed by digests that every server computes: SHA-256, which a server whose
// OpenSSL runs in FIPS mode computes, and not MD5, which it refuses (PF67).
func TestTheCoverageIsKeyedByADigestEveryServerComputes(t *testing.T) {
	d := dbtest.New(t)
	owner := d.Connect(t, d.OwnerConfig)
	var definition, volatility string
	if err := owner.QueryRow(context.Background(), "select indexdef from pg_indexes where indexname = 'run_files_by_digests'").Scan(&definition); err != nil {
		t.Fatalf("the coverage's key: %v", err)
	}
	if err := owner.QueryRow(context.Background(), "select provolatile::text from pg_proc where proname = 'text_sha256'").Scan(&volatility); err != nil {
		t.Fatalf("text_sha256: %v", err)
	}

	if !strings.Contains(definition, "text_sha256(profile)") || !strings.Contains(definition, "text_sha256(path)") || strings.Contains(definition, "md5") {
		t.Errorf("the coverage's key is %q, want the SHA-256 of the profile and of the path, and no MD5", definition)
	}
	if volatility != "i" {
		t.Errorf("text_sha256 is of volatility %q, want immutable, as a key's expression is", volatility)
	}
}

// hostOf is the host:port of a connection URL.
func hostOf(t *testing.T, raw string) string {
	t.Helper()
	cfg, err := pgx.ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	return net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))
}

// Going back before the teams takes the memberships of teams with them, which the older table does not know, and leaves
// every role there was.
func TestMigrateDownDeletesTheMembershipsOfTeams(t *testing.T) {
	d := dbtest.New(t)
	org := d.Store(t).Org()
	seed(t, d, org)
	ctx := context.Background()
	owner := d.Connect(t, d.OwnerConfig)
	if n := countBound(t, owner, org, "select count(*) from memberships"); n != 2 {
		t.Fatalf("the seed wrote %d memberships, want the organization's and the team's", n)
	}

	if err := store.MigrateDown(ctx, d.OwnerConfig, 16, &bytes.Buffer{}); err != nil {
		t.Fatalf("rolling back with a team that has a member: %v", err)
	}

	if n := countBound(t, owner, org, "select count(*) from memberships where object_type = 'organization' and relation = 'admin'"); n != 1 {
		t.Errorf("%d roles in the organization are left, want the one there was", n)
	}
	if n := countBound(t, owner, org, "select count(*) from memberships"); n != 1 {
		t.Errorf("%d memberships are left, want the organization's alone", n)
	}
	var forced bool
	if err := owner.QueryRow(ctx, "select relforcerowsecurity from pg_class where relname = 'memberships'").Scan(&forced); err != nil || !forced {
		t.Errorf("row-level security is forced: %v (%v), want it as it was", forced, err)
	}
}

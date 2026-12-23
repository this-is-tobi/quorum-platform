package dbtest_test

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"testing"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
)

// recording is a testing.TB whose Fatal is recorded and stops the goroutine, as
// the real one does, so the helper under test cannot go on past it.
type recording struct {
	testing.TB
	mu      sync.Mutex
	message string
}

func (r *recording) Helper() {}

func (r *recording) Fatal(args ...any) {
	r.mu.Lock()
	r.message = fmt.Sprint(args...)
	r.mu.Unlock()
	runtime.Goexit()
}

func TestATestWithoutADatabaseURLFailsWithItsFix(t *testing.T) {
	t.Setenv("QUORUM_PLATFORM_TEST_DATABASE_URL", "")
	rec := &recording{TB: t}

	done := make(chan struct{})
	go func() {
		defer close(done)
		dbtest.New(rec)
		t.Error("New returned, where a test with no database must stop")
	}()
	<-done

	const want = "set QUORUM_PLATFORM_TEST_DATABASE_URL, or run make test, which starts one"
	if rec.message != want {
		t.Errorf("Fatal said %q, want %q", rec.message, want)
	}
}

func TestEachTestGetsADatabaseOfItsOwn(t *testing.T) {
	ctx := context.Background()
	var first string

	t.Run("the first test", func(t *testing.T) {
		d := dbtest.New(t)
		first = d.Name
		if _, err := d.Connect(t, d.OwnerConfig).Exec(ctx, "create table only_the_first (n int)"); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("the second test", func(t *testing.T) {
		d := dbtest.New(t)
		if d.Name == first {
			t.Errorf("both tests got the database %s", d.Name)
		}
		var tables int
		err := d.Connect(t, d.OwnerConfig).QueryRow(ctx, "select count(*) from pg_class where relname = 'only_the_first'").Scan(&tables)
		if err != nil || tables != 0 {
			t.Errorf("the second test sees %d tables of the first (%v), want none", tables, err)
		}
		var gone, here bool
		err = d.Super(t).QueryRow(ctx,
			"select not exists (select 1 from pg_database where datname = $1), exists (select 1 from pg_database where datname = $2)",
			first, d.Name).Scan(&gone, &here)
		if err != nil || !gone || !here {
			t.Errorf("the first test's database is gone %v and this one is there %v (%v), want both", gone, here, err)
		}
	})
}

func TestAnUnmigratedDatabaseHoldsNoSchemaAndANewOneHoldsAll(t *testing.T) {
	ctx := context.Background()
	tables := func(d *dbtest.DB) (n int) {
		t.Helper()
		err := d.Connect(t, d.OwnerConfig).QueryRow(ctx,
			"select count(*) from pg_class where relkind = 'r' and relnamespace = 'public'::regnamespace").Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}

	if n := tables(dbtest.Unmigrated(t)); n != 0 {
		t.Errorf("an unmigrated database holds %d tables, want none", n)
	}
	if n := tables(dbtest.New(t)); n != 26 {
		t.Errorf("a migrated database holds %d tables, want the 25 of the schema and goose's", n)
	}
}

func TestTheOwnerIsNoSuperuserAndHasNoBypassrls(t *testing.T) {
	d := dbtest.New(t)
	rows, err := d.Super(t).Query(context.Background(),
		"select rolname, rolsuper, rolbypassrls, rolcreatedb from pg_roles where rolname in ('quorum_platform', 'quorum_platform_app') order by rolname")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type role struct{ super, bypass, createdb bool }
	got := map[string]role{}
	for rows.Next() {
		var name string
		var r role
		if err := rows.Scan(&name, &r.super, &r.bypass, &r.createdb); err != nil {
			t.Fatal(err)
		}
		got[name] = r
	}
	want := map[string]role{"quorum_platform": {createdb: true}, "quorum_platform_app": {}}
	for name, wanted := range want {
		if got[name] != wanted {
			t.Errorf("role %s is %+v, want %+v: no superuser and no BYPASSRLS, as CloudNativePG's owner is", name, got[name], wanted)
		}
	}
}

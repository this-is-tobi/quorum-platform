package dbtest

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/this-is-tobi/quorum-platform/internal/store/db"
)

// Some faults of a query are in its plan alone: it answers right, and reads every finding of a project once for each finding
// of a run. A test of the time it takes would fail for a busy machine and pass on a fast one, so what is held to a bound is
// the rows the plan's scans read and the pairs its joins leave out, which the data and the statistics alone decide.

// Unanalyzed begins a transaction of the app's role, bound to the organization, for the rows a query's plan is read on. The
// test never commits it, and it is rolled back when the test ends: autovacuum's analyze reaches no row that is not committed,
// so the planner knows of these rows what it knows of a run's in the transaction that writes them, which is nothing.
func (d *DB) Unanalyzed(t testing.TB) pgx.Tx {
	t.Helper()
	ctx := context.Background()
	tx, err := d.Connect(t, d.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", d.Store(t).Org().String()); err != nil {
		t.Fatal(err)
	}
	return tx
}

// Misstate writes what the planner is told a table holds, as statistics do that were gathered when it held other rows: so
// many rows on so many pages, which it scales by the pages the table has when it plans.
func (d *DB) Misstate(t testing.TB, table string, rows, pages int) {
	t.Helper()
	ctx := context.Background()
	maintenance := *d.super
	maintenance.Path = "/" + d.Name
	conn, err := pgx.Connect(ctx, maintenance.String())
	if err != nil {
		t.Fatalf("connecting as the superuser: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "update pg_class set reltuples = $2, relpages = $3 where oid = $1::text::regclass", table, rows, pages); err != nil {
		t.Fatalf("misstating the statistics of %s: %v", table, err)
	}
}

// Findings is how many findings a project's two runs found, by which of them found them.
type Findings struct{ Both, Gone, Made int }

// Reviewed writes on tx a project and two runs of CI on it, both read. The first run found the Both and the Gone findings,
// and the second the Both again and the Made ones, which are new: the n-th of them has the file, category and function of
// the n-th Gone one, as code that moved has. Findings are numbered from 1 in that order, every occurrence cites a row of code,
// and it returns the ids of the project and of the second run.
func Reviewed(t testing.TB, tx pgx.Tx, f Findings) (project, second uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	err := tx.QueryRow(ctx, "insert into projects (org_id, slug, name) values (app_org(), 'reviewed', 'reviewed') returning id").Scan(&project)
	if err != nil {
		t.Fatal(err)
	}
	exec(`insert into runs (org_id, project_id, number, provenance, quorum_version, source, profiles, digest, bytes_gz, size_bytes, status)
		select app_org(), $1, n, 'ci', '0.18.0', '{"kind": "range"}', '{security}', sha256(n::text::bytea), '\x00', 1, 'read'
		from generate_series(1, 2) n`, project)
	exec(`insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run,
			first_seen_at, last_seen_at)
		select app_org(), $1, n, 'f' || n, 'security', 'src/' || key || '.ts', 'correctness', 'fn' || key,
			case when n > $2::int + $3::int then 2 else 1 end, case when n > $2::int and n <= $2::int + $3::int then 1 else 2 end, now(), now()
		from generate_series(1, $2::int + $3::int + $4::int) n
		cross join lateral (select case when n > $2::int + $3::int then $2::int + 1 + (n - $2::int - $3::int - 1) % greatest($3::int, 1) else n end as key) k`,
		project, f.Both, f.Gone, f.Made)
	exec(`insert into occurrences (org_id, run_id, finding_id, list, position, evidence, evidence_row)
		select app_org(), r.id, f.id, 'kept', f.number, E' a\n+ b\n c', 1
		from findings f join runs r on r.project_id = f.project_id and r.number in (f.first_run, f.last_run)
		where f.project_id = $1`, project)
	if err := tx.QueryRow(ctx, "select id from runs where project_id = $1 and number = 2", project).Scan(&second); err != nil {
		t.Fatal(err)
	}
	return project, second
}

// JoinFilter is what Visited counts the pairs of rows under that a join compared and then left out. A join that loops one side
// for each row of the other shows in it even when it read each side's table once, and keeps the rows it read to loop over.
const JoinFilter = "join filter"

// Visited runs on tx the query that call makes, under explain (analyze) first and then for its answer, and returns the rows
// the plan's scans of each table read: those they returned and those they read and left out, each time they ran. Under
// JoinFilter it returns the pairs of rows the plan's joins compared and left out, and under the name of an index the entries
// that bitmap scans of it read: they name no table, and a plan that joins two bitmaps may read far more of one than it then
// takes from the table.
func Visited(t testing.TB, tx pgx.Tx, call func(q *db.Queries) error) map[string]int {
	t.Helper()
	planned := &planned{t: t, tx: tx, visited: map[string]int{}}
	if err := call(db.New(planned)); err != nil {
		t.Fatal(err)
	}
	if len(planned.visited) == 0 {
		t.Fatal("the plan read no table: did the call make a query?")
	}
	return planned.visited
}

// planned is the connection of a query whose plan is read: each statement is explained, in a savepoint that undoes what
// explain (analyze) wrote by running it, and then run.
type planned struct {
	t       testing.TB
	tx      pgx.Tx
	visited map[string]int
}

func (p *planned) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p.explain(ctx, sql, args)
	return p.tx.Exec(ctx, sql, args...)
}

func (p *planned) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	p.explain(ctx, sql, args)
	return p.tx.Query(ctx, sql, args...)
}

func (p *planned) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p.explain(ctx, sql, args)
	return p.tx.QueryRow(ctx, sql, args...)
}

// node is a node of a plan. The rows and the rows removed are averages of each time the node ran.
type node struct {
	Type      string  `json:"Node Type"`
	Relation  string  `json:"Relation Name"`
	Index     string  `json:"Index Name"`
	Rows      float64 `json:"Actual Rows"`
	Loops     float64 `json:"Actual Loops"`
	Filtered  float64 `json:"Rows Removed by Filter"`
	Rechecked float64 `json:"Rows Removed by Index Recheck"`
	Unjoined  float64 `json:"Rows Removed by Join Filter"`
	Plans     []node  `json:"Plans"`
}

func (n node) count(visited map[string]int) {
	if n.Relation != "" {
		visited[n.Relation] += int((n.Rows + n.Filtered + n.Rechecked) * n.Loops)
	}
	if n.Type == "Bitmap Index Scan" {
		visited[n.Index] += int(n.Rows * n.Loops)
	}
	if n.Unjoined > 0 {
		visited[JoinFilter] += int(n.Unjoined * n.Loops)
	}
	for _, under := range n.Plans {
		under.count(visited)
	}
}

func (p *planned) explain(ctx context.Context, sql string, args []any) {
	p.t.Helper()
	savepoint, err := p.tx.Begin(ctx)
	if err != nil {
		p.t.Fatal(err)
	}
	defer func() { _ = savepoint.Rollback(ctx) }()
	var raw []byte
	if err := savepoint.QueryRow(ctx, "explain (analyze, format json) "+sql, args...).Scan(&raw); err != nil {
		p.t.Fatalf("explaining %s: %v", sql, err)
	}
	var plans []struct{ Plan node }
	if err := json.Unmarshal(raw, &plans); err != nil {
		p.t.Fatalf("the plan %s: %v", raw, err)
	}
	for _, plan := range plans {
		plan.Plan.count(p.visited)
	}
}

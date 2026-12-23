package store_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
)

// goose's version table holds no tenant data and carries no policy: the app may
// read it, so that /readyz can tell which schema it serves, and may not write it.
const versionTable = "goose_db_version"

// every table the migrations make. The catalog tests walk what the database holds,
// so a table added without a policy fails them; this list is what keeps a table that
// disappeared from going unnoticed.
var knownTables = []string{
	"audit_checks", "audit_entries", "decisions", "deployment", "device_logins", "findings", "label_answers", "lifecycle_rules", "local_codes", "logins", "match_proposals", "memberships",
	"occurrences", "org_settings", "organizations", "principals", "projects", "run_files", "runs",
	"sessions", "submit_tokens", "team_projects", "teams", "trust_bindings", "validations", "votes",
}

// every view the migrations make, for the same reason: the walk finds a view without the hold,
// and this list finds one that disappeared.
var knownViews = []string{"finding_state"}

type tableInfo struct {
	name   string
	hasOrg bool
}

func tablesOf(t *testing.T, conn *pgx.Conn) []tableInfo {
	t.Helper()
	rows, err := conn.Query(context.Background(), `
		select c.relname,
		       exists (select 1 from pg_attribute a where a.attrelid = c.oid and a.attname = 'org_id' and not a.attisdropped)
		from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'public' and c.relkind in ('r', 'p')
		order by c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var tables []tableInfo
	for rows.Next() {
		var table tableInfo
		if err := rows.Scan(&table.name, &table.hasOrg); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, table)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return tables
}

// viewsOf is the views of the schema. A view cannot enable row-level security: what holds it is
// security_invoker, which makes it read its tables with the caller's rights, so their policies apply.
func viewsOf(t *testing.T, conn *pgx.Conn) []tableInfo {
	t.Helper()
	rows, err := conn.Query(context.Background(), `
		select c.relname,
		       exists (select 1 from pg_attribute a where a.attrelid = c.oid and a.attname = 'org_id' and not a.attisdropped)
		from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'public' and c.relkind in ('v', 'm')
		order by c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var views []tableInfo
	for rows.Next() {
		var view tableInfo
		if err := rows.Scan(&view.name, &view.hasOrg); err != nil {
			t.Fatal(err)
		}
		views = append(views, view)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return views
}

// relationsOf is the tables and the views, which the tests of what a role reads and may do walk alike.
func relationsOf(t *testing.T, conn *pgx.Conn) []tableInfo {
	t.Helper()
	return append(tablesOf(t, conn), viewsOf(t, conn)...)
}

// tenantTables are the tables the policy `tenant` guards: every table with an
// org_id but the deployment's row, and the organizations themselves.
func tenantTables(tables []tableInfo) []tableInfo {
	var found []tableInfo
	for _, table := range tables {
		if table.name == versionTable || table.name == "deployment" {
			continue
		}
		if table.hasOrg || table.name == "organizations" {
			found = append(found, table)
		}
	}
	return found
}

func quoted(name string) string { return pgx.Identifier{name}.Sanitize() }

// bound runs fn in a transaction bound to org, and rolls it back: what a test
// writes through it never stays.
func bound(t *testing.T, conn *pgx.Conn, org uuid.UUID, fn func(pgx.Tx) error) error {
	t.Helper()
	ctx := context.Background()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", org.String()); err != nil {
		t.Fatal(err)
	}
	return fn(tx)
}

func countBound(t *testing.T, conn *pgx.Conn, org uuid.UUID, query string, args ...any) int {
	t.Helper()
	var n int
	err := bound(t, conn, org, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), query, args...).Scan(&n)
	})
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// seed writes one row into every tenant table for org, as the owner with the
// organization bound, since forced row-level security binds the owner too. The
// organization and, for the deployment's, its deployment row exist already.
func seed(t *testing.T, d *dbtest.DB, org uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	owner := d.Connect(t, d.OwnerConfig)
	id := func() string { return uuid.NewString() }
	principal, project, run, finding, candidate, occurrence, binding, team := id(), id(), id(), id(), id(), id(), id(), id()
	digest := strings.ReplaceAll(id(), "-", "")
	statements := []string{
		fmt.Sprintf(`insert into principals (id, org_id, issuer, subject) values ('%s', '%s', 'https://issuer.example.com', 'subject-%s')`, principal, org, principal),
		fmt.Sprintf(`insert into memberships (org_id, subject_id, relation, object_type, object_id) values ('%s', '%s', 'admin', 'organization', '%s')`, org, principal, org),
		fmt.Sprintf(`insert into projects (id, org_id, slug, name) values ('%s', '%s', 'example', 'Example')`, project, org),
		fmt.Sprintf(`insert into runs (id, org_id, project_id, number, provenance, quorum_version, digest, bytes_gz, size_bytes, status)
			values ('%s', '%s', '%s', 1, 'upload', '0.18.0', decode('%s', 'hex'), '\x00', 2, 'read')`, run, org, project, digest),
		fmt.Sprintf(`insert into run_files (org_id, run_id, profile, path, status) values ('%s', '%s', 'security', 'src/main.go', 'reviewed')`, org, run),
		fmt.Sprintf(`insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, first_run, last_run, first_seen_at, last_seen_at)
			values ('%s', '%s', '%s', 1, 'fingerprint-%s', 'security', 'src/main.go', 'injection', 1, 1, now(), now())`, finding, org, project, finding),
		fmt.Sprintf(`insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at)
			values ('%s', '%s', '%s', 2, 'fingerprint-%s', 'security', 'src/main.go', 'injection', 'handle', 1, 1, now(), now())`, candidate, org, project, candidate),
		fmt.Sprintf(`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id) values ('%s', '%s', '%s', '%s', '%s')`,
			org, project, finding, candidate, run),
		fmt.Sprintf(`insert into occurrences (id, org_id, run_id, finding_id, list, position) values ('%s', '%s', '%s', '%s', 'kept', 0)`, occurrence, org, run, finding),
		fmt.Sprintf(`insert into votes (org_id, occurrence_id, position, lens, keep) values ('%s', '%s', 0, 'correctness', true)`, org, occurrence),
		fmt.Sprintf(`insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id)
			values ('%s', '%s', 'lifecycle', 'resolved', 'person', '%s')`, org, finding, principal),
		fmt.Sprintf(`insert into label_answers (org_id, finding_id, occurrence_id, person_id, stage, answer) values ('%s', '%s', '%s', '%s', 'blind', 'true')`,
			org, finding, occurrence, principal),
		fmt.Sprintf(`insert into validations (org_id, result_digest, fingerprint, verdict) values ('%s', decode('%s', 'hex'), 'fingerprint-%s', 'skipped')`, org, digest, finding),
		fmt.Sprintf(`insert into sessions (id_hash, org_id, principal_id, mode, expires_at)
			values (decode('%s', 'hex'), '%s', '%s', 'local', now() + interval '1 hour')`, digest, org, principal),
		fmt.Sprintf(`insert into logins (state_hash, org_id, nonce, verifier, expires_at)
			values (decode('%s', 'hex'), '%s', 'nonce', 'verifier', now() + interval '5 minutes')`, digest, org),
		fmt.Sprintf(`insert into local_codes (code_hash, org_id, expires_at)
			values (decode('%s', 'hex'), '%s', now() + interval '5 minutes')`, digest, org),
		fmt.Sprintf(`insert into trust_bindings (id, org_id, project_id, name, issuer, repository, repository_id, owner_id, workflow, events, created_by)
			values ('%s', '%s', '%s', 'example', 'https://token.actions.example.com', 'example/project', 74, 65,
			        '.github/workflows/quorum.yml', '{push,pull_request}', '%s')`, binding, org, project, principal),
		fmt.Sprintf(`insert into submit_tokens (org_id, project_id, token_hash, binding_id, issuer, subject_id, expires_at)
			values ('%s', '%s', decode('%s', 'hex'), '%s', 'https://token.actions.example.com', 'jti-%s', now() + interval '10 minutes')`,
			org, project, digest+digest, binding, binding),
		fmt.Sprintf(`insert into device_logins (org_id, project_id, device_hash, user_hash, expires_at)
			values ('%s', '%s', decode('%s', 'hex'), decode('%s', 'hex'), now() + interval '10 minutes')`,
			org, project, digest+digest, digest+digest),
		fmt.Sprintf(`insert into org_settings (org_id, not_exploitable_days, suppression_days, updated_by, updated_at)
			values ('%s', 90, 30, '%s', now())`, org, principal),
		fmt.Sprintf(`insert into lifecycle_rules (org_id, project_id, resolve_after_runs, updated_by) values ('%s', '%s', 3, '%s')`,
			org, project, principal),
		fmt.Sprintf(`insert into teams (id, org_id, slug, name, created_by) values ('%s', '%s', 'example', 'Example', '%s')`, team, org, principal),
		fmt.Sprintf(`insert into team_projects (org_id, team_id, project_id, relation, created_by) values ('%s', '%s', '%s', 'viewer', '%s')`,
			org, team, project, principal),
		fmt.Sprintf(`insert into memberships (org_id, subject_id, relation, object_type, object_id) values ('%s', '%s', 'member', 'team', '%s')`, org, principal, team),
		fmt.Sprintf(`insert into audit_entries (org_id, seq, at, actor_type, actor_id, action, object_type, object_id, prev_hash, hash)
			values ('%s', 1, now(), 'person', '%s', 'session.ended', 'person', '%s', decode('%s', 'hex'), decode('%s', 'hex'))`,
			org, principal, principal, digest+digest, digest+digest),
		fmt.Sprintf(`insert into audit_checks (org_id, at, last_seq, last_hash, took_ms) values ('%s', now(), 1, decode('%s', 'hex'), 3)`, org, digest+digest),
	}
	err := bound(t, owner, org, func(tx pgx.Tx) error {
		for _, statement := range statements {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return fmt.Errorf("%w in %.60q", err, strings.Join(strings.Fields(statement), " "))
			}
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatalf("seeding %s: %v", org, err)
	}
}

func TestEveryTableForcesRowLevelSecurityWithItsPolicy(t *testing.T) {
	d := dbtest.New(t)
	conn := d.Connect(t, d.AppConfig)
	tables := tablesOf(t, conn)

	names := make([]string, 0, len(tables))
	for _, table := range tables {
		names = append(names, table.name)
	}
	for _, known := range knownTables {
		if !slices.Contains(names, known) {
			t.Errorf("the schema holds no table %s, which the migrations make; it holds %v", known, names)
		}
	}
	if !slices.Contains(names, versionTable) {
		t.Errorf("the schema holds no %s: goose has not run", versionTable)
	}

	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			var enabled, forced bool
			err := conn.QueryRow(context.Background(),
				`select relrowsecurity, relforcerowsecurity from pg_class where oid = $1::regclass`,
				quoted(table.name)).Scan(&enabled, &forced)
			if err != nil {
				t.Fatal(err)
			}
			policies := policiesOf(t, conn, table.name)

			if table.name == versionTable {
				if len(policies) != 0 {
					t.Errorf("goose's version table holds no tenant data and has policies %v", policies)
				}
				return
			}
			if !enabled || !forced {
				t.Errorf("row-level security is enabled %v and forced %v, want both", enabled, forced)
			}

			want := map[string]policy{}
			switch {
			case table.name == "deployment":
				// Its one row names the organization and holds no tenant data, so anyone reads it. The
				// migrator, with the organization bound, writes it; the app has no grant to.
				want["deployment_read"] = policy{cmd: "SELECT", qual: "true"}
				want["deployment_insert"] = policy{cmd: "INSERT", check: "(org_id = app_org())"}
			case table.name == "organizations":
				want["tenant"] = policy{cmd: "ALL", qual: "(id = app_org())", check: "(id = app_org())"}
			case table.hasOrg:
				want["tenant"] = policy{cmd: "ALL", qual: "(org_id = app_org())", check: "(org_id = app_org())"}
			default:
				t.Fatalf("a table with no org_id that this test has no rule for: %s", table.name)
			}
			if len(policies) != len(want) {
				t.Errorf("policies %v, want %v", policies, want)
			}
			for name, wanted := range want {
				if got, found := policies[name]; !found || got != wanted {
					t.Errorf("policy %s is %+v, want %+v", name, got, wanted)
				}
			}
		})
	}
}

type policy struct{ cmd, qual, check string }

func policiesOf(t *testing.T, conn *pgx.Conn, table string) map[string]policy {
	t.Helper()
	rows, err := conn.Query(context.Background(), `
		select policyname, cmd, coalesce(qual, ''), coalesce(with_check, ''), permissive, roles::text
		from pg_policies where schemaname = 'public' and tablename = $1`, table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	found := map[string]policy{}
	for rows.Next() {
		var name, permissive, roles string
		var p policy
		if err := rows.Scan(&name, &p.cmd, &p.qual, &p.check, &permissive, &roles); err != nil {
			t.Fatal(err)
		}
		if permissive != "PERMISSIVE" || roles != "{public}" {
			t.Errorf("policy %s on %s is %s for %s, want a permissive policy for everyone", name, table, permissive, roles)
		}
		found[name] = p
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

func TestEveryViewIsSecurityInvoker(t *testing.T) {
	d := dbtest.New(t)
	conn := d.Connect(t, d.AppConfig)
	views := viewsOf(t, conn)

	names := make([]string, 0, len(views))
	for _, view := range views {
		names = append(names, view.name)
	}
	for _, known := range knownViews {
		if !slices.Contains(names, known) {
			t.Errorf("the schema holds no view %s, which the migrations make; it holds %v", known, names)
		}
	}
	for _, view := range views {
		var options []string
		if err := conn.QueryRow(context.Background(), `select coalesce(reloptions, '{}') from pg_class where oid = $1::regclass`, quoted(view.name)).Scan(&options); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(options, "security_invoker=true") {
			t.Errorf("the view %s has the options %v, want security_invoker=true: without it the view reads its tables as its owner, past their row-level security", view.name, options)
		}
		if !view.hasOrg {
			t.Errorf("the view %s has no org_id column, which every tenant row carries", view.name)
		}
	}
}

func TestNoTenantBoundReadsZeroRowsOfEveryTable(t *testing.T) {
	d := dbtest.New(t)
	org := d.Store(t).Org()
	seed(t, d, org)
	owner, app := d.Connect(t, d.OwnerConfig), d.Connect(t, d.AppConfig)

	for _, table := range tenantTables(relationsOf(t, app)) {
		t.Run(table.name, func(t *testing.T) {
			query := "select count(*) from " + quoted(table.name)
			if n := countBound(t, owner, org, query); n == 0 {
				t.Fatalf("the test seeded nothing into %s, so reading none proves nothing", table.name)
			}
			var unbound int
			if err := app.QueryRow(context.Background(), query).Scan(&unbound); err != nil {
				t.Fatal(err)
			}
			if unbound != 0 {
				t.Errorf("the app's role read %d rows of %s with no organization bound, want 0", unbound, table.name)
			}
		})
	}

	// The deployment's row is the one a role reads before it can bind anything.
	var deployments int
	if err := app.QueryRow(context.Background(), "select count(*) from deployment").Scan(&deployments); err != nil || deployments != 1 {
		t.Errorf("an unbound read of deployment found %d rows (%v), want its one", deployments, err)
	}
}

func TestAnotherTenantsRowsAreInvisibleAndUnwritable(t *testing.T) {
	d := dbtest.New(t)
	ours, theirs := d.Store(t).Org(), d.SecondOrg(t)
	seed(t, d, ours)
	seed(t, d, theirs)
	owner, app := d.Connect(t, d.OwnerConfig), d.Connect(t, d.AppConfig)

	for _, table := range tenantTables(relationsOf(t, app)) {
		t.Run(table.name, func(t *testing.T) {
			column := "org_id"
			if table.name == "organizations" {
				column = "id"
			}
			quotedTable := quoted(table.name)
			if n := countBound(t, app, ours, fmt.Sprintf("select count(*) from %s where %s = $1", quotedTable, column), theirs); n != 0 {
				t.Errorf("bound to one organization, the app read %d rows of the other's %s, want 0", n, table.name)
			}
			wantOurs := countBound(t, owner, theirs, fmt.Sprintf("select count(*) from %s", quotedTable))
			if n := countBound(t, app, ours, "select count(*) from "+quotedTable); n != wantOurs {
				t.Errorf("bound to one organization, the app read %d rows of %s, want the organization's own %d", n, table.name, wantOurs)
			}

			if !table.hasOrg {
				return
			}
			var mayInsert bool
			if err := app.QueryRow(context.Background(), "select has_table_privilege($1::regclass, 'insert')", quotedTable).Scan(&mayInsert); err != nil {
				t.Fatal(err)
			}
			if !mayInsert {
				return
			}
			err := bound(t, app, ours, func(tx pgx.Tx) error {
				_, err := tx.Exec(context.Background(), fmt.Sprintf("insert into %s (org_id) values ($1)", quotedTable), theirs)
				return err
			})
			if err == nil || !strings.Contains(err.Error(), "new row violates row-level security policy") {
				t.Errorf("an insert into %s naming the other organization failed with %v, want a row-level security violation", table.name, err)
			}
		})
	}

	t.Run("an update and a delete reach no row of the other organization", func(t *testing.T) {
		for _, statement := range []string{
			"update projects set name = 'taken' where org_id = $1",
			"update principals set name = 'taken' where org_id = $1",
			"delete from sessions where org_id = $1",
			"delete from memberships where org_id = $1",
		} {
			var affected int64
			err := bound(t, app, ours, func(tx pgx.Tx) error {
				tag, err := tx.Exec(context.Background(), statement, theirs)
				affected = tag.RowsAffected()
				return err
			})
			if err != nil || affected != 0 {
				t.Errorf("%q affected %d rows (%v), want 0", statement, affected, err)
			}
		}
	})
}

func TestTheAppRoleOwnsNothingAndCannotBypassOrDisable(t *testing.T) {
	d := dbtest.New(t)
	app := d.Connect(t, d.AppConfig)
	ctx := context.Background()

	var superuser, bypass bool
	var owned int
	err := app.QueryRow(ctx, `
		select r.rolsuper, r.rolbypassrls,
		       (select count(*) from pg_class c where c.relowner = r.oid)
		from pg_roles r where r.rolname = current_user`).Scan(&superuser, &bypass, &owned)
	if err != nil {
		t.Fatal(err)
	}
	if superuser || bypass || owned != 0 {
		t.Errorf("the app's role: superuser %v, BYPASSRLS %v, owns %d relations; want no, no, none", superuser, bypass, owned)
	}

	for _, statement := range []string{
		"alter table projects disable row level security",
		"alter table projects no force row level security",
		"drop policy tenant on projects",
		"drop table projects",
	} {
		if _, err := app.Exec(ctx, statement); err == nil || !strings.Contains(err.Error(), "must be owner of") || !strings.Contains(err.Error(), "projects") {
			t.Errorf("%q: %v, want the refusal that the role is no owner", statement, err)
		}
	}

	if _, err := app.Exec(ctx, "set row_security = off"); err != nil {
		t.Fatal(err)
	}
	_, err = app.Exec(ctx, "select count(*) from projects")
	if err == nil || !strings.Contains(err.Error(), "query would be affected by row-level security policy") {
		t.Errorf("with row_security off, a read of projects: %v, want the refusal rather than a bypass", err)
	}
}

func TestDecisionsCannotBeUpdatedOrDeletedByTheApp(t *testing.T) {
	d := dbtest.New(t)
	org := d.Store(t).Org()
	seed(t, d, org)
	app := d.Connect(t, d.AppConfig)
	ctx := context.Background()

	err := bound(t, app, org, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			insert into decisions (org_id, finding_id, axis, value, decider_type)
			select org_id, finding_id, 'judgement', 'true', 'person' from decisions limit 1`)
		return err
	})
	if err != nil {
		t.Errorf("the app could not append a decision: %v", err)
	}
	for _, statement := range []string{
		"update decisions set note = 'rewritten'",
		"update decisions set value = 'false'",
		"delete from decisions",
		"truncate decisions",
	} {
		err := bound(t, app, org, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "permission denied for table decisions") {
			t.Errorf("%q: %v, want permission denied: decisions are append-only", statement, err)
		}
	}
}

// appGrants is what Decision 13 lets the app's role do to each table, and nothing
// else: the safety of a policy that lets the owner write the deployment's row rests on
// the app having no grant to, and a later migration that widens a table is a change to
// this matrix, read as one.
var appGrants = map[string][]string{
	"principals":    {"INSERT", "SELECT", "UPDATE"},
	"projects":      {"INSERT", "SELECT", "UPDATE"},
	"runs":          {"INSERT", "SELECT", "UPDATE"},
	"findings":      {"INSERT", "SELECT", "UPDATE"},
	"memberships":   {"DELETE", "INSERT", "SELECT", "UPDATE"},
	"sessions":      {"DELETE", "INSERT", "SELECT", "UPDATE"},
	"local_codes":   {"DELETE", "INSERT", "SELECT", "UPDATE"},
	"logins":        {"DELETE", "INSERT", "SELECT"},
	"run_files":     {"INSERT", "SELECT"},
	"occurrences":   {"INSERT", "SELECT"},
	"votes":         {"INSERT", "SELECT"},
	"decisions":     {"INSERT", "SELECT"},
	"organizations": {"SELECT"},
	"deployment":    {"SELECT"},
	"validations":   {"SELECT"},
	"finding_state": {"SELECT"},
	versionTable:    {"SELECT"},

	"trust_bindings": {"DELETE", "INSERT", "SELECT", "UPDATE"},
	// A token may be updated on its expiry alone, which is a grant on that column and is no row of this matrix:
	// see the column-level check of the test that reads it.
	"submit_tokens": {"DELETE", "INSERT", "SELECT"},

	// A sign-in a terminal began and a person allows: written when it begins, decided and used by updates, and swept.
	"device_logins": {"DELETE", "INSERT", "SELECT", "UPDATE"},

	// A finding a run made that may be the same as one an edit moved: proposed when the run is read, decided by a person.
	"match_proposals": {"INSERT", "SELECT", "UPDATE"},

	// A team and the roles it gives on projects: an admin makes, renames and deletes one, and gives and takes a role.
	"teams":         {"DELETE", "INSERT", "SELECT", "UPDATE"},
	"team_projects": {"DELETE", "INSERT", "SELECT", "UPDATE"},

	// The organization's expiries, one row written by the first save and changed by the next; and a project's rule to resolve
	// a finding that runs no longer find, which a person sets, changes and removes.
	"org_settings":    {"INSERT", "SELECT", "UPDATE"},
	"lifecycle_rules": {"DELETE", "INSERT", "SELECT", "UPDATE"},

	// What a person said of a finding before they were shown the panel's verdict, and once after: neither is ever changed.
	"label_answers": {"INSERT", "SELECT"},

	// The audit trail and what its daily check found: added to, and never changed, by whoever holds the app's role.
	"audit_entries": {"INSERT", "SELECT"},
	"audit_checks":  {"INSERT", "SELECT"},
}

// tablePrivilegesOf is every privilege a table can be granted on the server under
// test, sorted as the matrix is. PostgreSQL 17 added MAINTAIN, a word 16 rejects.
func tablePrivilegesOf(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	var version int
	if err := conn.QueryRow(context.Background(), "select current_setting('server_version_num')::int").Scan(&version); err != nil {
		t.Fatal(err)
	}
	privileges := []string{"DELETE", "INSERT", "REFERENCES", "SELECT", "TRIGGER", "TRUNCATE", "UPDATE"}
	if version >= 170000 {
		privileges = append(privileges, "MAINTAIN")
	}
	slices.Sort(privileges)
	return privileges
}

func TestTheAppRoleHoldsExactlyTheGrantsOfTheMatrix(t *testing.T) {
	d := dbtest.New(t)
	org := d.Store(t).Org()
	app := d.Connect(t, d.AppConfig)
	ctx := context.Background()
	tablePrivileges := tablePrivilegesOf(t, app)

	// What the catalog lists as granted to the role, table by table.
	listed := map[string][]string{}
	rows, err := app.Query(ctx, `
		select table_name, privilege_type from information_schema.role_table_grants
		where grantee = current_user and table_schema = 'public' order by table_name, privilege_type`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var table, privilege string
		if err := rows.Scan(&table, &privilege); err != nil {
			t.Fatal(err)
		}
		listed[table] = append(listed[table], privilege)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	for _, table := range relationsOf(t, app) {
		want, found := appGrants[table.name]
		if !found {
			t.Errorf("table %s has no row in the matrix of the app's grants: add it, with what the app may do to it", table.name)
			continue
		}
		if got := listed[table.name]; !slices.Equal(got, want) {
			t.Errorf("the grants listed to the app on %s are %v, want %v", table.name, got, want)
		}

		// What the role can actually do, which counts what PUBLIC and a role it is a
		// member of grant too, and the privileges nothing here lists.
		var effective []string
		for _, privilege := range tablePrivileges {
			var has bool
			if err := app.QueryRow(ctx, "select has_table_privilege(current_user, $1::regclass, $2)", quoted(table.name), privilege).Scan(&has); err != nil {
				t.Fatal(err)
			}
			if has {
				effective = append(effective, privilege)
			}
		}
		if !slices.Equal(effective, want) {
			t.Errorf("the app can %v on %s, want %v", effective, table.name, want)
		}
	}
	for table := range appGrants {
		if _, found := listed[table]; !found {
			t.Errorf("the matrix names %s, which the app has no grant on", table)
		}
	}

	// The matrix is by table, with one exception, which is read as one: the expiry of a submit token, the one column a
	// changed binding's tokens are updated on, so that no other column of a token can be rewritten.
	columns, err := app.Query(ctx, `
		select c.relname || '.' || a.attname from pg_attribute a join pg_class c on c.oid = a.attrelid
		where c.relnamespace = 'public'::regnamespace and a.attacl is not null order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	var columnGrants []string
	for columns.Next() {
		var column string
		if err := columns.Scan(&column); err != nil {
			t.Fatal(err)
		}
		columnGrants = append(columnGrants, column)
	}
	columns.Close()
	if err := columns.Err(); err != nil || !slices.Equal(columnGrants, []string{"submit_tokens.expires_at"}) {
		t.Errorf("the app holds the column-level grants %v (%v), want submit_tokens.expires_at alone: the matrix is by table", columnGrants, err)
	}

	// The deployment's row is the owner's to write, with the organization bound, and the
	// app is refused every way of writing it, bound or not.
	for _, statement := range []string{
		"insert into deployment (org_id) values ($1)",
		"update deployment set org_id = $1",
		"delete from deployment where org_id = $1",
	} {
		err := bound(t, app, org, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, statement, org)
			return err
		})
		if err == nil || !strings.Contains(err.Error(), "permission denied for table deployment") {
			t.Errorf("%q: %v, want permission denied", statement, err)
		}
		if _, err := app.Exec(ctx, statement, org); err == nil || !strings.Contains(err.Error(), "permission denied for table deployment") {
			t.Errorf("%q with no organization bound: %v, want permission denied", statement, err)
		}
	}
}

// A person is a member of a team and holds a role on a project or in the organization, and the table takes neither for the
// other: a role on a team would be a role nothing reads, and a member of a project a relation that is no role.
func TestATeamMembershipIsNoRole(t *testing.T) {
	d := dbtest.New(t)
	org := d.Store(t).Org()
	seed(t, d, org)
	app := d.Connect(t, d.AppConfig)
	ctx := context.Background()

	for _, tc := range []struct {
		relation, object string
		held             bool
	}{
		{"member", "team", true},
		{"viewer", "team", false},
		{"admin", "team", false},
		{"member", "project", false},
		{"member", "organization", false},
		{"viewer", "project", true},
		{"owner", "project", false},
	} {
		t.Run(tc.relation+" of a "+tc.object, func(t *testing.T) {
			err := bound(t, app, org, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `insert into memberships (org_id, subject_id, relation, object_type, object_id)
					select app_org(), id, $1, $2, gen_random_uuid() from principals`, tc.relation, tc.object)
				return err
			})
			if held := err == nil; held != tc.held {
				t.Errorf("written: %v (%v), want %v", held, err, tc.held)
			}
		})
	}
}

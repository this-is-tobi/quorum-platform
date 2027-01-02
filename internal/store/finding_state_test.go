package store_test

import (
	"context"
	"io"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/platformtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/store/migrations"
)

// decidedTwice writes on tx two decisions of each axis for each finding, the second following the first, as a batch does: what
// holds is that the finding is true, open and not suppressed, which only the decisions that are followed say otherwise.
func decidedTwice(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `with first as (
		insert into decisions (org_id, finding_id, axis, value, decider_type, created_at)
		select app_org(), f.id, a.axis, a.was, 'person', now() - interval '1 hour'
		from findings f
		cross join (values ('judgement', 'false'), ('lifecycle', 'resolved'), ('suppression', 'suppressed')) a(axis, was)
		returning id, finding_id, axis
	)
	insert into decisions (org_id, finding_id, axis, value, decider_type, supersedes)
	select app_org(), finding_id, axis, case axis when 'judgement' then 'true' when 'lifecycle' then 'open' else 'none' end, 'person', id
	from first`); err != nil {
		t.Fatalf("deciding each finding twice: %v", err)
	}
}

// The view finding_state is read just after an upload, a batch or a rule wrote thousands of decisions, which no statistics count
// yet, or which statistics gathered before say are few. A read left to the planner then reads the decisions once for each finding:
// the view looks up each finding's decisions by their keys instead, whatever the planner believes.
func TestTheViewReadsTheDecisionsOfEachFindingByItsKeys(t *testing.T) {
	const findings = 1000
	reads := []struct {
		name string
		// read runs one of the queries that read the view for the project, and says what it found that is not what holds.
		read func(t *testing.T, q *db.Queries, project uuid.UUID)
	}{
		{"the rule's open findings", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			open, err := q.RuleOpenFindings(context.Background(), project)
			if err != nil || len(open) != findings {
				t.Errorf("the rule reads %d open findings (%v), want %d", len(open), err, findings)
			}
		}},
		{"the queue's list", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			rows, err := q.QueueRows(context.Background(), db.QueueRowsParams{
				ProjectID: &project, Projects: []uuid.UUID{project}, Now: time.Now(), RowLimit: 50,
				Status: "open", Judgement: "all", Suppression: "none", Sort: "level", Texts: []string{},
			})
			if err != nil || len(rows) != 50 {
				t.Fatalf("the queue lists %d findings (%v), want a page of 50", len(rows), err)
			}
			for _, row := range rows {
				if row.Judgement != "true" || row.Lifecycle != "open" || row.SuppressionValue != "none" {
					t.Errorf("finding %d reads %s, %s and %s, want what its last decisions say: true, open and none",
						row.Number, row.Judgement, row.Lifecycle, row.SuppressionValue)
					break
				}
			}
		}},
		{"the queue's count", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			counts, err := q.QueueCounts(context.Background(), db.QueueCountsParams{
				ProjectID: &project, Projects: []uuid.UUID{project}, Now: time.Now(),
				Status: "open", Judgement: "true", Suppression: "none", Sort: "level", Texts: []string{},
			})
			if err != nil || counts.Total != findings || counts.Shown != findings {
				t.Errorf("the queue counts %d of %d findings (%v), want all %d", counts.Shown, counts.Total, err, findings)
			}
		}},
		{"the export's file", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			// A file is read in parts of this many findings.
			const part = 250
			chosen, err := q.ExportedFindings(context.Background(), db.ExportedFindingsParams{Project: project, Room: part, At: time.Now()})
			if err != nil || chosen.InAll != findings || len(chosen.Findings) != part {
				t.Fatalf("the export chooses %d of %d findings (%v), want %d of all %d", len(chosen.Findings), chosen.InAll, err, part, findings)
			}
			rows, err := q.ExportedResults(context.Background(), db.ExportedResultsParams{Findings: chosen.Findings, At: time.Now()})
			if err != nil || len(rows) != part {
				t.Fatalf("the export reads %d findings (%v), want %d", len(rows), err, part)
			}
			for _, row := range rows {
				if row.Judgement != "true" || row.Suppression != "none" {
					t.Errorf("finding %d is exported as %s and %s, want what its last decisions say: true and none", row.Number, row.Judgement, row.Suppression)
					break
				}
			}
		}},
		{"the summary", func(t *testing.T, q *db.Queries, project uuid.UUID) {
			rows, err := q.SummaryFindings(context.Background(), db.SummaryFindingsParams{ProjectID: project, Now: time.Now(), WeekStart: time.Now()})
			if err != nil || len(rows) != 1 || rows[0].Open != findings || rows[0].IsTrue != findings || rows[0].Suppressed != 0 {
				t.Errorf("the summary reads %+v (%v), want %d findings open and true, none suppressed", rows, err, findings)
			}
		}},
	}

	for _, state := range []struct {
		name     string
		misstate bool
	}{
		{name: "on rows never analyzed"},
		{name: "on statistics that say the decisions are few", misstate: true},
	} {
		for _, read := range reads {
			t.Run(read.name+" "+state.name, func(t *testing.T) {
				d := dbtest.New(t)
				if state.misstate {
					d.Misstate(t, "decisions", 1, 100_000)
				}
				tx := d.Unanalyzed(t)
				project, _ := dbtest.Reviewed(t, tx, dbtest.Findings{Both: findings})
				decidedTwice(t, tx)

				visited := dbtest.Visited(t, tx, func(q *db.Queries) error {
					read.read(t, q, project)
					return nil
				})

				// Six decisions a finding, each looked at once and asked once whether another follows it.
				if rows := visited["decisions"] + visited[dbtest.JoinFilter]; rows > 16*findings {
					t.Errorf("the read visited %d rows of decisions and pairs for %d findings, want at most 16 each", rows, findings)
				}
			})
		}
	}
}

// A cluster migrates while the pods it replaces still serve. The view's migration runs beside an upload, which holds the
// findings and then reads the view in one transaction, and beside the pages that read the view, which lock it before the
// findings: a migration that held the findings while it asked for the view ended in a deadlock with such a page.
func TestTheViewsMigrationRunsBesideAnUploadAndAPage(t *testing.T) {
	d := dbtest.New(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := store.MigrateDown(ctx, d.OwnerConfig, 21, io.Discard); err != nil {
		t.Fatalf("rolling back to 21: %v", err)
	}
	// An upload that has written findings and has yet to read the view.
	upload, err := d.Connect(t, d.AppConfig).Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := upload.Exec(ctx, "lock table findings in row exclusive mode"); err != nil {
		t.Fatalf("holding the findings as an upload does: %v", err)
	}
	super := d.Super(t)
	waiting := func() (backends int) {
		if err := super.QueryRow(ctx, "select count(*) from pg_stat_activity where datname = $1 and wait_event_type = 'Lock' and state = 'active'",
			d.Name).Scan(&backends); err != nil {
			t.Fatal(err)
		}
		return backends
	}

	migrated := make(chan error, 1)
	go func() { migrated <- store.Migrate(ctx, d.OwnerConfig, "default", io.Discard) }()
	platformtest.WaitFor(t, func() bool { return waiting() == 1 })

	// A page arrives while the migration waits for the upload, and is answered meanwhile: it does not queue behind it.
	page := make(chan error, 1)
	reader := d.Connect(t, d.AppConfig)
	go func() {
		var findings int
		page <- reader.QueryRow(ctx, "select count(*) from finding_state").Scan(&findings)
	}()
	platformtest.WaitFor(t, func() bool { return len(page) == 1 || waiting() == 2 })
	if len(page) == 0 {
		t.Error("the page waits behind the migration, want it answered while the migration waits for the upload")
	}

	var findings int
	if err := upload.QueryRow(ctx, "select count(*) from finding_state").Scan(&findings); err != nil {
		t.Errorf("the upload's read of the view: %v", err)
	}
	if err := upload.Commit(ctx); err != nil {
		t.Errorf("the upload: %v", err)
	}
	if err := <-page; err != nil {
		t.Errorf("the page's read of the view: %v", err)
	}
	if err := <-migrated; err != nil {
		t.Errorf("the migration: %v", err)
	}
}

const (
	coarseKeyIndex = "findings_by_coarse_key"
	coarseKeyOn    = `findings (org_id, project_id, text_sha256(profile), text_sha256(file), text_sha256(category), text_sha256(function))
		where function is not null and function <> ''`
)

// What the view's migration leaves each way: after up the view with its six fences and no index of the coarse key, and after
// down 00015's view and the index, valid. Its statements run each by itself, so that a run that stopped between two leaves
// some of them done, and the next run goes through all the same.
func TestTheViewsMigrationLeavesItsViewAndItsIndexEachWay(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	owner := d.Connect(t, d.OwnerConfig)
	exec := func(sql string) {
		t.Helper()
		if _, err := owner.Exec(ctx, sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	// 00015's view as its migration writes it, made beside the platform's for PostgreSQL to say both in the same words.
	script, err := fs.ReadFile(migrations.FS, "00015_triage_rules.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, view, found := strings.Cut(string(script), "create view finding_state ")
	view, _, ended := strings.Cut(view, ";\n")
	if !found || !ended {
		t.Fatal("00015 holds no statement that creates finding_state")
	}
	exec("create temporary view of_00015 " + view)
	definition := func(name string) (text string) {
		t.Helper()
		if err := owner.QueryRow(ctx, "select pg_get_viewdef($1::regclass)", name).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	leaves := func(when string, version, fences int, indexed bool) {
		t.Helper()
		var at int
		var held bool
		if err := owner.QueryRow(ctx, `select (select max(version_id) from goose_db_version where is_applied),
			reloptions = '{security_invoker=true}' and has_table_privilege('quorum_platform_app', oid, 'select')
			from pg_class where oid = 'public.finding_state'::regclass`).Scan(&at, &held); err != nil {
			t.Fatal(err)
		}
		if at != version || !held {
			t.Errorf("%s: at version %d with the view's option and grant %v, want version %d with both", when, at, held, version)
		}
		if n := strings.Count(definition("finding_state"), "OFFSET 0"); n != fences {
			t.Errorf("%s: the view holds %d fences, want %d", when, n, fences)
		}
		if fences == 0 && definition("finding_state") != definition("of_00015") {
			t.Errorf("%s: the view is not 00015's:\n%s", when, definition("finding_state"))
		}
		if _, valid, unique, found := theIndex(t, owner, coarseKeyIndex); found != indexed || (indexed && (!valid || unique)) {
			t.Errorf("%s: the coarse key's index is there %v, valid %v and unique %v, want it there %v, valid and not unique",
				when, found, valid, unique, indexed)
		}
	}
	up := func(when string) {
		t.Helper()
		if _, err := migrateAs(t, d.OwnerConfig, "default"); err != nil {
			t.Fatalf("%s: migrating: %v", when, err)
		}
		leaves(when, 22, 6, false)
	}
	down := func(when string) {
		t.Helper()
		if err := store.MigrateDown(ctx, d.OwnerConfig, 21, io.Discard); err != nil {
			t.Fatalf("%s: rolling back: %v", when, err)
		}
		leaves(when, 21, 0, true)
	}

	leaves("migrated", 22, 6, false)
	down("rolled back")
	exec("drop index " + coarseKeyIndex)
	up("migrated after a run that stopped once it had dropped the index")
	down("rolled back again")
	findingsOfOneKey(t, d, owner)
	leaveInvalidIndex(t, owner, coarseKeyIndex, coarseKeyOn)
	up("migrated after a run that stopped while it dropped the index")
	leaveInvalidIndex(t, owner, coarseKeyIndex, coarseKeyOn)
	down("rolled back after a run that stopped while it built the index")
	up("migrated once more")
	exec("create index " + coarseKeyIndex + " on " + coarseKeyOn)
	down("rolled back after a run that stopped once it had built the index")
}

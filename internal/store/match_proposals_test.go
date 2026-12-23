package store_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/this-is-tobi/quorum-platform/internal/dbtest"
	"github.com/this-is-tobi/quorum-platform/internal/store"
)

// proposalFixture is a project with a run and three findings, committed, which a proposal hangs from.
type proposalFixture struct {
	ciFixture
	run      uuid.UUID
	findings [3]uuid.UUID
}

func newProposalFixture(t *testing.T) proposalFixture {
	t.Helper()
	f := proposalFixture{ciFixture: newCIFixture(t), run: uuid.New(), findings: [3]uuid.UUID{uuid.New(), uuid.New(), uuid.New()}}
	err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
		ctx := context.Background()
		if _, err := tx.Exec(ctx, `insert into runs (id, org_id, project_id, number, provenance, quorum_version, digest, bytes_gz, size_bytes, status)
			values ($1, $2, $3, 1, 'upload', '0.18.0', decode('00', 'hex'), '\x00', 2, 'read')`, f.run, f.org, f.project); err != nil {
			return err
		}
		for i, id := range f.findings {
			if _, err := tx.Exec(ctx, `insert into findings (id, org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at)
				values ($1, $2, $3, $4, $5, 'security', 'src/main.go', 'injection', 'handle', 1, 1, now(), now())`,
				id, f.org, f.project, i+1, fmt.Sprintf("fingerprint-%d", i+1)); err != nil {
				return err
			}
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatalf("writing the fixture: %v", err)
	}
	return f
}

// propose writes the proposal of the finding to the candidate, with the state, as the app's role does.
func (f proposalFixture) propose(tx pgx.Tx, finding, candidate int, state string) error {
	_, err := tx.Exec(context.Background(),
		`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id, state) values ($1, $2, $3, $4, $5, $6)`,
		f.org, f.project, f.findings[finding], f.findings[candidate], f.run, state)
	return err
}

func TestAProposalAndAMergeHoldTheirChecks(t *testing.T) {
	f := newProposalFixture(t)
	for _, tc := range []struct {
		name           string
		statement      func(tx pgx.Tx) error
		code, violated string
	}{
		{"a finding proposed as itself", func(tx pgx.Tx) error { return f.propose(tx, 1, 1, "pending") }, checkViolation, "match_proposals_check"},
		{"a state of none of the four", func(tx pgx.Tx) error { return f.propose(tx, 1, 0, "maybe") }, checkViolation, "match_proposals_state_check"},
		{"a finding proposed twice, to another candidate", func(tx pgx.Tx) error {
			if err := f.propose(tx, 2, 0, "pending"); err != nil {
				return err
			}
			return f.propose(tx, 2, 1, "pending")
		}, uniqueViolation, "match_proposals_finding_id_key"},
		{"a finding proposed twice, to the same candidate", func(tx pgx.Tx) error {
			if err := f.propose(tx, 2, 0, "pending"); err != nil {
				return err
			}
			return f.propose(tx, 2, 0, "pending")
		}, uniqueViolation, "match_proposals_finding_id_key"},
		{"a candidate that is no finding", func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(),
				`insert into match_proposals (org_id, project_id, finding_id, candidate_id, run_id) values ($1, $2, $3, $4, $5)`,
				f.org, f.project, f.findings[1], uuid.New(), f.run)
			return err
		}, foreignKeyViolation, "match_proposals_candidate_id_fkey"},
		{"a finding merged into itself", func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `update findings set merged_into = id, merged_at = now() where id = $1`, f.findings[0])
			return err
		}, checkViolation, "findings_merged_into_another"},
		{"a finding merged into one that is no finding", func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `update findings set merged_into = $2, merged_at = now() where id = $1`, f.findings[0], uuid.New())
			return err
		}, foreignKeyViolation, "findings_merged_into_fkey"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, tc.statement)

			if code, constraint := violationOf(err); code != tc.code || constraint != tc.violated {
				t.Errorf("the statement ended with %v (%s, %s), want %s on %s", err, code, constraint, tc.code, tc.violated)
			}
		})
	}

	t.Run("a pending proposal, decided and merged by the app's role", func(t *testing.T) {
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			ctx := context.Background()
			if err := f.propose(tx, 1, 0, "pending"); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update match_proposals set state = 'confirmed', decided_by = $1, decided_at = now(), decision_ms = 1200`, f.person); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `update findings set merged_into = $2, merged_at = now() where id = $1`, f.findings[1], f.findings[0])
			return err
		})
		if err != nil {
			t.Errorf("the app's role was refused: %v", err)
		}
	})
}

// The proposals that name a finding as their candidate are read by its page, by its list of proposals and by the confirm that
// makes the candidate an alias, and the table's other indexes lead with id or finding_id: an index of candidate_id, which is the
// table's unique keys' and primary key's alone otherwise.
func TestTheProposalsAreIndexedByTheirCandidate(t *testing.T) {
	d := dbtest.New(t)
	owner := d.Connect(t, d.OwnerConfig)

	var definition string
	err := owner.QueryRow(context.Background(),
		"select indexdef from pg_indexes where tablename = 'match_proposals' and indexname = 'match_proposals_by_candidate'").Scan(&definition)
	if err != nil {
		t.Fatalf("the index of the candidate: %v", err)
	}

	if !strings.HasSuffix(definition, "USING btree (candidate_id)") {
		t.Errorf("the index of the candidate is %q, want a btree of candidate_id", definition)
	}
}

const (
	coarseKeyIndex = "findings_by_coarse_key"
	coarseKeyOn    = `findings (org_id, project_id, text_sha256(profile), text_sha256(file), text_sha256(category), text_sha256(function))
		where function is not null and function <> ''`
	aliasIndex = "findings_by_merged_into"
	aliasOn    = `findings (merged_into) where merged_into is not null`
)

// theIndex is what the catalog says of an index of the findings: its oid, whether it holds, and whether it is unique.
func theIndex(t *testing.T, conn *pgx.Conn, name string) (oid uint32, valid, unique, found bool) {
	t.Helper()
	err := conn.QueryRow(context.Background(), `select i.indexrelid, i.indisvalid, i.indisunique
		from pg_index i where i.indexrelid = to_regclass('public.`+name+`')`).Scan(&oid, &valid, &unique)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, false, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return oid, valid, unique, true
}

// A concurrent build that fails leaves its index behind, invalid, and `create index if not exists` finds it by its name and does
// nothing: the migration drops one that does not hold before it builds.
func TestTheCoarseIndexMigrationReplacesAnInvalidIndex(t *testing.T) {
	replacesAnInvalidIndex(t, coarseKeyIndex, coarseKeyOn)
}

// The index of a finding's aliases is built by the same migration, in the same way, and left as a failed build leaves it.
func TestTheAliasIndexMigrationReplacesAnInvalidIndex(t *testing.T) {
	replacesAnInvalidIndex(t, aliasIndex, aliasOn)
}

// replayMigration14 makes the database one that migration 14 has not run on, and migrates it: goose refuses a version that is
// missing below the one the database is at, so the migrations above 14 are rolled back first, as an operator who rolled back
// would, and migrate then runs 14 and each after it again. Rolling back 14 itself would drop the index the test is about.
func replayMigration14(t *testing.T, d *dbtest.DB, owner *pgx.Conn) (string, error) {
	t.Helper()
	if err := store.MigrateDown(context.Background(), d.OwnerConfig, 14, io.Discard); err != nil {
		t.Fatalf("rolling back to 14: %v", err)
	}
	if _, err := owner.Exec(context.Background(), "delete from goose_db_version where version_id = 14"); err != nil {
		t.Fatal(err)
	}
	return migrateAs(t, d.OwnerConfig, "default")
}

// replacesAnInvalidIndex fails the build of the index of a name, as a unique build does over three findings of one key, two of
// them merged into the third, and then runs migration 14 again.
func replacesAnInvalidIndex(t *testing.T, name, on string) {
	t.Helper()
	d := dbtest.New(t)
	ctx := context.Background()
	org := d.Store(t).Org()
	owner := d.Connect(t, d.OwnerConfig)
	built, valid, unique, found := theIndex(t, owner, name)
	if !found || !valid || unique {
		t.Fatalf("the migrated database holds the index (%v) valid %v and unique %v, want it, valid and not unique", found, valid, unique)
	}

	project := uuid.New()
	err := bound(t, owner, org, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `insert into projects (id, org_id, slug, name) values ($1, $2, 'example', 'Example')`, project, org); err != nil {
			return err
		}
		for number := 1; number <= 3; number++ {
			if _, err := tx.Exec(ctx, `insert into findings (org_id, project_id, number, fingerprint, profile, file, category, function, first_run, last_run, first_seen_at, last_seen_at)
				values ($1, $2, $3, $4, 'security', 'src/main.go', 'injection', 'handle', 1, 1, now(), now())`,
				org, project, number, fmt.Sprintf("fingerprint-%d", number)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `update findings set merged_into = (select id from findings where number = 3), merged_at = now() where number < 3`)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	// A unique build refuses the two findings of a key, or the two merged into one: it fails midway and leaves the index invalid.
	if _, err := owner.Exec(ctx, "drop index "+name); err != nil {
		t.Fatal(err)
	}
	_, err = owner.Exec(ctx, "create unique index concurrently "+name+" on "+on)
	if code, _ := violationOf(err); code != uniqueViolation {
		t.Fatalf("the unique build ended with %v, want it refused for the findings of a key", err)
	}
	if _, valid, _, found := theIndex(t, owner, name); !found || valid {
		t.Fatalf("after the failed build the index is there (%v) and valid (%v), want it there and invalid", found, valid)
	}

	out, err := replayMigration14(t, d, owner)
	if err != nil {
		t.Fatalf("migrating again: %v", err)
	}

	if !strings.HasPrefix(out, "migrated the database from 13 to 18;") {
		t.Errorf("migrate said %q, want it to run migration 14 again, and the ones after it", out)
	}
	rebuilt, valid, unique, found := theIndex(t, owner, name)
	if !found || !valid || unique {
		t.Fatalf("after the migration the index is there (%v), valid %v and unique %v, want it, valid and not unique", found, valid, unique)
	}
	if rebuilt == built {
		t.Errorf("the index is the one that failed, want one that was built again")
	}

	// A migration that finds the index holding keeps it: nothing is built again.
	if _, err := replayMigration14(t, d, owner); err != nil {
		t.Fatalf("migrating a third time: %v", err)
	}
	if kept, valid, _, found := theIndex(t, owner, name); !found || !valid || kept != rebuilt {
		t.Errorf("the index that held is %d, valid %v and found %v, want %d kept as it was", kept, valid, found, rebuilt)
	}
}

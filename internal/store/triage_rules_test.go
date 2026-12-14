package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const notNullViolation = "23502"

func TestTheOrganizationsExpiriesHoldTheirChecks(t *testing.T) {
	f := newCIFixture(t)
	insert := func(columns, values string, args ...any) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `insert into org_settings (org_id, `+columns+`) values ($1, `+values+`)`, append([]any{f.org}, args...)...)
			return err
		}
	}
	for _, tc := range []struct {
		name      string
		statement func(tx pgx.Tx) error
		code      string
		violated  string
	}{
		{"no day for a not exploitable judgement", insert("not_exploitable_days", "$2", 0), checkViolation, "org_settings_not_exploitable_days_check"},
		{"3,651 days for a not exploitable judgement", insert("not_exploitable_days", "$2", 3651), checkViolation, "org_settings_not_exploitable_days_check"},
		{"no day for a suppression", insert("suppression_days", "$2", 0), checkViolation, "org_settings_suppression_days_check"},
		{"3,651 days for a suppression", insert("suppression_days", "$2", 3651), checkViolation, "org_settings_suppression_days_check"},
		{"a person who is none", insert("updated_by", "$2", uuid.New()), foreignKeyViolation, "org_settings_updated_by_fkey"},
		{"a second row for the organization", func(tx pgx.Tx) error {
			if err := insert("not_exploitable_days", "$2", 10)(tx); err != nil {
				return err
			}
			return insert("not_exploitable_days", "$2", 20)(tx)
		}, uniqueViolation, "org_settings_pkey"},
		{"an organization that is none", func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `insert into org_settings (org_id) values ($1)`, uuid.New())
			return err
		}, "42501", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, tc.statement)

			if code, constraint := violationOf(err); code != tc.code || constraint != tc.violated {
				t.Errorf("the statement ended with %v (%s, %s), want %s on %s", err, code, constraint, tc.code, tc.violated)
			}
		})
	}

	t.Run("the bounds and the defaults, written by the app's role", func(t *testing.T) {
		var days [4]int
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			ctx := context.Background()
			if _, err := tx.Exec(ctx, `insert into org_settings (org_id, updated_by, updated_at) values ($1, $2, now())`, f.org, f.person); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `select not_exploitable_days, suppression_days from org_settings`).Scan(&days[0], &days[1]); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update org_settings set not_exploitable_days = 1, suppression_days = 3650, updated_at = now()`); err != nil {
				return err
			}
			return tx.QueryRow(ctx, `select not_exploitable_days, suppression_days from org_settings`).Scan(&days[2], &days[3])
		})
		if err != nil {
			t.Fatalf("the app's role was refused: %v", err)
		}
		if days != [4]int{180, 180, 1, 3650} {
			t.Errorf("the row holds %v, want the defaults 180 and 180, then 1 and 3650", days)
		}
	})
}

func TestAProjectsRuleToResolveHoldsItsChecks(t *testing.T) {
	f := newCIFixture(t)
	insert := func(project uuid.UUID, runs int, by any) func(tx pgx.Tx) error {
		return func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(),
				`insert into lifecycle_rules (org_id, project_id, resolve_after_runs, updated_by) values ($1, $2, $3, $4)`, f.org, project, runs, by)
			return err
		}
	}
	for _, tc := range []struct {
		name      string
		statement func(tx pgx.Tx) error
		code      string
		violated  string
	}{
		{"one run", insert(f.project, 1, f.person), checkViolation, "lifecycle_rules_resolve_after_runs_check"},
		{"21 runs", insert(f.project, 21, f.person), checkViolation, "lifecycle_rules_resolve_after_runs_check"},
		{"a project that is none", insert(uuid.New(), 3, f.person), foreignKeyViolation, "lifecycle_rules_project_id_fkey"},
		{"a person that is none", insert(f.project, 3, uuid.New()), foreignKeyViolation, "lifecycle_rules_updated_by_fkey"},
		{"no person", insert(f.project, 3, nil), notNullViolation, ""},
		{"a second rule for the project", func(tx pgx.Tx) error {
			if err := insert(f.project, 3, f.person)(tx); err != nil {
				return err
			}
			return insert(f.project, 4, f.person)(tx)
		}, uniqueViolation, "lifecycle_rules_project_id_key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := bound(t, f.app, f.org, tc.statement)

			code, constraint := violationOf(err)
			if code != tc.code || (tc.violated != "" && constraint != tc.violated) {
				t.Errorf("the statement ended with %v (%s, %s), want %s on %s", err, code, constraint, tc.code, tc.violated)
			}
		})
	}

	t.Run("2 and 20 runs, set, changed and removed by the app's role", func(t *testing.T) {
		var changed time.Time
		err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
			ctx := context.Background()
			if err := insert(f.project, 2, f.person)(tx); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `update lifecycle_rules set resolve_after_runs = 20, updated_at = now()`); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `select updated_at from lifecycle_rules`).Scan(&changed); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `delete from lifecycle_rules`)
			return err
		})
		if err != nil {
			t.Fatalf("the app's role was refused: %v", err)
		}
		if changed.IsZero() {
			t.Error("the rule kept no time of its change")
		}
	})
}

// suppressionOf is the suppression columns finding_state holds for a finding.
type suppressionOf struct {
	id      *uuid.UUID
	value   string
	expires *time.Time
	trigger *string
}

func TestTheFindingStateViewReadsTheCurrentSuppression(t *testing.T) {
	f := newProposalFixture(t)
	ctx := context.Background()
	finding := f.findings[0]
	occurrence := uuid.New()
	err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into occurrences (id, org_id, run_id, finding_id, list, position) values ($1, $2, $3, $4, 'kept', 0)`,
			occurrence, f.org, f.run, finding)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	})
	if err != nil {
		t.Fatal(err)
	}
	decide := func(tx pgx.Tx, axis, value string, expires *time.Time, trigger *string, supersedes *uuid.UUID) (id uuid.UUID, err error) {
		err = tx.QueryRow(ctx, `insert into decisions (org_id, finding_id, axis, value, decider_type, decider_id, expires_at, trigger, supersedes)
			values ($1, $2, $3, $4, 'person', $5, $6, $7::jsonb, $8) returning id`,
			f.org, finding, axis, value, f.person, expires, trigger, supersedes).Scan(&id)
		return id, err
	}
	read := func(tx pgx.Tx) (got suppressionOf) {
		t.Helper()
		err := tx.QueryRow(ctx, `select suppression_id, suppression_value, suppression_expires_at, suppression_trigger::text from finding_state where id = $1`,
			finding).Scan(&got.id, &got.value, &got.expires, &got.trigger)
		if err != nil {
			t.Fatalf("reading the view: %v", err)
		}
		return got
	}
	expires := time.Now().UTC().Add(10 * 24 * time.Hour).Truncate(time.Microsecond)
	// The text jsonb prints it as: the key sorted, a space after the colon.
	trigger := `{"recheck": "row"}`

	err = bound(t, f.app, f.org, func(tx pgx.Tx) error {
		if got := read(tx); got.id != nil || got.value != "none" || got.expires != nil || got.trigger != nil {
			t.Errorf("a finding no one suppressed reads %+v, want none, with no decision, no expiry and no trigger", got)
		}

		if _, err := decide(tx, "judgement", "not-exploitable", &expires, nil, nil); err != nil {
			return err
		}
		if _, err := decide(tx, "lifecycle", "resolved", nil, nil, nil); err != nil {
			return err
		}
		if got := read(tx); got.id != nil || got.value != "none" {
			t.Errorf("a finding judged and resolved reads %+v, want no suppression: another axis is no suppression", got)
		}

		suppressed, err := decide(tx, "suppression", "suppressed", &expires, &trigger, nil)
		if err != nil {
			return err
		}
		got := read(tx)
		if got.id == nil || *got.id != suppressed || got.value != "suppressed" || got.expires == nil || !got.expires.Equal(expires) ||
			got.trigger == nil || *got.trigger != trigger {
			t.Errorf("a suppressed finding reads %+v, want the decision %s, suppressed until %s, with the trigger %s", got, suppressed, expires, trigger)
		}

		lifted, err := decide(tx, "suppression", "none", nil, nil, &suppressed)
		if err != nil {
			return err
		}
		if got := read(tx); got.id == nil || *got.id != lifted || got.value != "none" || got.expires != nil || got.trigger != nil {
			t.Errorf("a finding whose suppression was lifted reads %+v, want the decision %s, none", got, lifted)
		}

		var judgement, lifecycle string
		if err := tx.QueryRow(ctx, `select judgement, lifecycle from finding_state where id = $1`, finding).Scan(&judgement, &lifecycle); err != nil {
			return err
		}
		if judgement != "not-exploitable" || lifecycle != "resolved" {
			t.Errorf("the view reads %s and %s, want the judgement and the lifecycle it always read", judgement, lifecycle)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEffectiveSuppressionExpiresAtItsTime(t *testing.T) {
	f := newCIFixture(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	for _, tc := range []struct {
		name    string
		value   *string
		expires *time.Time
		want    string
	}{
		{"a suppression that holds", ptr("suppressed"), &future, "suppressed"},
		{"a suppression that has expired", ptr("suppressed"), &past, "none"},
		{"a suppression that expires now", ptr("suppressed"), &now, "none"},
		{"a suppression that never expires", ptr("suppressed"), nil, "suppressed"},
		{"a suppression lifted", ptr("none"), nil, "none"},
		{"a finding no one suppressed", nil, nil, "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got string
			err := bound(t, f.app, f.org, func(tx pgx.Tx) error {
				return tx.QueryRow(context.Background(), `select effective_suppression($1, $2, $3)`, tc.value, tc.expires, now).Scan(&got)
			})
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Errorf("effective_suppression is %q, want %q", got, tc.want)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

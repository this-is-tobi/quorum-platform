package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/store/migrations"
)

// migrateWait is how long Migrate waits for a database that does not answer: an
// init container starts with the cluster's database, and the cluster may be
// creating it. It is a variable so that a test need not wait five minutes.
var migrateWait = 5 * time.Minute

const (
	migrateRetry = time.Second
	// organizationLock is the advisory lock two migrators hold in turn to write the
	// organization: the bytes of "quorum".
	organizationLock = 0x71756f72756d
)

// migrator is one run of the migrations: a connection that checks the role and
// writes the organization, and goose, which holds a lock of its own on the database
// for as long as it migrates, so that two pods never migrate at once.
type migrator struct {
	conn     *pgx.Conn
	provider *goose.Provider
}

func newMigrator(ctx context.Context, cfg config.Database) (*migrator, error) {
	cc, err := ConnConfig(cfg)
	if err != nil {
		return nil, err
	}
	conn, err := connectWithWait(ctx, cc)
	if err != nil {
		return nil, err
	}
	if err := checkMigrator(ctx, conn); err != nil {
		_ = conn.Close(ctx)
		return nil, err
	}
	// The lock is retried every second for five minutes, goose's default being every five seconds.
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockTimeout(1, 300))
	if err != nil {
		_ = conn.Close(ctx)
		return nil, err
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, stdlib.OpenDB(*cc), migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		_ = conn.Close(ctx)
		return nil, err
	}
	return &migrator{conn: conn, provider: provider}, nil
}

func (m *migrator) close(ctx context.Context) {
	_ = m.provider.Close()
	_ = m.conn.Close(ctx)
}

// connectWithWait connects, and while the database is not there to be reached,
// tries again every second, up to migrateWait.
func connectWithWait(ctx context.Context, cc *pgx.ConnConfig) (*pgx.Conn, error) {
	deadline := time.Now().Add(migrateWait)
	for {
		conn, err := pgx.ConnectConfig(ctx, cc)
		if err == nil {
			return conn, nil
		}
		// A server that is starting, shutting down or recovering is class 57 and passes.
		// One that answers otherwise, with a wrong password or no such database, is
		// there and has said no: waiting would not change it.
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && !strings.HasPrefix(pgErr.Code, "57") {
			return nil, fmt.Errorf("the database refused the migrator: %w", err)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return nil, fmt.Errorf("the database at %s:%d did not answer for %s: check database.* in the chart's values",
				cc.Host, cc.Port, humanDuration(migrateWait))
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("waiting for the database at %s:%d: %w", cc.Host, cc.Port, ctx.Err())
		case <-time.After(min(migrateRetry, remaining)):
		}
	}
}

// humanDuration writes 5m, not 5m0s.
func humanDuration(d time.Duration) string {
	s := d.String()
	if strings.HasSuffix(s, "m0s") {
		s = s[:len(s)-2]
	}
	if strings.HasSuffix(s, "h0m") {
		s = s[:len(s)-2]
	}
	return s
}

// checkMigrator refuses what a migration cannot do: grant to an app role that
// does not exist, or create in a schema the connected role may not create in,
// as the app's role may not.
func checkMigrator(ctx context.Context, conn *pgx.Conn) error {
	var exists, mayCreate bool
	var role string
	err := conn.QueryRow(ctx,
		"select exists (select 1 from pg_roles where rolname = $1), has_schema_privilege(current_user, 'public', 'create'), current_user",
		appRole).Scan(&exists, &mayCreate, &role)
	if err != nil {
		return fmt.Errorf("the database did not answer the migrator's checks: %w", err)
	}
	if !exists {
		return fmt.Errorf("the role %s does not exist yet: create it (the chart's CloudNativePG values do), then the migration runs again", appRole)
	}
	if !mayCreate {
		return fmt.Errorf("the role %s cannot create in the schema public: run migrate as the database's owner (the chart's database.owner)", role)
	}
	return nil
}

// Migrate brings the database's schema to this binary's, as the owner, and
// writes the organization and the deployment row when there are none, renaming the
// organization to organization when that changed. Two Migrates at once, as two pods
// start, migrate once. It says what it did on out.
func Migrate(ctx context.Context, cfg config.Database, organization string, out io.Writer) error {
	m, err := newMigrator(ctx, cfg)
	if err != nil {
		return err
	}
	defer m.close(ctx)

	from, err := schemaVersion(ctx, m.conn)
	if err != nil {
		return fmt.Errorf("reading the database's version: %w", err)
	}
	if _, err := m.provider.Up(ctx); err != nil {
		return fmt.Errorf("migrating the database: %w", err)
	}
	to, err := schemaVersion(ctx, m.conn)
	if err != nil {
		return fmt.Errorf("reading the database's version: %w", err)
	}
	renamedFrom, err := writeOrganization(ctx, m.conn, organization)
	if err != nil {
		return fmt.Errorf("writing the organization: %w", err)
	}

	if from == to {
		_, _ = fmt.Fprintf(out, "the database is already at %d; organization %s", to, organization)
	} else {
		_, _ = fmt.Fprintf(out, "migrated the database from %d to %d; organization %s", from, to, organization)
	}
	if renamedFrom != "" {
		_, _ = fmt.Fprintf(out, " (renamed from %s)", renamedFrom)
	}
	_, _ = fmt.Fprintln(out)
	return nil
}

// MigrateDown rolls the schema back to version, by hand: a rollback of the
// platform does not roll the schema back with it, and a schema newer than the
// binary's is refused by /readyz until one of the two is moved.
func MigrateDown(ctx context.Context, cfg config.Database, version int64, out io.Writer) error {
	m, err := newMigrator(ctx, cfg)
	if err != nil {
		return err
	}
	defer m.close(ctx)

	from, err := schemaVersion(ctx, m.conn)
	if err != nil {
		return fmt.Errorf("reading the database's version: %w", err)
	}
	switch {
	case version < 0 || version > from:
		return fmt.Errorf("down-to %d is above the database's version %d: name a version from 0 to %d", version, from, from)
	case version == from:
		_, _ = fmt.Fprintf(out, "the database is already at %d\n", from)
		return nil
	}
	if _, err := m.provider.DownTo(ctx, version); err != nil {
		return fmt.Errorf("rolling the database back: %w", err)
	}
	_, _ = fmt.Fprintf(out, "migrated the database down from %d to %d\n", from, version)
	return nil
}

// writeOrganization makes the organization and the deployment row, once, and
// renames the organization when its name changed, which it returns the old one
// of. Forced row-level security binds the owner as it binds everyone, so the
// organization is bound in the transaction that writes it.
func writeOrganization(ctx context.Context, conn *pgx.Conn, name string) (renamedFrom string, err error) {
	tx, err := conn.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Two migrators that both find no organization would both write one.
	if _, err := tx.Exec(ctx, "select pg_advisory_xact_lock($1)", int64(organizationLock)); err != nil {
		return "", err
	}

	q := db.New(tx)
	org, err := q.DeploymentOrganization(ctx)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		org = uuid.New()
		if err := bindOrganization(ctx, tx, org); err != nil {
			return "", err
		}
		if err := q.CreateOrganization(ctx, db.CreateOrganizationParams{ID: org, Name: name}); err != nil {
			return "", err
		}
		if err := q.CreateDeployment(ctx, org); err != nil {
			return "", err
		}
	case err != nil:
		return "", err
	default:
		if err := bindOrganization(ctx, tx, org); err != nil {
			return "", err
		}
		current, err := q.GetOrganization(ctx)
		if err != nil {
			return "", err
		}
		if current.Name != name {
			if err := q.RenameOrganization(ctx, name); err != nil {
				return "", err
			}
			renamedFrom = current.Name
		}
	}
	return renamedFrom, tx.Commit(ctx)
}

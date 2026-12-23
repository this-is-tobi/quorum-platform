package store

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/this-is-tobi/quorum-platform/internal/config"
)

// The tests live in package store_test, which the test database's helpers import
// the store into, so what they need of the store's insides is named here.

// OpenOneConnection opens a store whose pool holds one connection: every
// transaction it runs is run on the same one.
func OpenOneConnection(ctx context.Context, cfg config.Database) (*Store, error) {
	return open(ctx, cfg, func(c *pgxpool.Config) { c.MaxConns = 1 })
}

// MaxConns is the most connections the store's pool holds.
func MaxConns(s *Store) int32 { return s.pool.Config().MaxConns }

// WithoutOrganization runs fn in a transaction that binds no organization, which
// is what a query outside WithOrg would be, and rolls it back.
func WithoutOrganization(ctx context.Context, s *Store, fn func(pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx)
}

// SetMigrateWait changes how long Migrate waits for the database, and returns what
// puts it back.
func SetMigrateWait(wait time.Duration) (restore func()) {
	old := migrateWait
	migrateWait = wait
	return func() { migrateWait = old }
}

// SetAppRole changes the role Migrate grants to, and returns what puts it back.
func SetAppRole(name string) (restore func()) {
	old := appRole
	appRole = name
	return func() { appRole = old }
}

// NoAnswer says whether an error is one of a database that is not there yet.
var NoAnswer = noAnswer

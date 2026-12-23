// Package store is the platform's one door to PostgreSQL. Every table forces
// row-level security and the role the server connects as owns none of them, so a
// query that names no organization reads nothing; the store opens each
// transaction with the deployment's organization bound, and the pool that holds
// the connections is not exported, so no query runs outside that door.
package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/this-is-tobi/quorum-platform/internal/config"
	"github.com/this-is-tobi/quorum-platform/internal/store/db"
	"github.com/this-is-tobi/quorum-platform/internal/store/migrations"
)

// wantedVersion is the schema version of the newest migration this binary holds,
// the one a database must be at for the binary to serve it.
var wantedVersion = sync.OnceValue(func() int64 {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		return 0
	}
	var newest int64
	for _, entry := range entries {
		number, _, _ := strings.Cut(entry.Name(), "_")
		if version, err := strconv.ParseInt(number, 10, 64); err == nil && version > newest {
			newest = version
		}
	}
	return newest
})

const (
	// databaseVariable is the setting a refusal about the connection names.
	databaseVariable = "QUORUM_PLATFORM_DATABASE_URL"
	connectTimeout   = 10 * time.Second
	// maxConns is the most connections a server holds to the database.
	maxConns = 16
)

// ErrNoRows is what a query of one row answers when there is none, so that a caller
// tells "none" from a failure without importing the driver: only this package does.
var ErrNoRows = pgx.ErrNoRows

// ErrNoAnswer is a database that is not there to be reached, or not yet: it may come, where one that answered and refused the
// platform would refuse it again.
var ErrNoAnswer = errors.New("the database did not answer")

// noAnswer says whether err is one of a database that is not there yet. A server that is starting, shutting down or recovering is
// class 57 and passes. One that answers otherwise, with a wrong password or no such database, is there and has said no.
func noAnswer(err error) bool {
	var refused *pgconn.PgError
	return !errors.As(err, &refused) || strings.HasPrefix(refused.Code, "57")
}

// uniqueViolation is the code PostgreSQL gives a row that repeats the key of a unique constraint.
const uniqueViolation = "23505"

// IsUniqueViolation says whether err is the database refusing a row for repeating the key of the unique constraint
// named, so that a caller tells a repeat from a failure without importing the driver: only this package does.
func IsUniqueViolation(err error, constraint string) bool {
	var refused *pgconn.PgError
	return errors.As(err, &refused) && refused.Code == uniqueViolation && refused.ConstraintName == constraint
}

// Precision is how finely PostgreSQL keeps a time: to the microsecond.
const Precision = time.Microsecond

// Timestamp is t as the database keeps it, truncated to the microsecond and with no
// monotonic reading. A time the platform writes is taken through it at its source:
// Go's clock counts nanoseconds on Linux, and pgx drops what PostgreSQL cannot keep,
// so a time written whole reads back as another, and the time the code holds and the
// one the database holds differ. Taken at this precision, they are the same.
func Timestamp(t time.Time) time.Time { return t.Truncate(Precision) }

// appRole is the role the server connects as, which the chart's database and
// Compose's create before the platform ever runs, and which the migrations grant
// to. It is a variable so that a test can ask for one that does not exist.
var appRole = "quorum_platform_app"

// Store is a pool of connections that run every transaction for one organization.
type Store struct {
	pool *pgxpool.Pool
	org  uuid.UUID
	// verifiesTLS says whether the connection checks the server's certificate, which
	// the settings decide and the server cannot tell from the other end.
	verifiesTLS bool
}

// ConnConfig is how cfg reaches PostgreSQL: the URL, or libpq's PG* variables
// when it is empty, and the password read from its file, never from the
// environment. A trailing line break in the file is not part of the password.
func ConnConfig(cfg config.Database) (*pgx.ConnConfig, error) {
	pool, err := poolConfig(cfg)
	if err != nil {
		return nil, err
	}
	return pool.ConnConfig, nil
}

func poolConfig(cfg config.Database) (*pgxpool.Config, error) {
	pc, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		// pgx hides a password it parsed, and the settings refuse one in the URL.
		return nil, fmt.Errorf("%s is no connection pgx can read: %w", databaseVariable, err)
	}
	if cfg.PasswordFile != "" {
		password, err := os.ReadFile(cfg.PasswordFile)
		if err != nil {
			return nil, fmt.Errorf("QUORUM_PLATFORM_DATABASE_PASSWORD_FILE: %w", err)
		}
		pc.ConnConfig.Password = strings.TrimRight(string(password), "\r\n")
	}
	if pc.ConnConfig.ConnectTimeout == 0 {
		pc.ConnConfig.ConnectTimeout = connectTimeout
	}
	// The pool is bounded by the platform, not by the machine's processors as pgx's
	// default is, so that two servers and the migrator fit in a database's connections
	// and a burst of slow requests waits for a connection rather than taking more. An
	// operator who knows better names pool_max_conns in the connection.
	if !strings.Contains(cfg.URL, "pool_max_conns") {
		pc.MaxConns = maxConns
	}
	if pc.ConnConfig.RuntimeParams["application_name"] == "" {
		pc.ConnConfig.RuntimeParams["application_name"] = "quorum-platform"
	}
	return pc, nil
}

// Open connects to the database and reads the organization it serves, the one the
// migration wrote, so that every transaction binds it. It refuses a database
// nobody migrated, in words that name the fix, and tries once: a database that does
// not answer is ErrNoAnswer, which a caller may try again.
func Open(ctx context.Context, cfg config.Database) (*Store, error) {
	return open(ctx, cfg, nil)
}

func open(ctx context.Context, cfg config.Database, tune func(*pgxpool.Config)) (*Store, error) {
	pc, err := poolConfig(cfg)
	if err != nil {
		return nil, err
	}
	// The spans name the statement and never its arguments, which may be a person's:
	// otelpgx records them only when asked to.
	pc.ConnConfig.Tracer = otelpgx.NewTracer()
	if tune != nil {
		tune(pc)
	}
	tlsConfig := pc.ConnConfig.TLSConfig
	pool, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("the database pool: %w", err)
	}
	s := &Store{pool: pool, verifiesTLS: tlsConfig != nil && (!tlsConfig.InsecureSkipVerify || tlsConfig.VerifyPeerCertificate != nil)}

	s.org, err = db.New(pool).DeploymentOrganization(ctx)
	var pgErr *pgconn.PgError
	switch {
	case err == nil:
		return s, nil
	case errors.Is(err, pgx.ErrNoRows):
		err = errors.New("the database names no organization yet: run quorum-platform migrate as the database's owner, then serve")
	case errors.As(err, &pgErr) && pgErr.Code == "42P01":
		err = errors.New("the database holds no schema yet: run quorum-platform migrate as the database's owner, then serve")
	case noAnswer(err):
		err = fmt.Errorf("%w (%w): check %s and the PG* variables", ErrNoAnswer, err, databaseVariable)
	default:
		err = fmt.Errorf("the database refused the platform (%w): check %s, the password file and that the role is the app's", err, databaseVariable)
	}
	pool.Close()
	return nil, err
}

// Close ends the connections. The store is not used afterwards.
func (s *Store) Close() { s.pool.Close() }

// Org is the organization this deployment serves, read from the deployment's row
// when the store was opened.
func (s *Store) Org() uuid.UUID { return s.org }

// WithOrg runs fn in a transaction bound to the deployment's organization, and
// commits it when fn returns nil; any error, or a panic, rolls it back. It is the
// one way to write. It reads what is committed, whatever the database's own default:
// an act that waited for another at the end of the audit trail then sees its entry.
func (s *Store) WithOrg(ctx context.Context, fn func(*db.Queries) error) error {
	return s.within(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, fn)
}

// WithOrgRead is WithOrg in a read-only transaction: whatever fn tries to write
// is refused by the database.
func (s *Store) WithOrgRead(ctx context.Context, fn func(*db.Queries) error) error {
	return s.within(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly}, fn)
}

// WithOrgSnapshot is WithOrgRead over one snapshot of the database: every read of fn sees the rows the first
// one saw, whatever is committed meanwhile, so that numbers read apart add up as numbers read at once. The
// summary reads through it; the views that read one answer at a time keep to WithOrgRead.
func (s *Store) WithOrgSnapshot(ctx context.Context, fn func(*db.Queries) error) error {
	return s.within(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, fn)
}

func (s *Store) within(ctx context.Context, options pgx.TxOptions, fn func(*db.Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, options)
	if err != nil {
		return err
	}
	// After a commit this does nothing; after a panic or an error it ends the transaction.
	defer func() { _ = tx.Rollback(ctx) }()
	if err := bindOrganization(ctx, tx, s.org); err != nil {
		return err
	}
	if err := fn(db.New(tx)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// bindOrganization makes org the organization of the transaction, for that
// transaction alone: is_local is true, so the binding ends with it and the next
// transaction on the same connection starts with none.
func bindOrganization(ctx context.Context, tx pgx.Tx, org uuid.UUID) error {
	_, err := tx.Exec(ctx, "select set_config('app.org', $1, true)", org.String())
	return err
}

// CheckRole refuses a connection that row-level security does not bind: a role
// that owns a table of the schema, that has BYPASSRLS or that is a superuser, or
// that is a member of one that does, since SET ROLE makes it that role whatever
// it inherits (NOINHERIT, or a membership granted WITH INHERIT FALSE, withholds
// the rights and not the membership). The platform would serve with its policies
// in place and none of them applied. The refusal is a setting's problem, which
// serve prints with its fix and exits 2 on.
func (s *Store) CheckRole(ctx context.Context) error {
	var role string
	var superuser, bypass, owns, becomesOwner, becomesUnbound bool
	// pg_has_role's 'member' counts the role itself and every role it is a member of,
	// by any path and inheriting or not.
	err := s.pool.QueryRow(ctx, `
		select r.rolname, r.rolsuper, r.rolbypassrls,
		       exists (
		         select 1 from pg_class c
		         where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p')
		           and c.relowner = r.oid
		       ),
		       exists (
		         select 1 from pg_class c
		         where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p')
		           and pg_has_role(r.oid, c.relowner, 'member')
		       ),
		       exists (
		         select 1 from pg_roles o
		         where pg_has_role(r.oid, o.oid, 'member') and (o.rolsuper or o.rolbypassrls)
		       )
		from pg_roles r where r.rolname = current_user`).Scan(&role, &superuser, &bypass, &owns, &becomesOwner, &becomesUnbound)
	if err != nil {
		return fmt.Errorf("the database did not answer the check of its role (%w): check %s", err, databaseVariable)
	}
	refuse := func(why, fix string) error {
		return config.Problem{
			Variable: databaseVariable,
			What:     fmt.Sprintf("the platform connects as %s, which %s, so row-level security does not bind it", role, why),
			Fix:      fix,
		}
	}
	const fixRole = "serve with a role that is no superuser and has no BYPASSRLS (the chart's database.app)"
	switch {
	case superuser:
		return refuse("is a superuser", fixRole)
	case bypass:
		return refuse("has BYPASSRLS", fixRole)
	case owns:
		return refuse("owns its tables", "serve with a role that owns none (the chart's database.app)")
	case becomesOwner:
		return refuse("can become a role that owns its tables", "serve with a role that is a member of none that owns them (the chart's database.app)")
	case becomesUnbound:
		return refuse("can become a superuser or a role with BYPASSRLS",
			"serve with a role that is a member of none that is a superuser or has BYPASSRLS (the chart's database.app)")
	}
	return nil
}

// querier is what the version query needs, a pool or a connection.
type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// schemaVersion is the newest migration goose has applied, 0 for a database it has
// never touched. A version a later migration took back is not counted, whether
// goose recorded it by deleting its row or by writing one that is not applied.
func schemaVersion(ctx context.Context, q querier) (int64, error) {
	var version int64
	err := q.QueryRow(ctx, `
		select coalesce(max(version_id), 0) from (
		  select distinct on (version_id) version_id, is_applied
		  from goose_db_version order by version_id, id desc
		) latest where is_applied`).Scan(&version)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "42P01" {
		return 0, nil
	}
	return version, err
}

// SchemaState is the schema version the database is at, read from goose's version
// table, and the one this binary was built for.
func (s *Store) SchemaState(ctx context.Context) (current, wanted int64, err error) {
	current, err = schemaVersion(ctx, s.pool)
	return current, wantedVersion(), err
}

// readyTimeout bounds how long a readiness check waits for the database, so that a
// database that has gone quiet is reported, not waited for.
const readyTimeout = 3 * time.Second

// Ready says whether the database is fit to serve, and when it is not, why in the
// words /readyz shows after "not ready: ": it does not answer, or its schema is
// not the binary's. A schema newer than the binary's means the platform was rolled
// back; it is refused so that a rollback never serves a schema it does not know.
//
// Those words are for whoever reads /readyz, and name no cause beyond the kind. When
// a look fails, cause is what the database said, for the log: an unreachable host, a
// timeout and a grant that was revoked read alike on /readyz and differently there.
// It names the host, the user and the database, as pgx does, and never a password.
func (s *Store) Ready(ctx context.Context) (ready bool, reason string, cause error) {
	ctx, cancel := context.WithTimeout(ctx, readyTimeout)
	defer cancel()
	current, wanted, err := s.SchemaState(ctx)
	switch {
	case err != nil:
		return false, "the database did not answer", err
	case current > wanted:
		return false, fmt.Sprintf("the database's schema %04d is newer than this binary's %04d: roll the platform forward", current, wanted), nil
	case current < wanted:
		return false, fmt.Sprintf("the database's schema %04d is older than this binary's %04d: run quorum-platform migrate", current, wanted), nil
	}
	return true, "", nil
}

// TLS says whether the connection to the database is encrypted, and whether the platform checked who it spoke to.
type TLS string

// The states of a connection to the database.
const (
	// TLSVerified is a connection that is encrypted and checks the server's certificate.
	TLSVerified TLS = "verified"
	// TLSUnverified is a connection that is encrypted and does not check it.
	TLSUnverified TLS = "unverified"
	// TLSNone is a connection that is not encrypted.
	TLSNone TLS = "none"
)

// DatabaseFacts is what the platform found of the database it is connected to: what the platform page and the start
// log say of it.
type DatabaseFacts struct {
	// Version is the server's, such as 16.4.
	Version string
	// Tables is how many tables hold their rows under forced row-level security.
	Tables int
	// Role is who the platform connects as.
	Role string
	// OwnsNone says that the role owns no table and has neither BYPASSRLS nor a superuser's rights, so that the
	// policies bind it.
	OwnsNone bool
	// TLS is how the connection is secured.
	TLS TLS
}

// DatabaseFacts reads how the platform is connected: the server, how many tables hold their rows under forced
// row-level security, who it connects as, whether that role is one the policies bind, and whether the connection
// is encrypted. CheckRole refuses a role they do not bind before the platform serves, so the page states what
// that found true, read again.
func (s *Store) DatabaseFacts(ctx context.Context) (DatabaseFacts, error) {
	var facts DatabaseFacts
	var encrypted bool
	err := s.pool.QueryRow(ctx, `
		select current_setting('server_version'), r.rolname,
		       (select count(*) from pg_class c
		         where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p') and c.relforcerowsecurity),
		       not r.rolsuper and not r.rolbypassrls and not exists (
		         select 1 from pg_class c
		         where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p') and c.relowner = r.oid),
		       coalesce((select ssl from pg_stat_ssl where pid = pg_backend_pid()), false)
		from pg_roles r where r.rolname = current_user`).Scan(&facts.Version, &facts.Role, &facts.Tables, &facts.OwnsNone, &encrypted)
	if err != nil {
		return DatabaseFacts{}, err
	}
	switch {
	case encrypted && s.verifiesTLS:
		facts.TLS = TLSVerified
	case encrypted:
		facts.TLS = TLSUnverified
	default:
		facts.TLS = TLSNone
	}
	facts.Version, _, _ = strings.Cut(facts.Version, " ")
	return facts, nil
}

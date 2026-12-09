// Package store provides SQLite-backed persistence for the issue tracker.
//
// This file defines the API contract shared by the data layer and the web
// layer.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	_ "modernc.org/sqlite"

	"github.com/podhmo/go-classic-mpa-sample/database/legacyschema"
)

// ErrNotFound is returned when a requested row does not exist.
var ErrNotFound = errors.New("store: not found")

// ErrVersionConflict reports a conditional update whose expected version
// no longer matches the stored row.
var ErrVersionConflict = errors.New("store: version conflict")

// Store wraps the SQLite database handle.
type Store struct {
	db *sql.DB
}

// sqliteMemoryDSN reports whether the SQLite URI selects an in-memory
// database. Checking the parsed query avoids mistaking a filename such as
// archive-mode=memory.db for the mode=memory parameter.
func sqliteMemoryDSN(dsn string) bool {
	if strings.HasPrefix(dsn, "file::memory:") {
		return true
	}
	_, query, ok := strings.Cut(dsn, "?")
	if !ok {
		return false
	}
	// SQLite ignores a URI fragment; do not let it become part of the final
	// query parameter when mirroring that parsing here.
	query, _, _ = strings.Cut(query, "#")
	values, err := url.ParseQuery(query)
	if err != nil {
		return false
	}
	// SQLite applies repeated URI parameters in order, so the last mode wins.
	modes := values["mode"]
	return len(modes) > 0 && modes[len(modes)-1] == "memory"
}

// FromMigratedDB returns a Store on an already migrated SQLite pool.
// Ownership stays with the caller; Close remains safe because database/sql
// Close is idempotent, but composition roots that share the pool with Laravel
// should close the owning database handle rather than the store.
func FromMigratedDB(db *sql.DB) (*Store, error) {
	return &Store{db: db}, nil
}

// FromDB migrates and returns a Store on an already configured SQLite pool.
// Unlike the production bootstrap path, it keeps the legacy session table
// available for the classic comparison implementation even when the database
// previously went through Laravel's production migration that drops it.
func FromDB(db *sql.DB) (*Store, error) {
	ctx := context.Background()
	if err := legacyschema.Migrate(ctx, db); err != nil {
		return nil, err
	}
	if err := legacyschema.EnsureLegacySessions(ctx, db); err != nil {
		return nil, err
	}
	s, err := FromMigratedDB(db)
	if err != nil {
		return nil, err
	}
	if err := s.DeleteExpiredSessions(ctx); err != nil {
		return nil, fmt.Errorf("store: sweep expired sessions: %w", err)
	}
	return s, nil
}

// Open opens (or creates) the SQLite database at path, enables foreign keys,
// and migrates the schema to the latest version. It does NOT insert demo
// data; callers invoke SeedDemoData for that. Use ":memory:" (or a
// shared-cache memory DSN) for tests.
func Open(path string) (*Store, error) {
	dsn := path
	switch {
	case path == ":memory:":
		dsn = "file::memory:"
	case !strings.HasPrefix(path, "file:"):
		dsn = "file:" + path
	}
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	memory := sqliteMemoryDSN(dsn)
	dsn += sep + "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)&_txlock=immediate"
	if !memory {
		dsn += "&_pragma=journal_mode(WAL)"
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if memory {
		// database/sql opens a fresh in-memory DB per pooled connection, so
		// pin a single connection to keep one shared database alive.
		db.SetMaxOpenConns(1)
		db.SetMaxIdleConns(1)
	}
	s, err := FromDB(db)
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Analyze runs the SQLite ANALYZE command, refreshing the query planner's
// statistics (the internal sqlite_stat% tables). It is safe to re-run — the
// "init" subcommand uses it so a freshly set up database does not start
// with stale or missing planner statistics.
func (s *Store) Analyze(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, "ANALYZE"); err != nil {
		return fmt.Errorf("store: analyze: %w", err)
	}
	return nil
}

// SchemaObjects lists the database's tables and named indexes as recorded
// in sqlite_master, each sorted by name. Internal bookkeeping objects are
// filtered so the result reflects only the schema declared by Open:
// sqlite_stat% tables (ANALYZE output) are excluded from tables and
// sqlite_autoindex% (UNIQUE/PRIMARY KEY backing indexes) from indexes.
// sqlite_sequence (AUTOINCREMENT bookkeeping) is a real part of the
// declared schema and stays in the table list.
func (s *Store) SchemaObjects(ctx context.Context) (tables, indexes []string, err error) {
	list := func(where string) ([]string, error) {
		rows, err := s.db.QueryContext(ctx,
			"SELECT name FROM sqlite_master WHERE "+where+" ORDER BY name")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return nil, err
			}
			out = append(out, name)
		}
		return out, rows.Err()
	}

	tables, err = list("type='table' AND name NOT LIKE 'sqlite_stat%'")
	if err != nil {
		return nil, nil, fmt.Errorf("store: list tables: %w", err)
	}
	indexes, err = list("type='index' AND name NOT LIKE 'sqlite_autoindex%'")
	if err != nil {
		return nil, nil, fmt.Errorf("store: list indexes: %w", err)
	}
	return tables, indexes, nil
}

type scanner interface{ Scan(...any) error }

// scanUser builds the author from a LEFT JOIN's nullable user columns; a
// NULL id means an anonymous post.
func scanUser(id sql.NullInt64, name sql.NullString, created nullSQLiteTime) *User {
	if !id.Valid {
		return nil
	}
	return &User{ID: id.Int64, Name: name.String, CreatedAt: created.Time}
}

// nullID maps a 0 author ID (anonymous) to SQL NULL.
func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

// checkVersionedAffected distinguishes a version mismatch from a missing
// row after a conditional UPDATE. existsQuery must select the row's current
// version with the same identity predicates as the UPDATE.
func checkVersionedAffected(ctx context.Context, tx *sql.Tx, res sql.Result, existsQuery string, args ...any) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	var version int64
	if err := tx.QueryRowContext(ctx, existsQuery, args...).Scan(&version); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	return ErrVersionConflict
}

func checkAffected(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

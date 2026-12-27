//declscope:shared

package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	sqliteDriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type rowScanner interface{ Scan(...any) error }

// scanAuthor builds the author from a LEFT JOIN's nullable user columns; a
// NULL id means an anonymous post.
func scanAuthor(id sql.NullInt64, name sql.NullString, created sql.NullInt64, createdVia sql.NullString, avatarKey sql.NullString) *User {
	if !id.Valid {
		return nil
	}
	return &User{ID: id.Int64, Name: name.String, CreatedAt: time.Unix(created.Int64, 0).UTC(), CreatedVia: createdVia.String, AvatarKey: avatarKey.String}
}

// avatarUseCounts counts persisted assignments inside tx. The count and the
// user INSERT/UPDATE must share one immediate transaction so concurrent
// creators serialize their view of the least-used keys.
func avatarUseCounts(ctx context.Context, tx *sql.Tx) (map[string]int, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT avatar_key, COUNT(*) FROM users WHERE avatar_key <> '' GROUP BY avatar_key")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := map[string]int{}
	for rows.Next() {
		var key string
		var n int
		if err := rows.Scan(&key, &n); err != nil {
			return nil, err
		}
		counts[key] = n
	}
	return counts, rows.Err()
}

// nullZeroID maps a zero ID to SQL NULL; nonzero IDs pass through unchanged.
func nullZeroID(id int64) any {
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

// isUniqueViolation reports the SQLite error produced by a UNIQUE
// constraint conflict.
func isUniqueViolation(err error) bool {
	var sqliteErr *sqliteDriver.Error
	return errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE
}

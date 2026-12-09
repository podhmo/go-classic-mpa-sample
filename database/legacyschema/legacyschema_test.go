package legacyschema

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

type nullSQLiteTime struct {
	Time  time.Time
	Valid bool
}

func (n *nullSQLiteTime) Scan(src any) error {
	if src == nil {
		n.Time, n.Valid = time.Time{}, false
		return nil
	}
	n.Valid = true
	switch src := src.(type) {
	case time.Time:
		n.Time = src.UTC()
		return nil
	case int64:
		n.Time = time.Unix(src, 0).UTC()
		return nil
	case string:
		t, err := time.ParseInLocation("2006-01-02 15:04:05.999999999", src, time.UTC)
		n.Time = t
		return err
	case []byte:
		t, err := time.ParseInLocation("2006-01-02 15:04:05.999999999", string(src), time.UTC)
		n.Time = t
		return err
	default:
		return fmt.Errorf("cannot scan %T as SQLite datetime", src)
	}
}

var _ sql.Scanner = (*nullSQLiteTime)(nil)

const testMergeLease = 5 * time.Minute

func TestMigrateV10UsersPasswordColumnsAreNullable(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL,
		created_at DATETIME NOT NULL
	);
	INSERT INTO users(name, password_hash, created_at) VALUES ('legacy', 'argon', '2026-01-01 00:00:00')`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV10(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx,
		"INSERT INTO users(name, password_hash, password, created_at) VALUES ('new', NULL, NULL, '2026-01-01 00:00:00')"); err != nil {
		t.Fatalf("nullable password columns: %v", err)
	}
	var legacyHash, password sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT password_hash, password FROM users WHERE name = 'legacy'").Scan(&legacyHash, &password); err != nil {
		t.Fatal(err)
	}
	if !legacyHash.Valid || legacyHash.String != "argon" || password.Valid {
		t.Fatalf("legacy row after rebuild: hash=%v password=%v", legacyHash, password)
	}

	// AUTOINCREMENT history survives even when the copied table is empty.
	if _, err := db.ExecContext(ctx, "DELETE FROM users"); err != nil {
		t.Fatal(err)
	}
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV10(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestMigrateV10PreservesAutoincrementWhenUsersEmpty(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE COLLATE NOCASE,
		password_hash TEXT NOT NULL,
		created_at DATETIME NOT NULL
	);
	INSERT INTO users(name, password_hash, created_at) VALUES ('gone', 'argon', '2026-01-01 00:00:00');
	DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV10(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx, "INSERT INTO users(name, created_at) VALUES ('next', '2026-01-01 00:00:00')")
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	if id != 2 {
		t.Fatalf("next id = %d, want 2 (AUTOINCREMENT history preserved)", id)
	}
}

// TestMigrateV4AddsColumns drives the upgrade path of the guarded ALTERs:
// a pre-moderation table (v3 shape) gains the columns on Open.
func TestMigrateV4AddsColumns(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v3.db")

	// Build a database shaped like a v3 one: the moderation columns are
	// absent and user_version is stamped 3. Running migrate() then runs
	// only migrateV4.
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE comments (id INTEGER PRIMARY KEY, issue_id INTEGER, body TEXT, created_at INTEGER);
		CREATE TABLE discussion_threads (id INTEGER PRIMARY KEY, discussion_id INTEGER, body TEXT, created_at INTEGER);
		CREATE TABLE discussion_comments (id INTEGER PRIMARY KEY, thread_id INTEGER, body TEXT, created_at INTEGER);
		INSERT INTO comments VALUES(1, 1, 'old', 0);
		PRAGMA user_version = 3`); err != nil {
		t.Fatalf("build v3 db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	// migrate() alone: Open would create the full schema first.
	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer raw.Close()
	if err := migrate(ctx, raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var version int
	if err := raw.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		t.Fatalf("user_version: %v", err)
	}
	if version != schemaVersion {
		t.Fatalf("version = %d, want %d", version, schemaVersion)
	}
	for _, table := range []string{"comments", "discussion_threads", "discussion_comments"} {
		var n int
		if err := raw.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM pragma_table_info('"+table+"') WHERE name IN ('edited_at','hidden_at','hidden_reason')").Scan(&n); err != nil {
			t.Fatalf("probe %s: %v", table, err)
		}
		if n != 3 {
			t.Fatalf("%s gained %d moderation columns, want 3", table, n)
		}
	}
	// Existing rows keep working — NULLs read back as unedited/visible.
	var hid nullSQLiteTime
	if err := raw.QueryRowContext(ctx, "SELECT hidden_at FROM comments WHERE id = 1").Scan(&hid); err != nil {
		t.Fatalf("select: %v", err)
	}
	if hid.Valid {
		t.Fatal("legacy row reads hidden")
	}
	// The CHECK lands on migrated columns too.
	if _, err := raw.ExecContext(ctx,
		"UPDATE comments SET hidden_reason = 'bogus' WHERE id = 1"); err == nil {
		t.Fatal("CHECK constraint missing on migrated column")
	}
}

func TestMigrateV8SplitsMergeReservationTokenAndExpiry(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	start := time.Unix(1700000000, 0).UTC()
	if _, err := db.ExecContext(ctx, `CREATE TABLE pull_requests (id INTEGER PRIMARY KEY, merging_at INTEGER);
		INSERT INTO pull_requests(id, merging_at) VALUES (1, ?)`, start.UnixNano()); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV8(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	var token int64
	var expires nullSQLiteTime
	if err := db.QueryRowContext(ctx, "SELECT merge_token, merge_expires_at FROM pull_requests WHERE id = 1").Scan(&token, &expires); err != nil {
		t.Fatal(err)
	}
	if token != start.UnixNano() {
		t.Fatalf("token = %d, want legacy merging_at %d", token, start.UnixNano())
	}
	if want := start.Add(testMergeLease); !expires.Valid || !expires.Time.Equal(want) {
		t.Fatalf("expires = %v (valid %v), want %v", expires.Time, expires.Valid, want)
	}
}

func TestMigrateV9ConvertsUnixTimestamps(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(ctx, `CREATE TABLE comments (created_at INTEGER, edited_at INTEGER, hidden_at INTEGER);
		CREATE TABLE changes (created_at INTEGER);
		INSERT INTO comments VALUES (1700000000, NULL, 1700000100);
		INSERT INTO changes VALUES (1700000200)`); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrateV9(ctx, tx); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		query string
		want  time.Time
	}{
		{"comment created", "SELECT typeof(created_at), created_at FROM comments", time.Unix(1700000000, 0).UTC()},
		{"comment hidden", "SELECT typeof(hidden_at), hidden_at FROM comments", time.Unix(1700000100, 0).UTC()},
		{"change created", "SELECT typeof(created_at), created_at FROM changes", time.Unix(1700000200, 0).UTC()},
	} {
		var typ string
		var got nullSQLiteTime
		if err := db.QueryRowContext(ctx, tc.query).Scan(&typ, &got); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if typ != "text" {
			t.Errorf("%s stored type = %s, want text", tc.name, typ)
		}
		if !got.Valid || !got.Time.Equal(tc.want) {
			t.Errorf("%s = %v (valid %v), want %v", tc.name, got.Time, got.Valid, tc.want)
		}
	}
}

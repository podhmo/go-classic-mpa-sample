package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
)

func TestCreateUserAndAuthenticate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	hash, err := auth.HashBcryptPassword("correct horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	id, err := s.CreateUser(ctx, "alice", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	u, err := s.UserByID(ctx, id)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if u.Name != "alice" {
		t.Errorf("name = %q, want alice", u.Name)
	}
	if _, err := s.UserByID(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}

	got, err := s.AuthenticateUser(ctx, "alice", "correct horse")
	if err != nil {
		t.Fatalf("AuthenticateUser: %v", err)
	}
	if got.ID != id {
		t.Errorf("authenticated ID = %d, want %d", got.ID, id)
	}
	if _, err := s.AuthenticateUser(ctx, "ALICE", "correct horse"); err != nil {
		t.Errorf("case-insensitive login failed: %v", err)
	}
	for _, tc := range []struct{ name, password string }{
		{"alice", "wrong"},
		{"nobody", "correct horse"},
	} {
		if _, err := s.AuthenticateUser(ctx, tc.name, tc.password); !errors.Is(err, ErrInvalidCredentials) {
			t.Errorf("AuthenticateUser(%q, …): err = %v, want ErrInvalidCredentials", tc.name, err)
		}
	}
}

func TestCreateUserDuplicateName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")

	if _, err := s.CreateUser(ctx, "Bob", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	for _, name := range []string{"Bob", "bob", "BOB"} {
		if _, err := s.CreateUser(ctx, name, hash); !errors.Is(err, ErrDuplicateName) {
			t.Errorf("CreateUser(%q): err = %v, want ErrDuplicateName", name, err)
		}
	}
}

func TestSessionLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")
	uid, err := s.CreateUser(ctx, "carol", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	token, err := s.CreateSession(ctx, uid, 30*24*time.Hour)
	if err != nil {
		t.Fatalf("CreateSession: %v", err)
	}
	// The database must hold only the token's hash, never the token itself.
	var rowCount int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sessions WHERE id = ?", token).Scan(&rowCount); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if rowCount != 0 {
		t.Error("plaintext token must not be stored")
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sessions WHERE id = ?", auth.HashToken(token)).Scan(&rowCount); err != nil {
		t.Fatalf("count sessions: %v", err)
	}
	if rowCount != 1 {
		t.Error("expected the hashed token to be stored")
	}

	u, err := s.SessionUser(ctx, token, 24*time.Hour)
	if err != nil {
		t.Fatalf("SessionUser: %v", err)
	}
	if u.ID != uid {
		t.Errorf("session user ID = %d, want %d", u.ID, uid)
	}

	if err := s.DeleteSession(ctx, token); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}
	if _, err := s.SessionUser(ctx, token, time.Hour); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted session: err = %v, want ErrNotFound", err)
	}
	if _, err := s.SessionUser(ctx, "no-such-token", time.Hour); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown session: err = %v, want ErrNotFound", err)
	}
}

func TestSessionExpiryAndRenewal(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")
	uid, _ := s.CreateUser(ctx, "dave", hash)
	insert := func(token string, createdAt, expiresAt time.Time) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx,
			"INSERT INTO sessions(id, user_id, created_at, expires_at) VALUES(?, ?, ?, ?)",
			auth.HashToken(token), uid, createdAt.Unix(), expiresAt.Unix()); err != nil {
			t.Fatalf("insert session: %v", err)
		}
	}

	now := time.Now().UTC()

	insert("expired", now.Add(-48*time.Hour), now.Add(-time.Hour))
	if _, err := s.SessionUser(ctx, "expired", 12*time.Hour); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expired session: err = %v, want ErrNotFound", err)
	}
	var n int
	s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sessions WHERE id = ?",
		auth.HashToken("expired")).Scan(&n)
	if n != 0 {
		t.Error("expired session should be deleted on lookup")
	}

	// Sliding renewal: past the half-life point, expires_at is pushed out
	// by the session's original lifetime (12h here).
	insert("stale", now.Add(-12*time.Hour), now.Add(-2*time.Hour))
	if _, err := s.SessionUser(ctx, "stale", 12*time.Hour); !errors.Is(err, ErrNotFound) {
		t.Fatalf("setup assumption broken: stale session should be expired, got %v", err)
	}
	insert("renew", now.Add(-10*time.Hour), now.Add(2*time.Hour))
	if _, err := s.SessionUser(ctx, "renew", 12*time.Hour); err != nil {
		t.Fatalf("SessionUser: %v", err)
	}
	var expiresAt int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT expires_at FROM sessions WHERE id = ?", auth.HashToken("renew")).Scan(&expiresAt); err != nil {
		t.Fatalf("read expires_at: %v", err)
	}
	want := time.Now().UTC().Add(12 * time.Hour)
	if dt := expiresAt - want.Unix(); dt < -60 || dt > 60 {
		t.Errorf("renewed expires_at drift = %ds, want ≈ +12h from now", dt)
	}

	// A second lookup does not renew again (remaining > half of ttl) and,
	// crucially, does not inflate the idle window past the original ttl.
	if _, err := s.SessionUser(ctx, "renew", 12*time.Hour); err != nil {
		t.Fatalf("SessionUser second lookup: %v", err)
	}
	var expiresAt2 int64
	if err := s.db.QueryRowContext(ctx,
		"SELECT expires_at FROM sessions WHERE id = ?", auth.HashToken("renew")).Scan(&expiresAt2); err != nil {
		t.Fatalf("read expires_at: %v", err)
	}
	if expiresAt2 != expiresAt {
		t.Errorf("second lookup changed expires_at: %d -> %d", expiresAt, expiresAt2)
	}

	insert("fresh", now.Add(-time.Hour), now.Add(11*time.Hour))
	before := now.Add(11 * time.Hour).Unix()
	if _, err := s.SessionUser(ctx, "fresh", 12*time.Hour); err != nil {
		t.Fatalf("SessionUser: %v", err)
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT expires_at FROM sessions WHERE id = ?", auth.HashToken("fresh")).Scan(&expiresAt); err != nil {
		t.Fatalf("read expires_at: %v", err)
	}
	if expiresAt != before {
		t.Errorf("fresh session was renewed: expires_at = %d, want %d", expiresAt, before)
	}
}

func TestUserByName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")
	if _, err := s.CreateUser(ctx, "dave", hash); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	u, err := s.UserByName(ctx, "dave")
	if err != nil {
		t.Fatalf("UserByName: %v", err)
	}
	if u.Name != "dave" {
		t.Errorf("name = %q, want dave", u.Name)
	}
	if _, err := s.UserByName(ctx, "DAVE"); err != nil {
		t.Errorf("case-insensitive lookup failed: %v", err)
	}
	if _, err := s.UserByName(ctx, "nobody"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing user: err = %v, want ErrNotFound", err)
	}
}

func TestAPITokenLifecycle(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")
	uid, err := s.CreateUser(ctx, "erin", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if has, err := s.HasAPITokens(ctx); err != nil || has {
		t.Fatalf("HasAPITokens on empty table = %v, %v; want false, nil", has, err)
	}

	token, err := s.CreateAPIToken(ctx, uid)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	// The database must hold only the token's hash, never the token itself.
	var rowCount int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM api_tokens WHERE id = ?", token).Scan(&rowCount); err != nil {
		t.Fatalf("count api_tokens: %v", err)
	}
	if rowCount != 0 {
		t.Error("plaintext token must not be stored")
	}
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM api_tokens WHERE id = ?", auth.HashToken(token)).Scan(&rowCount); err != nil {
		t.Fatalf("count api_tokens: %v", err)
	}
	if rowCount != 1 {
		t.Error("expected the hashed token to be stored")
	}

	u, err := s.APITokenUser(ctx, token)
	if err != nil {
		t.Fatalf("APITokenUser: %v", err)
	}
	if u.ID != uid {
		t.Errorf("token user ID = %d, want %d", u.ID, uid)
	}
	if has, err := s.HasAPITokens(ctx); err != nil || !has {
		t.Errorf("HasAPITokens after issue = %v, %v; want true, nil", has, err)
	}

	if err := s.DeleteAPIToken(ctx, token); err != nil {
		t.Fatalf("DeleteAPIToken: %v", err)
	}
	if _, err := s.APITokenUser(ctx, token); !errors.Is(err, ErrNotFound) {
		t.Errorf("revoked token: err = %v, want ErrNotFound", err)
	}
	if _, err := s.APITokenUser(ctx, "no-such-token"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown token: err = %v, want ErrNotFound", err)
	}
}

// TestListAndDeleteAPITokenByID covers the metadata side `auth token
// list`/`revoke ID` use: rows come back newest first with the owning
// user, and deletion by the stored hash id is strict (ErrNotFound).
func TestListAndDeleteAPITokenByID(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashBcryptPassword("pw")
	uid, err := s.CreateUser(ctx, "frank", hash)
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	t1, err := s.CreateAPIToken(ctx, uid)
	if err != nil {
		t.Fatalf("CreateAPIToken 1: %v", err)
	}
	t2, err := s.CreateAPIToken(ctx, uid)
	if err != nil {
		t.Fatalf("CreateAPIToken 2: %v", err)
	}

	tokens, err := s.ListAPITokens(ctx)
	if err != nil {
		t.Fatalf("ListAPITokens: %v", err)
	}
	if len(tokens) != 2 {
		t.Fatalf("ListAPITokens = %d rows, want 2", len(tokens))
	}
	// The id is the stored SHA-256 hash — never the plaintext.
	wantIDs := map[string]bool{auth.HashToken(t1): true, auth.HashToken(t2): true}
	for _, tok := range tokens {
		if tok.User == nil || tok.User.ID != uid {
			t.Errorf("token %s resolved to user %+v, want %d", tok.ID[:8], tok.User, uid)
		}
		if !wantIDs[tok.ID] {
			t.Errorf("token id %s is neither issued token's hash", tok.ID[:8])
		}
	}

	if err := s.DeleteAPITokenByID(ctx, tokens[0].ID); err != nil {
		t.Fatalf("DeleteAPITokenByID: %v", err)
	}
	tokens, err = s.ListAPITokens(ctx)
	if err != nil {
		t.Fatalf("ListAPITokens after delete: %v", err)
	}
	if len(tokens) != 1 {
		t.Fatalf("ListAPITokens = %d rows after delete, want 1", len(tokens))
	}
	if err := s.DeleteAPITokenByID(ctx, "not-a-real-hash"); !errors.Is(err, ErrNotFound) {
		t.Errorf("DeleteAPITokenByID unknown: err = %v, want ErrNotFound", err)
	}
}

func TestAuthenticateMigratesLegacyArgonPassword(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	legacy, err := auth.HashPassword("correct horse")
	if err != nil {
		t.Fatalf("legacy HashPassword: %v", err)
	}
	res, err := s.db.ExecContext(ctx,
		"INSERT INTO users(name, password_hash, created_at) VALUES('legacy', ?, ?)", legacy, sqliteNow())
	if err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := s.AuthenticateUser(ctx, "legacy", "wrong"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong legacy password err = %v", err)
	}
	u, err := s.AuthenticateUser(ctx, "legacy", "correct horse")
	if err != nil {
		t.Fatalf("legacy login: %v", err)
	}
	if u.ID != id {
		t.Fatalf("legacy login id = %d, want %d", u.ID, id)
	}
	var migrated, old sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT password, password_hash FROM users WHERE id = ?", id).Scan(&migrated, &old); err != nil {
		t.Fatal(err)
	}
	if !migrated.Valid || !auth.VerifyBcryptPassword("correct horse", migrated.String) {
		t.Fatalf("migrated bcrypt password = %q", migrated.String)
	}
	if old.Valid {
		t.Fatalf("legacy hash remains after migration: %q", old.String)
	}
	if _, err := s.AuthenticateUser(ctx, "legacy", "correct horse"); err != nil {
		t.Fatalf("bcrypt login after migration: %v", err)
	}
}

func TestAuthenticateLegacyPasswordLongerThanBcryptLimitDoesNotMigrate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	password := strings.Repeat("x", maxBcryptPasswordBytes+1)
	legacy, err := auth.HashPassword(password)
	if err != nil {
		t.Fatalf("legacy HashPassword: %v", err)
	}
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO users(name, password_hash, created_at) VALUES('long-legacy', ?, ?)", legacy, sqliteNow()); err != nil {
		t.Fatalf("insert legacy user: %v", err)
	}

	if _, err := s.AuthenticateUser(ctx, "long-legacy", password); err != nil {
		t.Fatalf("long legacy password login: %v", err)
	}
	var migrated, old sql.NullString
	if err := s.db.QueryRowContext(ctx,
		"SELECT password, password_hash FROM users WHERE name = 'long-legacy'").Scan(&migrated, &old); err != nil {
		t.Fatal(err)
	}
	if migrated.Valid {
		t.Fatalf("overlong legacy password was migrated to bcrypt: %q", migrated.String)
	}
	if !old.Valid {
		t.Fatal("overlong legacy password lost its Argon2id hash")
	}
}

func TestFreshUsersHaveLaravelRememberToken(t *testing.T) {
	s := newTestStore(t)
	var count int
	if err := s.db.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'remember_token'").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("users.remember_token columns = %d, want 1", count)
	}
}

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

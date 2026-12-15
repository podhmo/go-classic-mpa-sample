//declscope:namespace account

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/avatar"
)

func TestCreateUserAssignsPersistentAvatar(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateUser(ctx, "avatar-user", "hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	u, err := s.UserByID(ctx, id)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if u.AvatarKey == "" {
		t.Fatal("CreateUser left avatar_key empty")
	}
	if _, ok := avatar.Lookup(u.AvatarKey); !ok {
		t.Fatalf("avatar_key = %q, want a catalog key", u.AvatarKey)
	}

	again, err := s.UserByName(ctx, "avatar-user")
	if err != nil {
		t.Fatalf("UserByName: %v", err)
	}
	if again.AvatarKey != u.AvatarKey {
		t.Fatalf("avatar changed between reads: %q -> %q", u.AvatarKey, again.AvatarKey)
	}
}

func TestCreateUserAvatarsUseCollisionAvoidingLottery(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	counts := map[string]int{}

	for i := range avatar.Count() * 2 {
		id, err := s.CreateUser(ctx, fmt.Sprintf("avatar-lottery-%02d", i), "hash")
		if err != nil {
			t.Fatalf("CreateUser %d: %v", i, err)
		}
		u, err := s.UserByID(ctx, id)
		if err != nil {
			t.Fatalf("UserByID %d: %v", i, err)
		}
		if i < avatar.Count() && counts[u.AvatarKey] > 0 {
			t.Fatalf("user %d repeated avatar %q before the catalog was exhausted", i, u.AvatarKey)
		}
		counts[u.AvatarKey]++
	}
	if len(counts) != avatar.Count() {
		t.Fatalf("used %d avatar keys, want full catalog size %d", len(counts), avatar.Count())
	}
	for key, n := range counts {
		if n != 2 {
			t.Errorf("avatar %q used %d times after two balanced rounds, want 2", key, n)
		}
	}
}

func TestConcurrentCreateUserKeepsAvatarLottery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "avatar-concurrent.db")
	const handles = 4
	stores := make([]*Store, 0, handles)
	for range handles {
		stores = append(stores, mustOpen(t, path))
	}

	ctx := context.Background()
	start := make(chan struct{})
	errs := make(chan error, avatar.Count())
	names := make(chan string, avatar.Count())
	var wg sync.WaitGroup
	for i := range avatar.Count() {
		name := fmt.Sprintf("concurrent-avatar-%02d", i)
		s := stores[i%len(stores)]
		wg.Go(func() {
			<-start
			_, err := s.CreateUser(ctx, name, "hash")
			errs <- err
			names <- name
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	close(names)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent CreateUser: %v", err)
		}
	}

	seen := map[string]int{}
	for name := range names {
		u, err := stores[0].UserByName(ctx, name)
		if err != nil {
			t.Fatalf("UserByName(%q): %v", name, err)
		}
		seen[u.AvatarKey]++
	}
	for key, n := range seen {
		if n != 1 {
			t.Errorf("avatar %q used %d times in the first concurrent round, want 1", key, n)
		}
	}
	if len(seen) != avatar.Count() {
		t.Errorf("used %d distinct avatars, want catalog size %d", len(seen), avatar.Count())
	}
}

func TestMigrateV9BackfillsAvatars(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v8-users.db")

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE users (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL UNIQUE COLLATE NOCASE,
			password_hash TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			created_via TEXT NOT NULL DEFAULT 'unknown'
		);
		INSERT INTO users(name, password_hash, created_at, created_via) VALUES
			('one', 'hash', 0, 'web'),
			('two', 'hash', 0, 'web'),
			('three', 'hash', 0, 'local-as');
		PRAGMA user_version = 8`); err != nil {
		t.Fatalf("build v8 db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close fixture: %v", err)
	}

	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("reopen fixture: %v", err)
	}
	defer raw.Close()
	if err := migrate(ctx, raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	rows, err := raw.QueryContext(ctx, "SELECT name, avatar_key FROM users ORDER BY id")
	if err != nil {
		t.Fatalf("select avatars: %v", err)
	}
	assigned := map[string]string{}
	used := map[string]bool{}
	for rows.Next() {
		var name, key string
		if err := rows.Scan(&name, &key); err != nil {
			rows.Close()
			t.Fatalf("scan avatar: %v", err)
		}
		if key == "" {
			t.Errorf("%s has no avatar after migration", name)
		}
		if used[key] {
			t.Errorf("avatar %q repeated during initial backfill", key)
		}
		used[key] = true
		assigned[name] = key
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("close rows: %v", err)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(assigned) != 3 {
		t.Fatalf("read %d users, want 3", len(assigned))
	}

	if err := migrate(ctx, raw); err != nil {
		t.Fatalf("second migrate: %v", err)
	}
	for name, want := range assigned {
		var got string
		if err := raw.QueryRowContext(ctx, "SELECT avatar_key FROM users WHERE name = ?", name).Scan(&got); err != nil {
			t.Fatalf("reread %s: %v", name, err)
		}
		if got != want {
			t.Errorf("%s avatar changed on idempotent migration: %q -> %q", name, want, got)
		}
	}
}

func TestCreateUserAndAuthenticate(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	hash, err := auth.HashPassword("correct horse")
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
	if u.CreatedVia != userCreatedViaWeb {
		t.Errorf("created_via = %q, want %q", u.CreatedVia, userCreatedViaWeb)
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

func TestEnsureDisplayUser(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	u, err := s.EnsureDisplayUser(ctx, "agent-a")
	if err != nil {
		t.Fatalf("EnsureDisplayUser: %v", err)
	}
	if u.ID == 0 || u.Name != "agent-a" {
		t.Fatalf("provisioned user = %+v, want id and name agent-a", u)
	}
	if u.CreatedVia != userCreatedViaLocalAs {
		t.Fatalf("created_via = %q, want %q", u.CreatedVia, userCreatedViaLocalAs)
	}
	if _, ok := avatar.Lookup(u.AvatarKey); !ok {
		t.Fatalf("local-as avatar_key = %q, want a catalog key", u.AvatarKey)
	}

	again, err := s.EnsureDisplayUser(ctx, "AGENT-A")
	if err != nil {
		t.Fatalf("EnsureDisplayUser case variant: %v", err)
	}
	if again.ID != u.ID || again.Name != "agent-a" {
		t.Errorf("case variant = %+v, want same canonical user %+v", again, u)
	}

	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM users WHERE name = ?", "agent-a").Scan(&count); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if count != 1 {
		t.Errorf("users count = %d, want 1", count)
	}
	if _, err := s.AuthenticateUser(ctx, "agent-a", ""); !errors.Is(err, ErrInvalidCredentials) {
		t.Errorf("empty password login: err = %v, want ErrInvalidCredentials", err)
	}
}

// TestMigrateV8AddsCreatedVia upgrades a users table shaped before the
// provenance column existed: pre-existing rows cannot be classified, so
// they become "unknown" rather than being guessed as web registrations.
func TestMigrateV8AddsCreatedVia(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "v7.db")

	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := db.ExecContext(ctx, `
		CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT NOT NULL UNIQUE COLLATE NOCASE, password_hash TEXT NOT NULL, created_at INTEGER NOT NULL);
		INSERT INTO users(name, password_hash, created_at) VALUES('legacy', 'hash', 0);
		PRAGMA user_version = 7`); err != nil {
		t.Fatalf("build v7 db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	raw, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer raw.Close()
	if err := migrate(ctx, raw); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	var via string
	if err := raw.QueryRowContext(ctx, "SELECT created_via FROM users WHERE name = 'legacy'").Scan(&via); err != nil {
		t.Fatalf("select created_via: %v", err)
	}
	if via != userCreatedViaUnknown {
		t.Fatalf("legacy created_via = %q, want %q", via, userCreatedViaUnknown)
	}
	if _, err := raw.ExecContext(ctx,
		"INSERT INTO users(name, password_hash, created_at, created_via) VALUES('bad', 'hash', 0, 'bogus')"); err == nil {
		t.Fatal("CHECK constraint missing on migrated created_via")
	}
}

func TestCreateUserDuplicateName(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	hash, _ := auth.HashPassword("pw")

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
	hash, _ := auth.HashPassword("pw")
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
	hash, _ := auth.HashPassword("pw")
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
	hash, _ := auth.HashPassword("pw")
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
	hash, _ := auth.HashPassword("pw")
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
	hash, _ := auth.HashPassword("pw")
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

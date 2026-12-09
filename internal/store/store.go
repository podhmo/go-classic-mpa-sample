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

// Business timestamps are stored as UTC SQLite datetime text. Legacy
// sessions are the exception and still use Unix seconds; production browser
// auth uses Laravel sessions, so this table belongs only to the classic
// comparison corpus.
const legacySessionsDDL = `
CREATE TABLE IF NOT EXISTS sessions (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
`

// schemaDDL is the complete current schema, built in one shot: the app is
// pre-release and databases are disposable, so there is no released
// upgrade path to preserve. Schema work edits this definition directly;
// upgrading old files becomes a concern only after a real release.
const schemaDDL = `
CREATE TABLE IF NOT EXISTS workspaces (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	slug TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
);
-- The init-time default workspace (see EnsureDefaultWorkspace for the
-- later check that resurrects it when the table is empty).
INSERT INTO workspaces(slug, name, description, created_at)
	SELECT 'default', 'default', 'Default workspace.', datetime('now')
	WHERE NOT EXISTS (SELECT 1 FROM workspaces);
CREATE TABLE IF NOT EXISTS users (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT,                    -- legacy argon2id PHC hash, cleared after login-time migration
	password TEXT,                         -- Laravel-compatible bcrypt hash
	remember_token TEXT,                   -- Laravel auth remember-me token
	created_at DATETIME NOT NULL
);
` + legacySessionsDDL + `
CREATE TABLE IF NOT EXISTS api_tokens (
	id TEXT PRIMARY KEY,
	user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_api_tokens_user ON api_tokens(user_id);
CREATE TABLE IF NOT EXISTS issues (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	title TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open', 'closed')),
	version INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	author_id INTEGER REFERENCES users(id)
);
-- The comment-moderation columns (edited_at/hidden_at/hidden_reason)
-- are shared by comments, discussion_threads and discussion_comments;
-- hidden_reason holds one of the store.HideReason* values.
CREATE TABLE IF NOT EXISTS comments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	issue_id INTEGER NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
	author_id INTEGER REFERENCES users(id),
	body TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	edited_at DATETIME,
	hidden_at DATETIME,
	hidden_reason TEXT CHECK(hidden_reason IN ('spam','abuse','off-topic','outdated','duplicate','resolved','low-quality'))
);
-- Labels are managed data, not constants: workspace_id NULL marks a
-- shared master row, a set one scopes the label to that workspace. kind
-- keeps issue and discussion labels as separate pools; archived hides a
-- label from pickers without unlinking it from existing issues.
CREATE TABLE IF NOT EXISTS labels (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER REFERENCES workspaces(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK(kind IN ('issue', 'discussion')),
	name TEXT NOT NULL,
	color TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	archived INTEGER NOT NULL DEFAULT 0
);
` + defaultLabelsDDL + `
CREATE TABLE IF NOT EXISTS issue_labels (
	issue_id INTEGER NOT NULL REFERENCES issues(id) ON DELETE CASCADE,
	label_id INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	PRIMARY KEY (issue_id, label_id)
);
CREATE TABLE IF NOT EXISTS discussion_labels (
	discussion_id INTEGER NOT NULL REFERENCES discussions(id) ON DELETE CASCADE,
	label_id INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	PRIMARY KEY (discussion_id, label_id)
);
CREATE TABLE IF NOT EXISTS discussion_categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	slug TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT 'open' CHECK(format IN ('open', 'qa'))
);
CREATE TABLE IF NOT EXISTS discussions (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
	category_id INTEGER NOT NULL REFERENCES discussion_categories(id),
	author_id INTEGER REFERENCES users(id),
	title TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	version INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);
CREATE TABLE IF NOT EXISTS discussion_threads (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	discussion_id INTEGER NOT NULL REFERENCES discussions(id) ON DELETE CASCADE,
	author_id INTEGER REFERENCES users(id),
	is_answer INTEGER NOT NULL DEFAULT 0,
	body TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	edited_at DATETIME,
	hidden_at DATETIME,
	hidden_reason TEXT CHECK(hidden_reason IN ('spam','abuse','off-topic','outdated','duplicate','resolved','low-quality'))
);
CREATE TABLE IF NOT EXISTS discussion_comments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	thread_id INTEGER NOT NULL REFERENCES discussion_threads(id) ON DELETE CASCADE,
	author_id INTEGER REFERENCES users(id),
	body TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	edited_at DATETIME,
	hidden_at DATETIME,
	hidden_reason TEXT CHECK(hidden_reason IN ('spam','abuse','off-topic','outdated','duplicate','resolved','low-quality'))
);
` + pullsDDL + changesDDL + `
CREATE INDEX IF NOT EXISTS idx_issues_workspace_status_created ON issues(workspace_id, status, created_at);
CREATE INDEX IF NOT EXISTS idx_comments_issue_created ON comments(issue_id, created_at);
CREATE INDEX IF NOT EXISTS idx_issue_labels_label ON issue_labels(label_id);
CREATE INDEX IF NOT EXISTS idx_discussion_labels_label ON discussion_labels(label_id);
CREATE UNIQUE INDEX IF NOT EXISTS idx_labels_kind_name_ws ON labels(kind, name, COALESCE(workspace_id, 0));
CREATE UNIQUE INDEX IF NOT EXISTS idx_dthreads_answer ON discussion_threads(discussion_id) WHERE is_answer = 1;
CREATE INDEX IF NOT EXISTS idx_dthreads_discussion_created ON discussion_threads(discussion_id, created_at);
CREATE INDEX IF NOT EXISTS idx_dcomments_thread_created ON discussion_comments(thread_id, created_at);
CREATE INDEX IF NOT EXISTS idx_discussions_workspace_created ON discussions(workspace_id, created_at);
CREATE INDEX IF NOT EXISTS idx_discussions_workspace_category_created ON discussions(workspace_id, category_id, created_at);
`

// changesDDL is kept out of line so migrateV2 can apply it alone to
// databases stamped user_version=1 before the table existed — schemaDDL
// concatenates it so fresh v1 databases get the identical definition.
const changesDDL = `
-- Cross-process change hints (commitTx writes, WatchChanges tails → SSE
-- hub). Volatile by design; PurgeChanges bounds the table.
CREATE TABLE IF NOT EXISTS changes (
	seq INTEGER PRIMARY KEY AUTOINCREMENT,
	topic TEXT NOT NULL,
	kind TEXT NOT NULL,
	target INTEGER NOT NULL,
	parent INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL
);
`

// defaultLabelsDDL seeds the shared master labels every database needs.
// It is part of both the init schema and migrateV3: INSERT ... WHERE NOT
// EXISTS makes replaying it on a database that already has the row a
// no-op.
const defaultLabelsDDL = `
INSERT INTO labels(workspace_id, kind, name, color)
	SELECT NULL, 'issue', 'Bug', '#d73a4a'
	WHERE NOT EXISTS (SELECT 1 FROM labels WHERE kind = 'issue' AND name = 'Bug' AND workspace_id IS NULL);
INSERT INTO labels(workspace_id, kind, name, color)
	SELECT NULL, 'issue', 'Documentation', '#1f6feb'
	WHERE NOT EXISTS (SELECT 1 FROM labels WHERE kind = 'issue' AND name = 'Documentation' AND workspace_id IS NULL);
INSERT INTO labels(workspace_id, kind, name, color)
	SELECT NULL, 'issue', 'Enhancement', '#a2eeef'
	WHERE NOT EXISTS (SELECT 1 FROM labels WHERE kind = 'issue' AND name = 'Enhancement' AND workspace_id IS NULL);
INSERT INTO labels(workspace_id, kind, name, color)
	SELECT NULL, 'issue', 'Feature', '#0075ca'
	WHERE NOT EXISTS (SELECT 1 FROM labels WHERE kind = 'issue' AND name = 'Feature' AND workspace_id IS NULL);
`

// migrations is the ordered list of schema upgrades: migrations[i] moves a
// database from PRAGMA user_version i to i+1.
var migrations = []func(ctx context.Context, tx *sql.Tx) error{
	migrateV1,  // current schema in one shot
	migrateV2,  // changes table — reaches databases already stamped v1
	migrateV3,  // labels gain workspace_id/kind/archived + discussion_labels
	migrateV4,  // comment-moderation columns on the three post tables
	migrateV5,  // pull_requests + pr_comments
	migrateV6,  // optimistic-concurrency version columns
	migrateV7,  // pull-request merge reservations
	migrateV8,  // merge reservation token/expiry split
	migrateV9,  // business timestamps become UTC datetime text
	migrateV10, // users gain Laravel-compatible nullable bcrypt password
	migrateV11, // users gain Laravel auth remember_token
}

// schemaVersion is the user_version a fully migrated database reports.
var schemaVersion = len(migrations)

func migrateV1(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, schemaDDL); err != nil {
		return err
	}
	// A database created before the schema was squashed already has an
	// issues table that CREATE IF NOT EXISTS leaves untouched; its missing
	// columns would surface later as confusing query errors, so fail fast
	// (pre-release databases are disposable).
	var n int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('issues') WHERE name = 'workspace_id'").Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("store: database schema predates workspaces — delete the file and re-run init")
	}
	return nil
}

// migrateV2 adds the changes table to a database that passed the squashed
// v1 before the table was introduced (migrateV1 is skipped for those, so
// the table would never appear and every commitTx insert would fail).
func migrateV2(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, changesDDL)
	return err
}

// migrate applies every schema version the database is missing, stamping
// PRAGMA user_version after each. Each version runs in its own
// transaction, so a failed migration leaves the database at the last good
// version and can be retried on the next Open. A database newer than
// schemaVersion is rejected rather than silently downgraded.
func migrate(ctx context.Context, db *sql.DB) error {
	var version int
	if err := db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if version > schemaVersion {
		return fmt.Errorf("store: database schema version %d is newer than supported %d", version, schemaVersion)
	}
	for ; version < schemaVersion; version++ {
		if rebuildNeedsFKOff[version] {
			if err := migrateWithFKOff(ctx, db, version); err != nil {
				return err
			}
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if err := migrations[version](ctx, tx); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: migrate schema to version %d: %w", version+1, err)
		}
		// PRAGMA does not accept bound parameters.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
			tx.Rollback()
			return fmt.Errorf("store: stamp schema version %d: %w", version+1, err)
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// migrateV3 turns the constant-era labels table into managed rows: it
// gains workspace_id (NULL = shared master), kind (issue|discussion) and
// an archived flag, and its UNIQUE(name) constraint is replaced by
// uniqueness on (kind, name, workspace) so a workspace label may reuse a
// master name. The old rows survive as master issue labels; the four
// former constant labels become master rows via defaultLabelsDDL.
//
// rebuildNeedsFKOff marks this migration for migrate(): DROP TABLE labels
// fires issue_labels' ON DELETE CASCADE even inside a transaction, which
// would wipe the existing label links. The connection's foreign_keys
// pragma must be OFF around the rebuild, and PRAGMA foreign_keys is a
// no-op inside a transaction — so migrate() toggles it on the dedicated
// connection before BeginTx.
var rebuildNeedsFKOff = map[int]bool{2: true, 9: true} // migrations[2] = migrateV3, migrations[9] = migrateV10

func migrateV3(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
CREATE TABLE labels_new (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	workspace_id INTEGER REFERENCES workspaces(id) ON DELETE CASCADE,
	kind TEXT NOT NULL CHECK(kind IN ('issue', 'discussion')),
	name TEXT NOT NULL,
	color TEXT NOT NULL,
	archived INTEGER NOT NULL DEFAULT 0
);
INSERT INTO labels_new(id, workspace_id, kind, name, color, archived)
	SELECT id, NULL, 'issue', name, color, 0 FROM labels;
-- Preserve AUTOINCREMENT history: DROP removes the old table's
-- sqlite_sequence row, so copy it to the replacement or a previously
-- deleted (highest) label id gets reused.
UPDATE sqlite_sequence SET seq = MAX(seq, IFNULL((SELECT seq FROM sqlite_sequence WHERE name='labels'), 0))
	WHERE name='labels_new';
DROP TABLE labels;
ALTER TABLE labels_new RENAME TO labels;
CREATE UNIQUE INDEX idx_labels_kind_name_ws ON labels(kind, name, COALESCE(workspace_id, 0));
CREATE TABLE IF NOT EXISTS discussion_labels (
	discussion_id INTEGER NOT NULL REFERENCES discussions(id) ON DELETE CASCADE,
	label_id INTEGER NOT NULL REFERENCES labels(id) ON DELETE CASCADE,
	PRIMARY KEY (discussion_id, label_id)
);
CREATE INDEX IF NOT EXISTS idx_discussion_labels_label ON discussion_labels(label_id);
`+defaultLabelsDDL)
	return err
}

// migrateV4 adds the comment-moderation columns shared by the three
// post tables (comments, discussion_threads, discussion_comments):
// edited_at stamps a body change, hidden_at+hidden_reason carry a
// minimize state. Each ALTER is guarded by a pragma_table_info probe
// because a fresh database already has the columns via schemaDDL — the
// squashed v1 — and would otherwise fail on "duplicate column name".
func migrateV4(ctx context.Context, tx *sql.Tx) error {
	const reasonCheck = " TEXT CHECK(hidden_reason IN ('spam','abuse','off-topic','outdated','duplicate','resolved','low-quality'))"
	cols := []struct{ name, ddl string }{
		{"edited_at", "edited_at INTEGER"},
		{"hidden_at", "hidden_at INTEGER"},
		{"hidden_reason", "hidden_reason" + reasonCheck},
	}
	for _, table := range []string{"comments", "discussion_threads", "discussion_comments"} {
		for _, col := range cols {
			var n int
			if err := tx.QueryRowContext(ctx, fmt.Sprintf(
				"SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = ?", table), col.name).Scan(&n); err != nil {
				return err
			}
			if n > 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+col.ddl); err != nil {
				return err
			}
		}
	}
	return nil
}

// pullsDDL is kept out of line so migrateV5 can apply it alone to
// databases stamped v4 before the tables existed — schemaDDL concatenates
// it so fresh databases get the identical definition (the changesDDL /
// migrateV2 pattern).
const pullsDDL = `
-- Pull requests: the DB row is the PR's identity; code-derived data
-- (commits, diff, conflicts) is always computed from git. The *_sha
-- columns record close/merge-time resolutions so a completed PR's diff
-- stays reproducible after its branches are deleted — the pinned
-- refs/zatudan/pr/<id>/head keeps the commits reachable
-- (docs/sketch/ja/pull-requests.md).
CREATE TABLE IF NOT EXISTS pull_requests (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	base_ref TEXT NOT NULL,                -- normalized (symbolic-full-name) or sha
	head_ref TEXT NOT NULL,
	title TEXT NOT NULL,
	body TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open' CHECK(status IN ('open','closed','merged')),
	version INTEGER NOT NULL DEFAULT 1,
	author_id INTEGER REFERENCES users(id),
	base_sha TEXT,                         -- resolved at create time (display)
	head_sha TEXT,                         -- resolved at close/merge time
	merge_base_sha TEXT,                   -- merge-base at close/merge time
	merge_sha TEXT,                        -- merged only: result commit
	merge_method TEXT,                     -- merged only: merge|squash|rebase
	merge_token INTEGER,                   -- merge-reservation ownership token
	merge_expires_at DATETIME,             -- merge-reservation expiry in UTC
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL,
	closed_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_pull_requests_status_created ON pull_requests(status, created_at DESC);
-- At most one open PR per (base, head) pair — closed/merged pairs may
-- be recreated (the idx_dthreads_answer precedent).
CREATE UNIQUE INDEX IF NOT EXISTS idx_pull_requests_open_pair ON pull_requests(base_ref, head_ref) WHERE status = 'open';
CREATE TABLE IF NOT EXISTS pr_comments (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	pr_id INTEGER NOT NULL REFERENCES pull_requests(id) ON DELETE CASCADE,
	-- anchor: NULL = conversation comment, set = review comment. line is a
	-- 1-based line number inside the blob anchor_sha names.
	path TEXT,
	line INTEGER,
	side TEXT NOT NULL DEFAULT 'right' CHECK(side IN ('left','right')),
	anchor_sha TEXT,                       -- commit whose blob the line refers to
	diff_snippet TEXT,                     -- surrounding lines captured at post time
	body TEXT NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	author_id INTEGER REFERENCES users(id),
	edited_at DATETIME,
	hidden_at DATETIME,
	hidden_reason TEXT CHECK(hidden_reason IN ('spam','abuse','off-topic','outdated','duplicate','resolved','low-quality')),
	created_at DATETIME NOT NULL,
	CHECK ((path IS NULL) = (line IS NULL))
);
CREATE INDEX IF NOT EXISTS idx_pr_comments_pr ON pr_comments(pr_id, created_at);
`

// migrateV5 adds the pull_requests/pr_comments tables to a database
// stamped v4 (migrateV1 is skipped for those, so the tables would never
// appear otherwise).
func migrateV5(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, pullsDDL)
	return err
}

// migrateV6 adds optimistic-concurrency versions to mutable content rows.
// The guards mirror migrateV4: a fresh schema already carries the columns,
// while an older database receives them with version 1 for existing rows.
func migrateV6(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{
		"issues", "comments", "labels", "discussions", "discussion_threads",
		"discussion_comments", "pull_requests", "pr_comments",
	} {
		var n int
		if err := tx.QueryRowContext(ctx, fmt.Sprintf(
			"SELECT COUNT(*) FROM pragma_table_info('%s') WHERE name = 'version'", table)).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		// Focused migration tests rebuild only the table under test; a real
		// database reaches v6 with every content table present.
		var exists int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN version INTEGER NOT NULL DEFAULT 1"); err != nil {
			return err
		}
	}
	return nil
}

// migrateV7 adds the cross-process merge reservation used to serialize
// pull-request merges before the git side effects begin.
func migrateV7(ctx context.Context, tx *sql.Tx) error {
	var exists int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'pull_requests'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	var n int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('pull_requests') WHERE name = 'merging_at'").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	// Fresh schemas already carry the v8 token/expiry representation. They
	// still pass through this migration because the schema is squashed into v1.
	var split int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('pull_requests') WHERE name = 'merge_token'").Scan(&split); err != nil {
		return err
	}
	if split > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, "ALTER TABLE pull_requests ADD COLUMN merging_at INTEGER")
	return err
}

// migrateV8 separates merge-reservation ownership from its expiry. The
// legacy merging_at integer was both a token and a Unix-nano start time;
// keeping token equality independent of timestamp precision makes the
// representation safe to move to Laravel's datetime text encoding.
func migrateV8(ctx context.Context, tx *sql.Tx) error {
	var exists int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'pull_requests'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	var n int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('pull_requests') WHERE name = 'merge_token'").Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE pull_requests ADD COLUMN merge_token INTEGER"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, "ALTER TABLE pull_requests ADD COLUMN merge_expires_at DATETIME"); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE pull_requests
		SET merge_token = merging_at,
			merge_expires_at = datetime((merging_at / 1000000000.0) + 300, 'unixepoch')
		WHERE merging_at IS NOT NULL`)
	return err
}

// migrateV9 converts business timestamps from Unix seconds integer to
// UTC SQLite datetime text. Sessions are intentionally excluded: legacy
// browser auth still owns that table. SQLite datetime() produces the same
// second-precision text layout Laravel writes for time.Time values.
func migrateV9(ctx context.Context, tx *sql.Tx) error {
	columns := map[string][]string{
		"workspaces":          {"created_at"},
		"users":               {"created_at"},
		"api_tokens":          {"created_at"},
		"issues":              {"created_at", "updated_at"},
		"comments":            {"created_at", "edited_at", "hidden_at"},
		"discussions":         {"created_at", "updated_at"},
		"discussion_threads":  {"created_at", "edited_at", "hidden_at"},
		"discussion_comments": {"created_at", "edited_at", "hidden_at"},
		"changes":             {"created_at"},
		"pull_requests":       {"created_at", "updated_at", "closed_at"},
		"pr_comments":         {"created_at", "edited_at", "hidden_at"},
	}
	for table, names := range columns {
		var exists int
		if err := tx.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", table).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			continue
		}
		for _, name := range names {
			var hasColumn int
			if err := tx.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM pragma_table_info('"+table+"') WHERE name = ?", name).Scan(&hasColumn); err != nil {
				return err
			}
			if hasColumn == 0 {
				continue
			}
			if _, err := tx.ExecContext(ctx,
				"UPDATE "+table+" SET "+name+" = datetime("+name+", 'unixepoch') WHERE "+name+" IS NOT NULL AND typeof("+name+") = 'integer'"); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrateV10 rebuilds users so password_hash can become nullable legacy
// data and password can hold the Laravel-compatible bcrypt hash. SQLite
// cannot relax NOT NULL with ALTER TABLE, so the table is rebuilt with FKs
// disabled; child rows keep their user ids.
func migrateV10(ctx context.Context, tx *sql.Tx) error {
	var exists int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'users'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	var hasPassword int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'password'").Scan(&hasPassword); err != nil {
		return err
	}
	if hasPassword > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
CREATE TABLE users_new (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE COLLATE NOCASE,
	password_hash TEXT,
	password TEXT,
	created_at DATETIME NOT NULL
);
INSERT INTO users_new(id, name, password_hash, password, created_at)
	SELECT id, name, password_hash, NULL, created_at FROM users;
INSERT INTO sqlite_sequence(name, seq)
	SELECT 'users_new', seq FROM sqlite_sequence
	WHERE name='users' AND NOT EXISTS (SELECT 1 FROM sqlite_sequence WHERE name='users_new');
UPDATE sqlite_sequence SET seq = MAX(seq, IFNULL((SELECT seq FROM sqlite_sequence WHERE name='users'), 0))
	WHERE name='users_new';
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
`)
	return err
}

// migrateV11 adds the nullable remember token Laravel auth uses for its
// remember-me cookie. It is additive, so unlike v10 no table rebuild or FK
// dance is needed.
func migrateV11(ctx context.Context, tx *sql.Tx) error {
	var exists int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'users'").Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return nil
	}
	var hasColumn int
	if err := tx.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'remember_token'").Scan(&hasColumn); err != nil {
		return err
	}
	if hasColumn > 0 {
		return nil
	}
	_, err := tx.ExecContext(ctx, "ALTER TABLE users ADD COLUMN remember_token TEXT")
	return err
}

// migrateWithFKOff runs one migration on a dedicated connection with
// PRAGMA foreign_keys OFF, verifying the result before re-enabling.
// Used for migrations that DROP a parent table (see rebuildNeedsFKOff).
func migrateWithFKOff(ctx context.Context, db *sql.DB, version int) error {
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	// foreign_keys can only change outside a transaction.
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return fmt.Errorf("store: disable foreign keys for migration %d: %w", version+1, err)
	}
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := migrations[version](ctx, tx); err != nil {
		tx.Rollback()
		return fmt.Errorf("store: migrate schema to version %d: %w", version+1, err)
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version+1)); err != nil {
		tx.Rollback()
		return fmt.Errorf("store: stamp schema version %d: %w", version+1, err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// FKs stayed off through the tx; check the rebuilt data before
	// re-enabling, then restore the pragma this connection's DSN set.
	violations := 0
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM pragma_foreign_key_check").Scan(&violations); err != nil {
		return fmt.Errorf("store: foreign key check after migration %d: %w", version+1, err)
	}
	if violations > 0 {
		return fmt.Errorf("store: migration to version %d left %d foreign key violations", version+1, violations)
	}
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("store: re-enable foreign keys: %w", err)
	}
	return nil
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

// MigrateSchema applies every legacy schema migration missing from db.
// Production invokes it through the Laravel migration baseline; the classic
// comparison corpus still invokes it through Open/FromDB.
func MigrateSchema(ctx context.Context, db *sql.DB) error {
	return migrate(ctx, db)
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
	if err := MigrateSchema(ctx, db); err != nil {
		return nil, err
	}
	if err := ensureLegacySessionsSchema(ctx, db); err != nil {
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

func ensureLegacySessionsSchema(ctx context.Context, db *sql.DB) error {
	_, err := db.ExecContext(ctx, legacySessionsDDL)
	if err != nil {
		return fmt.Errorf("store: ensure legacy sessions schema: %w", err)
	}
	return nil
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

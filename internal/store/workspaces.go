// Workspaces: GitHub-repository-like containers (see the frozen baseline in
// database/legacyschema). Every issue and discussion belongs to exactly one workspace; deleting a workspace cascades to its contents like a
// GitHub repository deletion. Design: docs/sketch/ja/workspaces.md.
package store

import (
	"context"
	"database/sql"
	"errors"

	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	sqliteDriver "modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

// Frozen compatibility vocabulary lives in legacycontract. Aliases keep the
// classic store API stable while API/CLI boundaries migrate to the owner.
var ErrDuplicateSlug = legacycontract.ErrDuplicateSlug
var ErrLastWorkspace = legacycontract.ErrLastWorkspace

const DefaultWorkspaceSlug = legacycontract.DefaultWorkspaceSlug

type Workspace = legacycontract.Workspace
type WorkspaceInput = legacycontract.WorkspaceInput

// ListWorkspaces returns every workspace ordered by slug, each with its
// issue and discussion counts populated.
func (s *Store) ListWorkspaces(ctx context.Context) ([]*Workspace, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT w.id, w.slug, w.name, w.description, w.created_at,
			(SELECT COUNT(*) FROM issues i WHERE i.workspace_id = w.id),
			(SELECT COUNT(*) FROM discussions d WHERE d.workspace_id = w.id)
		FROM workspaces w ORDER BY w.slug`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Workspace
	for rows.Next() {
		ws, err := scanWorkspace(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// WorkspaceRefBySlug returns one workspace by slug without counting its
// contents. Hot scoped routes use this lookup; screens that display counts
// should use WorkspaceBySlug or ListWorkspaces instead.
func (s *Store) WorkspaceRefBySlug(ctx context.Context, slug string) (*Workspace, error) {
	ws, err := scanWorkspaceRef(s.db.QueryRowContext(ctx,
		`SELECT w.id, w.slug, w.name, w.description, w.created_at
		FROM workspaces w WHERE w.slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// WorkspaceBySlug returns one workspace by slug, or ErrNotFound.
func (s *Store) WorkspaceBySlug(ctx context.Context, slug string) (*Workspace, error) {
	return s.findWorkspace(ctx, "slug", slug)
}

// WorkspaceByID returns one workspace by id, or ErrNotFound.
func (s *Store) WorkspaceByID(ctx context.Context, id int64) (*Workspace, error) {
	return s.findWorkspace(ctx, "id", id)
}

func (s *Store) findWorkspace(ctx context.Context, col string, key any) (*Workspace, error) {
	ws, err := scanWorkspace(s.db.QueryRowContext(ctx,
		`SELECT w.id, w.slug, w.name, w.description, w.created_at,
			(SELECT COUNT(*) FROM issues i WHERE i.workspace_id = w.id),
			(SELECT COUNT(*) FROM discussions d WHERE d.workspace_id = w.id)
		FROM workspaces w WHERE w.`+col+` = ?`, key))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return ws, nil
}

// CreateWorkspace inserts a workspace and returns its id. Returns
// ErrDuplicateSlug when the slug is taken.
func (s *Store) CreateWorkspace(ctx context.Context, in WorkspaceInput) (int64, error) {
	name := in.Name
	if name == "" {
		name = in.Slug
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	res, err := tx.ExecContext(ctx,
		"INSERT INTO workspaces(slug, name, description, created_at) VALUES(?, ?, ?, ?)",
		in.Slug, name, in.Description, sqliteNow())
	if err != nil {
		var sqliteErr *sqliteDriver.Error
		if errors.As(err, &sqliteErr) && sqliteErr.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
			return 0, ErrDuplicateSlug
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := s.commitTx(ctx, tx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindNew, Target: id}); err != nil {
		return 0, err
	}
	return id, nil
}

// DeleteWorkspace removes the workspace; its issues and discussions — and
// through them their comments, threads, replies and label links — go via
// ON DELETE CASCADE. Returns ErrNotFound for an unknown slug and
// ErrLastWorkspace when it is the only workspace left.
func (s *Store) DeleteWorkspace(ctx context.Context, slug string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var id int64
	err = tx.QueryRowContext(ctx, "SELECT id FROM workspaces WHERE slug = ?", slug).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	var n int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM workspaces").Scan(&n); err != nil {
		return err
	}
	if n <= 1 {
		return ErrLastWorkspace
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM workspaces WHERE id = ?", id); err != nil {
		return err
	}
	return s.commitTx(ctx, tx, liveupdates.Change{Topic: liveupdates.WorkspacesTopic, Kind: liveupdates.KindDelete, Target: id})
}

// EnsureDefaultWorkspace creates the 'default' workspace, but only when
// no workspaces exist at all — it never resurrects a deliberately deleted
// default while other workspaces remain. init and server startup both
// call this so an emptied tracker regains a container.
func (s *Store) EnsureDefaultWorkspace(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO workspaces(slug, name, description, created_at)
	SELECT 'default', 'default', 'Default workspace.', ?
	WHERE NOT EXISTS (SELECT 1 FROM workspaces)`, sqliteNow())
	return err
}

func scanWorkspaceRef(s scanner) (*Workspace, error) {
	var w Workspace
	var ts nullSQLiteTime
	if err := s.Scan(&w.ID, &w.Slug, &w.Name, &w.Description, &ts); err != nil {
		return nil, err
	}
	w.CreatedAt = ts.Time
	return &w, nil
}

func scanWorkspace(s scanner) (*Workspace, error) {
	var w Workspace
	var ts nullSQLiteTime
	if err := s.Scan(&w.ID, &w.Slug, &w.Name, &w.Description, &ts,
		&w.IssueCount, &w.DiscussionCount); err != nil {
		return nil, err
	}
	w.CreatedAt = ts.Time
	return &w, nil
}

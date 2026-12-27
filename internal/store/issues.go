//declscope:namespace issue

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Issue is a single tracker entry belonging to one workspace. Labels is
// populated by read methods. Author is the posting account, or nil for an
// anonymous post.
type Issue struct {
	ID          int64
	WorkspaceID int64
	Title       string
	Body        string
	Status      string // StatusOpen or StatusClosed
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Labels      []Label
	Author      *User
}

// Comment is a plaintext comment on an issue, shown in chronological order.
type Comment struct {
	ID        int64
	IssueID   int64
	Body      string
	Version   int64
	CreatedAt time.Time
	Author    *User
	Moderation
}

// IssueInput carries validated form values for create/update.
type IssueInput struct {
	Title    string
	Body     string
	LabelIDs []int64
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the update conditional on the row still carrying that version.
	ExpectedVersion int64
}

// ListFilter controls ListIssues. Zero values apply the defaults documented
// per field.
type ListFilter struct {
	Status  string // "" means StatusOpen; "all" disables status filtering
	Query   string // case-insensitive substring match on title OR body
	LabelID int64  // 0 means no label filter
	Sort    string // "newest" (default, created_at DESC) or "oldest" (ASC)
	Page    int    // 1-based; invalid or absurd values fall back to 1
	PerPage int    // <= 0 defaults to 20; absurd values are capped
}

// ListIssues returns the page of issues in workspace wsID matching f
// (each with Labels populated) and the total number of matching issues
// before pagination.
func (s *Store) ListIssues(ctx context.Context, wsID int64, f ListFilter) ([]*Issue, int, error) {
	var conds []string
	var args []any

	conds = append(conds, "i.workspace_id = ?")
	args = append(args, wsID)

	search := ParseIssueSearchQuery(f.Query)
	status := f.Status
	if status == "" {
		status = StatusOpen
		if len(search.Statuses) > 0 {
			status = "all"
		}
	}
	if status != "all" {
		conds = append(conds, "i.status = ?")
		args = append(args, status)
	}
	if len(search.Statuses) > 1 {
		// One issue cannot carry two statuses; repeated conflicting is:
		// qualifiers are ANDed and therefore match nothing.
		conds = append(conds, "1 = 0")
	} else if len(search.Statuses) == 1 {
		conds = append(conds, "i.status = ?")
		args = append(args, search.Statuses[0])
	}
	for _, term := range search.Terms {
		conds = append(conds, "(instr(lower(i.title), lower(?)) > 0 OR instr(lower(i.body), lower(?)) > 0)")
		args = append(args, term, term)
	}
	for _, name := range search.Labels {
		conds = append(conds, `EXISTS (
			SELECT 1 FROM issue_labels il JOIN labels l ON l.id = il.label_id
			WHERE il.issue_id = i.id AND l.kind = ? AND lower(l.name) = lower(?)
			AND (l.workspace_id IS NULL OR l.workspace_id = ?))`)
		args = append(args, KindLabelIssue, name, wsID)
	}
	for _, name := range search.Authors {
		conds = append(conds, "EXISTS (SELECT 1 FROM users ua WHERE ua.id = i.author_id AND ua.name = ?)")
		args = append(args, name)
	}
	if f.LabelID > 0 {
		conds = append(conds, "EXISTS (SELECT 1 FROM issue_labels il WHERE il.issue_id = i.id AND il.label_id = ?)")
		args = append(args, f.LabelID)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM issues i"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dir := "DESC"
	if f.Sort == "oldest" {
		dir = "ASC"
	}
	page, perPage := normalizePage(f.Page, f.PerPage)

	q := `SELECT i.id, i.workspace_id, i.title, i.body, i.status, i.created_at, i.updated_at, i.version,
		u.id, u.name, u.created_at, u.created_via, u.avatar_key
		FROM issues i LEFT JOIN users u ON u.id = i.author_id` + where +
		" ORDER BY i.created_at " + dir + ", i.id " + dir + " LIMIT ? OFFSET ?"
	rows, err := s.db.QueryContext(ctx, q, append(args, perPage, int64(page-1)*int64(perPage))...)
	if err != nil {
		return nil, 0, err
	}
	var issues []*Issue
	for rows.Next() {
		i, err := scanIssue(rows)
		if err != nil {
			rows.Close()
			return nil, 0, err
		}
		issues = append(issues, i)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, 0, err
	}
	rows.Close()

	if err := s.attachLabels(ctx, issues); err != nil {
		return nil, 0, err
	}
	return issues, total, nil
}

// GetIssue returns one issue with Labels, or ErrNotFound. The lookup is
// global — callers that need workspace scoping compare Issue.WorkspaceID
// against their context.
func (s *Store) GetIssue(ctx context.Context, id int64) (*Issue, error) {
	i, err := scanIssue(s.db.QueryRowContext(ctx,
		`SELECT i.id, i.workspace_id, i.title, i.body, i.status, i.created_at, i.updated_at, i.version,
			u.id, u.name, u.created_at, u.created_via, u.avatar_key
			FROM issues i LEFT JOIN users u ON u.id = i.author_id WHERE i.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.attachLabels(ctx, []*Issue{i}); err != nil {
		return nil, err
	}
	return i, nil
}

// GetIssueInWorkspace is GetIssue scoped to wsID: a right id in another
// workspace is the same ErrNotFound as a missing id.
func (s *Store) GetIssueInWorkspace(ctx context.Context, wsID, id int64) (*Issue, error) {
	i, err := scanIssue(s.db.QueryRowContext(ctx,
		`SELECT i.id, i.workspace_id, i.title, i.body, i.status, i.created_at, i.updated_at, i.version,
			u.id, u.name, u.created_at, u.created_via, u.avatar_key
			FROM issues i LEFT JOIN users u ON u.id = i.author_id
			WHERE i.id = ? AND i.workspace_id = ?`, id, wsID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := s.attachLabels(ctx, []*Issue{i}); err != nil {
		return nil, err
	}
	return i, nil
}

// CreateIssue inserts an open issue in workspace wsID and returns its
// new ID (also the issue number; IDs are never reused and stay global
// across workspaces). authorID is the posting user's ID, or 0 for an
// anonymous post.
func (s *Store) CreateIssue(ctx context.Context, wsID int64, in IssueInput, authorID int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := time.Now().UTC().Unix()
	res, err := tx.ExecContext(ctx,
		"INSERT INTO issues(workspace_id, title, body, status, created_at, updated_at, author_id) VALUES(?, ?, ?, ?, ?, ?, ?)",
		wsID, in.Title, in.Body, StatusOpen, now, now, nullZeroID(authorID))
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := setIssueLabels(ctx, tx, id, wsID, in.LabelIDs); err != nil {
		return 0, err
	}
	if err := s.commitTx(ctx, tx,
		events.Change{Topic: events.IssuesTopic, Kind: events.KindNew, Target: id},
		workspaceCountsChange(wsID)); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateIssue replaces title/body/labels and bumps UpdatedAt. Returns
// ErrNotFound if the issue does not exist.
func (s *Store) UpdateIssue(ctx context.Context, id int64, in IssueInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := "UPDATE issues SET title = ?, body = ?, version = version + 1, updated_at = ? WHERE id = ?"
	args := []any{in.Title, in.Body, time.Now().UTC().Unix(), id}
	if in.ExpectedVersion > 0 {
		query += " AND version = ?"
		args = append(args, in.ExpectedVersion)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if in.ExpectedVersion > 0 {
		if err := checkVersionedAffected(ctx, tx, res,
			"SELECT version FROM issues WHERE id = ?", id); err != nil {
			return err
		}
	} else if err := checkAffected(res); err != nil {
		return err
	}
	var wsID int64
	if err := tx.QueryRowContext(ctx, "SELECT workspace_id FROM issues WHERE id = ?", id).Scan(&wsID); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	if err := setIssueLabels(ctx, tx, id, wsID, in.LabelIDs); err != nil {
		return err
	}
	if err := s.commitTx(ctx, tx,
		events.Change{Topic: events.IssueTopic(id), Kind: events.KindEdit, Target: id},
		events.Change{Topic: events.IssuesTopic, Kind: events.KindEdit, Target: id}); err != nil {
		return err
	}
	return nil
}

// IssuePatch is a partial issue update. Nil Title/Body leave the stored
// value unchanged; SetLabels controls whether LabelIDs replaces the label
// set (including with an empty slice).
type IssuePatch struct {
	Title     *string
	Body      *string
	LabelIDs  []int64
	SetLabels bool
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the patch conditional on the row still carrying that version.
	ExpectedVersion int64
}

func patchString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

// PatchIssueInWorkspace applies patch to an issue scoped to wsID without
// first loading it. As with UpdateIssue, updated_at bumps even when the
// patch only rewrites the same values. ErrNotFound covers both a missing
// issue and an issue in another workspace.
func (s *Store) PatchIssueInWorkspace(ctx context.Context, wsID, id int64, patch IssuePatch) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	query := `UPDATE issues SET title = COALESCE(?, title), body = COALESCE(?, body),
			version = version + 1, updated_at = ?
			WHERE id = ? AND workspace_id = ?`
	args := []any{patchString(patch.Title), patchString(patch.Body), time.Now().UTC().Unix(), id, wsID}
	if patch.ExpectedVersion > 0 {
		query += " AND version = ?"
		args = append(args, patch.ExpectedVersion)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if patch.ExpectedVersion > 0 {
		if err := checkVersionedAffected(ctx, tx, res,
			"SELECT version FROM issues WHERE id = ? AND workspace_id = ?", id, wsID); err != nil {
			return err
		}
	} else if err := checkAffected(res); err != nil {
		return err
	}
	if patch.SetLabels {
		if err := setIssueLabels(ctx, tx, id, wsID, patch.LabelIDs); err != nil {
			return err
		}
	}
	if err := s.commitTx(ctx, tx,
		events.Change{Topic: events.IssueTopic(id), Kind: events.KindEdit, Target: id},
		events.Change{Topic: events.IssuesTopic, Kind: events.KindEdit, Target: id}); err != nil {
		return err
	}
	return nil
}

// SetIssueStatus sets status to StatusOpen or StatusClosed. Returns
// ErrNotFound if the issue does not exist.
func (s *Store) SetIssueStatus(ctx context.Context, id int64, status string) error {
	if status != StatusOpen && status != StatusClosed {
		return fmt.Errorf("store: invalid status %q", status)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// updated_at is bumped only when the status actually changes; a no-op
	// post (e.g. closing an already-closed issue) leaves it alone. The
	// updated_at clause precedes the status assignment so the CASE compares
	// against the pre-update status. An existing row always matches the
	// UPDATE, so RowsAffected still reports 0 only when the issue is missing.
	res, err := tx.ExecContext(ctx,
		"UPDATE issues SET updated_at = CASE WHEN status != ? THEN ? ELSE updated_at END, status = ? WHERE id = ?",
		status, time.Now().UTC().Unix(), status, id)
	if err != nil {
		return err
	}
	if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		events.Change{Topic: events.IssueTopic(id), Kind: events.KindStatus, Target: id},
		events.Change{Topic: events.IssuesTopic, Kind: events.KindStatus, Target: id})
}

// DeleteIssue removes the issue along with its comments and label links.
// Returns ErrNotFound if the issue does not exist.
func (s *Store) DeleteIssue(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var wsID int64
	if err := tx.QueryRowContext(ctx, "SELECT workspace_id FROM issues WHERE id = ?", id).Scan(&wsID); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, "DELETE FROM issues WHERE id = ?", id)
	if err != nil {
		return err
	}
	if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		events.Change{Topic: events.IssueTopic(id), Kind: events.KindDelete, Target: id},
		events.Change{Topic: events.IssuesTopic, Kind: events.KindDelete, Target: id},
		workspaceCountsChange(wsID))
}

// ListComments returns comments for an issue in chronological order.
func (s *Store) ListComments(ctx context.Context, issueID int64) ([]*Comment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT c.id, c.issue_id, c.body, c.created_at, c.version,
			c.edited_at, c.hidden_at, c.hidden_reason,
			u.id, u.name, u.created_at, u.created_via, u.avatar_key
			FROM comments c LEFT JOIN users u ON u.id = c.author_id
			WHERE c.issue_id = ? ORDER BY c.created_at ASC, c.id ASC`,
		issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []*Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetComment returns one comment scoped to its issue, or ErrNotFound.
func (s *Store) GetComment(ctx context.Context, issueID, commentID int64) (*Comment, error) {
	c, err := scanComment(s.db.QueryRowContext(ctx,
		`SELECT c.id, c.issue_id, c.body, c.created_at, c.version,
			c.edited_at, c.hidden_at, c.hidden_reason,
			u.id, u.name, u.created_at, u.created_via, u.avatar_key
			FROM comments c LEFT JOIN users u ON u.id = c.author_id
			WHERE c.issue_id = ? AND c.id = ?`, issueID, commentID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// CreateComment appends a comment. Returns ErrNotFound if the issue is
// missing. authorID is the posting user's ID, or 0 for an anonymous post.
func (s *Store) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM issues WHERE id = ?", issueID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	now := time.Now().UTC().Unix()
	res, err := tx.ExecContext(ctx,
		"INSERT INTO comments(issue_id, body, created_at, author_id) VALUES(?, ?, ?, ?)",
		issueID, body, now, nullZeroID(authorID))
	if err != nil {
		return 0, err
	}
	// A new comment is activity on the issue, so bump its updated_at with
	// the comment's timestamp.
	if _, err := tx.ExecContext(ctx,
		"UPDATE issues SET updated_at = ? WHERE id = ?", now, issueID); err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := s.commitTx(ctx, tx, events.Change{Topic: events.IssueTopic(issueID), Kind: events.KindComment, Target: id}); err != nil {
		return 0, err
	}
	return id, nil
}

// attachLabels populates Labels on each issue with a single grouped query.
func (s *Store) attachLabels(ctx context.Context, issues []*Issue) error {
	if len(issues) == 0 {
		return nil
	}
	byID := make(map[int64]*Issue, len(issues))
	ph := make([]string, len(issues))
	args := make([]any, len(issues))
	for i, is := range issues {
		byID[is.ID] = is
		ph[i] = "?"
		args[i] = is.ID
	}
	q := `SELECT il.issue_id, l.id, l.name, l.color, l.kind, COALESCE(l.workspace_id, 0), l.version, l.archived
		FROM issue_labels il JOIN labels l ON l.id = il.label_id
		WHERE il.issue_id IN (` + strings.Join(ph, ",") + `) ORDER BY l.name`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var issueID int64
		var l Label
		if err := rows.Scan(&issueID, &l.ID, &l.Name, &l.Color, &l.Kind, &l.WorkspaceID, &l.Version, &l.Archived); err != nil {
			return err
		}
		if is := byID[issueID]; is != nil {
			is.Labels = append(is.Labels, l)
		}
	}
	return rows.Err()
}

// setIssueLabels replaces the label set of an issue inside tx.
// Attachments to archived labels survive the replace: they are not
// selectable in pickers, so an unrelated edit cannot carry them and must
// not drop them. Only master (workspace_id NULL) and the issue's own
// workspace labels may be attached.
func setIssueLabels(ctx context.Context, tx *sql.Tx, issueID, wsID int64, labelIDs []int64) error {
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM issue_labels WHERE issue_id = ? AND label_id NOT IN (SELECT id FROM labels WHERE archived = 1)",
		issueID); err != nil {
		return err
	}
	for _, lid := range labelIDs {
		// Label ids that do not exist in labels make the SELECT yield no
		// row (nothing inserted); duplicates hit the PRIMARY KEY conflict
		// that OR IGNORE skips. Both are silently dropped rather than
		// failing with a constraint error.
		if _, err := tx.ExecContext(ctx,
			`INSERT OR IGNORE INTO issue_labels(issue_id, label_id)
				SELECT ?, id FROM labels WHERE id = ? AND kind = '`+KindLabelIssue+`' AND archived = 0
				AND (workspace_id IS NULL OR workspace_id = ?)`,
			issueID, lid, wsID); err != nil {
			return err
		}
	}
	return nil
}

func scanIssue(s rowScanner) (*Issue, error) {
	var i Issue
	var c, u int64
	var aid sql.NullInt64
	var aname sql.NullString
	var acreated sql.NullInt64
	var acreatedVia sql.NullString
	var aavatar sql.NullString
	if err := s.Scan(&i.ID, &i.WorkspaceID, &i.Title, &i.Body, &i.Status, &c, &u, &i.Version, &aid, &aname, &acreated, &acreatedVia, &aavatar); err != nil {
		return nil, err
	}
	i.CreatedAt = time.Unix(c, 0).UTC()
	i.UpdatedAt = time.Unix(u, 0).UTC()
	i.Author = scanAuthor(aid, aname, acreated, acreatedVia, aavatar)
	return &i, nil
}

func scanComment(s rowScanner) (*Comment, error) {
	var c Comment
	var ts int64
	var ed, hid sql.NullInt64
	var reason sql.NullString
	var aid sql.NullInt64
	var aname sql.NullString
	var acreated sql.NullInt64
	var acreatedVia sql.NullString
	var aavatar sql.NullString
	if err := s.Scan(&c.ID, &c.IssueID, &c.Body, &ts, &c.Version, &ed, &hid, &reason, &aid, &aname, &acreated, &acreatedVia, &aavatar); err != nil {
		return nil, err
	}
	c.CreatedAt = time.Unix(ts, 0).UTC()
	c.Moderation = scanModeration(ed, hid, reason)
	c.Author = scanAuthor(aid, aname, acreated, acreatedVia, aavatar)
	return &c, nil
}

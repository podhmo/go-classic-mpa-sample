// Pull requests: a DB row is the PR's identity — (base_ref, head_ref)
// plus conversation data — while commits, diffs and conflicts are always
// computed from git on the fly (docs/sketch/ja/pull-requests.md). Closing
// records the final SHAs so the diff stays reproducible; the git side
// pins refs/zatudan/pr/<id>/head to keep the commits reachable, and that
// pin is applied through the create/close/merge calls below.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
)

const (
	PRStatusOpen   = legacycontract.PRStatusOpen
	PRStatusClosed = legacycontract.PRStatusClosed
	PRStatusMerged = legacycontract.PRStatusMerged
)

var (
	ErrDuplicatePR         = legacycontract.ErrDuplicatePR
	ErrInvalidPRTransition = legacycontract.ErrInvalidPRTransition
	ErrMergeInProgress     = legacycontract.ErrMergeInProgress
	ErrPinFailed           = legacycontract.ErrPinFailed
	ErrSameRef             = legacycontract.ErrSameRef
	ErrInvalidAnchor       = legacycontract.ErrInvalidAnchor
)

type PullRequest = legacycontract.PullRequest
type PRComment = legacycontract.PRComment
type PRInput = legacycontract.PRInput
type PRCommentInput = legacycontract.PRCommentInput
type PRListFilter = legacycontract.PRListFilter

// prColumns lists pull_requests in SELECT order shared by the scans.
const prColumns = `p.id, p.base_ref, p.head_ref, p.title, p.body, p.status,
	p.base_sha, p.head_sha, p.merge_base_sha, p.merge_sha, p.merge_method,
	p.created_at, p.updated_at, p.closed_at, p.version,
	u.id, u.name, u.created_at`

// ListPullRequests returns the page matching f plus the total before
// pagination. PRs are a top-level resource — no workspace filter.
func (s *Store) ListPullRequests(ctx context.Context, f PRListFilter) ([]*PullRequest, int, error) {
	var conds []string
	var args []any
	switch f.Status {
	case "", PRStatusOpen:
		conds = append(conds, "p.status = 'open'")
	case "all":
	case PRStatusClosed, PRStatusMerged:
		conds = append(conds, "p.status = ?")
		args = append(args, f.Status)
	default:
		// Unknown filters behave like "all" rather than erroring, the
		// same tolerance the issue list's ?status= shows.
	}
	if f.Query != "" {
		conds = append(conds, "(instr(lower(p.title), lower(?)) > 0 OR instr(lower(p.body), lower(?)) > 0)")
		args = append(args, f.Query, f.Query)
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int
	if err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM pull_requests p"+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	dir := "DESC"
	if f.Sort == "oldest" {
		dir = "ASC"
	}
	page, perPage := normalizePage(f.Page, f.PerPage)
	q := `SELECT ` + prColumns + `
		FROM pull_requests p LEFT JOIN users u ON u.id = p.author_id` + where +
		" ORDER BY p.created_at " + dir + ", p.id " + dir + " LIMIT ? OFFSET ?"
	rows, err := s.db.QueryContext(ctx, q, append(args, perPage, int64(page-1)*int64(perPage))...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var out []*PullRequest
	for rows.Next() {
		p, err := scanPullRequest(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// GetPullRequest returns one PR or ErrNotFound.
func (s *Store) GetPullRequest(ctx context.Context, id int64) (*PullRequest, error) {
	p, err := scanPullRequest(s.db.QueryRowContext(ctx,
		`SELECT `+prColumns+`
		FROM pull_requests p LEFT JOIN users u ON u.id = p.author_id
		WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// CreatePullRequest inserts an open PR and returns its id. pin is invoked
// after the row commits — a failed pin leaves the PR visible and returns
// ErrPinFailed with the valid id so callers can offer repair instead of
// rolling user-visible state back. base == head is rejected before
// insert; a second open PR for the same pair reports ErrDuplicatePR via
// the partial unique index.
func (s *Store) CreatePullRequest(ctx context.Context, in PRInput, authorID int64, pin func(prID int64) error) (int64, error) {
	if in.BaseRef == in.HeadRef {
		return 0, ErrSameRef
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	now := sqliteNow()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO pull_requests(base_ref, head_ref, title, body, base_sha, head_sha, author_id, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		in.BaseRef, in.HeadRef, in.Title, in.Body, in.BaseSHA, in.HeadSHA, nullID(authorID), now, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrDuplicatePR
		}
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindNew, Target: id}); err != nil {
		return 0, err
	}
	if pin != nil {
		if err := pin(id); err != nil {
			return id, errors.Join(ErrPinFailed, err)
		}
	}
	return id, nil
}

// UpdatePullRequest replaces title/body and bumps UpdatedAt. Refs are
// immutable after creation (the pin and the live resolution both assume
// it), matching the sketch's "edit = メタデータ" scope.
func (s *Store) UpdatePullRequest(ctx context.Context, id int64, in PRInput) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	query := "UPDATE pull_requests SET title = ?, body = ?, version = version + 1, updated_at = ? WHERE id = ?"
	args := []any{in.Title, in.Body, sqliteNow(), id}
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
			"SELECT version FROM pull_requests WHERE id = ?", id); err != nil {
			return err
		}
	} else if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindEdit, Target: id})
}

// DeletePullRequest removes the PR and its comments (CASCADE).
func (s *Store) DeletePullRequest(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := formatSQLiteTime(time.Now().UTC())
	res, err := tx.ExecContext(ctx,
		"DELETE FROM pull_requests WHERE id = ? AND (merge_expires_at IS NULL OR merge_expires_at <= ?)", id, now)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var expires nullSQLiteTime
		err := tx.QueryRowContext(ctx,
			"SELECT merge_expires_at FROM pull_requests WHERE id = ?", id).Scan(&expires)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if expires.Valid && expires.Time.After(time.Now().UTC()) {
			return ErrMergeInProgress
		}
		return ErrInvalidPRTransition
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindDelete, Target: id},
		liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindDelete, Target: id})
}

// ClosePullRequest records the final head/merge-base resolution and moves
// open → closed. headSHA/mergeBaseSHA are resolved by the caller first so
// the stored values and the pin update describe the same moment.
// ErrInvalidPRTransition when the PR is not open.
func (s *Store) ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	nowText := formatSQLiteTime(time.Now().UTC())
	res, err := tx.ExecContext(ctx,
		`UPDATE pull_requests SET status = 'closed', head_sha = ?, merge_base_sha = ?,
			updated_at = ?, closed_at = ? WHERE id = ? AND status = 'open'
			AND (merge_expires_at IS NULL OR merge_expires_at <= ?)`,
		headSHA, mergeBaseSHA, nowText, nowText, id, nowText)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// Existence must be probed through the tx: :memory: pins a
		// single connection, so s.db queries would deadlock here.
		var status string
		var expires nullSQLiteTime
		err := tx.QueryRowContext(ctx,
			"SELECT status, merge_expires_at FROM pull_requests WHERE id = ?", id).Scan(&status, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status == PRStatusOpen && expires.Valid && expires.Time.After(time.Now().UTC()) {
			return ErrMergeInProgress
		}
		return ErrInvalidPRTransition
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id},
		liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
}

// ReopenPullRequest moves closed → open, clearing closed_at. Merged is
// terminal — ErrInvalidPRTransition there and from open.
func (s *Store) ReopenPullRequest(ctx context.Context, id int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		`UPDATE pull_requests SET status = 'open', updated_at = ?, closed_at = NULL
			WHERE id = ? AND status = 'closed'`,
		sqliteNow(), id)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicatePR
		}
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// Existence must be probed through the tx: :memory: pins a
		// single connection, so s.db queries would deadlock here.
		var one int
		err := tx.QueryRowContext(ctx,
			"SELECT 1 FROM pull_requests WHERE id = ?", id).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return ErrInvalidPRTransition
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id},
		liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
}

// mergeLease bounds a merge reservation. Callers give the git operation a
// shorter deadline, so an unexpired reservation normally means its owner is
// still running; expiry is the minimal crash-recovery mechanism.
const (
	mergeLease      = 5 * time.Minute
	MergeGitTimeout = legacycontract.MergeGitTimeout
)

// ReserveMerge takes the cross-process merge reservation for an open pull
// request and returns its ownership token. The token is random and independent of the
// reservation expiry, so datetime precision never affects ownership equality.
func (s *Store) ReserveMerge(ctx context.Context, id int64) (int64, error) {
	now := time.Now().UTC()
	tokenN, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	if err != nil {
		return 0, err
	}
	token := tokenN.Int64() + 1
	expires := formatSQLiteTime(now.Add(mergeLease))
	nowText := formatSQLiteTime(now)
	res, err := s.db.ExecContext(ctx,
		`UPDATE pull_requests SET merge_token = ?, merge_expires_at = ?
			WHERE id = ? AND status = 'open' AND (merge_expires_at IS NULL OR merge_expires_at <= ?)`,
		token, expires, id, nowText)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n > 0 {
		return token, nil
	}
	var status string
	err = s.db.QueryRowContext(ctx,
		"SELECT status FROM pull_requests WHERE id = ?", id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if status != PRStatusOpen {
		return 0, ErrInvalidPRTransition
	}
	return 0, ErrMergeInProgress
}

// ReleaseMerge releases token's reservation. It is a no-op when the token
// no longer owns the row, so a stale owner cannot clear a newer lease.
func (s *Store) ReleaseMerge(ctx context.Context, id int64, token int64) error {
	_, err := s.db.ExecContext(ctx,
		"UPDATE pull_requests SET merge_token = NULL, merge_expires_at = NULL WHERE id = ? AND merge_token = ?",
		id, token)
	return err
}

type PRMergeInfo = legacycontract.PRMergeInfo

// MarkMerged moves open → merged with the merge's resulting SHAs.
// ErrInvalidPRTransition when the PR is not open.
func (s *Store) MarkMerged(ctx context.Context, id int64, info PRMergeInfo) error {
	return s.MarkMergedWithReservation(ctx, id, info, 0)
}

// MarkMergedWithReservation is MarkMerged restricted to the process holding
// token's merge reservation when token is positive; it also clears that
// reservation in the same write as the status transition.
func (s *Store) MarkMergedWithReservation(ctx context.Context, id int64, info PRMergeInfo, token int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := sqliteNow()
	query := `UPDATE pull_requests SET status = 'merged', merge_sha = ?, merge_method = ?,
		head_sha = ?, merge_base_sha = ?, merge_token = NULL, merge_expires_at = NULL, updated_at = ?, closed_at = ?
		WHERE id = ? AND status = 'open'`
	if token == 0 {
		query += " AND (merge_expires_at IS NULL OR merge_expires_at <= ?)"
	}
	args := []any{info.MergeSHA, info.MergeMethod, info.HeadSHA, info.MergeBaseSHA, now, now, id}
	if token > 0 {
		query += " AND merge_token = ?"
		args = append(args, token)
	} else {
		args = append(args, now)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// Existence must be probed through the tx: :memory: pins a
		// single connection, so s.db queries would deadlock here.
		var status string
		var mergeToken sql.NullInt64
		var expires nullSQLiteTime
		err := tx.QueryRowContext(ctx,
			"SELECT status, merge_token, merge_expires_at FROM pull_requests WHERE id = ?", id).Scan(&status, &mergeToken, &expires)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if status != PRStatusOpen {
			return ErrInvalidPRTransition
		}
		if (token > 0 && (!mergeToken.Valid || mergeToken.Int64 != token)) || (token == 0 && expires.Valid && expires.Time.After(time.Now().UTC())) {
			return ErrMergeInProgress
		}
		return ErrInvalidPRTransition
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(id), Kind: liveupdates.KindStatus, Target: id},
		liveupdates.Change{Topic: liveupdates.PullsTopic, Kind: liveupdates.KindStatus, Target: id})
}

// prCommentColumns lists pr_comments in the order scanPRComment expects
// (moderation triple sits before the author columns like everywhere).
const prCommentColumns = `c.id, c.pr_id, c.path, c.line, c.side, c.anchor_sha, c.diff_snippet, c.body,
	c.edited_at, c.hidden_at, c.hidden_reason, c.created_at, c.version,
	u.id, u.name, u.created_at`

// ListPRComments returns the PR's conversation in chronological order —
// plain comments and anchored review comments share one timeline.
func (s *Store) ListPRComments(ctx context.Context, prID int64) ([]*PRComment, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT `+prCommentColumns+`
		FROM pr_comments c LEFT JOIN users u ON u.id = c.author_id
		WHERE c.pr_id = ? ORDER BY c.created_at ASC, c.id ASC`, prID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*PRComment
	for rows.Next() {
		c, err := scanPRComment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetPRComment returns one comment scoped to its PR, or ErrNotFound.
func (s *Store) GetPRComment(ctx context.Context, prID, commentID int64) (*PRComment, error) {
	c, err := scanPRComment(s.db.QueryRowContext(ctx,
		`SELECT `+prCommentColumns+`
		FROM pr_comments c LEFT JOIN users u ON u.id = c.author_id
		WHERE c.pr_id = ? AND c.id = ?`, prID, commentID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

// CreatePRComment appends a comment and bumps the PR's updated_at (a new
// post is activity — the issue/discussion rule). Anchor consistency
// (path ⇔ line set) is enforced by the schema CHECK; this validates it
// first for a friendlier error. ErrNotFound when the PR is missing.
func (s *Store) CreatePRComment(ctx context.Context, prID int64, in PRCommentInput, authorID int64) (int64, error) {
	if (in.Path == "") != (in.Line == 0) {
		return 0, ErrInvalidAnchor
	}
	side := in.Side
	if side == "" {
		side = "right"
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var exists int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM pull_requests WHERE id = ?", prID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	now := sqliteNow()
	res, err := tx.ExecContext(ctx,
		`INSERT INTO pr_comments(pr_id, path, line, side, anchor_sha, diff_snippet, body, author_id, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		prID, nullStr(in.Path), nullInt(int64(in.Line)), side, nullStr(in.AnchorSHA), nullStr(in.DiffSnippet), in.Body, nullID(authorID), now)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE pull_requests SET updated_at = ? WHERE id = ?", now, prID); err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	if err := s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(prID), Kind: liveupdates.KindComment, Target: id}); err != nil {
		return 0, err
	}
	return id, nil
}

// UpdatePRComment replaces a comment's body, stamping edited_at on a real
// change. ErrNotFound when missing or belonging to a different PR.
func (s *Store) UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error {
	return s.UpdatePRCommentVersion(ctx, prID, commentID, body, 0)
}

// UpdatePRCommentVersion is UpdatePRComment conditional on the row
// version when expectedVersion is positive.
func (s *Store) UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	query := `UPDATE pr_comments SET body = ?, version = version + 1,
			edited_at = CASE WHEN body != ? THEN ? ELSE edited_at END
			WHERE id = ? AND pr_id = ?`
	args := []any{body, body, sqliteNow(), commentID, prID}
	if expectedVersion > 0 {
		query += " AND version = ?"
		args = append(args, expectedVersion)
	}
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if expectedVersion > 0 {
		if err := checkVersionedAffected(ctx, tx, res,
			"SELECT version FROM pr_comments WHERE id = ? AND pr_id = ?", commentID, prID); err != nil {
			return err
		}
	} else if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(prID), Kind: liveupdates.KindComment, Target: commentID})
}

// DeletePRComment removes a comment permanently.
func (s *Store) DeletePRComment(ctx context.Context, prID, commentID int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx,
		"DELETE FROM pr_comments WHERE id = ? AND pr_id = ?", commentID, prID)
	if err != nil {
		return err
	}
	if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(prID), Kind: liveupdates.KindRemove, Target: commentID})
}

// SetPRCommentHidden minimizes a comment with a required reason, or
// restores it when reason is "". ErrInvalidHideReason/ErrNotFound.
func (s *Store) SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := setHidden(ctx, tx, "pr_comments", "pr_id", prID, commentID, reason)
	if err != nil {
		return err
	}
	if err := checkAffected(res); err != nil {
		return err
	}
	return s.commitTx(ctx, tx,
		liveupdates.Change{Topic: liveupdates.PullRequestTopic(prID), Kind: liveupdates.KindComment, Target: commentID})
}

// nullStr maps "" to SQL NULL for the anchor fields whose CHECK needs
// real NULLs.
func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullInt maps 0 to SQL NULL (the anchor's line column).
func nullInt(n int64) any {
	if n == 0 {
		return nil
	}
	return n
}

func scanPullRequest(s scanner) (*PullRequest, error) {
	var p PullRequest
	var baseSHA, headSHA, mbaseSHA, mergeSHA, method sql.NullString
	var created, updated nullSQLiteTime
	var closed nullSQLiteTime
	var aid sql.NullInt64
	var aname sql.NullString
	var acreated nullSQLiteTime
	if err := s.Scan(&p.ID, &p.BaseRef, &p.HeadRef, &p.Title, &p.Body, &p.Status,
		&baseSHA, &headSHA, &mbaseSHA, &mergeSHA, &method,
		&created, &updated, &closed, &p.Version,
		&aid, &aname, &acreated); err != nil {
		return nil, err
	}
	p.BaseSHA, p.HeadSHA = baseSHA.String, headSHA.String
	p.MergeBaseSHA, p.MergeSHA, p.MergeMethod = mbaseSHA.String, mergeSHA.String, method.String
	p.CreatedAt, p.UpdatedAt = created.Time, updated.Time
	if closed.Valid {
		t := closed.Time
		p.ClosedAt = &t
	}
	p.Author = scanUser(aid, aname, acreated)
	return &p, nil
}

func scanPRComment(s scanner) (*PRComment, error) {
	var c PRComment
	var path sql.NullString
	var line sql.NullInt64
	var anchorSHA, snippet sql.NullString
	var ed, hid nullSQLiteTime
	var reason sql.NullString
	var ts nullSQLiteTime
	var aid sql.NullInt64
	var aname sql.NullString
	var acreated nullSQLiteTime
	if err := s.Scan(&c.ID, &c.PRID, &path, &line, &c.Side, &anchorSHA, &snippet, &c.Body,
		&ed, &hid, &reason, &ts, &c.Version,
		&aid, &aname, &acreated); err != nil {
		return nil, err
	}
	c.Path = path.String
	c.Line = int(line.Int64)
	c.AnchorSHA = anchorSHA.String
	c.DiffSnippet = snippet.String
	c.CreatedAt = ts.Time
	c.Moderation = scanModeration(ed, hid, reason)
	c.Author = scanUser(aid, aname, acreated)
	return &c, nil
}

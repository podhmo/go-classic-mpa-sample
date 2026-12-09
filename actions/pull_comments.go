package actions

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
)

var ErrAnchorPath = errors.New("pull comment anchor path is outside the diff")

// PullCommentInput carries the validated body plus optional review anchor.
// Empty Path means a conversation comment; anchored comments carry all of
// Line/Side/AnchorSHA/DiffSnippet as the legacy-compatible projection.
type PullCommentInput struct {
	Body        string
	Path        string
	Line        int
	Side        string
	AnchorSHA   string
	DiffSnippet string
}

func BuildPRComment(ctx context.Context, repo services.PullRepo, pr *models.PullRequest, body, path, line, side string) (PullCommentInput, error) {
	in := PullCommentInput{Body: strings.TrimSpace(body)}
	if path == "" {
		return in, nil
	}

	lineNo, _ := strconv.Atoi(line)
	if err := gitrepo.ValidatePath(path); err != nil || lineNo < 1 ||
		(side != "" && side != "right" && side != "left") {
		return in, ErrInvalidAnchor
	}
	if side == "" {
		side = "right"
	}
	from, to := pullgit.FilesRange(ctx, repo, pr)
	changes, err := repo.ChangedFiles(ctx, from, to)
	inDiff := false
	if err == nil {
		for _, change := range changes {
			if change.NewPath == path || change.OldPath == path {
				inDiff = true
				break
			}
		}
	}
	if err != nil || !inDiff {
		return in, ErrAnchorPath
	}

	in.Path, in.Line, in.Side = path, lineNo, side
	anchorSHA := pr.HeadSHAValue()
	if pr.Open() {
		if sha, err := repo.RevParse(ctx, pr.HeadRef); err == nil {
			anchorSHA = sha
		}
	}
	in.AnchorSHA = anchorSHA
	snippetSHA := anchorSHA
	if side == "left" {
		snippetSHA = pr.MergeBaseSHAValue()
		if pr.Open() {
			if mb, err := repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef); err == nil {
				snippetSHA = mb
			}
		}
	}
	if snippetSHA != "" {
		if snippet, _, err := repo.Snippet(ctx, snippetSHA, path, lineNo, 2); err == nil {
			in.DiffSnippet = snippet
		}
	}
	return in, nil
}

// CreatePRComment appends a conversation or anchored review comment, bumps
// the pull's activity timestamp, and records its invalidation hint atomically.
func CreatePRComment(ctx context.Context, prID int64, in PullCommentInput, authorID int64) (*models.PullComment, error) {
	if (in.Path == "") != (in.Line == 0) {
		return nil, ErrInvalidAnchor
	}
	return db.TransactionValueWithAttempts(ctx, 3, func(ctx context.Context) (*models.PullComment, error) {
		if _, err := model.Find[models.PullRequest](ctx, prID); db.IsNotFound(err) {
			return nil, sql.ErrNoRows
		} else if err != nil {
			return nil, err
		}

		side := in.Side
		if side == "" {
			side = "right"
		}
		comment := &models.PullComment{
			PRID:     prID,
			Side:     side,
			Body:     in.Body,
			AuthorID: nullableID(authorID),
		}
		if in.Path != "" {
			path := in.Path
			line := int64(in.Line)
			comment.Path = &path
			comment.Line = &line
			if in.AnchorSHA != "" {
				anchorSHA := in.AnchorSHA
				comment.AnchorSHA = &anchorSHA
			}
			if in.DiffSnippet != "" {
				snippet := in.DiffSnippet
				comment.DiffSnippet = &snippet
			}
		}
		if err := model.Create(ctx, comment); err != nil {
			return nil, err
		}
		if _, err := db.Exec(ctx, "UPDATE pull_requests SET updated_at = ? WHERE id = ?", comment.CreatedAt, prID); err != nil {
			return nil, err
		}
		if err := RecordChange(ctx, events.Change{Topic: events.PullRequestTopic(prID), Kind: events.KindComment, Target: comment.ID}); err != nil {
			return nil, err
		}
		return comment, nil
	})
}

// UpdatePRComment replaces a comment body with legacy optimistic-concurrency
// semantics, stamping edited_at only when the text changed.
func UpdatePRComment(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		query := db.Table("pr_comments").Where("id", "=", commentID).Where("pr_id", "=", prID)
		if expectedVersion > 0 {
			query = query.Where("version", "=", expectedVersion)
		}
		affected, err := query.Update(ctx, db.Values{
			"body":      body,
			"version":   db.Raw("version + 1"),
			"edited_at": db.Raw("CASE WHEN body != ? THEN ? ELSE edited_at END", body, time.Now().UTC()),
		})
		if err != nil {
			return err
		}
		if affected == 0 {
			exists, err := db.Table("pr_comments").Where("id", "=", commentID).Where("pr_id", "=", prID).Count(ctx)
			if err != nil {
				return err
			}
			if exists == 0 {
				return sql.ErrNoRows
			}
			if expectedVersion > 0 {
				return ErrVersionConflict
			}
			return sql.ErrNoRows
		}
		return RecordChange(ctx, events.Change{Topic: events.PullRequestTopic(prID), Kind: events.KindComment, Target: commentID})
	})
}

// DeletePRComment permanently removes a comment scoped to its pull.
func DeletePRComment(ctx context.Context, prID, commentID int64) error {
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		result, err := db.Exec(ctx, "DELETE FROM pr_comments WHERE id = ? AND pr_id = ?", commentID, prID)
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, events.Change{Topic: events.PullRequestTopic(prID), Kind: events.KindRemove, Target: commentID})
	})
}

// SetPRCommentHidden minimizes a comment with a required reason, or restores
// it when reason is empty. Moderation does not bump pull activity.
func SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error {
	if reason != "" && !moderation.ValidHideReason(reason) {
		return ErrInvalidHideReason
	}
	return db.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		var result sql.Result
		var err error
		if reason == "" {
			result, err = db.Exec(ctx,
				"UPDATE pr_comments SET hidden_at = NULL, hidden_reason = NULL WHERE id = ? AND pr_id = ?",
				commentID, prID)
		} else {
			result, err = db.Exec(ctx,
				"UPDATE pr_comments SET hidden_at = ?, hidden_reason = ? WHERE id = ? AND pr_id = ?",
				time.Now().UTC(), reason, commentID, prID)
		}
		if err != nil {
			return err
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if affected == 0 {
			return sql.ErrNoRows
		}
		return RecordChange(ctx, events.Change{Topic: events.PullRequestTopic(prID), Kind: events.KindComment, Target: commentID})
	})
}

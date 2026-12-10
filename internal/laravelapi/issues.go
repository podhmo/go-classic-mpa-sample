package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
)

// Issues adapts production issue/comment actions and read models to the
// frozen /api/v1 backend shape. Method names intentionally mirror the
// classic store contract so the compatibility handler can use either backend
// without resource-specific branching.
type Issues struct {
	database *db.DB
}

func NewIssues(database *db.DB) *Issues {
	return &Issues{database: database}
}

func (s *Issues) ListIssues(ctx context.Context, wsID int64, f legacycontract.ListFilter) ([]*legacycontract.Issue, int, error) {
	issues, total, err := issueload.ListIssues(s.database.Context(ctx), wsID, legacyconv.IssueFilter(f))
	return legacyconv.Issues(issues), total, err
}

func (s *Issues) GetIssueInWorkspace(ctx context.Context, wsID, id int64) (*legacycontract.Issue, error) {
	issue, err := issueload.IssueInWorkspace(s.database.Context(ctx), wsID, id)
	return legacyconv.Issue(issue), err
}

func (s *Issues) ListComments(ctx context.Context, issueID int64) ([]*legacycontract.Comment, error) {
	comments, err := issueload.ListComments(s.database.Context(ctx), issueID)
	return legacyconv.Comments(comments), err
}

func (s *Issues) GetComment(ctx context.Context, issueID, commentID int64) (*legacycontract.Comment, error) {
	comment, err := issueload.CommentInIssue(s.database.Context(ctx), issueID, commentID)
	return legacyconv.Comment(comment), err
}

func (s *Issues) CreateIssue(ctx context.Context, wsID int64, input legacycontract.IssueInput, authorID int64) (int64, error) {
	issue, err := actions.CreateIssue(s.database.Context(ctx), wsID, legacyconv.IssueInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return issue.ID, nil
}

func (s *Issues) PatchIssueInWorkspace(ctx context.Context, wsID, id int64, patch legacycontract.IssuePatch) error {
	return actions.PatchIssue(s.database.Context(ctx), wsID, id, legacyconv.IssuePatch(patch))
}

func (s *Issues) SetIssueStatus(ctx context.Context, id int64, status string) error {
	return actions.SetIssueStatus(s.database.Context(ctx), id, status)
}

func (s *Issues) DeleteIssue(ctx context.Context, id int64) error {
	return actions.DeleteIssue(s.database.Context(ctx), id)
}

func (s *Issues) CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error) {
	comment, err := actions.CreateComment(s.database.Context(ctx), issueID, body, authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (s *Issues) UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error {
	return actions.UpdateComment(s.database.Context(ctx), issueID, commentID, body, expectedVersion)
}

func (s *Issues) DeleteComment(ctx context.Context, issueID, commentID int64) error {
	return actions.DeleteComment(s.database.Context(ctx), issueID, commentID)
}

func (s *Issues) SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error {
	return actions.SetCommentHidden(s.database.Context(ctx), issueID, commentID, reason)
}

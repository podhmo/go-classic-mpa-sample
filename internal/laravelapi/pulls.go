package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

// Pulls adapts production pull/comment actions and read models to the frozen
// /api/v1 backend shape. Git pin and merge orchestration stays inside the
// production actions that own the browser workflow too.
type Pulls struct {
	database *db.DB
}

func NewPulls(database *db.DB) *Pulls {
	return &Pulls{database: database}
}

func (s *Pulls) ListPullRequests(ctx context.Context, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error) {
	pulls, total, err := pullload.ListPullRequests(s.database.Context(ctx), legacyconv.PullFilter(f))
	return legacyconv.Pulls(pulls), total, err
}

func (s *Pulls) GetPullRequest(ctx context.Context, id int64) (*legacycontract.PullRequest, error) {
	pull, err := pullload.PullByID(s.database.Context(ctx), id)
	return legacyconv.Pull(pull), err
}

func (s *Pulls) ListPRComments(ctx context.Context, prID int64) ([]*legacycontract.PRComment, error) {
	comments, err := pullload.ListComments(s.database.Context(ctx), prID)
	return legacyconv.PullComments(comments), err
}

func (s *Pulls) GetPRComment(ctx context.Context, prID, commentID int64) (*legacycontract.PRComment, error) {
	comment, err := pullload.CommentInPull(s.database.Context(ctx), prID, commentID)
	return legacyconv.PullComment(comment), err
}

func (s *Pulls) CreatePullRequest(ctx context.Context, input legacycontract.PRInput, authorID int64, pin func(int64) error) (int64, error) {
	return actions.CreatePull(s.database.Context(ctx), legacyconv.PullInput(input), authorID, pin)
}

func (s *Pulls) UpdatePullRequest(ctx context.Context, id int64, input legacycontract.PRInput) error {
	return actions.UpdatePull(s.database.Context(ctx), id, legacyconv.PullInput(input))
}

func (s *Pulls) DeletePullRequest(ctx context.Context, id int64) error {
	return actions.DeletePull(s.database.Context(ctx), id)
}

func (s *Pulls) ClosePull(ctx context.Context, repo gitrepo.PullOperations, pr *legacycontract.PullRequest) error {
	dbctx := s.database.Context(ctx)
	productionPull, err := pullload.PullByID(dbctx, pr.ID)
	if err != nil {
		return err
	}
	return actions.ClosePull(dbctx, repo, productionPull)
}

func (s *Pulls) ReopenPullRequest(ctx context.Context, id int64) error {
	return actions.ReopenPull(s.database.Context(ctx), id)
}

func (s *Pulls) MergePull(ctx context.Context, repo gitrepo.PullOperations, pr *legacycontract.PullRequest, method gitrepo.MergeMethod, message string) error {
	dbctx := s.database.Context(ctx)
	productionPull, err := pullload.PullByID(dbctx, pr.ID)
	if err != nil {
		return err
	}
	_, err = actions.MergePull(dbctx, repo, productionPull, method, message)
	return err
}

func (s *Pulls) CreatePRComment(ctx context.Context, prID int64, input legacycontract.PRCommentInput, authorID int64) (int64, error) {
	comment, err := actions.CreatePRComment(s.database.Context(ctx), prID, legacyconv.PullCommentInput(input), authorID)
	if err != nil {
		return 0, err
	}
	return comment.ID, nil
}

func (s *Pulls) UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error {
	return actions.UpdatePRComment(s.database.Context(ctx), prID, commentID, body, expectedVersion)
}

func (s *Pulls) DeletePRComment(ctx context.Context, prID, commentID int64) error {
	return actions.DeletePRComment(s.database.Context(ctx), prID, commentID)
}

func (s *Pulls) SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error {
	return actions.SetPRCommentHidden(s.database.Context(ctx), prID, commentID, reason)
}

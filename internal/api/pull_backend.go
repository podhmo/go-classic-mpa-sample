package api

import (
	"context"
	"log"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
)

// classicPullBackend adapts the frozen store contract to the narrow pull
// backend shape. The legacy store owns only persistence, so pin updates and
// merge reservation/git orchestration remain in this compatibility adapter;
// production uses the shared actions implementation instead.
type classicPullBackend struct {
	store ClassicStore
}

func (b classicPullBackend) ListPullRequests(ctx context.Context, f legacycontract.PRListFilter) ([]*legacycontract.PullRequest, int, error) {
	return b.store.ListPullRequests(ctx, f)
}

func (b classicPullBackend) GetPullRequest(ctx context.Context, id int64) (*legacycontract.PullRequest, error) {
	return b.store.GetPullRequest(ctx, id)
}

func (b classicPullBackend) ListPRComments(ctx context.Context, prID int64) ([]*legacycontract.PRComment, error) {
	return b.store.ListPRComments(ctx, prID)
}

func (b classicPullBackend) GetPRComment(ctx context.Context, prID, commentID int64) (*legacycontract.PRComment, error) {
	return b.store.GetPRComment(ctx, prID, commentID)
}

func (b classicPullBackend) CreatePullRequest(ctx context.Context, input legacycontract.PRInput, authorID int64, pin func(int64) error) (int64, error) {
	return b.store.CreatePullRequest(ctx, input, authorID, pin)
}

func (b classicPullBackend) UpdatePullRequest(ctx context.Context, id int64, input legacycontract.PRInput) error {
	return b.store.UpdatePullRequest(ctx, id, input)
}

func (b classicPullBackend) DeletePullRequest(ctx context.Context, id int64) error {
	return b.store.DeletePullRequest(ctx, id)
}

func (b classicPullBackend) ClosePull(ctx context.Context, repo gitrepo.PullOperations, pr *legacycontract.PullRequest) error {
	headSHA, err := repo.RevParse(ctx, pr.HeadRef)
	if err != nil {
		headSHA = ""
	}
	if headSHA != "" {
		if err := repo.UpdatePin(ctx, pr.ID, headSHA); err != nil {
			return err
		}
	}
	mergeBase, _ := repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef)
	return b.store.ClosePullRequest(ctx, pr.ID, headSHA, mergeBase)
}

func (b classicPullBackend) ReopenPullRequest(ctx context.Context, id int64) error {
	return b.store.ReopenPullRequest(ctx, id)
}

func (b classicPullBackend) MergePull(ctx context.Context, repo gitrepo.PullOperations, pr *legacycontract.PullRequest, method gitrepo.MergeMethod, message string) error {
	token, err := b.store.ReserveMerge(ctx, pr.ID)
	if err != nil {
		return err
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := b.store.ReleaseMerge(releaseCtx, pr.ID, token); err != nil {
			log.Printf("api: pulls: release merge reservation #%d: %v", pr.ID, err)
		}
	}()

	mergeCtx, stopMerge := context.WithTimeout(ctx, legacycontract.MergeGitTimeout)
	res, err := repo.Merge(mergeCtx, pr.BaseRef, pr.HeadRef, method, message)
	stopMerge()
	if err != nil {
		return err
	}
	// The merge is already applied at this point. Keep it successful when
	// pinning fails, but make the unprotected commit visible in the server log.
	if err := repo.UpdatePin(ctx, pr.ID, res.HeadSHA); err != nil {
		log.Printf("api: pulls: pin #%d on merge: %v", pr.ID, err)
	}
	return b.store.MarkMergedWithReservation(ctx, pr.ID, legacycontract.PRMergeInfo{
		MergeSHA:     res.MergeSHA,
		MergeMethod:  string(res.Method),
		HeadSHA:      res.HeadSHA,
		MergeBaseSHA: res.MergeBaseSHA,
	}, token)
}

func (b classicPullBackend) CreatePRComment(ctx context.Context, prID int64, input legacycontract.PRCommentInput, authorID int64) (int64, error) {
	return b.store.CreatePRComment(ctx, prID, input, authorID)
}

func (b classicPullBackend) UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error {
	return b.store.UpdatePRCommentVersion(ctx, prID, commentID, body, expectedVersion)
}

func (b classicPullBackend) DeletePRComment(ctx context.Context, prID, commentID int64) error {
	return b.store.DeletePRComment(ctx, prID, commentID)
}

func (b classicPullBackend) SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error {
	return b.store.SetPRCommentHidden(ctx, prID, commentID, reason)
}

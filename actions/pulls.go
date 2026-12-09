package actions

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/services"
)

var ErrPinUnrepairable = errors.New("pull pin is not repairable")

func ClosePull(ctx context.Context, st services.Store, repo services.PullRepo, pr *store.PullRequest) error {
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
	return st.ClosePullRequest(ctx, pr.ID, headSHA, mergeBase)
}

func RepairPullPin(ctx context.Context, repo services.PullRepo, pr *store.PullRequest) (bool, error) {
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHA
	}
	needs, current, err := repo.PinRepairState(ctx, pr.ID, expected)
	if err != nil {
		return false, err
	}
	if !needs {
		return false, nil
	}

	target := pr.HeadSHA
	if pr.Open() {
		target, err = repo.RevParse(ctx, pr.HeadRef)
		if err != nil {
			return false, ErrPinUnrepairable
		}
	}
	if target == "" {
		return false, ErrPinUnrepairable
	}
	if err := repo.RepairPin(ctx, pr.ID, target, current); err != nil {
		return false, err
	}
	return true, nil
}

func MergePull(ctx context.Context, st services.Store, repo services.PullRepo, pr *store.PullRequest, method gitrepo.MergeMethod, message string) (*gitrepo.MergeResult, error) {
	token, err := st.ReserveMerge(ctx, pr.ID)
	if err != nil {
		return nil, err
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := st.ReleaseMerge(releaseCtx, pr.ID, token); err != nil {
			log.Printf("actions: pulls: release merge reservation #%d: %v", pr.ID, err)
		}
	}()

	mergeCtx, stopMerge := context.WithTimeout(ctx, store.MergeGitTimeout)
	res, err := repo.Merge(mergeCtx, pr.BaseRef, pr.HeadRef, method, message)
	stopMerge()
	if err != nil {
		return nil, err
	}

	if err := repo.UpdatePin(ctx, pr.ID, res.HeadSHA); err != nil {
		log.Printf("actions: pulls: pin #%d on merge: %v", pr.ID, err)
	}
	if err := st.MarkMergedWithReservation(ctx, pr.ID, store.PRMergeInfo{
		MergeSHA:     res.MergeSHA,
		MergeMethod:  string(res.Method),
		HeadSHA:      res.HeadSHA,
		MergeBaseSHA: res.MergeBaseSHA,
	}, token); err != nil {
		return nil, err
	}
	return res, nil
}

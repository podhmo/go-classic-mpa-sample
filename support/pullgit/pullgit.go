// Package pullgit derives git revision ranges for pull request views.
package pullgit

import (
	"context"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

type Repo interface {
	MergeBase(context.Context, string, string) (string, error)
}

func DiffRange(pr *store.PullRequest) (from, to string) {
	if pr.Open() {
		return pr.BaseRef, pr.HeadRef
	}
	from, to = pr.MergeBaseSHA, pr.HeadSHA
	if from == "" {
		from = pr.BaseRef
	}
	if to == "" {
		to = gitrepo.PinRef(pr.ID)
	}
	return from, to
}

func FilesRange(ctx context.Context, repo Repo, pr *store.PullRequest) (from, to string) {
	from, to = DiffRange(pr)
	if pr.Open() {
		if mb, err := repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef); err == nil && mb != "" {
			from = mb
		}
	}
	return from, to
}

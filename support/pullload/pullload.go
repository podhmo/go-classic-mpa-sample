// Package pullload resolves pull request route models shared by the pull
// resource and its sub-resources.
package pullload

import (
	"context"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Store interface {
	layout.UserStore
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
	GetPullRequest(context.Context, int64) (*store.PullRequest, error)
}

type Detail struct {
	layout.Base
	PR *store.PullRequest
}

func Base(r *lweb.Request, st Store) (layout.Base, error) {
	base, err := layout.Resolve(r, st)
	if err != nil {
		return layout.Base{}, err
	}
	ws, err := workspace.LookupDefault(r, st)
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "pulls"
	base.Workspace = ws
	return base, nil
}

func Load(r *lweb.Request, st Store) (Detail, error) {
	base, err := Base(r, st)
	if err != nil {
		return Detail{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	pr, err := st.GetPullRequest(r, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Base: base, PR: pr}, nil
}

type CommentStore interface {
	Store
	ListPRComments(context.Context, int64) ([]*store.PRComment, error)
}

type CommentDetail struct {
	layout.Base
	PR      *store.PullRequest
	Comment *store.PRComment
}

func LoadComment(r *lweb.Request, st CommentStore) (CommentDetail, error) {
	detail, err := Load(r, st)
	if err != nil {
		return CommentDetail{}, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return CommentDetail{}, store.ErrNotFound
	}
	comments, err := st.ListPRComments(r, detail.PR.ID)
	if err != nil {
		return CommentDetail{}, err
	}
	for _, comment := range comments {
		if comment.ID == commentID {
			return CommentDetail{Base: detail.Base, PR: detail.PR, Comment: comment}, nil
		}
	}
	return CommentDetail{}, store.ErrNotFound
}

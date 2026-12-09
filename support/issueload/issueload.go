// Package issueload resolves the canonical workspace-scoped issue route model
// shared by the issue resource and its sub-resources.
package issueload

import (
	"context"
	"net/http"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Store interface {
	layout.UserStore
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	GetIssue(context.Context, int64) (*store.Issue, error)
}

type Detail struct {
	layout.Base
	Issue *store.Issue
}

func Load(r *lweb.Request, st Store) (Detail, error) {
	base, err := layout.Resolve(r, st)
	if err != nil {
		return Detail{}, err
	}
	ws, err := st.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return Detail{}, err
	}
	base.Section = "issues"
	base.Workspace = ws

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	issue, err := st.GetIssue(r, id)
	if err != nil {
		return Detail{}, err
	}
	if issue.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, store.ErrNotFound
		}
		real, err := st.WorkspaceByID(r, issue.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	return Detail{Base: base, Issue: issue}, nil
}

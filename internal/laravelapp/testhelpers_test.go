package laravelapp

import (
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

func newLegacyTestHandler(st *store.Store, token string, repo *gitrepo.Repo) http.Handler {
	apiWorkspaceStore := func(ws *store.Workspace) api.WorkspaceStore { return st.InID(ws.ID) }
	webWorkspaceStore := func(ws *store.Workspace) legacyweb.WorkspaceStore { return st.InID(ws.ID) }

	var apiHandler http.Handler
	if token != "" {
		apiHandler = api.New(api.Dependencies{Auth: st, Workspaces: st, Categories: st, PullRequest: st}, token, repo, apiWorkspaceStore)
	}
	opts := []legacyweb.Option{legacyweb.WithAPIHandler(apiHandler)}
	if repo != nil {
		opts = append(opts, legacyweb.WithRepo(repo))
	}
	return legacyweb.New(
		legacyweb.Dependencies{Workspaces: st, Auth: st, Resources: st, Categories: st, PullRequest: st},
		webWorkspaceStore,
		opts...,
	)
}

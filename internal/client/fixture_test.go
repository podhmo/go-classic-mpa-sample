//declscope:shared

package client

import (
	"net/http/httptest"
	"testing"

	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// newFixture stands up a real API (real store in a temp DB) behind httptest
// and returns a client pointed at it — the remote mode path end to end.
func newFixture(t *testing.T, token string) (*Client, *store.Store) {
	t.Helper()
	st, err := store.Open(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	srv := httptest.NewServer(api.New(api.Dependencies{Auth: st, Workspaces: st, Categories: st, PullRequest: st}, token, nil, func(ws *store.Workspace) api.WorkspaceStore { return st.InID(ws.ID) }))
	t.Cleanup(srv.Close)
	return New(srv.URL, token).In("default"), st
}

package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

var errLegacyWorkspaceLookup = errors.New("legacy workspace store used")

type workspaceStoreSpy struct{ *store.Store }

func (workspaceStoreSpy) ListWorkspaces(context.Context) ([]*store.Workspace, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) WorkspaceBySlug(context.Context, string) (*store.Workspace, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteWorkspace(context.Context, string) error {
	return errLegacyWorkspaceLookup
}

func TestWorkspaceEndpointsUseLaravelModelsWhenDatabaseIsBound(t *testing.T) {
	database, err := db.Open(db.Config{URL: "sqlite:" + filepath.Join(t.TempDir(), "test.db")}, sqlite.Driver)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { database.Close() })
	st, err := store.FromDB(database.Pool())
	if err != nil {
		t.Fatalf("store.FromDB: %v", err)
	}
	srv := httptest.NewServer(New(workspaceStoreSpy{st}, testToken, nil, database))
	t.Cleanup(srv.Close)

	if code, _ := do(t, srv, "GET", "/api/v1/workspaces", ""); code != http.StatusOK {
		t.Fatalf("list workspaces = %d, want 200", code)
	}
	if code, _ := do(t, srv, "GET", "/api/v1/workspaces/default", ""); code != http.StatusOK {
		t.Fatalf("get workspace = %d, want 200", code)
	}
	if code, _ := do(t, srv, "GET", "/api/v1/w/default/issues", ""); code != http.StatusOK {
		t.Fatalf("scoped issues = %d, want 200", code)
	}
	if code, _ := do(t, srv, "POST", "/api/v1/workspaces", `{"slug":"alpha"}`); code != http.StatusCreated {
		t.Fatalf("create workspace = %d, want 201", code)
	}
	if code, _ := do(t, srv, "DELETE", "/api/v1/workspaces/alpha", ""); code != http.StatusNoContent {
		t.Fatalf("delete workspace = %d, want 204", code)
	}
}

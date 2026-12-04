// Package laravelstory hosts the Laravel app's storybook fixtures behind a
// small boundary. minigo interprets the stories themselves, while Laravel
// and its dependency graph remain compiled host code.
package laravelstory

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/laravelapp"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

var workspaces = []*store.Workspace{
	{ID: 1, Slug: "default", Name: "default", Description: "Storybook workspace.", IssueCount: 3, DiscussionCount: 2},
	{ID: 2, Slug: "labs", Name: "Labs", Description: "Experimental projects.", IssueCount: 12, DiscussionCount: 4},
}

type fixtureStore struct {
	workspaces []*store.Workspace
}

func (s fixtureStore) ListWorkspaces(context.Context) ([]*store.Workspace, error) {
	return s.workspaces, nil
}

func (s fixtureStore) WorkspaceRefBySlug(_ context.Context, slug string) (*store.Workspace, error) {
	for _, ws := range s.workspaces {
		if ws.Slug == slug {
			return ws, nil
		}
	}
	return nil, store.ErrNotFound
}

func (s fixtureStore) WorkspaceBySlug(ctx context.Context, slug string) (*store.Workspace, error) {
	return s.WorkspaceRefBySlug(ctx, slug)
}

func (s fixtureStore) CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error) {
	panic("storybook: CreateWorkspace not implemented")
}

func (s fixtureStore) DeleteWorkspace(context.Context, string) error {
	panic("storybook: DeleteWorkspace not implemented")
}

func (s fixtureStore) SessionUser(context.Context, string, time.Duration) (*store.User, error) {
	return nil, store.ErrNotFound
}

func fixture(name string) []*store.Workspace {
	if name == "empty" {
		return nil
	}
	return workspaces
}

func appFor(fixtureName string) (*laravelappShim, error) {
	app, err := laravelapp.NewWithLogger(fixtureStore{workspaces: fixture(fixtureName)}, http.NotFoundHandler(), false, events.NewHub(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		return nil, err
	}
	return &laravelappShim{app: app}, nil
}

// laravelappShim hides the concrete framework type inside the host boundary.
type laravelappShim struct {
	app interface {
		ServeHTTP(http.ResponseWriter, *http.Request)
		Close() error
	}
}

// RenderPage renders one GET path through the real Laravel application and
// returns the response body for a print story.
func RenderPage(path, fixtureName string) string {
	app, err := appFor(fixtureName)
	if err != nil {
		panic(err)
	}
	defer app.app.Close()
	rec := httptest.NewRecorder()
	app.app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code >= http.StatusInternalServerError {
		panic(fmt.Sprintf("render failed: %d %s", rec.Code, rec.Body.String()))
	}
	return rec.Body.String()
}

// ServeFragment replays the workspace-list fragment endpoint for a handler
// story, preserving status and headers.
func ServeFragment(w http.ResponseWriter, r *http.Request) {
	app, err := appFor("default")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer app.app.Close()
	app.app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/workspaces/fragments/list", nil))
}

// Package laravelstory hosts the Laravel app's storybook fixtures behind a
// small boundary. minigo interprets the stories themselves, while Laravel
// and its dependency graph remain compiled host code.
package laravelstory

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/laravelapp"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

var workspaces = []*store.Workspace{
	{ID: 1, Slug: "default", Name: "default", Description: "Storybook workspace.", IssueCount: 3, DiscussionCount: 2},
	{ID: 2, Slug: "labs", Name: "Labs", Description: "Experimental projects.", IssueCount: 12, DiscussionCount: 4},
}

var fixtureIssues = []*store.Issue{
	{ID: 101, WorkspaceID: 1, Title: "Migrate the issue list", Body: "Laravel vertical slice fixture.", Status: store.StatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
	{ID: 102, WorkspaceID: 1, Title: "Compare pagination contracts", Body: "Fixture.", Status: store.StatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)},
	{ID: 103, WorkspaceID: 1, Title: "Close the migration loop", Body: "Fixture.", Status: store.StatusClosed, Version: 1, CreatedAt: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)},
}

func fixtureIssueList(wsID int64, f store.ListFilter) []*store.Issue {
	search := store.ParseIssueSearchQuery(f.Query)
	out := make([]*store.Issue, 0, len(fixtureIssues))
	for _, issue := range fixtureIssues {
		if issue.WorkspaceID != wsID {
			continue
		}
		status := f.Status
		if status == "" {
			status = store.StatusOpen
			if len(search.Statuses) > 0 {
				status = "all"
			}
		}
		if status != "all" && issue.Status != status {
			continue
		}
		if len(search.Statuses) == 1 && issue.Status != search.Statuses[0] {
			continue
		}
		matched := true
		for _, term := range search.Terms {
			if !strings.Contains(strings.ToLower(issue.Title), strings.ToLower(term)) && !strings.Contains(strings.ToLower(issue.Body), strings.ToLower(term)) {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		copyIssue := *issue
		for _, label := range fixtureLabels {
			if issue.ID == 101 && label.ID == 11 {
				copyIssue.Labels = append(copyIssue.Labels, *label)
			}
		}
		if f.LabelID != 0 {
			matched = false
			for _, label := range copyIssue.Labels {
				if label.ID == f.LabelID {
					matched = true
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, &copyIssue)
	}
	if f.Sort == "oldest" {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

type fixtureStore struct {
	workspaces []*store.Workspace
	labels     []*store.Label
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

var fixtureLabels = []*store.Label{
	{ID: 11, WorkspaceID: 1, Kind: store.KindLabelIssue, Name: "bug", Color: "#d73a4a", Version: 1},
	{ID: 12, WorkspaceID: 0, Kind: store.KindLabelIssue, Name: "documentation", Color: "#0075ca", Version: 1},
	{ID: 13, WorkspaceID: 1, Kind: store.KindLabelDiscussion, Name: "question", Color: "#d4a72c", Version: 1},
	{ID: 14, WorkspaceID: 1, Kind: store.KindLabelIssue, Name: "wontfix", Color: "#8250df", Version: 1, Archived: true},
}

func listFixtureLabels(labels []*store.Label, wsID int64, kind string, archived bool) []*store.Label {
	out := make([]*store.Label, 0, len(labels))
	for _, label := range labels {
		if label.Kind == kind && label.Archived == archived && (label.WorkspaceID == 0 || label.WorkspaceID == wsID) {
			out = append(out, label)
		}
	}
	return out
}

func (s fixtureStore) ListLabels(_ context.Context, wsID int64, kind string) ([]*store.Label, error) {
	return listFixtureLabels(s.labels, wsID, kind, false), nil
}
func (s fixtureStore) ListArchivedLabels(_ context.Context, wsID int64, kind string) ([]*store.Label, error) {
	return listFixtureLabels(s.labels, wsID, kind, true), nil
}
func (s fixtureStore) GetLabel(_ context.Context, id int64) (*store.Label, error) {
	for _, label := range s.labels {
		if label.ID == id {
			return label, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) CreateLabel(context.Context, int64, string, store.LabelInput) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) UpdateLabel(context.Context, int64, store.LabelInput) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) ArchiveLabel(context.Context, int64, bool) error {
	return errors.New("storybook fixture is read-only")
}

func (fixtureStore) ListIssues(_ context.Context, wsID int64, f store.ListFilter) ([]*store.Issue, int, error) {
	issues := fixtureIssueList(wsID, f)
	return issues, len(issues), nil
}
func (fixtureStore) GetIssueInWorkspace(_ context.Context, wsID, id int64) (*store.Issue, error) {
	for _, issue := range fixtureIssues {
		if issue.WorkspaceID == wsID && issue.ID == id {
			return issue, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) DeleteIssue(context.Context, int64) error {
	return errors.New("storybook fixture is read-only")
}

func (s fixtureStore) SessionUser(context.Context, string, time.Duration) (*store.User, error) {
	return nil, store.ErrNotFound
}

func (fixtureStore) AuthenticateUser(context.Context, string, string) (*store.User, error) {
	return nil, store.ErrInvalidCredentials
}
func (fixtureStore) CreateUser(context.Context, string, string) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) CreateSession(context.Context, int64, time.Duration) (string, error) {
	return "", errors.New("storybook fixture is read-only")
}
func (fixtureStore) DeleteSession(context.Context, string) error {
	return errors.New("storybook fixture is read-only")
}

func fixture(name string) []*store.Workspace {
	if name == "empty" {
		return nil
	}
	return workspaces
}

func appFor(fixtureName string) (*laravelappShim, error) {
	app, err := laravelapp.NewWithLogger(fixtureStore{workspaces: fixture(fixtureName), labels: fixtureLabels}, http.NotFoundHandler(), false, events.NewHub(), slog.New(slog.NewTextHandler(io.Discard, nil)))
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

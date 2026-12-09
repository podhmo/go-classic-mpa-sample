package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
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

func (workspaceStoreSpy) ListIssues(context.Context, int64, store.ListFilter) ([]*store.Issue, int, error) {
	return nil, 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) GetIssue(context.Context, int64) (*store.Issue, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ListComments(context.Context, int64) ([]*store.Comment, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) LabelByName(context.Context, int64, string, string) (*store.Label, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ListLabels(context.Context, int64, string) ([]*store.Label, error) {
	return nil, errLegacyWorkspaceLookup
}

func (workspaceStoreSpy) CreateIssue(context.Context, int64, store.IssueInput, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) PatchIssueInWorkspace(context.Context, int64, int64, store.IssuePatch) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetIssueStatus(context.Context, int64, string) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteIssue(context.Context, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) GetComment(context.Context, int64, int64) (*store.Comment, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateComment(context.Context, int64, string, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdateCommentVersion(context.Context, int64, int64, string, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteComment(context.Context, int64, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetCommentHidden(context.Context, int64, int64, string) error {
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
	labelID, err := st.CreateLabel(t.Context(), 0, store.KindLabelIssue, store.LabelInput{Name: "bug", Color: "#ff0000"})
	if err != nil {
		t.Fatalf("CreateLabel: %v", err)
	}
	issueID, err := st.CreateIssue(t.Context(), 1, store.IssueInput{Title: "model-read issue", Body: "body", LabelIDs: []int64{labelID}}, 0)
	if err != nil {
		t.Fatalf("CreateIssue: %v", err)
	}
	if _, err := st.CreateComment(t.Context(), issueID, "model-read comment", 0); err != nil {
		t.Fatalf("CreateComment: %v", err)
	}
	srv := httptest.NewServer(New(workspaceStoreSpy{st}, testToken, nil, database))
	t.Cleanup(srv.Close)

	if code, _ := do(t, srv, "GET", "/api/v1/workspaces", ""); code != http.StatusOK {
		t.Fatalf("list workspaces = %d, want 200", code)
	}
	if code, _ := do(t, srv, "GET", "/api/v1/workspaces/default", ""); code != http.StatusOK {
		t.Fatalf("get workspace = %d, want 200", code)
	}
	if code, body := do(t, srv, "GET", "/api/v1/w/default/issues?label=bug", ""); code != http.StatusOK {
		t.Fatalf("scoped issues = %d, want 200", code)
	} else if total, _ := body["total"].(float64); total != 1 {
		t.Fatalf("scoped issues total = %v, want 1", body["total"])
	}
	if code, body := do(t, srv, "GET", "/api/v1/w/default/issues/"+strconv.FormatInt(issueID, 10), ""); code != http.StatusOK {
		t.Fatalf("get issue = %d, want 200", code)
	} else if comments, _ := body["comments"].([]any); len(comments) != 1 {
		t.Fatalf("get issue comments = %#v, want one comment", body["comments"])
	}
	req, err := http.NewRequest("GET", srv.URL+"/api/v1/w/default/issues/"+strconv.FormatInt(issueID, 10)+"/markdown", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("GET markdown: %v", err)
	}
	defer res.Body.Close()
	buf := new(strings.Builder)
	if _, err := io.Copy(buf, res.Body); err != nil {
		t.Fatalf("read markdown: %v", err)
	}
	if res.StatusCode != http.StatusOK || !strings.Contains(buf.String(), "model-read comment") {
		t.Fatalf("markdown = %d %q, want issue export", res.StatusCode, buf.String())
	}
	if code, body := do(t, srv, "POST", "/api/v1/w/default/issues", `{"title":"api write issue","body":"before"}`); code != http.StatusCreated {
		t.Fatalf("create issue = %d, want 201", code)
	} else {
		created, _ := body["issue"].(map[string]any)
		id := int64(created["id"].(float64))
		issuePath := "/api/v1/w/default/issues/" + strconv.FormatInt(id, 10)
		if code, _ := do(t, srv, "PATCH", issuePath, `{"body":"after"}`); code != http.StatusOK {
			t.Fatalf("patch issue = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", issuePath+"/status", `{"status":"closed"}`); code != http.StatusOK {
			t.Fatalf("close issue = %d, want 200", code)
		}
		var commentID int64
		if code, body := do(t, srv, "POST", issuePath+"/comments", `{"body":"write comment"}`); code != http.StatusCreated {
			t.Fatalf("create comment = %d, want 201", code)
		} else {
			comment, _ := body["comment"].(map[string]any)
			commentID = int64(comment["id"].(float64))
		}
		commentPath := issuePath + "/comments/" + strconv.FormatInt(commentID, 10)
		if code, _ := do(t, srv, "PATCH", commentPath, `{"body":"edited comment"}`); code != http.StatusOK {
			t.Fatalf("patch comment = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", commentPath+"/hide", `{"reason":"spam"}`); code != http.StatusOK {
			t.Fatalf("hide comment = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", commentPath+"/unhide", `{}`); code != http.StatusOK {
			t.Fatalf("unhide comment = %d, want 200", code)
		}
		if code, _ := do(t, srv, "DELETE", commentPath, ""); code != http.StatusNoContent {
			t.Fatalf("delete comment = %d, want 204", code)
		}
		if code, _ := do(t, srv, "DELETE", issuePath, ""); code != http.StatusNoContent {
			t.Fatalf("delete issue = %d, want 204", code)
		}
	}
	if code, _ := do(t, srv, "POST", "/api/v1/workspaces", `{"slug":"alpha"}`); code != http.StatusCreated {
		t.Fatalf("create workspace = %d, want 201", code)
	}
	if code, _ := do(t, srv, "DELETE", "/api/v1/workspaces/alpha", ""); code != http.StatusNoContent {
		t.Fatalf("delete workspace = %d, want 204", code)
	}
}

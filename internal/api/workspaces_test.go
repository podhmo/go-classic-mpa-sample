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

func (workspaceStoreSpy) APITokenUser(context.Context, string) (*store.User, error) {
	return nil, errLegacyWorkspaceLookup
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

func (workspaceStoreSpy) GetLabel(context.Context, int64) (*store.Label, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateLabel(context.Context, int64, string, store.LabelInput) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdateLabel(context.Context, int64, store.LabelInput) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ArchiveLabel(context.Context, int64, bool) error {
	return errLegacyWorkspaceLookup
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

func (workspaceStoreSpy) ListDiscussions(context.Context, int64, store.DiscussionListFilter) ([]*store.Discussion, int, error) {
	return nil, 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) GetDiscussion(context.Context, int64) (*store.Discussion, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateDiscussion(context.Context, int64, store.DiscussionInput, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdateDiscussion(context.Context, int64, store.DiscussionInput) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteDiscussion(context.Context, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ListDiscussionThreads(context.Context, int64) ([]*store.DiscussionThread, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateDiscussionThread(context.Context, int64, string, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreateDiscussionComment(context.Context, int64, int64, string, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetThreadAnswer(context.Context, int64, int64, bool) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdateDiscussionThreadVersion(context.Context, int64, int64, string, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteDiscussionThread(context.Context, int64, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetDiscussionThreadHidden(context.Context, int64, int64, string) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdateDiscussionCommentVersion(context.Context, int64, int64, int64, string, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeleteDiscussionComment(context.Context, int64, int64, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetDiscussionCommentHidden(context.Context, int64, int64, int64, string) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ListDiscussionCategories(context.Context) ([]*store.DiscussionCategory, error) {
	return nil, errLegacyWorkspaceLookup
}

func (workspaceStoreSpy) ListPullRequests(context.Context, store.PRListFilter) ([]*store.PullRequest, int, error) {
	return nil, 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) GetPullRequest(context.Context, int64) (*store.PullRequest, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreatePullRequest(context.Context, store.PRInput, int64, func(int64) error) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdatePullRequest(context.Context, int64, store.PRInput) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeletePullRequest(context.Context, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ClosePullRequest(context.Context, int64, string, string) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ReopenPullRequest(context.Context, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) MarkMerged(context.Context, int64, store.PRMergeInfo) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ReserveMerge(context.Context, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ReleaseMerge(context.Context, int64, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) MarkMergedWithReservation(context.Context, int64, store.PRMergeInfo, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) ListPRComments(context.Context, int64) ([]*store.PRComment, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) GetPRComment(context.Context, int64, int64) (*store.PRComment, error) {
	return nil, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) CreatePRComment(context.Context, int64, store.PRCommentInput, int64) (int64, error) {
	return 0, errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) UpdatePRCommentVersion(context.Context, int64, int64, string, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) DeletePRComment(context.Context, int64, int64) error {
	return errLegacyWorkspaceLookup
}
func (workspaceStoreSpy) SetPRCommentHidden(context.Context, int64, int64, string) error {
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
	if _, err := database.Pool().ExecContext(t.Context(),
		"INSERT INTO discussion_categories(name, slug, description, format) VALUES('Q&A', 'qa', '', 'qa')"); err != nil {
		t.Fatalf("seed category: %v", err)
	}
	categories, err := st.ListDiscussionCategories(t.Context())
	if err != nil || len(categories) == 0 {
		t.Fatalf("ListDiscussionCategories: %v len=%d", err, len(categories))
	}
	discussionID, err := st.CreateDiscussion(t.Context(), 1, store.DiscussionInput{Title: "model-read discussion", Body: "body", CategoryID: categories[0].ID}, 0)
	if err != nil {
		t.Fatalf("CreateDiscussion: %v", err)
	}
	threadID, err := st.CreateDiscussionThread(t.Context(), discussionID, "model-read thread", 0)
	if err != nil {
		t.Fatalf("CreateDiscussionThread: %v", err)
	}
	if _, err := st.CreateDiscussionComment(t.Context(), discussionID, threadID, "model-read reply", 0); err != nil {
		t.Fatalf("CreateDiscussionComment: %v", err)
	}
	userID, err := st.CreateUser(t.Context(), "token-user", "irrelevant-hash")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	userToken, err := st.CreateAPIToken(t.Context(), userID)
	if err != nil {
		t.Fatalf("CreateAPIToken: %v", err)
	}
	srv := httptest.NewServer(New(workspaceStoreSpy{st}, testToken, nil, database))
	t.Cleanup(srv.Close)

	if code, _ := do(t, srv, "GET", "/api/v1/workspaces", ""); code != http.StatusOK {
		t.Fatalf("list workspaces = %d, want 200", code)
	}
	authReq, err := http.NewRequest("GET", srv.URL+"/api/v1/workspaces", nil)
	if err != nil {
		t.Fatal(err)
	}
	authReq.Header.Set("Authorization", "Bearer "+userToken)
	authRes, err := srv.Client().Do(authReq)
	if err != nil {
		t.Fatalf("GET workspaces with user token: %v", err)
	}
	authRes.Body.Close()
	if authRes.StatusCode != http.StatusOK {
		t.Fatalf("user token workspaces = %d, want 200", authRes.StatusCode)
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
	if code, body := do(t, srv, "POST", "/api/v1/w/default/labels", `{"name":"api-write","color":"#00ff00","kind":"issue"}`); code != http.StatusCreated {
		t.Fatalf("create label = %d %#v, want 201", code, body)
	} else {
		label := body["label"].(map[string]any)
		labelPath := "/api/v1/w/default/labels/" + strconv.FormatInt(int64(label["id"].(float64)), 10)
		if code, body := do(t, srv, "PATCH", labelPath, `{"color":"#0000ff"}`); code != http.StatusOK {
			t.Fatalf("patch label = %d %#v, want 200", code, body)
		}
		if code, _ := do(t, srv, "DELETE", labelPath, ""); code != http.StatusNoContent {
			t.Fatalf("archive label = %d, want 204", code)
		}
	}
	if code, _ := do(t, srv, "GET", "/api/v1/discussion-categories", ""); code != http.StatusOK {
		t.Fatalf("list discussion categories = %d, want 200", code)
	}
	if code, body := do(t, srv, "GET", "/api/v1/w/default/discussions?category=qa&answered=no", ""); code != http.StatusOK {
		t.Fatalf("scoped discussions = %d, want 200", code)
	} else if total, _ := body["total"].(float64); total != 1 {
		t.Fatalf("scoped discussions total = %v, want 1", body["total"])
	}
	discussionPath := "/api/v1/w/default/discussions/" + strconv.FormatInt(discussionID, 10)
	if code, body := do(t, srv, "GET", discussionPath, ""); code != http.StatusOK {
		t.Fatalf("get discussion = %d, want 200", code)
	} else if threads, _ := body["threads"].([]any); len(threads) != 1 {
		t.Fatalf("get discussion threads = %#v, want one thread", body["threads"])
	}
	if code, body := do(t, srv, "POST", "/api/v1/w/default/discussions", `{"title":"api write discussion","body":"before","category":"qa"}`); code != http.StatusCreated {
		t.Fatalf("create discussion = %d, want 201", code)
	} else {
		created, _ := body["discussion"].(map[string]any)
		id := int64(created["id"].(float64))
		path := "/api/v1/w/default/discussions/" + strconv.FormatInt(id, 10)
		if code, _ := do(t, srv, "PATCH", path, `{"body":"after"}`); code != http.StatusOK {
			t.Fatalf("patch discussion = %d, want 200", code)
		}
		var threadID int64
		if code, body := do(t, srv, "POST", path+"/threads", `{"body":"write thread"}`); code != http.StatusCreated {
			t.Fatalf("create discussion thread = %d, want 201", code)
		} else {
			thread, _ := body["thread"].(map[string]any)
			threadID = int64(thread["id"].(float64))
		}
		threadPath := path + "/threads/" + strconv.FormatInt(threadID, 10)
		if code, body := do(t, srv, "PATCH", threadPath, `{"body":"edited thread"}`); code != http.StatusOK {
			t.Fatalf("patch discussion thread = %d %#v, want 200", code, body)
		}
		if code, _ := do(t, srv, "POST", threadPath+"/hide", `{"reason":"spam"}`); code != http.StatusOK {
			t.Fatalf("hide discussion thread = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", threadPath+"/unhide", `{}`); code != http.StatusOK {
			t.Fatalf("unhide discussion thread = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", threadPath+"/answer", `{"answer":true}`); code != http.StatusNoContent {
			t.Fatalf("mark answer = %d, want 204", code)
		}
		var commentID int64
		if code, body := do(t, srv, "POST", threadPath+"/comments", `{"body":"write reply"}`); code != http.StatusCreated {
			t.Fatalf("create discussion reply = %d, want 201", code)
		} else {
			comment, _ := body["comment"].(map[string]any)
			commentID = int64(comment["id"].(float64))
		}
		commentPath := threadPath + "/comments/" + strconv.FormatInt(commentID, 10)
		if code, _ := do(t, srv, "PATCH", commentPath, `{"body":"edited reply"}`); code != http.StatusOK {
			t.Fatalf("patch discussion reply = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", commentPath+"/hide", `{"reason":"spam"}`); code != http.StatusOK {
			t.Fatalf("hide discussion reply = %d, want 200", code)
		}
		if code, _ := do(t, srv, "POST", commentPath+"/unhide", `{}`); code != http.StatusOK {
			t.Fatalf("unhide discussion reply = %d, want 200", code)
		}
		if code, _ := do(t, srv, "DELETE", commentPath, ""); code != http.StatusNoContent {
			t.Fatalf("delete discussion reply = %d, want 204", code)
		}
		if code, _ := do(t, srv, "DELETE", threadPath, ""); code != http.StatusNoContent {
			t.Fatalf("delete discussion thread = %d, want 204", code)
		}
		if code, _ := do(t, srv, "DELETE", path, ""); code != http.StatusNoContent {
			t.Fatalf("delete discussion = %d, want 204", code)
		}
	}
	if code, _ := do(t, srv, "POST", "/api/v1/workspaces", `{"slug":"alpha"}`); code != http.StatusCreated {
		t.Fatalf("create workspace = %d, want 201", code)
	}
	if code, _ := do(t, srv, "DELETE", "/api/v1/workspaces/alpha", ""); code != http.StatusNoContent {
		t.Fatalf("delete workspace = %d, want 204", code)
	}
}

// Package laravelstory hosts the Laravel app's storybook fixtures behind a
// small boundary. minigo interprets the stories themselves, while Laravel
// and its dependency graph remain compiled host code.
package laravelstory

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	laraveldb "go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
)

var workspaces = []*models.Workspace{
	{ID: 1, Slug: "default", Name: "default", Description: "Storybook workspace.", IssuesCount: 3, DiscussionsCount: 2},
	{ID: 2, Slug: "labs", Name: "Labs", Description: "Experimental projects.", IssuesCount: 12, DiscussionsCount: 4},
}

var fixtureDiscussionCategories = []*models.DiscussionCategory{
	{ID: 21, Name: "General", Slug: "general", Format: models.DiscussionFormatOpen},
	{ID: 22, Name: "Q&A", Slug: "qa", Format: models.DiscussionFormatQA},
}

var fixtureDiscussions = []*models.Discussion{
	{ID: 201, WorkspaceID: 1, CategoryID: 21, Title: "Compare discussion filters", Body: "Laravel fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)},
	{ID: 202, WorkspaceID: 1, CategoryID: 22, Title: "How should answer invalidation work?", Body: "Question fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)},
}

var fixtureComments = []*models.Comment{
	{ID: 301, IssueID: 101, Body: "A **markdown** comment fixture.", CreatedAt: time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)},
	{ID: 302, IssueID: 101, Body: "Hidden comment fixture.", CreatedAt: time.Date(2026, 12, 5, 9, 45, 0, 0, time.UTC), HiddenAt: ptr(time.Date(2026, 12, 5, 9, 45, 0, 0, time.UTC)), HiddenReason: ptr(moderation.HideReasonSpam)},
}

var fixtureDiscussionThreads = []*models.DiscussionThread{
	{ID: 401, DiscussionID: 201, Body: "First thread fixture with **markdown**.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), Comments: []models.DiscussionComment{
		{ID: 501, ThreadID: 401, Body: "Reply fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 15, 0, 0, time.UTC)},
		{ID: 502, ThreadID: 401, Body: "Hidden reply fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC), HiddenAt: ptr(time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC)), HiddenReason: ptr(moderation.HideReasonOutdated)},
	}},
	{ID: 402, DiscussionID: 202, IsAnswer: true, Body: "Accepted answer fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)},
}

var fixturePulls = []*models.PullRequest{
	{ID: 601, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/live-fragments", Title: "Refetch pull fragments after SSE hints", Body: "Laravel pull fixture.", Status: models.PullStatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)},
	{ID: 602, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/review-anchors", Title: "Anchor review comments to diff lines", Body: "Fixture.", Status: models.PullStatusMerged, Version: 2, CreatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
	{ID: 603, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/pin-repair", Title: "Repair stale pull pins", Body: "Fixture.", Status: models.PullStatusClosed, Version: 1, CreatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)},
}

var fixturePRComments = []*models.PullComment{
	{ID: 701, PRID: 601, Body: "Conversation comment fixture with **markdown**.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)},
	{ID: 702, PRID: 601, Path: ptr("internal/live/client.js"), Line: ptr(int64(12)), Side: "right", AnchorSHA: ptr("abcdef0123456789abcdef0123456789abcdef01"), DiffSnippet: ptr("@@ -10,6 +10,7 @@"), Body: "Anchored fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 15, 0, 0, time.UTC)},
	{ID: 703, PRID: 601, Body: "Hidden moderation fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 30, 0, 0, time.UTC), HiddenAt: ptr(time.Date(2026, 12, 6, 9, 30, 0, 0, time.UTC)), HiddenReason: ptr(moderation.HideReasonOutdated)},
}

var fixtureIssues = []*models.Issue{
	{ID: 101, WorkspaceID: 1, Title: "Migrate the issue list", Body: "Laravel vertical slice fixture.", Status: models.IssueStatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
	{ID: 102, WorkspaceID: 1, Title: "Compare pagination contracts", Body: "Fixture.", Status: models.IssueStatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)},
	{ID: 103, WorkspaceID: 1, Title: "Close the migration loop", Body: "Fixture.", Status: models.IssueStatusClosed, Version: 1, CreatedAt: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)},
}

var errFixtureNotFound = errors.New("storybook fixture not found")

func ptr[T any](v T) *T { return &v }

type fixtureIndex struct {
	workspaces []*models.Workspace
}

func (s fixtureIndex) workspaceBySlug(slug string) (*models.Workspace, error) {
	for _, ws := range s.workspaces {
		if ws.Slug == slug {
			return ws, nil
		}
	}
	return nil, errFixtureNotFound
}

func (s fixtureIndex) pullRequest(id int64) (*models.PullRequest, error) {
	for _, pr := range fixturePulls {
		if pr.ID == id {
			return pr, nil
		}
	}
	return nil, errFixtureNotFound
}

func (s fixtureIndex) issueInWorkspace(wsID, id int64) (*models.Issue, error) {
	for _, issue := range fixtureIssues {
		if issue.WorkspaceID == wsID && issue.ID == id {
			return issue, nil
		}
	}
	return nil, errFixtureNotFound
}

func (s fixtureIndex) discussion(id int64) (*models.Discussion, error) {
	for _, discussion := range fixtureDiscussions {
		if discussion.ID == id {
			return discussion, nil
		}
	}
	return nil, errFixtureNotFound
}

var fixtureLabels = []*models.Label{
	{ID: 11, WorkspaceID: ptr(int64(1)), Kind: models.LabelKindIssue, Name: "bug", Color: "#d73a4a", Version: 1},
	{ID: 12, Kind: models.LabelKindIssue, Name: "documentation", Color: "#0075ca", Version: 1},
	{ID: 13, WorkspaceID: ptr(int64(1)), Kind: models.LabelKindDiscussion, Name: "question", Color: "#d4a72c", Version: 1},
	{ID: 14, WorkspaceID: ptr(int64(1)), Kind: models.LabelKindIssue, Name: "wontfix", Color: "#8250df", Version: 1, Archived: true},
}

func fixture(name string) []*models.Workspace {
	if name == "empty" {
		return nil
	}
	return workspaces
}

func storybookDatabase(fixtureName string) (*bootstrap.Database, error) {
	database, err := bootstrap.OpenDatabase("sqlite::memory:")
	if err != nil {
		return nil, err
	}
	if err := seedStorybookWorkspaceModels(database, fixtureName); err != nil {
		_ = database.Close()
		return nil, err
	}
	return database, nil
}

func insertStorybookRow(ctx context.Context, table string, values laraveldb.Values) error {
	return laraveldb.Table(table).Insert(ctx, values)
}

func storybookBoolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}

func storybookNullableString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func seedStorybookWorkspaceModels(database *bootstrap.Database, fixtureName string) error {
	ctx := database.DB.Context(context.Background())
	return laraveldb.TransactionWithAttempts(ctx, 3, func(ctx context.Context) error {
		if _, err := laraveldb.Table("workspaces").Delete(ctx); err != nil {
			return err
		}
		if fixtureName == "empty" {
			return nil
		}

		for _, category := range fixtureDiscussionCategories {
			if err := insertStorybookRow(ctx, "discussion_categories", laraveldb.Values{
				"id": category.ID, "name": category.Name, "slug": category.Slug, "description": "", "format": category.Format,
			}); err != nil {
				return err
			}
		}
		storyTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
		for _, ws := range workspaces {
			if err := insertStorybookRow(ctx, "workspaces", laraveldb.Values{
				"id": ws.ID, "slug": ws.Slug, "name": ws.Name, "description": ws.Description, "created_at": storyTime,
			}); err != nil {
				return err
			}
		}
		for _, label := range fixtureLabels {
			if err := insertStorybookRow(ctx, "labels", laraveldb.Values{
				"id": label.ID, "workspace_id": label.WorkspaceID, "kind": label.Kind, "name": label.Name, "color": label.Color, "version": label.Version, "archived": storybookBoolInt(label.Archived),
			}); err != nil {
				return err
			}
		}
		for _, issue := range fixtureIssues {
			if err := insertStorybookRow(ctx, "issues", laraveldb.Values{
				"id": issue.ID, "workspace_id": issue.WorkspaceID, "title": issue.Title, "body": issue.Body, "status": issue.Status, "version": issue.Version, "created_at": storyTime, "updated_at": storyTime,
			}); err != nil {
				return err
			}
		}
		if err := insertStorybookRow(ctx, "issue_labels", laraveldb.Values{"issue_id": 101, "label_id": 11}); err != nil {
			return err
		}
		for id := int64(1000); id < 1000+12; id++ {
			if err := insertStorybookRow(ctx, "issues", laraveldb.Values{
				"id": id, "workspace_id": 2, "title": fmt.Sprintf("Labs fixture issue %d", id), "body": "", "status": "open", "version": 1, "created_at": storyTime, "updated_at": storyTime,
			}); err != nil {
				return err
			}
		}
		for _, discussion := range fixtureDiscussions {
			if err := insertStorybookRow(ctx, "discussions", laraveldb.Values{
				"id": discussion.ID, "workspace_id": discussion.WorkspaceID, "category_id": discussion.CategoryID, "title": discussion.Title, "body": discussion.Body, "version": discussion.Version, "created_at": storyTime, "updated_at": storyTime,
			}); err != nil {
				return err
			}
		}
		for id := int64(2000); id < 2000+4; id++ {
			if err := insertStorybookRow(ctx, "discussions", laraveldb.Values{
				"id": id, "workspace_id": 2, "category_id": 21, "title": fmt.Sprintf("Labs fixture discussion %d", id), "body": "", "version": 1, "created_at": storyTime, "updated_at": storyTime,
			}); err != nil {
				return err
			}
		}
		if err := insertStorybookRow(ctx, "discussion_labels", laraveldb.Values{"discussion_id": 202, "label_id": 13}); err != nil {
			return err
		}
		for _, thread := range fixtureDiscussionThreads {
			createdAt := thread.CreatedAt.UTC().Format("2006-01-02 15:04:05")
			if err := insertStorybookRow(ctx, "discussion_threads", laraveldb.Values{
				"id": thread.ID, "discussion_id": thread.DiscussionID, "is_answer": storybookBoolInt(thread.IsAnswer), "body": thread.Body, "version": thread.Version, "created_at": createdAt,
			}); err != nil {
				return err
			}
			for _, reply := range thread.Comments {
				replyCreatedAt := reply.CreatedAt.UTC().Format("2006-01-02 15:04:05")
				var hiddenAt, hiddenReason any
				if reply.Hidden() {
					hiddenAt = replyCreatedAt
					hiddenReason = storybookNullableString(reply.HiddenReason)
				}
				if err := insertStorybookRow(ctx, "discussion_comments", laraveldb.Values{
					"id": reply.ID, "thread_id": reply.ThreadID, "body": reply.Body, "version": reply.Version, "created_at": replyCreatedAt, "hidden_at": hiddenAt, "hidden_reason": hiddenReason,
				}); err != nil {
					return err
				}
			}
		}

		for _, pull := range fixturePulls {
			createdAt := pull.CreatedAt.UTC().Format("2006-01-02 15:04:05")
			updatedAt := pull.UpdatedAt.UTC().Format("2006-01-02 15:04:05")
			if err := insertStorybookRow(ctx, "pull_requests", laraveldb.Values{
				"id": pull.ID, "base_ref": pull.BaseRef, "head_ref": pull.HeadRef, "title": pull.Title, "body": pull.Body, "status": pull.Status, "version": pull.Version, "created_at": createdAt, "updated_at": updatedAt,
			}); err != nil {
				return err
			}
		}
		for _, comment := range fixturePRComments {
			createdAt := comment.CreatedAt.UTC().Format("2006-01-02 15:04:05")
			var path, line, anchorSHA, diffSnippet, hiddenAt, hiddenReason any
			if comment.PathValue() != "" {
				path = comment.PathValue()
				line = int64(comment.LineValue())
			}
			if comment.AnchorSHAValue() != "" {
				anchorSHA = comment.AnchorSHAValue()
			}
			if comment.DiffSnippetValue() != "" {
				diffSnippet = comment.DiffSnippetValue()
			}
			if comment.Hidden() {
				hiddenAt = createdAt
				hiddenReason = storybookNullableString(comment.HiddenReason)
			}
			side := comment.Side
			if side == "" {
				side = "right"
			}
			if err := insertStorybookRow(ctx, "pr_comments", laraveldb.Values{
				"id": comment.ID, "pr_id": comment.PRID, "path": path, "line": line, "side": side, "anchor_sha": anchorSHA, "diff_snippet": diffSnippet, "body": comment.Body, "version": comment.Version, "created_at": createdAt, "hidden_at": hiddenAt, "hidden_reason": hiddenReason,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func appFor(fixtureName string) (*laravelappShim, error) {
	return appForBasePath(fixtureName, "")
}

func appForBasePath(fixtureName, basePath string) (*laravelappShim, error) {
	database, err := storybookDatabase(fixtureName)
	if err != nil {
		return nil, err
	}
	var app appHandle
	if basePath == "" {
		app, err = bootstrap.NewStorybook(fixturePullRepo{}, database)
	} else {
		app, err = bootstrap.NewStorybookWithBasePath(fixturePullRepo{}, database, basePath)
	}
	if err != nil {
		_ = database.Close()
		return nil, err
	}
	return &laravelappShim{app: app}, nil
}

type fixturePullRepo struct{}

func (fixturePullRepo) Refs(context.Context) ([]gitrepo.RefName, error) {
	return []gitrepo.RefName{
		{Name: "refs/heads/main", Short: "main"},
		{Name: "refs/heads/feat/live-fragments", Short: "feat/live-fragments"},
		{Name: "refs/heads/feat/review-anchors", Short: "feat/review-anchors"},
		{Name: "refs/heads/feat/pin-repair", Short: "feat/pin-repair"},
	}, nil
}

func (fixturePullRepo) CurrentBranch(context.Context) (string, error) {
	return "refs/heads/feat/live-fragments", nil
}

func (fixturePullRepo) NormalizeRef(_ context.Context, ref string) (string, error) {
	if ref == "" {
		return "", gitrepo.ErrBadRef
	}
	if strings.HasPrefix(ref, "refs/") {
		return ref, nil
	}
	return "refs/heads/" + ref, nil
}

func (fixturePullRepo) RevParse(context.Context, string) (string, error) {
	return "0123456789abcdef0123456789abcdef01234567", nil
}

func (fixturePullRepo) RevParsePair(context.Context, string, string) (string, string, error) {
	return "0123456789abcdef0123456789abcdef01234567", "abcdef0123456789abcdef0123456789abcdef01", nil
}

func (fixturePullRepo) Log(context.Context, string, string) ([]gitrepo.Commit, error) {
	return []gitrepo.Commit{
		{SHA: "abcdef0123456789abcdef0123456789abcdef01", ShortSHA: "abcdef0", Subject: "Refetch pull fragments", Author: "fixture", Date: time.Date(2026, 12, 6, 8, 30, 0, 0, time.UTC)},
	}, nil
}

func (fixturePullRepo) CheckMergeResolved(context.Context, string, string) (*gitrepo.MergeCheck, error) {
	return &gitrepo.MergeCheck{Status: gitrepo.MergeClean}, nil
}

func (fixturePullRepo) CheckMerge(context.Context, string, string) (*gitrepo.MergeCheck, error) {
	return &gitrepo.MergeCheck{Status: gitrepo.MergeClean}, nil
}

func (fixturePullRepo) Merge(context.Context, string, string, gitrepo.MergeMethod, string) (*gitrepo.MergeResult, error) {
	panic("storybook: Merge not implemented")
}

func (fixturePullRepo) UpdatePin(context.Context, int64, string) error {
	panic("storybook: UpdatePin not implemented")
}

func (fixturePullRepo) RepairPin(context.Context, int64, string, string) error {
	panic("storybook: RepairPin not implemented")
}

func (fixturePullRepo) MergeBase(context.Context, string, string) (string, error) {
	return "0123456789abcdef0123456789abcdef01234567", nil
}

func (fixturePullRepo) ChangedFiles(context.Context, string, string) ([]gitrepo.FileChange, error) {
	return []gitrepo.FileChange{
		{Status: "M", OldPath: "internal/live/client.js", NewPath: "internal/live/client.js"},
	}, nil
}

func (fixturePullRepo) Diff(context.Context, string, string, ...string) (string, bool, error) {
	return `diff --git a/internal/live/client.js b/internal/live/client.js
index 1111111..2222222 100644
--- a/internal/live/client.js
+++ b/internal/live/client.js
@@ -10,7 +10,8 @@
 context
-oldFetch()
+newFetch()
+scheduleRefetch()
 context
`, false, nil
}

func (fixturePullRepo) Snippet(context.Context, string, string, int, int) (string, int, error) {
	return `newFetch()
scheduleRefetch()`, 11, nil
}

func (fixturePullRepo) PinRepairState(_ context.Context, id int64, _ string) (bool, string, error) {
	return id == 601, "", nil
}

func (fixturePullRepo) PinHead(context.Context, int64, string) error {
	return nil
}

func (fixturePullRepo) Unpin(context.Context, int64) error {
	return nil
}

type appHandle interface {
	ServeHTTP(http.ResponseWriter, *http.Request)
	Close() error
}

// laravelappShim hides the concrete framework type inside the host boundary.
type laravelappShim struct {
	app appHandle
}

// RenderPage renders one GET path through the real Laravel application and
// returns the response body for a print story.
func RenderPage(path, fixtureName string) string {
	return renderPageWithBasePath(path, fixtureName, "")
}

const storybookFixtureQuery = "__storybook_fixture"

var liveEndpointAttrPattern = regexp.MustCompile(`(data-live-(?:events|fragment)=")([^"]+)(")`)

func renderPageWithBasePath(path, fixtureName, basePath string) string {
	app, err := appForBasePath(fixtureName, basePath)
	if err != nil {
		panic(err)
	}
	defer app.app.Close()
	rec := httptest.NewRecorder()
	app.app.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code >= http.StatusInternalServerError {
		panic(fmt.Sprintf("render failed: %d %s", rec.Code, rec.Body.String()))
	}
	return rewriteLiveFixtureURLs(rec.Body.String(), fixtureName)
}

// rewriteLiveFixtureURLs keeps fixture identity in the client-owned live
// endpoint URLs. The page and fragment/SSE endpoints share the application's
// absolute routes, so the unified storybook proxy cannot otherwise tell an
// empty-fixture page apart from the default-fixture page.
func rewriteLiveFixtureURLs(body, fixtureName string) string {
	if fixtureName == "default" {
		return body
	}
	return liveEndpointAttrPattern.ReplaceAllStringFunc(body, func(attr string) string {
		parts := liveEndpointAttrPattern.FindStringSubmatch(attr)
		if len(parts) != 4 {
			return attr
		}
		separator := "?"
		if strings.Contains(parts[2], "?") {
			separator = "&amp;"
		}
		return parts[1] + parts[2] + separator + storybookFixtureQuery + "=" + url.QueryEscape(fixtureName) + parts[3]
	})
}

func requestFixtureName(r *http.Request) string {
	if name := r.URL.Query().Get(storybookFixtureQuery); name != "" {
		return name
	}
	return "default"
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

// ServeLiveFixture serves the narrow set of live-update endpoints needed by
// Laravel fixture pages in the unified storybook. It returns false for every
// other path so the classic application fallback keeps its normal meaning.
// List endpoints are safe to claim because classic does not implement them;
// detail endpoints are claimed only for IDs present in these fixtures.
func ServeLiveFixture(w http.ResponseWriter, r *http.Request) bool {
	if !isLiveFixturePath(r) {
		return false
	}
	app, err := appFor(requestFixtureName(r))
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return true
	}
	defer app.app.Close()
	app.app.ServeHTTP(w, r)
	return true
}

func isLiveFixturePath(r *http.Request) bool {
	path := r.URL.Path
	if path == "/workspaces/events" || path == "/workspaces/fragments/list" {
		return true
	}
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 3 && parts[0] == "pulls" {
		id, err := strconv.ParseInt(parts[1], 10, 64)
		if err != nil {
			return false
		}
		st := fixtureIndex{workspaces: fixture(requestFixtureName(r))}
		if _, err := st.pullRequest(id); err != nil {
			return false
		}
		if len(parts) == 3 && parts[2] == "events" {
			return true
		}
		return len(parts) == 4 && parts[2] == "fragments" && (parts[3] == "article" || parts[3] == "comments")
	}
	if len(parts) < 4 || parts[0] != "w" {
		return false
	}
	st := fixtureIndex{workspaces: fixture(requestFixtureName(r))}
	ws, err := st.workspaceBySlug(parts[1])
	if err != nil {
		return false
	}
	kind := parts[2]
	if kind != "issues" && kind != "discussions" {
		return false
	}
	// /w/{workspace}/{issues,discussions}/events and /fragments/list are
	// Laravel-only list live-update routes, so proxying them cannot shadow a
	// classic endpoint.
	if len(parts) == 4 && parts[3] == "events" {
		return true
	}
	if len(parts) == 5 && parts[3] == "fragments" && parts[4] == "list" {
		return true
	}
	id, err := strconv.ParseInt(parts[3], 10, 64)
	if err != nil {
		return false
	}
	if kind == "issues" {
		if _, err := st.issueInWorkspace(ws.ID, id); err != nil {
			return false
		}
	} else {
		discussion, err := st.discussion(id)
		if err != nil || discussion.WorkspaceID != ws.ID {
			return false
		}
	}
	// Detail events and fragments overlap classic route shapes, so claim only
	// the Laravel fixture IDs.
	if len(parts) == 5 && parts[4] == "events" {
		return true
	}
	if len(parts) != 6 || parts[4] != "fragments" {
		return false
	}
	if kind == "issues" {
		return parts[5] == "article" || parts[5] == "comments"
	}
	return parts[5] == "article" || parts[5] == "threads" || parts[5] == "replies"
}

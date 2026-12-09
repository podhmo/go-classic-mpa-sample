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
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

var workspaces = []*store.Workspace{
	{ID: 1, Slug: "default", Name: "default", Description: "Storybook workspace.", IssueCount: 3, DiscussionCount: 2},
	{ID: 2, Slug: "labs", Name: "Labs", Description: "Experimental projects.", IssueCount: 12, DiscussionCount: 4},
}

var fixtureDiscussionCategories = []*store.DiscussionCategory{
	{ID: 21, Name: "General", Slug: "general", Format: store.CategoryFormatOpen},
	{ID: 22, Name: "Q&A", Slug: "qa", Format: store.CategoryFormatQA},
}

var fixtureDiscussions = []*store.Discussion{
	{ID: 201, WorkspaceID: 1, Category: store.DiscussionCategory{ID: 21, Name: "General", Slug: "general", Format: store.CategoryFormatOpen}, Title: "Compare discussion filters", Body: "Laravel fixture.", Answered: false, Version: 1, CreatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC)},
	{ID: 202, WorkspaceID: 1, Category: store.DiscussionCategory{ID: 22, Name: "Q&A", Slug: "qa", Format: store.CategoryFormatQA}, Title: "How should answer invalidation work?", Body: "Question fixture.", Answered: true, Version: 1, CreatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)},
}

var fixtureComments = []*store.Comment{
	{ID: 301, IssueID: 101, Body: "A **markdown** comment fixture.", CreatedAt: time.Date(2026, 12, 5, 9, 30, 0, 0, time.UTC)},
	{ID: 302, IssueID: 101, Body: "Hidden comment fixture.", CreatedAt: time.Date(2026, 12, 5, 9, 45, 0, 0, time.UTC), Moderation: store.Moderation{Hidden: true, HiddenReason: store.HideReasonSpam}},
}

var fixtureDiscussionThreads = []*store.DiscussionThread{
	{ID: 401, DiscussionID: 201, Body: "First thread fixture with **markdown**.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC), Comments: []*store.DiscussionComment{
		{ID: 501, ThreadID: 401, Body: "Reply fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 15, 0, 0, time.UTC)},
		{ID: 502, ThreadID: 401, Body: "Hidden reply fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC), Moderation: store.Moderation{Hidden: true, HiddenReason: store.HideReasonOutdated}},
	}},
	{ID: 402, DiscussionID: 202, IsAnswer: true, Body: "Accepted answer fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)},
}

var fixturePulls = []*store.PullRequest{
	{ID: 601, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/live-fragments", Title: "Refetch pull fragments after SSE hints", Body: "Laravel pull fixture.", Status: store.PRStatusOpen, Version: 1, CreatedAt: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 6, 8, 0, 0, 0, time.UTC)},
	{ID: 602, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/review-anchors", Title: "Anchor review comments to diff lines", Body: "Fixture.", Status: store.PRStatusMerged, Version: 2, CreatedAt: time.Date(2026, 12, 5, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)},
	{ID: 603, BaseRef: "refs/heads/main", HeadRef: "refs/heads/feat/pin-repair", Title: "Repair stale pull pins", Body: "Fixture.", Status: store.PRStatusClosed, Version: 1, CreatedAt: time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC), UpdatedAt: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)},
}

var fixturePRComments = []*store.PRComment{
	{ID: 701, PRID: 601, Body: "Conversation comment fixture with **markdown**.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 0, 0, 0, time.UTC)},
	{ID: 702, PRID: 601, Path: "internal/live/client.js", Line: 12, Side: "right", AnchorSHA: "abcdef0123456789abcdef0123456789abcdef01", DiffSnippet: "@@ -10,6 +10,7 @@", Body: "Anchored fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 15, 0, 0, time.UTC)},
	{ID: 703, PRID: 601, Body: "Hidden moderation fixture.", Version: 1, CreatedAt: time.Date(2026, 12, 6, 9, 30, 0, 0, time.UTC), Moderation: store.Moderation{Hidden: true, HiddenReason: store.HideReasonOutdated}},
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

func (s fixtureStore) WorkspaceByID(_ context.Context, id int64) (*store.Workspace, error) {
	for _, ws := range s.workspaces {
		if ws.ID == id {
			return ws, nil
		}
	}
	return nil, store.ErrNotFound
}

func (s fixtureStore) CreateWorkspace(context.Context, store.WorkspaceInput) (int64, error) {
	panic("storybook: CreateWorkspace not implemented")
}

func (s fixtureStore) DeleteWorkspace(context.Context, string) error {
	panic("storybook: DeleteWorkspace not implemented")
}

func (s fixtureStore) ListPullRequests(_ context.Context, f store.PRListFilter) ([]*store.PullRequest, int, error) {
	out := make([]*store.PullRequest, 0, len(fixturePulls))
	status := f.Status
	if status == "" {
		status = store.PRStatusOpen
	}
	query := strings.ToLower(f.Query)
	for _, pr := range fixturePulls {
		if status != "all" && pr.Status != status {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(pr.Title), query) && !strings.Contains(strings.ToLower(pr.Body), query) {
			continue
		}
		out = append(out, pr)
	}
	if f.Sort == "oldest" {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	total := len(out)
	page := max(f.Page, 1)
	perPage := f.PerPage
	if perPage <= 0 {
		perPage = store.DefaultListPerPage
	}
	start := (page - 1) * perPage
	if start >= len(out) {
		return []*store.PullRequest{}, total, nil
	}
	end := min(start+perPage, len(out))
	return out[start:end], total, nil
}

func (s fixtureStore) GetPullRequest(_ context.Context, id int64) (*store.PullRequest, error) {
	for _, pr := range fixturePulls {
		if pr.ID == id {
			return pr, nil
		}
	}
	return nil, store.ErrNotFound
}

func (s fixtureStore) CreatePullRequest(context.Context, store.PRInput, int64, func(int64) error) (int64, error) {
	panic("storybook: CreatePullRequest not implemented")
}

func (s fixtureStore) UpdatePullRequest(context.Context, int64, store.PRInput) error {
	panic("storybook: UpdatePullRequest not implemented")
}

func (s fixtureStore) CreatePRComment(context.Context, int64, store.PRCommentInput, int64) (int64, error) {
	panic("storybook: CreatePRComment not implemented")
}

func (s fixtureStore) ClosePullRequest(context.Context, int64, string, string) error {
	panic("storybook: ClosePullRequest not implemented")
}

func (s fixtureStore) ReopenPullRequest(context.Context, int64) error {
	panic("storybook: ReopenPullRequest not implemented")
}

func (s fixtureStore) ReserveMerge(context.Context, int64) (int64, error) {
	panic("storybook: ReserveMerge not implemented")
}

func (s fixtureStore) ReleaseMerge(context.Context, int64, int64) error {
	panic("storybook: ReleaseMerge not implemented")
}

func (s fixtureStore) MarkMergedWithReservation(context.Context, int64, store.PRMergeInfo, int64) error {
	panic("storybook: MarkMergedWithReservation not implemented")
}

func (s fixtureStore) ListPRComments(_ context.Context, prID int64) ([]*store.PRComment, error) {
	out := make([]*store.PRComment, 0, len(fixturePRComments))
	for _, comment := range fixturePRComments {
		if comment.PRID == prID {
			out = append(out, comment)
		}
	}
	return out, nil
}

func (s fixtureStore) UpdatePRCommentVersion(context.Context, int64, int64, string, int64) error {
	panic("storybook: UpdatePRCommentVersion not implemented")
}

func (s fixtureStore) DeletePRComment(context.Context, int64, int64) error {
	panic("storybook: DeletePRComment not implemented")
}

func (s fixtureStore) SetPRCommentHidden(context.Context, int64, int64, string) error {
	panic("storybook: SetPRCommentHidden not implemented")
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
func (fixtureStore) GetIssue(_ context.Context, id int64) (*store.Issue, error) {
	for _, issue := range fixtureIssues {
		if issue.ID == id {
			return issue, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) GetIssueInWorkspace(_ context.Context, wsID, id int64) (*store.Issue, error) {
	for _, issue := range fixtureIssues {
		if issue.WorkspaceID == wsID && issue.ID == id {
			return issue, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) CreateIssue(context.Context, int64, store.IssueInput, int64) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) UpdateIssue(context.Context, int64, store.IssueInput) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) DeleteIssue(context.Context, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) SetIssueStatus(context.Context, int64, string) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) ListComments(_ context.Context, issueID int64) ([]*store.Comment, error) {
	out := make([]*store.Comment, 0, len(fixtureComments))
	for _, comment := range fixtureComments {
		if comment.IssueID == issueID {
			out = append(out, comment)
		}
	}
	return out, nil
}
func (fixtureStore) CreateComment(context.Context, int64, string, int64) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) GetComment(_ context.Context, issueID, commentID int64) (*store.Comment, error) {
	for _, comment := range fixtureComments {
		if comment.IssueID == issueID && comment.ID == commentID {
			return comment, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) UpdateCommentVersion(context.Context, int64, int64, string, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) DeleteComment(context.Context, int64, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) SetCommentHidden(context.Context, int64, int64, string) error {
	return errors.New("storybook fixture is read-only")
}

func (fixtureStore) ListDiscussionCategories(context.Context) ([]*store.DiscussionCategory, error) {
	return fixtureDiscussionCategories, nil
}
func (fixtureStore) ListDiscussions(_ context.Context, wsID int64, f store.DiscussionListFilter) ([]*store.Discussion, int, error) {
	out := make([]*store.Discussion, 0, len(fixtureDiscussions))
	for _, discussion := range fixtureDiscussions {
		if discussion.WorkspaceID != wsID || (f.CategorySlug != "" && discussion.Category.Slug != f.CategorySlug) ||
			(f.Answered == "yes" && !discussion.Answered) || (f.Answered == "no" && discussion.Answered) {
			continue
		}
		if f.Query != "" {
			q := strings.ToLower(f.Query)
			if !strings.Contains(strings.ToLower(discussion.Title), q) && !strings.Contains(strings.ToLower(discussion.Body), q) {
				continue
			}
		}
		copyDiscussion := *discussion
		if discussion.ID == 202 {
			copyDiscussion.Labels = []store.Label{*fixtureLabels[2]}
		}
		out = append(out, &copyDiscussion)
	}
	if f.Sort == "oldest" {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, len(out), nil
}
func (fixtureStore) GetDiscussion(_ context.Context, id int64) (*store.Discussion, error) {
	for _, discussion := range fixtureDiscussions {
		if discussion.ID == id {
			return discussion, nil
		}
	}
	return nil, store.ErrNotFound
}
func (fixtureStore) DeleteDiscussion(context.Context, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) CreateDiscussion(context.Context, int64, store.DiscussionInput, int64) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) UpdateDiscussion(context.Context, int64, store.DiscussionInput) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) ListDiscussionThreads(_ context.Context, discussionID int64) ([]*store.DiscussionThread, error) {
	out := make([]*store.DiscussionThread, 0, len(fixtureDiscussionThreads))
	for _, thread := range fixtureDiscussionThreads {
		if thread.DiscussionID == discussionID {
			out = append(out, thread)
		}
	}
	return out, nil
}
func (fixtureStore) CreateDiscussionThread(context.Context, int64, string, int64) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) CreateDiscussionComment(context.Context, int64, int64, string, int64) (int64, error) {
	return 0, errors.New("storybook fixture is read-only")
}
func (fixtureStore) SetThreadAnswer(context.Context, int64, int64, bool) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) UpdateDiscussionThreadVersion(context.Context, int64, int64, string, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) DeleteDiscussionThread(context.Context, int64, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) SetDiscussionThreadHidden(context.Context, int64, int64, string) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) UpdateDiscussionCommentVersion(context.Context, int64, int64, int64, string, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) DeleteDiscussionComment(context.Context, int64, int64, int64) error {
	return errors.New("storybook fixture is read-only")
}
func (fixtureStore) SetDiscussionCommentHidden(context.Context, int64, int64, int64, string) error {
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

func seedStorybookWorkspaceModels(database *bootstrap.Database, fixtureName string) error {
	ctx := context.Background()
	tx, err := database.DB.Pool().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DELETE FROM workspaces"); err != nil {
		return err
	}
	if fixtureName == "empty" {
		return tx.Commit()
	}

	for _, category := range fixtureDiscussionCategories {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO discussion_categories(id, name, slug, description, format) VALUES(?, ?, ?, '', ?)",
			category.ID, category.Name, category.Slug, category.Format); err != nil {
			return err
		}
	}
	storyTime := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05")
	for _, ws := range workspaces {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO workspaces(id, slug, name, description, created_at) VALUES(?, ?, ?, ?, ?)",
			ws.ID, ws.Slug, ws.Name, ws.Description, storyTime); err != nil {
			return err
		}
	}
	for _, label := range fixtureLabels {
		var workspaceID any
		if label.WorkspaceID != 0 {
			workspaceID = label.WorkspaceID
		}
		archived := 0
		if label.Archived {
			archived = 1
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO labels(id, workspace_id, kind, name, color, version, archived) VALUES(?, ?, ?, ?, ?, ?, ?)",
			label.ID, workspaceID, label.Kind, label.Name, label.Color, label.Version, archived); err != nil {
			return err
		}
	}
	for _, issue := range fixtureIssues {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO issues(id, workspace_id, title, body, status, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)",
			issue.ID, issue.WorkspaceID, issue.Title, issue.Body, issue.Status, issue.Version, storyTime, storyTime); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO issue_labels(issue_id, label_id) VALUES(101, 11)"); err != nil {
		return err
	}
	for id := int64(1000); id < 1000+12; id++ {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO issues(id, workspace_id, title, body, status, version, created_at, updated_at) VALUES(?, 2, ?, '', 'open', 1, ?, ?)",
			id, fmt.Sprintf("Labs fixture issue %d", id), storyTime, storyTime); err != nil {
			return err
		}
	}
	for _, discussion := range fixtureDiscussions {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO discussions(id, workspace_id, category_id, title, body, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?)",
			discussion.ID, discussion.WorkspaceID, discussion.Category.ID, discussion.Title, discussion.Body, discussion.Version, storyTime, storyTime); err != nil {
			return err
		}
	}
	for id := int64(2000); id < 2000+4; id++ {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO discussions(id, workspace_id, category_id, title, body, version, created_at, updated_at) VALUES(?, 2, 21, ?, '', 1, ?, ?)",
			id, fmt.Sprintf("Labs fixture discussion %d", id), storyTime, storyTime); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO discussion_labels(discussion_id, label_id) VALUES(202, 13)"); err != nil {
		return err
	}
	for _, thread := range fixtureDiscussionThreads {
		isAnswer := 0
		if thread.IsAnswer {
			isAnswer = 1
		}
		createdAt := thread.CreatedAt.UTC().Format("2006-01-02 15:04:05")
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO discussion_threads(id, discussion_id, is_answer, body, version, created_at) VALUES(?, ?, ?, ?, ?, ?)",
			thread.ID, thread.DiscussionID, isAnswer, thread.Body, thread.Version, createdAt); err != nil {
			return err
		}
		for _, reply := range thread.Comments {
			replyCreatedAt := reply.CreatedAt.UTC().Format("2006-01-02 15:04:05")
			var hiddenAt, hiddenReason any
			if reply.Hidden {
				hiddenAt = replyCreatedAt
				hiddenReason = reply.HiddenReason
			}
			if _, err := tx.ExecContext(ctx,
				"INSERT INTO discussion_comments(id, thread_id, body, version, created_at, hidden_at, hidden_reason) VALUES(?, ?, ?, ?, ?, ?, ?)",
				reply.ID, reply.ThreadID, reply.Body, reply.Version, replyCreatedAt, hiddenAt, hiddenReason); err != nil {
				return err
			}
		}
	}

	for _, pull := range fixturePulls {
		createdAt := pull.CreatedAt.UTC().Format("2006-01-02 15:04:05")
		updatedAt := pull.UpdatedAt.UTC().Format("2006-01-02 15:04:05")
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO pull_requests(id, base_ref, head_ref, title, body, status, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)",
			pull.ID, pull.BaseRef, pull.HeadRef, pull.Title, pull.Body, pull.Status, pull.Version, createdAt, updatedAt); err != nil {
			return err
		}
	}
	for _, comment := range fixturePRComments {
		createdAt := comment.CreatedAt.UTC().Format("2006-01-02 15:04:05")
		var path, anchorSHA, diffSnippet, hiddenAt, hiddenReason any
		var line any
		if comment.Path != "" {
			path = comment.Path
			line = comment.Line
		}
		if comment.AnchorSHA != "" {
			anchorSHA = comment.AnchorSHA
		}
		if comment.DiffSnippet != "" {
			diffSnippet = comment.DiffSnippet
		}
		if comment.Hidden {
			hiddenAt = createdAt
			hiddenReason = comment.HiddenReason
		}
		side := comment.Side
		if side == "" {
			side = "right"
		}
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO pr_comments(id, pr_id, path, line, side, anchor_sha, diff_snippet, body, version, created_at, hidden_at, hidden_reason) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			comment.ID, comment.PRID, path, line, side, anchorSHA, diffSnippet, comment.Body, comment.Version, createdAt, hiddenAt, hiddenReason); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func storybookBasePath() (string, error) {
	var candidates []string
	if _, file, _, ok := runtime.Caller(0); ok {
		candidates = append(candidates, filepath.Join(filepath.Dir(file), "..", ".."))
	}
	if wd, err := os.Getwd(); err == nil {
		for dir := wd; ; dir = filepath.Dir(dir) {
			candidates = append(candidates, dir)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
		}
	}
	for _, candidate := range candidates {
		basePath, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if info, err := os.Stat(filepath.Join(basePath, "resources", "views")); err == nil && info.IsDir() {
			return basePath, nil
		}
	}
	return "", errors.New("storybook: cannot locate resources/views")
}

func appFor(fixtureName string) (*laravelappShim, error) {
	basePath, err := storybookBasePath()
	if err != nil {
		return nil, err
	}
	return appForBasePath(fixtureName, basePath)
}

func appForBasePath(fixtureName, basePath string) (*laravelappShim, error) {
	database, err := storybookDatabase(fixtureName)
	if err != nil {
		return nil, err
	}
	app, err := bootstrap.NewStorybook(fixtureStore{workspaces: fixture(fixtureName), labels: fixtureLabels}, http.NotFoundHandler(), fixturePullRepo{}, events.NewHub(), slog.New(slog.NewTextHandler(io.Discard, nil)), database, basePath)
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
	basePath, err := storybookBasePath()
	if err != nil {
		panic(err)
	}
	return renderPageWithBasePath(path, fixtureName, basePath)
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
		st := fixtureStore{workspaces: fixture(requestFixtureName(r)), labels: fixtureLabels}
		if _, err := st.GetPullRequest(r.Context(), id); err != nil {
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
	st := fixtureStore{workspaces: fixture(requestFixtureName(r)), labels: fixtureLabels}
	ws, err := st.WorkspaceBySlug(r.Context(), parts[1])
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
		if _, err := st.GetIssueInWorkspace(r.Context(), ws.ID, id); err != nil {
			return false
		}
	} else {
		discussion, err := st.GetDiscussion(r.Context(), id)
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

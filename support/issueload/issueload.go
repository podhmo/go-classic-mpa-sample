// Package issueload resolves the canonical workspace-scoped issue route model
// shared by the issue resource and its sub-resources.
package issueload

import (
	"context"
	"net/http"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func issueQuery() *model.Builder[models.Issue] {
	return model.Query[models.Issue]().
		With("author").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
}

func legacyUser(user *models.User) *store.User {
	if user == nil {
		return nil
	}
	return &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func legacyLabel(label models.Label) store.Label {
	workspaceID := int64(0)
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return store.Label{
		ID:          label.ID,
		WorkspaceID: workspaceID,
		Kind:        label.Kind,
		Name:        label.Name,
		Color:       label.Color,
		Version:     label.Version,
		Archived:    label.Archived,
	}
}

// LegacyIssue converts the route model to the legacy view DTO while handlers
// still render through the original templates.
func LegacyIssue(issue *models.Issue) *store.Issue {
	out := &store.Issue{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
		Title:       issue.Title,
		Body:        issue.Body,
		Status:      issue.Status,
		Version:     issue.Version,
		CreatedAt:   issue.CreatedAt,
		UpdatedAt:   issue.UpdatedAt,
		Author:      legacyUser(issue.Author),
	}
	for _, label := range issue.Labels {
		out.Labels = append(out.Labels, legacyLabel(label))
	}
	return out
}

// LegacyComment converts a comment route model to the legacy view DTO.
func LegacyComment(comment *models.Comment) *store.Comment {
	out := &store.Comment{
		ID:        comment.ID,
		IssueID:   comment.IssueID,
		Body:      comment.Body,
		Version:   comment.Version,
		CreatedAt: comment.CreatedAt,
		Author:    legacyUser(comment.Author),
	}
	if comment.EditedAt != nil {
		out.EditedAt = *comment.EditedAt
	}
	out.Hidden = comment.HiddenAt != nil
	if comment.HiddenReason != nil {
		out.HiddenReason = *comment.HiddenReason
	}
	return out
}

func issueByID(ctx context.Context, id int64) (*models.Issue, error) {
	issue, err := issueQuery().Where("id", "=", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

func filteredIssues(wsID int64, f store.ListFilter) *model.Builder[models.Issue] {
	query := model.Query[models.Issue]().Where("workspace_id", "=", wsID)
	search := store.ParseIssueSearchQuery(f.Query)
	status := f.Status
	if status == "" {
		status = store.StatusOpen
		if len(search.Statuses) > 0 {
			status = "all"
		}
	}
	if status != "all" {
		query = query.Where("status", "=", status)
	}
	if len(search.Statuses) > 1 {
		query = query.WhereRaw("1 = 0")
	} else if len(search.Statuses) == 1 {
		query = query.Where("status", "=", search.Statuses[0])
	}
	for _, term := range search.Terms {
		query = query.WhereRaw("(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0)", term, term)
	}
	for _, name := range search.Labels {
		query = query.WhereRaw(`EXISTS (
			SELECT 1 FROM issue_labels il JOIN labels l ON l.id = il.label_id
			WHERE il.issue_id = issues.id AND l.kind = ? AND lower(l.name) = lower(?)
			AND (l.workspace_id IS NULL OR l.workspace_id = ?))`, store.KindLabelIssue, name, wsID)
	}
	for _, name := range search.Authors {
		query = query.WhereRaw("EXISTS (SELECT 1 FROM users ua WHERE ua.id = issues.author_id AND ua.name = ?)", name)
	}
	if f.LabelID > 0 {
		query = query.WhereRaw("EXISTS (SELECT 1 FROM issue_labels il WHERE il.issue_id = issues.id AND il.label_id = ?)", f.LabelID)
	}
	return query
}

// ListIssues reads one browser list page with authors and labels eager-loaded,
// plus the total before pagination. The filter SQL keeps the legacy search
// contract while the projection moves onto Laravel models.
func ListIssues(ctx context.Context, wsID int64, f store.ListFilter) ([]*store.Issue, int, error) {
	filtered := filteredIssues(wsID, f)
	total, err := filtered.Count(ctx)
	if err != nil {
		return nil, 0, err
	}

	page := f.Page
	if page < 1 || page > store.MaxListPage {
		page = 1
	}
	perPage := f.PerPage
	if perPage <= 0 {
		perPage = store.DefaultListPerPage
	} else if perPage > store.MaxListPerPage {
		perPage = store.MaxListPerPage
	}
	query := filtered.
		With("author").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		}).
		Limit(perPage).
		Offset((page - 1) * perPage)
	if f.Sort == "oldest" {
		query = query.OrderBy("created_at").OrderBy("id")
	} else {
		query = query.OrderByDesc("created_at").OrderByDesc("id")
	}
	issues, err := query.Get(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*store.Issue, 0, len(issues))
	for i := range issues {
		out = append(out, LegacyIssue(&issues[i]))
	}
	return out, total, nil
}

// IssueInWorkspace resolves an issue only when it belongs to wsID; an id from
// another workspace is the same not-found as a missing row.
func IssueInWorkspace(ctx context.Context, wsID, issueID int64) (*store.Issue, error) {
	issueModel, err := issueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	issue := LegacyIssue(issueModel)
	if issue.WorkspaceID != wsID {
		return nil, store.ErrNotFound
	}
	return issue, nil
}

// ListComments reads an issue's timeline with authors through Laravel model
// relationships, returning the legacy DTOs the current templates expect.
func ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error) {
	comments, err := model.Query[models.Comment]().
		With("author").
		Where("issue_id", "=", issueID).
		OrderBy("created_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*store.Comment, 0, len(comments))
	for i := range comments {
		out = append(out, LegacyComment(&comments[i]))
	}
	return out, nil
}

func commentByID(ctx context.Context, issueID, commentID int64) (*models.Comment, error) {
	comment, err := model.Query[models.Comment]().
		With("author").
		Where("id", "=", commentID).
		Where("issue_id", "=", issueID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

// CommentInIssue resolves one comment in an issue with its author.
func CommentInIssue(ctx context.Context, issueID, commentID int64) (*store.Comment, error) {
	comment, err := commentByID(ctx, issueID, commentID)
	if err != nil {
		return nil, err
	}
	return LegacyComment(comment), nil
}

type Detail struct {
	layout.Base
	Issue *store.Issue
}

func Load(r *lweb.Request) (Detail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.BySlug(r, r.PathValue("workspace"))
	if err != nil {
		return Detail{}, err
	}
	base.Section = "issues"
	base.Workspace = ws

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	issueModel, err := issueByID(r, id)
	if err != nil {
		return Detail{}, err
	}
	issue := LegacyIssue(issueModel)
	if issue.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, store.ErrNotFound
		}
		real, err := workspace.ByID(r, issue.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	return Detail{Base: base, Issue: issue}, nil
}

type CommentDetail struct {
	layout.Base
	Issue   *store.Issue
	Comment *store.Comment
}

// LoadComment resolves a comment inside the workspace-scoped issue. Unlike
// Load, cross-workspace issue URLs are not canonicalized here because comment
// mutation routes are not idempotent GETs.
func LoadComment(r *lweb.Request) (CommentDetail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.BySlug(r, r.PathValue("workspace"))
	if err != nil {
		return CommentDetail{}, err
	}
	base.Section = "issues"
	base.Workspace = ws

	issueID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || issueID <= 0 {
		return CommentDetail{}, store.ErrNotFound
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return CommentDetail{}, store.ErrNotFound
	}
	issueModel, err := issueByID(r, issueID)
	if err != nil {
		return CommentDetail{}, err
	}
	issue := LegacyIssue(issueModel)
	if issue.WorkspaceID != ws.ID {
		return CommentDetail{}, store.ErrNotFound
	}
	commentModel, err := commentByID(r, issue.ID, commentID)
	if err != nil {
		return CommentDetail{}, err
	}
	return CommentDetail{Base: base, Issue: issue, Comment: LegacyComment(commentModel)}, nil
}

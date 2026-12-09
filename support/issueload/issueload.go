// Package issueload resolves the canonical workspace-scoped issue route model
// shared by the issue resource and its sub-resources.
package issueload

import (
	"context"
	"database/sql"
	"net/http"
	"net/url"
	"strconv"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func issueQuery() *model.Builder[models.Issue] {
	return model.Query[models.Issue]().
		With("author").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
}

func ListURL(ws *models.Workspace, f ListFilter, explicitOpen bool) string {
	v := url.Values{}
	if f.Status != "" && (f.Status != models.IssueStatusOpen || explicitOpen) {
		v.Set("status", f.Status)
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.LabelID != 0 {
		v.Set("label", strconv.FormatInt(f.LabelID, 10))
	}
	if f.Sort != "" {
		v.Set("sort", f.Sort)
	}
	if f.Page > 1 {
		v.Set("page", strconv.Itoa(f.Page))
	}
	if enc := v.Encode(); enc != "" {
		return "/w/" + ws.Slug + "/issues?" + enc
	}
	return "/w/" + ws.Slug + "/issues"
}

func PageURL(ws *models.Workspace, f ListFilter, page int) string {
	f.Page = page
	return ListURL(ws, f, false)
}

func StatusURL(ws *models.Workspace, f ListFilter, status string) string {
	f.Status = status
	f.Page = 1
	return ListURL(ws, f, f.Query != "")
}

func LabelURL(ws *models.Workspace, f ListFilter, labelID int64) string {
	f.LabelID = labelID
	f.Page = 1
	return ListURL(ws, f, false)
}

// IssueFromRouteInWorkspace resolves the `{id}` issue route parameter only
// inside wsID. Cross-workspace IDs are the same not-found as missing rows.
func IssueFromRouteInWorkspace(r *lweb.Request, wsID int64) (*models.Issue, error) {
	issue, err := issueQuery().
		Where("workspace_id", "=", wsID).
		FromRoute(r, "id")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

func issueFromRoute(r *lweb.Request) (*models.Issue, error) {
	issue, err := issueQuery().FromRoute(r, "id")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

func commentFromRoute(r *lweb.Request, issueID int64) (*models.Comment, error) {
	comment, err := model.Query[models.Comment]().
		With("author").
		Where("issue_id", "=", issueID).
		FromRoute(r, "cid")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

func issueByID(ctx context.Context, id int64) (*models.Issue, error) {
	issue, err := issueQuery().Where("id", "=", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &issue, nil
}

func filteredIssues(wsID int64, f ListFilter) *model.Builder[models.Issue] {
	query := model.Query[models.Issue]().Where("workspace_id", "=", wsID)
	search := ParseSearchQuery(f.Query)
	status := f.Status
	if status == "" {
		status = models.IssueStatusOpen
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
		linkedLabel := db.Table("issue_labels as il").
			SelectRaw("1").
			Join("labels as l", "l.id", "=", "il.label_id").
			WhereColumn("il.issue_id", "=", "issues.id").
			Where("l.kind", "=", models.LabelKindIssue).
			WhereRaw("lower(l.name) = lower(?)", name).
			WhereGroup(func(q *db.Query) *db.Query {
				return q.WhereNull("l.workspace_id").OrWhere("l.workspace_id", "=", wsID)
			})
		query = query.WhereExists(linkedLabel)
	}
	for _, name := range search.Authors {
		author := db.Table("users as ua").
			SelectRaw("1").
			WhereColumn("ua.id", "=", "issues.author_id").
			Where("ua.name", "=", name)
		query = query.WhereExists(author)
	}
	if f.LabelID > 0 {
		link := db.Table("issue_labels as il").
			SelectRaw("1").
			WhereColumn("il.issue_id", "=", "issues.id").
			Where("il.label_id", "=", f.LabelID)
		query = query.WhereExists(link)
	}
	return query
}

// ListIssues reads one browser list page with authors and labels eager-loaded,
// plus the total before pagination. The filter SQL keeps the legacy search
// contract while the projection moves onto Laravel models.
func ListIssues(ctx context.Context, wsID int64, f ListFilter) ([]*models.Issue, int, error) {
	query := filteredIssues(wsID, f).
		With("author").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
	if f.Sort == "oldest" {
		query = query.OrderBy("created_at").OrderBy("id")
	} else {
		query = query.OrderByDesc("created_at").OrderByDesc("id")
	}
	result, err := query.Paginate(ctx, pager.ListPage(f.Page, f.PerPage))
	if err != nil {
		return nil, 0, err
	}
	issues := result.Items()
	out := make([]*models.Issue, 0, len(issues))
	for i := range issues {
		out = append(out, &issues[i])
	}
	return out, result.Total(), nil
}

// IssueInWorkspace resolves an issue only when it belongs to wsID; an id from
// another workspace is the same not-found as a missing row.
func IssueInWorkspace(ctx context.Context, wsID, issueID int64) (*models.Issue, error) {
	issueModel, err := issueByID(ctx, issueID)
	if err != nil {
		return nil, err
	}
	if issueModel.WorkspaceID != wsID {
		return nil, sql.ErrNoRows
	}
	return issueModel, nil
}

// ListComments reads an issue's timeline with authors through Laravel model
// relationships, with authors eager-loaded.
func ListComments(ctx context.Context, issueID int64) ([]*models.Comment, error) {
	comments, err := model.Query[models.Comment]().
		With("author").
		Where("issue_id", "=", issueID).
		OrderBy("created_at").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*models.Comment, 0, len(comments))
	for i := range comments {
		out = append(out, &comments[i])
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
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

// CommentInIssue resolves one comment in an issue with its author.
func CommentInIssue(ctx context.Context, issueID, commentID int64) (*models.Comment, error) {
	comment, err := commentByID(ctx, issueID, commentID)
	if err != nil {
		return nil, err
	}
	return comment, nil
}

type Detail struct {
	layout.Base
	Issue *models.Issue
}

func Load(r *lweb.Request) (Detail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return Detail{}, err
	}
	base.Section = "issues"
	base.Workspace = ws

	issueModel, err := issueFromRoute(r)
	if err != nil {
		return Detail{}, err
	}
	if issueModel.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, sql.ErrNoRows
		}
		real, err := workspace.ByID(r, issueModel.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	return Detail{Base: base, Issue: issueModel}, nil
}

type CommentDetail struct {
	layout.Base
	Issue   *models.Issue
	Comment *models.Comment
}

// LoadComment resolves a comment inside the workspace-scoped issue. Unlike
// Load, cross-workspace issue URLs are not canonicalized here because comment
// mutation routes are not idempotent GETs.
func LoadComment(r *lweb.Request) (CommentDetail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return CommentDetail{}, err
	}
	base.Section = "issues"
	base.Workspace = ws

	issueModel, err := issueFromRoute(r)
	if err != nil {
		return CommentDetail{}, err
	}
	if issueModel.WorkspaceID != ws.ID {
		return CommentDetail{}, sql.ErrNoRows
	}
	commentModel, err := commentFromRoute(r, issueModel.ID)
	if err != nil {
		return CommentDetail{}, err
	}
	return CommentDetail{Base: base, Issue: issueModel, Comment: commentModel}, nil
}

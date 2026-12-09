// Package issueload resolves the canonical workspace-scoped issue route model
// shared by the issue resource and its sub-resources.
package issueload

import (
	"context"
	"database/sql"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/urls"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func withIssueBrowserRelations(query *model.Builder[models.Issue]) *model.Builder[models.Issue] {
	return query.
		With("author").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
}

func issueQuery() *model.Builder[models.Issue] {
	return withIssueBrowserRelations(model.Query[models.Issue]())
}

func workspaceIssueQuery(wsID int64) *model.Builder[models.Issue] {
	return withIssueBrowserRelations(model.Related[models.Issue](&models.Workspace{ID: wsID}, "issues"))
}

// ListParams owns the browser-visible issue list query vocabulary. It can be
// passed either to the index route or to the list fragment route; non-route
// entries become query parameters through urls.Route.
func ListParams(ws *models.Workspace, f ListFilter, explicitOpen bool) urls.Params {
	params := urls.Params{"workspace": ws.Slug}
	if f.Status != "" && (f.Status != models.IssueStatusOpen || explicitOpen) {
		params["status"] = f.Status
	}
	if f.Query != "" {
		params["q"] = f.Query
	}
	if f.LabelID != 0 {
		params["label"] = f.LabelID
	}
	if f.Sort != "" {
		params["sort"] = f.Sort
	}
	if f.Page > 1 {
		params["page"] = f.Page
	}
	return params
}

func ListURL(ctx context.Context, ws *models.Workspace, f ListFilter, explicitOpen bool) string {
	return routepath.MustPath(ctx, "issues.index", ListParams(ws, f, explicitOpen))
}

func PageURL(ctx context.Context, ws *models.Workspace, f ListFilter, page int) string {
	f.Page = page
	return ListURL(ctx, ws, f, false)
}

func StatusURL(ctx context.Context, ws *models.Workspace, f ListFilter, status string) string {
	f.Status = status
	f.Page = 1
	return ListURL(ctx, ws, f, f.Query != "")
}

func LabelURL(ctx context.Context, ws *models.Workspace, f ListFilter, labelID int64) string {
	f.LabelID = labelID
	f.Page = 1
	return ListURL(ctx, ws, f, false)
}

// IssueFromRouteInWorkspace resolves the `{id}` issue route parameter only
// inside wsID. Cross-workspace IDs are the same not-found as missing rows.
func IssueFromRouteInWorkspace(r *lweb.Request, wsID int64) (*models.Issue, error) {
	issue, err := workspaceIssueQuery(wsID).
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

func commentQuery(issueID int64) *model.Builder[models.Comment] {
	return model.Related[models.Comment](&models.Issue{ID: issueID}, "comments").With("author")
}

func commentFromRoute(r *lweb.Request, issueID int64) (*models.Comment, error) {
	comment, err := commentQuery(issueID).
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
	query := workspaceIssueQuery(wsID)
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
		query = query.WhereHas("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.Where("kind", "=", models.LabelKindIssue).
				WhereRaw("lower(name) = lower(?)", name).
				WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
					return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
				})
		})
	}
	for _, name := range search.Authors {
		query = query.WhereHas("author", func(q *model.Builder[models.User]) *model.Builder[models.User] {
			return q.Where("name", "=", name)
		})
	}
	if f.LabelID > 0 {
		query = query.WhereHas("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.Where("id", "=", f.LabelID)
		})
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
	issueModel, err := workspaceIssueQuery(wsID).Where("id", "=", issueID).First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &issueModel, nil
}

// ListComments reads an issue's timeline with authors through Laravel model
// relationships, with authors eager-loaded.
func ListComments(ctx context.Context, issueID int64) ([]*models.Comment, error) {
	comments, err := commentQuery(issueID).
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
	comment, err := commentQuery(issueID).
		Where("id", "=", commentID).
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
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, real.Slug)}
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

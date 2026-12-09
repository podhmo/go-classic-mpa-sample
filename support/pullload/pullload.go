// Package pullload resolves pull request route models shared by the pull
// resource and its sub-resources.
package pullload

import (
	"context"
	"database/sql"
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

func pullQuery() *model.Builder[models.PullRequest] {
	return model.Query[models.PullRequest]().With("author")
}

// ListFilter controls ListPullRequests. Zero values apply the defaults
// documented per field.
type ListFilter struct {
	Status  string // open (default), closed, merged, or all
	Query   string // case-insensitive substring match on title OR body
	Sort    string // newest (default) or oldest
	Page    int    // 1-based; invalid or absurd values fall back to 1
	PerPage int    // <= 0 defaults to 20; absurd values are capped
}

func filteredPulls(f ListFilter) *model.Builder[models.PullRequest] {
	query := pullQuery()
	switch f.Status {
	case "", models.PullStatusOpen:
		query = query.WhereEq("status", models.PullStatusOpen)
	case "all":
	case models.PullStatusClosed, models.PullStatusMerged:
		query = query.WhereEq("status", f.Status)
	}
	if f.Query != "" {
		query = query.WhereRaw("(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0)", f.Query, f.Query)
	}
	return query
}

// ListPullRequests reads one browser list page plus the total before
// pagination, with authors eager-loaded through the production model.
func ListPullRequests(ctx context.Context, f ListFilter) ([]*models.PullRequest, int, error) {
	filtered := filteredPulls(f)
	total, err := filtered.Count(ctx)
	if err != nil {
		return nil, 0, err
	}
	page := f.Page
	if page < 1 || page > pager.MaxListPage {
		page = 1
	}
	perPage := f.PerPage
	if perPage <= 0 {
		perPage = pager.DefaultListPerPage
	} else if perPage > pager.MaxListPerPage {
		perPage = pager.MaxListPerPage
	}
	query := filtered.Limit(perPage).Offset((page - 1) * perPage)
	if f.Sort == "oldest" {
		query = query.OrderBy("created_at").OrderBy("id")
	} else {
		query = query.OrderByDesc("created_at").OrderByDesc("id")
	}
	pulls, err := query.Get(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*models.PullRequest, 0, len(pulls))
	for i := range pulls {
		out = append(out, &pulls[i])
	}
	return out, total, nil
}

// PullByID resolves a pull route model or the production canonical not-found.
func PullByID(ctx context.Context, id int64) (*models.PullRequest, error) {
	pull, err := pullQuery().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &pull, nil
}

func commentQuery() *model.Builder[models.PullComment] {
	return model.Query[models.PullComment]().With("author")
}

// ListComments reads a pull's conversation in display order.
func ListComments(ctx context.Context, prID int64) ([]*models.PullComment, error) {
	comments, err := commentQuery().
		WhereEq("pr_id", prID).
		OrderBy("created_at").OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*models.PullComment, 0, len(comments))
	for i := range comments {
		out = append(out, &comments[i])
	}
	return out, nil
}

// CommentInPull resolves one comment scoped to its pull.
func CommentInPull(ctx context.Context, prID, commentID int64) (*models.PullComment, error) {
	comment, err := commentQuery().
		WhereEq("pr_id", prID).
		WhereEq("id", commentID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

func ListURL(f ListFilter, page int) string {
	v := url.Values{}
	v.Set("status", f.Status)
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	v.Set("sort", f.Sort)
	if page > 1 {
		v.Set("page", strconv.Itoa(page))
	}
	return "/pulls?" + v.Encode()
}

func StatusURL(f ListFilter, status string) string {
	v := url.Values{}
	v.Set("status", status)
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	return "/pulls?" + v.Encode()
}

func pullFromRoute(r *lweb.Request) (*models.PullRequest, error) {
	pull, err := pullQuery().FromRoute(r, "id")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &pull, nil
}

func commentFromRoute(r *lweb.Request, prID int64) (*models.PullComment, error) {
	comment, err := commentQuery().
		WhereEq("pr_id", prID).
		FromRoute(r, "cid")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &comment, nil
}

type Detail struct {
	layout.Base
	PR *models.PullRequest
}

func Base(r *lweb.Request) (layout.Base, error) {
	base := layout.Resolve(r)
	ws, err := workspace.LookupDefault(r)
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "pulls"
	base.Workspace = ws
	return base, nil
}

func Load(r *lweb.Request) (Detail, error) {
	base, err := Base(r)
	if err != nil {
		return Detail{}, err
	}
	pr, err := pullFromRoute(r)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Base: base, PR: pr}, nil
}

type CommentDetail struct {
	layout.Base
	PR      *models.PullRequest
	Comment *models.PullComment
}

func LoadComment(r *lweb.Request) (CommentDetail, error) {
	detail, err := Load(r)
	if err != nil {
		return CommentDetail{}, err
	}
	comment, err := commentFromRoute(r, detail.PR.ID)
	if err != nil {
		return CommentDetail{}, err
	}
	return CommentDetail{Base: detail.Base, PR: detail.PR, Comment: comment}, nil
}

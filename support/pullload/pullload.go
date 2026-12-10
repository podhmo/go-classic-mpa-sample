// Package pullload resolves pull request route models shared by the pull
// resource and its sub-resources.
package pullload

import (
	"context"
	"database/sql"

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
	return query.When(f.Query != "", func(q *model.Builder[models.PullRequest]) *model.Builder[models.PullRequest] {
		return q.Scope(models.PullRequestTitleOrBodyContains(f.Query))
	})
}

// ListPullRequests reads one browser list page plus the total before
// pagination, with authors eager-loaded through the production model.
func ListPullRequests(ctx context.Context, f ListFilter) ([]*models.PullRequest, int, error) {
	query := filteredPulls(f)
	if f.Sort == "oldest" {
		query = query.Oldest("created_at").Oldest("id")
	} else {
		query = query.Latest("created_at").Latest("id")
	}
	result, err := query.Paginate(ctx, pager.ListPage(f.Page, f.PerPage))
	if err != nil {
		return nil, 0, err
	}
	pulls := result.Items()
	out := make([]*models.PullRequest, 0, len(pulls))
	for i := range pulls {
		out = append(out, &pulls[i])
	}
	return out, result.Total(), nil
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

func commentQuery(prID int64) *model.Builder[models.PullComment] {
	return model.Related[models.PullComment](&models.PullRequest{ID: prID}, "comments").With("author")
}

// ListComments reads a pull's conversation in display order.
func ListComments(ctx context.Context, prID int64) ([]*models.PullComment, error) {
	comments, err := commentQuery(prID).
		Oldest("created_at").Oldest("id").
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
	comment, err := commentQuery(prID).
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

func ListURL(ctx context.Context, f ListFilter, page int) string {
	params := urls.Params{"status": f.Status, "sort": f.Sort}
	if f.Query != "" {
		params["q"] = f.Query
	}
	if page > 1 {
		params["page"] = page
	}
	return routepath.MustPath(ctx, "pulls.index", params)
}

func StatusURL(ctx context.Context, f ListFilter, status string) string {
	params := urls.Params{"status": status}
	if f.Query != "" {
		params["q"] = f.Query
	}
	return routepath.MustPath(ctx, "pulls.index", params)
}

// PullFromRoute resolves the `{id}` pull route parameter with its author.
func PullFromRoute(r *lweb.Request) (*models.PullRequest, error) {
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
	comment, err := commentQuery(prID).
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
	pr, err := PullFromRoute(r)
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

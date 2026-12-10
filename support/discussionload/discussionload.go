// Package discussionload resolves discussion route models shared by the
// discussion resource and its nested post sub-resources.
package discussionload

import (
	"context"
	"database/sql"
	"net/http"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pager"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func withDiscussionSummaryRelations(query *model.Builder[models.Discussion]) *model.Builder[models.Discussion] {
	return query.
		With("category", "author").
		WithExists("answer_threads").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
}

func withDiscussionDetailRelations(query *model.Builder[models.Discussion]) *model.Builder[models.Discussion] {
	return withDiscussionSummaryRelations(query).
		WithQuery("threads", func(q *model.Builder[models.DiscussionThread]) *model.Builder[models.DiscussionThread] {
			return q.Oldest("created_at").Oldest("id").
				With("author").
				WithQuery("comments", func(c *model.Builder[models.DiscussionComment]) *model.Builder[models.DiscussionComment] {
					return c.Oldest("created_at").Oldest("id").With("author")
				})
		})
}

func discussionSummaryQuery() *model.Builder[models.Discussion] {
	return withDiscussionSummaryRelations(model.Query[models.Discussion]())
}

func workspaceDiscussionSummaryQuery(wsID int64) *model.Builder[models.Discussion] {
	return withDiscussionSummaryRelations(model.Related[models.Discussion](&models.Workspace{ID: wsID}, "discussions"))
}

func discussionQuery() *model.Builder[models.Discussion] {
	return withDiscussionDetailRelations(model.Query[models.Discussion]())
}

func workspaceDiscussionQuery(wsID int64) *model.Builder[models.Discussion] {
	return withDiscussionDetailRelations(model.Related[models.Discussion](&models.Workspace{ID: wsID}, "discussions"))
}

// ListFilter controls ListDiscussions. Zero values apply the defaults
// documented per field.
type ListFilter struct {
	CategorySlug string // "" means all categories
	Answered     string // "", "yes" (has an answer thread), or "no"
	Query        string // case-insensitive substring match on title OR body
	Sort         string // "newest" (default, created_at DESC) or "oldest" (ASC)
	Page         int    // 1-based; invalid or absurd values fall back to 1
	PerPage      int    // <= 0 defaults to 20
}

func filteredDiscussions(wsID int64, f ListFilter) *model.Builder[models.Discussion] {
	query := workspaceDiscussionSummaryQuery(wsID).
		When(f.CategorySlug != "", func(q *model.Builder[models.Discussion]) *model.Builder[models.Discussion] {
			return q.WhereRelationEq("category", "slug", f.CategorySlug)
		}).
		When(f.Query != "", func(q *model.Builder[models.Discussion]) *model.Builder[models.Discussion] {
			return q.Scope(models.DiscussionTitleOrBodyContains(f.Query))
		})
	switch f.Answered {
	case "yes":
		query = query.Has("answer_threads")
	case "no":
		query = query.DoesntHave("answer_threads")
	}
	return query
}

// ListDiscussions reads one browser list page with category/author/labels and
// the answer existence aggregate eager-loaded, plus the total before pagination.
func ListDiscussions(ctx context.Context, wsID int64, f ListFilter) ([]*models.Discussion, int, error) {
	query := filteredDiscussions(wsID, f)
	if f.Sort == "oldest" {
		query = query.Oldest("created_at").Oldest("id")
	} else {
		query = query.Latest("created_at").Latest("id")
	}
	result, err := query.Paginate(ctx, pager.ListPage(f.Page, f.PerPage))
	if err != nil {
		return nil, 0, err
	}
	discussions := result.Items()
	out := make([]*models.Discussion, 0, len(discussions))
	for i := range discussions {
		out = append(out, &discussions[i])
	}
	return out, result.Total(), nil
}

// ListCategories reads seed-defined discussion categories in display order.
func ListCategories(ctx context.Context) ([]*models.DiscussionCategory, error) {
	categories, err := model.Query[models.DiscussionCategory]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*models.DiscussionCategory, 0, len(categories))
	for i := range categories {
		out = append(out, &categories[i])
	}
	return out, nil
}

// DiscussionInWorkspace resolves a summary projection only when the discussion
// belongs to wsID; an id from another workspace is the same not-found as a
// missing row.
func DiscussionInWorkspace(ctx context.Context, wsID, discussionID int64) (*models.Discussion, error) {
	discussion, err := workspaceDiscussionSummaryQuery(wsID).
		WhereEq("id", discussionID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &discussion, nil
}

// DetailInWorkspace resolves a discussion and its nested posts only when the
// discussion belongs to wsID. It is the machine/API shape; browser canonical
// redirects still live in Load.
func DetailInWorkspace(ctx context.Context, wsID, discussionID int64) (*models.Discussion, []models.DiscussionThread, error) {
	discussionModel, err := workspaceDiscussionQuery(wsID).WhereEq("id", discussionID).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, nil, err
	}
	return &discussionModel, discussionModel.Threads, nil
}

// DiscussionFromRouteInWorkspace resolves the `{id}` discussion route
// parameter as a summary projection only inside wsID. Cross-workspace IDs are
// the same not-found as missing rows.
func DiscussionFromRouteInWorkspace(r *lweb.Request, wsID int64) (*models.Discussion, error) {
	discussion, err := workspaceDiscussionSummaryQuery(wsID).
		FromRoute(r, "id")
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &discussion, nil
}

func discussionByID(ctx context.Context, id int64) (*models.Discussion, error) {
	discussion, err := discussionQuery().WhereEq("id", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &discussion, nil
}

type Detail struct {
	layout.Base
	Discussion *models.Discussion
	Threads    []models.DiscussionThread
	Thread     *models.DiscussionThread
	Comment    *models.DiscussionComment
	Comments   []models.DiscussionComment
}

func Load(r *lweb.Request) (Detail, error) {
	return load(r, true)
}

func load(r *lweb.Request, detailed bool) (Detail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return Detail{}, err
	}
	base.Section = "discussions"
	base.Workspace = ws

	query := discussionSummaryQuery()
	if detailed {
		query = discussionQuery()
	}
	discussionModel, err := query.FromRoute(r, "id")
	if db.IsNotFound(err) {
		return Detail{}, sql.ErrNoRows
	}
	if err != nil {
		return Detail{}, err
	}
	if discussionModel.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, sql.ErrNoRows
		}
		real, err := workspace.ByID(r, discussionModel.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, real.Slug)}
	}
	return Detail{Base: base, Discussion: &discussionModel, Threads: discussionModel.Threads}, nil
}

func threadWithRepliesQuery(discussionID int64) *model.Builder[models.DiscussionThread] {
	return model.Related[models.DiscussionThread](&models.Discussion{ID: discussionID}, "threads").
		With("author").
		WithQuery("comments", func(q *model.Builder[models.DiscussionComment]) *model.Builder[models.DiscussionComment] {
			return q.Oldest("created_at").Oldest("id").With("author")
		})
}

// ThreadInDiscussion resolves one opening post with its replies and authors.
func ThreadInDiscussion(ctx context.Context, discussionID, threadID int64) (*models.DiscussionThread, error) {
	thread, err := threadWithRepliesQuery(discussionID).
		WhereEq("id", threadID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, sql.ErrNoRows
	}
	if err != nil {
		return nil, err
	}
	return &thread, nil
}

// ReplyInThread resolves one reply through its discussion/thread chain.
func ReplyInThread(ctx context.Context, discussionID, threadID, commentID int64) (*models.DiscussionComment, error) {
	thread, err := ThreadInDiscussion(ctx, discussionID, threadID)
	if err != nil {
		return nil, err
	}
	reply := FindReply(thread, commentID)
	if reply == nil {
		return nil, sql.ErrNoRows
	}
	return reply, nil
}

func FindThread(threads []models.DiscussionThread, id int64) *models.DiscussionThread {
	for i := range threads {
		if threads[i].ID == id {
			return &threads[i]
		}
	}
	return nil
}

func FindReply(thread *models.DiscussionThread, id int64) *models.DiscussionComment {
	if thread == nil {
		return nil
	}
	for i := range thread.Comments {
		if thread.Comments[i].ID == id {
			return &thread.Comments[i]
		}
	}
	return nil
}

func LoadThread(r *lweb.Request) (Detail, error) {
	page, err := load(r, false)
	if err != nil {
		return page, err
	}
	thread, err := threadWithRepliesQuery(page.Discussion.ID).FromRoute(r, "tid")
	if db.IsNotFound(err) {
		return page, sql.ErrNoRows
	}
	if err != nil {
		return page, err
	}
	page.Thread = &thread
	return page, nil
}

func LoadReply(r *lweb.Request) (Detail, error) {
	page, err := LoadThread(r)
	if err != nil {
		return page, err
	}
	comment, err := model.Related[models.DiscussionComment](page.Thread, "comments").
		With("author").
		FromRoute(r, "cid")
	if db.IsNotFound(err) {
		return page, sql.ErrNoRows
	}
	if err != nil {
		return page, err
	}
	page.Comment = &comment
	return page, nil
}

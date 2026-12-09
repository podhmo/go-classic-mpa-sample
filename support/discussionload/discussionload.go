// Package discussionload resolves discussion route models shared by the
// discussion resource and its nested post sub-resources.
package discussionload

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/model"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func discussionSummaryQuery() *model.Builder[models.Discussion] {
	return model.Query[models.Discussion]().
		With("category", "author").
		WithExists("answer_threads").
		WithQuery("labels", func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.OrderBy("name")
		})
}

func discussionQuery() *model.Builder[models.Discussion] {
	return discussionSummaryQuery().
		WithQuery("threads", func(q *model.Builder[models.DiscussionThread]) *model.Builder[models.DiscussionThread] {
			return q.OrderBy("created_at").OrderBy("id").
				With("author").
				WithQuery("comments", func(c *model.Builder[models.DiscussionComment]) *model.Builder[models.DiscussionComment] {
					return c.OrderBy("created_at").OrderBy("id").With("author")
				})
		})
}

func legacyUser(user *models.User) *store.User {
	if user == nil {
		return nil
	}
	return &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func legacyModeration(editedAt, hiddenAt *time.Time, hiddenReason *string) store.Moderation {
	var out store.Moderation
	if editedAt != nil {
		out.EditedAt = *editedAt
	}
	out.Hidden = hiddenAt != nil
	if hiddenReason != nil {
		out.HiddenReason = *hiddenReason
	}
	return out
}

func legacyCategory(category *models.DiscussionCategory) store.DiscussionCategory {
	if category == nil {
		return store.DiscussionCategory{}
	}
	return store.DiscussionCategory{
		ID:          category.ID,
		Name:        category.Name,
		Slug:        category.Slug,
		Description: category.Description,
		Format:      category.Format,
	}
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

// LegacyDiscussion converts the eager-loaded route model to the legacy view
// DTO while templates remain unchanged.
func LegacyDiscussion(discussion *models.Discussion) *store.Discussion {
	out := &store.Discussion{
		ID:          discussion.ID,
		WorkspaceID: discussion.WorkspaceID,
		Title:       discussion.Title,
		Body:        discussion.Body,
		CreatedAt:   discussion.CreatedAt,
		Version:     discussion.Version,
		UpdatedAt:   discussion.UpdatedAt,
		Category:    legacyCategory(discussion.Category),
		Author:      legacyUser(discussion.Author),
	}
	if discussion.Answered != nil {
		out.Answered = *discussion.Answered
	}
	for _, label := range discussion.Labels {
		out.Labels = append(out.Labels, legacyLabel(label))
	}
	return out
}

// LegacyThread converts an eager-loaded discussion thread and its replies.
func LegacyThread(thread *models.DiscussionThread) *store.DiscussionThread {
	out := &store.DiscussionThread{
		ID:           thread.ID,
		DiscussionID: thread.DiscussionID,
		IsAnswer:     thread.IsAnswer,
		Body:         thread.Body,
		Version:      thread.Version,
		CreatedAt:    thread.CreatedAt,
		Author:       legacyUser(thread.Author),
		Moderation:   legacyModeration(thread.EditedAt, thread.HiddenAt, thread.HiddenReason),
	}
	for i := range thread.Comments {
		out.Comments = append(out.Comments, LegacyReply(&thread.Comments[i]))
	}
	return out
}

// LegacyReply converts an eager-loaded discussion reply.
func LegacyReply(comment *models.DiscussionComment) *store.DiscussionComment {
	return &store.DiscussionComment{
		ID:         comment.ID,
		ThreadID:   comment.ThreadID,
		Body:       comment.Body,
		Version:    comment.Version,
		CreatedAt:  comment.CreatedAt,
		Author:     legacyUser(comment.Author),
		Moderation: legacyModeration(comment.EditedAt, comment.HiddenAt, comment.HiddenReason),
	}
}

func filteredDiscussions(wsID int64, f store.DiscussionListFilter) *model.Builder[models.Discussion] {
	query := discussionSummaryQuery().Where("workspace_id", "=", wsID)
	if f.CategorySlug != "" {
		query = query.WhereRelationEq("category", "slug", f.CategorySlug)
	}
	if f.Query != "" {
		query = query.WhereRaw("(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0)", f.Query, f.Query)
	}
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
func ListDiscussions(ctx context.Context, wsID int64, f store.DiscussionListFilter) ([]*store.Discussion, int, error) {
	filtered := filteredDiscussions(wsID, f)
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
	query := filtered.Limit(perPage).Offset((page - 1) * perPage)
	if f.Sort == "oldest" {
		query = query.OrderBy("created_at").OrderBy("id")
	} else {
		query = query.OrderByDesc("created_at").OrderByDesc("id")
	}
	discussions, err := query.Get(ctx)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*store.Discussion, 0, len(discussions))
	for i := range discussions {
		out = append(out, LegacyDiscussion(&discussions[i]))
	}
	return out, total, nil
}

// ListCategories reads seed-defined discussion categories in display order.
func ListCategories(ctx context.Context) ([]*store.DiscussionCategory, error) {
	categories, err := model.Query[models.DiscussionCategory]().OrderBy("name").Get(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*store.DiscussionCategory, 0, len(categories))
	for i := range categories {
		category := legacyCategory(&categories[i])
		out = append(out, &category)
	}
	return out, nil
}

// DiscussionInWorkspace resolves a summary projection only when the discussion
// belongs to wsID; an id from another workspace is the same not-found as a
// missing row.
func DiscussionInWorkspace(ctx context.Context, wsID, discussionID int64) (*store.Discussion, error) {
	discussion, err := discussionSummaryQuery().
		Where("id", "=", discussionID).
		Where("workspace_id", "=", wsID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return LegacyDiscussion(&discussion), nil
}

// DetailInWorkspace resolves a discussion and its nested posts only when the
// discussion belongs to wsID. It is the machine/API shape; browser canonical
// redirects still live in Load.
func DetailInWorkspace(ctx context.Context, wsID, discussionID int64) (*store.Discussion, []*store.DiscussionThread, error) {
	discussionModel, err := discussionByID(ctx, discussionID)
	if err != nil {
		return nil, nil, err
	}
	discussion := LegacyDiscussion(discussionModel)
	if discussion.WorkspaceID != wsID {
		return nil, nil, store.ErrNotFound
	}
	threads := make([]*store.DiscussionThread, 0, len(discussionModel.Threads))
	for i := range discussionModel.Threads {
		threads = append(threads, LegacyThread(&discussionModel.Threads[i]))
	}
	return discussion, threads, nil
}

func discussionByID(ctx context.Context, id int64) (*models.Discussion, error) {
	discussion, err := discussionQuery().Where("id", "=", id).First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &discussion, nil
}

type Detail struct {
	layout.Base
	Discussion *store.Discussion
	Threads    []*store.DiscussionThread
	Thread     *store.DiscussionThread
	Comment    *store.DiscussionComment
	Comments   []*store.DiscussionComment
}

func URL(ws *store.Workspace, discussion *store.Discussion) string {
	return fmt.Sprintf("/w/%s/discussions/%d", ws.Slug, discussion.ID)
}

func Load(r *lweb.Request) (Detail, error) {
	base := layout.Resolve(r)
	ws, err := workspace.BySlug(r, r.PathValue("workspace"))
	if err != nil {
		return Detail{}, err
	}
	base.Section = "discussions"
	base.Workspace = ws

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	discussionModel, err := discussionByID(r, id)
	if err != nil {
		return Detail{}, err
	}
	discussion := LegacyDiscussion(discussionModel)
	if discussion.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, store.ErrNotFound
		}
		real, err := workspace.ByID(r, discussion.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	threads := make([]*store.DiscussionThread, 0, len(discussionModel.Threads))
	for i := range discussionModel.Threads {
		threads = append(threads, LegacyThread(&discussionModel.Threads[i]))
	}
	return Detail{Base: base, Discussion: discussion, Threads: threads}, nil
}

// ThreadInDiscussion resolves one opening post with its replies and authors.
func ThreadInDiscussion(ctx context.Context, discussionID, threadID int64) (*store.DiscussionThread, error) {
	thread, err := model.Query[models.DiscussionThread]().
		With("author").
		WithQuery("comments", func(q *model.Builder[models.DiscussionComment]) *model.Builder[models.DiscussionComment] {
			return q.OrderBy("created_at").OrderBy("id").With("author")
		}).
		Where("id", "=", threadID).
		Where("discussion_id", "=", discussionID).
		First(ctx)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return LegacyThread(&thread), nil
}

// ReplyInThread resolves one reply through its discussion/thread chain.
func ReplyInThread(ctx context.Context, discussionID, threadID, commentID int64) (*store.DiscussionComment, error) {
	thread, err := ThreadInDiscussion(ctx, discussionID, threadID)
	if err != nil {
		return nil, err
	}
	reply := FindReply(thread, commentID)
	if reply == nil {
		return nil, store.ErrNotFound
	}
	return reply, nil
}

func FindThread(threads []*store.DiscussionThread, id int64) *store.DiscussionThread {
	for _, thread := range threads {
		if thread.ID == id {
			return thread
		}
	}
	return nil
}

func FindReply(thread *store.DiscussionThread, id int64) *store.DiscussionComment {
	if thread == nil {
		return nil
	}
	for _, comment := range thread.Comments {
		if comment.ID == id {
			return comment
		}
	}
	return nil
}

func LoadThread(r *lweb.Request) (Detail, error) {
	page, err := Load(r)
	if err != nil {
		return page, err
	}
	threadID, err := strconv.ParseInt(r.PathValue("tid"), 10, 64)
	if err != nil || threadID <= 0 {
		return page, store.ErrNotFound
	}
	page.Thread = FindThread(page.Threads, threadID)
	if page.Thread == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

func LoadReply(r *lweb.Request) (Detail, error) {
	page, err := LoadThread(r)
	if err != nil {
		return page, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return page, store.ErrNotFound
	}
	page.Comment = FindReply(page.Thread, commentID)
	if page.Comment == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

// Package pullload resolves pull request route models shared by the pull
// resource and its sub-resources.
package pullload

import (
	"context"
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

type Store interface {
	WorkspaceRefBySlug(context.Context, string) (*store.Workspace, error)
	ListWorkspaces(context.Context) ([]*store.Workspace, error)
}

func pullQuery() *model.Builder[models.PullRequest] {
	return model.Query[models.PullRequest]().With("author")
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

func text(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

// LegacyPull converts the eager-loaded route model to the legacy view DTO
// while templates and git-facing helpers remain unchanged.
func LegacyPull(pull *models.PullRequest) *store.PullRequest {
	return &store.PullRequest{
		ID:           pull.ID,
		BaseRef:      pull.BaseRef,
		HeadRef:      pull.HeadRef,
		Title:        pull.Title,
		Body:         pull.Body,
		Status:       pull.Status,
		Author:       legacyUser(pull.Author),
		BaseSHA:      text(pull.BaseSHA),
		HeadSHA:      text(pull.HeadSHA),
		MergeBaseSHA: text(pull.MergeBaseSHA),
		MergeSHA:     text(pull.MergeSHA),
		MergeMethod:  text(pull.MergeMethod),
		CreatedAt:    pull.CreatedAt,
		Version:      pull.Version,
		UpdatedAt:    pull.UpdatedAt,
		ClosedAt:     pull.ClosedAt,
	}
}

// LegacyComment converts an eager-loaded pull comment to the legacy DTO.
func LegacyComment(comment *models.PullComment) *store.PRComment {
	line := 0
	if comment.Line != nil {
		line = int(*comment.Line)
	}
	return &store.PRComment{
		ID:          comment.ID,
		PRID:        comment.PRID,
		Path:        text(comment.Path),
		Line:        line,
		Side:        comment.Side,
		AnchorSHA:   text(comment.AnchorSHA),
		DiffSnippet: text(comment.DiffSnippet),
		Body:        comment.Body,
		Version:     comment.Version,
		CreatedAt:   comment.CreatedAt,
		Author:      legacyUser(comment.Author),
		Moderation:  legacyModeration(comment.EditedAt, comment.HiddenAt, comment.HiddenReason),
	}
}

func filteredPulls(f store.PRListFilter) *model.Builder[models.PullRequest] {
	query := pullQuery()
	switch f.Status {
	case "", store.PRStatusOpen:
		query = query.WhereEq("status", store.PRStatusOpen)
	case "all":
	case store.PRStatusClosed, store.PRStatusMerged:
		query = query.WhereEq("status", f.Status)
	}
	if f.Query != "" {
		query = query.WhereRaw("(instr(lower(title), lower(?)) > 0 OR instr(lower(body), lower(?)) > 0)", f.Query, f.Query)
	}
	return query
}

// ListPullRequests reads one browser list page plus the total before pagination.
func ListPullRequests(r *lweb.Request, f store.PRListFilter) ([]*store.PullRequest, int, error) {
	filtered := filteredPulls(f)
	total, err := filtered.Count(r)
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
	pulls, err := query.Get(r)
	if err != nil {
		return nil, 0, err
	}
	out := make([]*store.PullRequest, 0, len(pulls))
	for i := range pulls {
		out = append(out, LegacyPull(&pulls[i]))
	}
	return out, total, nil
}

// PullByID resolves a pull route model or the store's canonical not-found.
func PullByID(r *lweb.Request, id int64) (*store.PullRequest, error) {
	pull, err := pullQuery().WhereEq("id", id).First(r)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return LegacyPull(&pull), nil
}

func commentQuery() *model.Builder[models.PullComment] {
	return model.Query[models.PullComment]().With("author")
}

// ListComments reads a pull's conversation in display order.
func ListComments(r *lweb.Request, prID int64) ([]*store.PRComment, error) {
	comments, err := commentQuery().
		WhereEq("pr_id", prID).
		OrderBy("created_at").OrderBy("id").
		Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]*store.PRComment, 0, len(comments))
	for i := range comments {
		out = append(out, LegacyComment(&comments[i]))
	}
	return out, nil
}

// CommentInPull resolves one comment scoped to its pull.
func CommentInPull(r *lweb.Request, prID, commentID int64) (*store.PRComment, error) {
	comment, err := commentQuery().
		WhereEq("pr_id", prID).
		WhereEq("id", commentID).
		First(r)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return LegacyComment(&comment), nil
}

type Detail struct {
	layout.Base
	PR *store.PullRequest
}

func Base(r *lweb.Request, st Store) (layout.Base, error) {
	base := layout.Resolve(r)
	ws, err := workspace.LookupDefault(r, st)
	if err != nil {
		return layout.Base{}, err
	}
	base.Section = "pulls"
	base.Workspace = ws
	return base, nil
}

func Load(r *lweb.Request, st Store) (Detail, error) {
	base, err := Base(r, st)
	if err != nil {
		return Detail{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	pr, err := PullByID(r, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Base: base, PR: pr}, nil
}

type CommentDetail struct {
	layout.Base
	PR      *store.PullRequest
	Comment *store.PRComment
}

func LoadComment(r *lweb.Request, st Store) (CommentDetail, error) {
	detail, err := Load(r, st)
	if err != nil {
		return CommentDetail{}, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return CommentDetail{}, store.ErrNotFound
	}
	comment, err := CommentInPull(r, detail.PR.ID, commentID)
	if err != nil {
		return CommentDetail{}, err
	}
	return CommentDetail{Base: detail.Base, PR: detail.PR, Comment: comment}, nil
}

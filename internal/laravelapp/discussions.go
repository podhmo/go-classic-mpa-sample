package laravelapp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// discussionStore is the read/delete surface for the migrated discussion
// list. Create/edit/detail/thread routes remain legacy fallback routes in
// this slice.
type discussionStore interface {
	workspaceStore
	ListDiscussions(context.Context, int64, store.DiscussionListFilter) ([]*store.Discussion, int, error)
	ListDiscussionCategories(context.Context) ([]*store.DiscussionCategory, error)
	GetDiscussion(context.Context, int64) (*store.Discussion, error)
	DeleteDiscussion(context.Context, int64) error
}

type Discussions struct {
	store discussionStore
	hub   *events.Hub
}

type discussionListPage struct {
	workspacePage
	Discussions     []*store.Discussion
	Categories      []*store.DiscussionCategory
	Filter          store.DiscussionListFilter
	Total           int
	Page            int
	TotalPages      int
	Pager           laravelPager
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
	FragmentURL     string
}

type discussionDeletePage struct {
	workspacePage
	Discussion *store.Discussion
}

func parseDiscussionListFilter(r *lweb.Request) store.DiscussionListFilter {
	q := r.URL.Query()
	f := store.DiscussionListFilter{
		CategorySlug: q.Get("category"),
		Answered:     q.Get("answered"),
		Query:        strings.TrimSpace(q.Get("q")),
		Sort:         q.Get("sort"),
		Page:         1,
		PerPage:      store.DefaultListPerPage,
	}
	if f.Answered != "yes" && f.Answered != "no" {
		f.Answered = ""
	}
	if f.Sort != "oldest" {
		f.Sort = ""
	}
	f.Page = parseIssuePageQuery(q.Get("page"))
	return f
}

func discussionListURL(ws *store.Workspace, f store.DiscussionListFilter) string {
	v := url.Values{}
	if f.CategorySlug != "" {
		v.Set("category", f.CategorySlug)
	}
	if f.Answered != "" {
		v.Set("answered", f.Answered)
	}
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	if f.Sort != "" {
		v.Set("sort", f.Sort)
	}
	if f.Page > 1 {
		v.Set("page", strconv.Itoa(f.Page))
	}
	if enc := v.Encode(); enc != "" {
		return "/w/" + ws.Slug + "/discussions?" + enc
	}
	return "/w/" + ws.Slug + "/discussions"
}

func discussionPageURL(ws *store.Workspace, f store.DiscussionListFilter, page int) string {
	f.Page = page
	return discussionListURL(ws, f)
}

func (h *Discussions) workspacePage(r *lweb.Request) (workspacePage, error) {
	base, err := (&Workspaces{store: h.store}).page(r)
	if err != nil {
		return workspacePage{}, err
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspacePage{}, err
	}
	base.Section = "discussions"
	base.Workspace = ws
	return base, nil
}

func (h *Discussions) listPage(r *lweb.Request) (discussionListPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionListPage{}, err
	}
	ws := base.Workspace
	f := parseDiscussionListFilter(r)
	discussions, total, err := h.store.ListDiscussions(r, ws.ID, f)
	if err != nil {
		return discussionListPage{}, err
	}
	perPage := store.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		discussions, total, err = h.store.ListDiscussions(r, ws.ID, f)
		if err != nil {
			return discussionListPage{}, err
		}
	}
	categories, err := h.store.ListDiscussionCategories(r)
	if err != nil {
		return discussionListPage{}, err
	}

	page := discussionListPage{
		workspacePage: base,
		Discussions:   discussions,
		Categories:    categories,
		Filter:        f,
		Total:         total,
		Page:          f.Page,
		TotalPages:    totalPages,
		Pager:         newLaravelPager(f.Page, totalPages, func(page int) string { return discussionPageURL(ws, f, page) }),
		HasActiveFilter: f.Query != "" || f.CategorySlug != "" ||
			f.Answered != "" || f.Sort != "",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = min(f.Page*perPage, total)
	}
	fragmentQuery := ""
	if idx := strings.Index(discussionListURL(ws, f), "?"); idx >= 0 {
		fragmentQuery = discussionListURL(ws, f)[idx:]
	}
	page.FragmentURL = "/w/" + ws.Slug + "/discussions/fragments/list" + fragmentQuery
	return page, nil
}

func (h *Discussions) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("discussions.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(legacyweb.StaticURL("speculation-rules.json")))
}

func (h *Discussions) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("discussions.index", page).Fragment("discussion-list")
}

func (h *Discussions) Events(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	ch, unsub := h.hub.Subscribe(events.DiscussionsTopic)
	return lweb.StreamEvents(func(send func(lweb.Event) error) error {
		defer unsub()
		for {
			select {
			case <-r.Done():
				return nil
			case change := <-ch:
				if err := send(lweb.Event{Name: change.Kind, Data: change, ID: strconv.FormatInt(change.Seq, 10)}); err != nil {
					return err
				}
			}
		}
	})
}

func (h *Discussions) deletePage(r *lweb.Request) (discussionDeletePage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return discussionDeletePage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return discussionDeletePage{}, store.ErrNotFound
	}
	discussion, err := h.store.GetDiscussion(r, id)
	if err != nil {
		return discussionDeletePage{}, err
	}
	if discussion.WorkspaceID != base.Workspace.ID {
		return discussionDeletePage{}, store.ErrNotFound
	}
	return discussionDeletePage{workspacePage: base, Discussion: discussion}, nil
}

func (h *Discussions) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("discussions.delete", page)
}

func (h *Discussions) Destroy(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspaceError(err)
	}
	if err := h.store.DeleteDiscussion(r, page.Discussion.ID); err != nil {
		return workspaceError(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/discussions").WithStatus(http.StatusSeeOther)
}

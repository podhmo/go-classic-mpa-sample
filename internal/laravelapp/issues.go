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

// issueStore is the read/delete surface for the migrated issue list. Issue
// create/edit/status/detail routes remain legacy fallback routes in this
// slice.
type issueStore interface {
	workspaceStore
	ListIssues(context.Context, int64, store.ListFilter) ([]*store.Issue, int, error)
	ListLabels(context.Context, int64, string) ([]*store.Label, error)
	GetIssueInWorkspace(context.Context, int64, int64) (*store.Issue, error)
	DeleteIssue(context.Context, int64) error
}

type Issues struct {
	store issueStore
	hub   *events.Hub
}

type issueListPage struct {
	workspacePage
	Issues          []*store.Issue
	Labels          []*store.Label
	Filter          store.ListFilter
	Total           int
	Page            int
	TotalPages      int
	Pager           laravelPager
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
	StatusExplicit  bool
	FragmentURL     string
}

type issueDeletePage struct {
	workspacePage
	Issue *store.Issue
}

type laravelPager struct {
	Page       int
	TotalPages int
	PrevURL    string
	NextURL    string
}

func newLaravelPager(page, totalPages int, pageURL func(int) string) laravelPager {
	p := laravelPager{Page: page, TotalPages: totalPages}
	if page > 1 {
		p.PrevURL = pageURL(page - 1)
	}
	if page < totalPages {
		p.NextURL = pageURL(page + 1)
	}
	return p
}

func parseIssuePageQuery(raw string) int {
	if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= store.MaxListPage {
		return n
	}
	return 1
}

func parseIssueListFilter(r *lweb.Request) store.ListFilter {
	q := r.URL.Query()
	f := store.ListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    1,
		PerPage: store.DefaultListPerPage,
	}
	if rawStatus := q.Get("status"); rawStatus != "" {
		switch f.Status {
		case store.StatusOpen, store.StatusClosed, "all":
		default:
			f.Status = store.StatusOpen
		}
	} else if len(store.ParseIssueSearchQuery(f.Query).Statuses) == 0 {
		f.Status = store.StatusOpen
	}
	if f.Sort != "oldest" {
		f.Sort = ""
	}
	f.Page = parseIssuePageQuery(q.Get("page"))
	if v := q.Get("label"); v != "" {
		if id, err := strconv.ParseInt(v, 10, 64); err == nil && id > 0 {
			f.LabelID = id
		}
	}
	return f
}

func issueListURL(ws *store.Workspace, f store.ListFilter, explicitOpen bool) string {
	v := url.Values{}
	if f.Status != "" && (f.Status != store.StatusOpen || explicitOpen) {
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

func issuePageURL(ws *store.Workspace, f store.ListFilter, page int) string {
	f.Page = page
	return issueListURL(ws, f, false)
}

func issueStatusURL(ws *store.Workspace, f store.ListFilter, status string) string {
	f.Status = status
	f.Page = 1
	return issueListURL(ws, f, f.Query != "")
}

func issueLabelURL(ws *store.Workspace, f store.ListFilter, labelID int64) string {
	f.LabelID = labelID
	f.Page = 1
	return issueListURL(ws, f, false)
}

func (h *Issues) workspacePage(r *lweb.Request) (workspacePage, error) {
	base, err := (&Workspaces{store: h.store}).page(r)
	if err != nil {
		return workspacePage{}, err
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspacePage{}, err
	}
	base.Section = "issues"
	base.Workspace = ws
	return base, nil
}

func (h *Issues) listPage(r *lweb.Request) (issueListPage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueListPage{}, err
	}
	ws := base.Workspace
	f := parseIssueListFilter(r)
	issues, total, err := h.store.ListIssues(r, ws.ID, f)
	if err != nil {
		return issueListPage{}, err
	}
	perPage := store.DefaultListPerPage
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && f.Page > totalPages {
		f.Page = totalPages
		issues, total, err = h.store.ListIssues(r, ws.ID, f)
		if err != nil {
			return issueListPage{}, err
		}
	}
	labels, err := h.store.ListLabels(r, ws.ID, store.KindLabelIssue)
	if err != nil {
		return issueListPage{}, err
	}

	page := issueListPage{
		workspacePage: base,
		Issues:        issues,
		Labels:        labels,
		Filter:        f,
		Total:         total,
		Page:          f.Page,
		TotalPages:    totalPages,
		Pager:         newLaravelPager(f.Page, totalPages, func(page int) string { return issuePageURL(ws, f, page) }),
		HasActiveFilter: f.Query != "" || f.LabelID != 0 ||
			f.Status != store.StatusOpen || f.Sort != "",
		StatusExplicit: r.URL.Query().Get("status") != "",
	}
	if total > 0 {
		page.RangeStart = (f.Page-1)*perPage + 1
		page.RangeEnd = min(f.Page*perPage, total)
	}
	fragmentQuery := ""
	if idx := strings.Index(issueListURL(ws, f, false), "?"); idx >= 0 {
		fragmentQuery = issueListURL(ws, f, false)[idx:]
	}
	page.FragmentURL = "/w/" + ws.Slug + "/issues/fragments/list" + fragmentQuery
	return page, nil
}

func (h *Issues) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("issues.index", page).
		WithHeader("Speculation-Rules", strconv.Quote(legacyweb.StaticURL("speculation-rules.json")))
}

func (h *Issues) ListFragment(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("issues.index", page).Fragment("issue-list")
}

func (h *Issues) Events(r *lweb.Request) *lweb.Response {
	if h.hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	ch, unsub := h.hub.Subscribe(events.IssuesTopic)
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

func (h *Issues) deletePage(r *lweb.Request) (issueDeletePage, error) {
	base, err := h.workspacePage(r)
	if err != nil {
		return issueDeletePage{}, err
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return issueDeletePage{}, store.ErrNotFound
	}
	issue, err := h.store.GetIssueInWorkspace(r, base.Workspace.ID, id)
	if err != nil {
		return issueDeletePage{}, err
	}
	return issueDeletePage{workspacePage: base, Issue: issue}, nil
}

func (h *Issues) Delete(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("issues.delete", page)
}

func (h *Issues) Destroy(r *lweb.Request) *lweb.Response {
	page, err := h.deletePage(r)
	if err != nil {
		return workspaceError(err)
	}
	if err := h.store.DeleteIssue(r, page.Issue.ID); err != nil {
		return workspaceError(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/issues").WithStatus(http.StatusSeeOther)
}

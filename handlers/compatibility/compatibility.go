package compatibility

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

// CurrentUser adapts the Laravel-authenticated user to the legacy user shape
// used by the styled fallback renderer. It returns nil for guests.
func CurrentUser(ctx context.Context) *store.User {
	return LegacyUser(models.CurrentUser(ctx))
}

// LegacyUser adapts a Laravel user model to the legacy projection embedded in
// unmigrated comment/discussion view models.
func LegacyUser(user *models.User) *store.User {
	if user == nil {
		return nil
	}
	return &store.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func New(legacy http.Handler) *Handlers {
	return &Handlers{legacy: legacy}
}

// Handlers owns the workspace-less compatibility redirects inside the
// Laravel router. It uses standard handlers because these routes forward the
// original method and body without inspecting them; normal Laravel handlers
// parse input before running.
type Handlers struct {
	legacy http.Handler
}

func (h *Handlers) Collection(kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.defaultWorkspace(r)
		if err != nil || ws == nil {
			h.legacy.ServeHTTP(w, r)
			return
		}
		h.redirect(w, r, "/w/"+ws.Slug+"/"+kind)
	}))
}

func (h *Handlers) Sub(kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := r.PathValue("rest")
		first, _, _ := strings.Cut(rest, "/")

		var slug string
		if first == "" || first == "new" {
			ws, err := h.defaultWorkspace(r)
			if err != nil || ws == nil {
				h.legacy.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		} else {
			id, err := strconv.ParseInt(first, 10, 64)
			if err != nil || id < 1 {
				h.legacy.ServeHTTP(w, r)
				return
			}
			ws, err := h.resourceWorkspace(r, kind, id)
			if err != nil {
				h.legacy.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		}

		h.redirect(w, r, "/w/"+slug+"/"+kind+"/"+rest)
	}))
}

func (h *Handlers) defaultWorkspace(r *http.Request) (*models.Workspace, error) {
	return workspace.LookupDefault(r.Context())
}

func (h *Handlers) resourceWorkspace(r *http.Request, kind string, id int64) (*models.Workspace, error) {
	var wsID int64
	if kind == "issues" {
		issue, err := model.Find[models.Issue](r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = issue.WorkspaceID
	} else {
		discussion, err := model.Find[models.Discussion](r.Context(), id)
		if err != nil {
			return nil, err
		}
		wsID = discussion.WorkspaceID
	}
	return workspace.ByID(r.Context(), wsID)
}

func (h *Handlers) redirect(w http.ResponseWriter, r *http.Request, target string) {
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	code := http.StatusFound
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusTemporaryRedirect
	}
	http.Redirect(w, r, target, code)
}

package compatibility

import (
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

func Collection(fallback http.Handler, kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := defaultWorkspace(r)
		if err != nil || ws == nil {
			fallback.ServeHTTP(w, r)
			return
		}
		redirect(w, r, "/w/"+ws.Slug+"/"+kind)
	}))
}

func Sub(fallback http.Handler, kind string) http.Handler {
	return http.NewCrossOriginProtection().Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rest := r.PathValue("rest")
		first, _, _ := strings.Cut(rest, "/")

		var slug string
		if first == "" || first == "new" {
			ws, err := defaultWorkspace(r)
			if err != nil || ws == nil {
				fallback.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		} else {
			id, err := strconv.ParseInt(first, 10, 64)
			if err != nil || id < 1 {
				fallback.ServeHTTP(w, r)
				return
			}
			ws, err := resourceWorkspace(r, kind, id)
			if err != nil {
				fallback.ServeHTTP(w, r)
				return
			}
			slug = ws.Slug
		}

		redirect(w, r, "/w/"+slug+"/"+kind+"/"+rest)
	}))
}

func defaultWorkspace(r *http.Request) (*models.Workspace, error) {
	return workspace.LookupDefault(r.Context())
}

func resourceWorkspace(r *http.Request, kind string, id int64) (*models.Workspace, error) {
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

func redirect(w http.ResponseWriter, r *http.Request, target string) {
	if resolution := uimessages.ResolveLocaleForRoute(r, false); resolution.RedirectTarget != "" {
		http.SetCookie(w, uimessages.LangCookie(resolution.Lang))
		http.Redirect(w, r, resolution.RedirectTarget, http.StatusSeeOther)
		return
	}
	if r.URL.RawQuery != "" {
		target += "?" + r.URL.RawQuery
	}
	code := http.StatusFound
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		code = http.StatusTemporaryRedirect
	}
	http.Redirect(w, r, target, code)
}

// Package draft carries the markdown-editor draft cleanup cookie contract.
package draft

import (
	"net/http"

	lweb "go.laravel.com/web"
)

func WithCookie(res *lweb.Response, key string) *lweb.Response {
	if key == "" {
		return res
	}
	return res.WithCookie(&http.Cookie{
		Name:     "zatudan_draft_posted",
		Value:    key,
		Path:     "/",
		MaxAge:   30,
		SameSite: http.SameSiteLaxMode,
	})
}

func RedirectWithCleanup(location, key string) *lweb.Response {
	return WithCookie(lweb.Redirect(location).WithStatus(http.StatusSeeOther), key)
}

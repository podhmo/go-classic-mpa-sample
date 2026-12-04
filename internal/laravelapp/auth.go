package laravelapp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

// authStore is the account surface the Laravel auth slice consumes. During
// the strangler migration the legacy users/sessions tables remain the system
// of record; Laravel owns only these browser routes.
type authStore interface {
	workspaceStore
	AuthenticateUser(context.Context, string, string) (*store.User, error)
	CreateSession(context.Context, int64, time.Duration) (string, error)
	DeleteSession(context.Context, string) error
}

type Auth struct {
	store authStore
}

type authPage struct {
	workspacePage
	Next     string
	Register bool
}

type loginInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Next     string `json:"next"`

	lang string
}

func (f *loginInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required.Message(legacyweb.MessageText(f.lang, "NameRequired"))),
		rule.Field(&f.Password, rule.Required.Message(legacyweb.MessageText(f.lang, "PasswordRequired"))),
	)
}

func (h *Auth) page(r *lweb.Request, next string) (authPage, error) {
	base, err := (&Workspaces{store: h.store}).page(r)
	if err != nil {
		return authPage{}, err
	}
	return authPage{workspacePage: base, Next: legacyweb.SafeNext(next)}, nil
}

func (h *Auth) LoginForm(r *lweb.Request) *lweb.Response {
	next := legacyweb.SafeNext(r.URL.Query().Get("next"))
	page, err := h.page(r, next)
	if err != nil {
		return lweb.Fail(err)
	}
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}

	return lweb.View("auth.login", page)
}

func (h *Auth) Login(r *lweb.Request) *lweb.Response {
	form := loginInput{lang: localeStateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}
	next := legacyweb.SafeNext(form.Next)

	user, err := h.store.AuthenticateUser(r, form.Name, form.Password)
	if errors.Is(err, store.ErrInvalidCredentials) {
		time.Sleep(legacyweb.FailedLoginDelay)
		return lweb.Invalid("name", legacyweb.MessageText(form.lang, "AuthLoginFailed"))
	}
	if err != nil {
		return lweb.Fail(err)
	}

	token, err := h.store.CreateSession(r, user.ID, legacyweb.SessionTTL)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.SessionCookie(token))
}

func (h *Auth) Logout(r *lweb.Request) *lweb.Response {
	if c, err := r.Cookie("session"); err == nil {
		if err := h.store.DeleteSession(r, c.Value); err != nil {
			return lweb.Fail(err)
		}
	}

	return lweb.Redirect("/issues").
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.ExpiredSessionCookie())
}

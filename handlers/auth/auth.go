package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	passwordauth "github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
)

// Store is the account surface consumed by the auth resource. During
// the strangler migration the legacy users/sessions tables remain the system
// of record; Laravel owns only these browser routes.
type Store interface {
	layout.UserStore
	AuthenticateUser(context.Context, string, string) (*store.User, error)
	CreateUser(context.Context, string, string) (int64, error)
	CreateSession(context.Context, int64, time.Duration) (string, error)
	DeleteSession(context.Context, string) error
}

type Handlers struct {
	store Store
}

type authPage struct {
	layout.Base
	Next     string
	Register bool
}

type registerInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Next     string `json:"next"`

	lang string
}

func (f *registerInput) Rules() validation.Rules {
	f.Name = strings.TrimSpace(f.Name)

	return validation.For(f,
		rule.Field(&f.Name,
			rule.Bail,
			rule.Required.Message(legacyweb.MessageText(f.lang, "NameRequired")),
			rule.Max(legacyweb.MaxAuthNameRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "AuthNameTooLong"), legacyweb.MaxAuthNameRunes)),
		),
		rule.Field(&f.Password,
			rule.Bail,
			rule.Required.Message(legacyweb.MessageText(f.lang, "PasswordRequired")),
			rule.Min(legacyweb.MinAuthPasswordRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "AuthPasswordShort"), legacyweb.MinAuthPasswordRunes)),
			rule.Max(legacyweb.MaxAuthPasswordRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "AuthPasswordTooLong"), legacyweb.MaxAuthPasswordRunes)),
		),
	)
}

func redirectRegisterInvalid(r *lweb.Request, invalid *lweb.InputError, form registerInput, next string) *lweb.Response {
	r.Session().FlashErrors("", invalid.Fields)
	r.Session().FlashInput(map[string]any{
		"name": form.Name,
		"next": next,
	})
	return lweb.Back()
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

func New(store Store) *Handlers {
	return &Handlers{store: store}
}

func handlersFrom(r *lweb.Request) *Handlers {
	s := services.From(r)
	return &Handlers{store: s.Store}
}

func RegisterForm(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).RegisterForm(r)
}

func Register(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Register(r)
}

func LoginForm(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).LoginForm(r)
}

func Login(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Login(r)
}

func Logout(r *lweb.Request) *lweb.Response {
	return handlersFrom(r).Logout(r)
}

func (h *Handlers) page(r *lweb.Request, next string) (authPage, error) {
	base, err := layout.Resolve(r, h.store)
	if err != nil {
		return authPage{}, err
	}
	return authPage{Base: base, Next: legacyweb.SafeNext(next)}, nil
}

func (h *Handlers) RegisterForm(r *lweb.Request) *lweb.Response {
	next := legacyweb.SafeNext(r.URL.Query().Get("next"))
	page, err := h.page(r, next)
	if err != nil {
		return lweb.Fail(err)
	}
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}
	page.Register = true

	return lweb.View("auth.register", page)
}

func (h *Handlers) Register(r *lweb.Request) *lweb.Response {
	form := registerInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := partial.ValidationInputError(err); invalid != nil {
			return redirectRegisterInvalid(r, invalid, form, legacyweb.SafeNext(form.Next))
		}
		return lweb.Fail(err)
	}
	next := legacyweb.SafeNext(form.Next)

	hash, err := passwordauth.HashPassword(form.Password)
	if err != nil {
		return lweb.Fail(err)
	}
	userID, err := h.store.CreateUser(r, form.Name, hash)
	if errors.Is(err, store.ErrDuplicateName) {
		invalid := &lweb.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{legacyweb.MessageText(form.lang, "AuthNameTaken")}}}}
		return redirectRegisterInvalid(r, invalid, form, next)
	}
	if err != nil {
		return lweb.Fail(err)
	}

	token, err := h.store.CreateSession(r, userID, legacyweb.SessionTTL)
	if err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.SessionCookie(token))
}

func (h *Handlers) LoginForm(r *lweb.Request) *lweb.Response {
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

func (h *Handlers) Login(r *lweb.Request) *lweb.Response {
	form := loginInput{lang: i18n.StateFrom(r.Context()).Lang}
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

func (h *Handlers) Logout(r *lweb.Request) *lweb.Response {
	if c, err := r.Cookie("session"); err == nil {
		if err := h.store.DeleteSession(r, c.Value); err != nil {
			return lweb.Fail(err)
		}
	}

	return lweb.Redirect("/issues").
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.ExpiredSessionCookie())
}

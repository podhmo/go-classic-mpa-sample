package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	laravelauth "go.laravel.com/auth"
	"go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	passwordauth "github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
)

// Store is the account surface consumed by the auth resource. The users
// table is still store-owned while persistence migrates; browser session auth
// itself is Laravel-owned, with legacy sessions only as a cleanup target.
type Store interface {
	layout.UserStore
	AuthenticateUser(context.Context, string, string) (*store.User, error)
	CreateUser(context.Context, string, string) (int64, error)
	DeleteSession(context.Context, string) error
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
			hash.Password.Message(legacyweb.MessageText(f.lang, "AuthPasswordTooLong")),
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

func page(r *lweb.Request, st Store, next string) (authPage, error) {
	base, err := layout.Resolve(r, st)
	if err != nil {
		return authPage{}, err
	}
	return authPage{Base: base, Next: legacyweb.SafeNext(next)}, nil
}

func findLaravelUser(r *lweb.Request, id int64) (*models.User, error) {
	user, err := model.Find[models.User](r, id)
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func RegisterForm(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	next := legacyweb.SafeNext(r.URL.Query().Get("next"))
	page, err := page(r, st, next)
	if err != nil {
		return lweb.Fail(err)
	}
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}
	page.Register = true

	return lweb.View("auth.register", page)
}

func Register(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	form := registerInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := partial.ValidationInputError(err); invalid != nil {
			return redirectRegisterInvalid(r, invalid, form, legacyweb.SafeNext(form.Next))
		}
		return lweb.Fail(err)
	}
	next := legacyweb.SafeNext(form.Next)

	hash, err := passwordauth.HashBcryptPassword(form.Password)
	if err != nil {
		return lweb.Fail(err)
	}
	userID, err := st.CreateUser(r, form.Name, hash)
	if errors.Is(err, store.ErrDuplicateName) {
		invalid := &lweb.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{legacyweb.MessageText(form.lang, "AuthNameTaken")}}}}
		return redirectRegisterInvalid(r, invalid, form, next)
	}
	if err != nil {
		return lweb.Fail(err)
	}

	user, err := findLaravelUser(r, userID)
	if err != nil {
		return lweb.Fail(err)
	}
	if err := laravelauth.Login(r, user, false); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
}

func LoginForm(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	next := legacyweb.SafeNext(r.URL.Query().Get("next"))
	page, err := page(r, st, next)
	if err != nil {
		return lweb.Fail(err)
	}
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}

	return lweb.View("auth.login", page)
}

func Login(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	form := loginInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}
	next := legacyweb.SafeNext(form.Next)

	user, err := st.AuthenticateUser(r, form.Name, form.Password)
	if errors.Is(err, store.ErrInvalidCredentials) {
		time.Sleep(legacyweb.FailedLoginDelay)
		return lweb.Invalid("name", legacyweb.MessageText(form.lang, "AuthLoginFailed"))
	}
	if err != nil {
		return lweb.Fail(err)
	}

	laravelUser, err := findLaravelUser(r, user.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	if err := laravelauth.Login(r, laravelUser, false); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
}

func Logout(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	if c, err := r.Cookie("session"); err == nil {
		if err := st.DeleteSession(r, c.Value); err != nil && !errors.Is(err, store.ErrNotFound) {
			return lweb.Fail(err)
		}
	}
	if err := laravelauth.Logout(r); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect("/issues").
		WithStatus(http.StatusSeeOther).
		WithCookie(legacyweb.ExpiredSessionCookie())
}

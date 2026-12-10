package auth

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	laravelauth "go.laravel.com/auth"
	"go.laravel.com/hash"
	laravelhash "go.laravel.com/hash"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/authflow"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type authPage struct {
	layout.Base
	Next     string
	Register bool
	Remember bool
}

type registerInput struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Next     string `json:"next"`

	lang string
}

func (f *registerInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name,
			rule.Bail,
			rule.Required.Message(uimessages.MessageText(f.lang, "NameRequired")),
			rule.Max(authflow.MaxNameRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "AuthNameTooLong"), authflow.MaxNameRunes)),
			model.Unique[models.User]().Message(uimessages.MessageText(f.lang, "AuthNameTaken")),
		),
		rule.Field(&f.Password,
			rule.Bail,
			rule.Required.Message(uimessages.MessageText(f.lang, "PasswordRequired")),
			rule.Min(authflow.MinPasswordRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "AuthPasswordShort"), authflow.MinPasswordRunes)),
			hash.Password.Message(uimessages.MessageText(f.lang, "AuthPasswordTooLong")),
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
	Remember bool   `json:"remember"`

	lang string
}

func (f *loginInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required.Message(uimessages.MessageText(f.lang, "NameRequired"))),
		rule.Field(&f.Password, rule.Required.Message(uimessages.MessageText(f.lang, "PasswordRequired"))),
	)
}

func page(r *lweb.Request, next string) authPage {
	return authPage{Base: layout.Resolve(r), Next: authflow.SafeNext(next)}
}

func RegisterForm(r *lweb.Request) *lweb.Response {
	next := authflow.SafeNext(r.URL.Query().Get("next"))
	page := page(r, next)
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}
	page.Register = true

	return lweb.View("auth.register", page)
}

func Register(r *lweb.Request) *lweb.Response {
	form := registerInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := partial.ValidationInputError(err); invalid != nil {
			return redirectRegisterInvalid(r, invalid, form, authflow.SafeNext(form.Next))
		}
		return lweb.Fail(err)
	}
	next := authflow.SafeNext(form.Next)

	hash, err := laravelhash.Make(r, form.Password)
	if err != nil {
		return lweb.Fail(err)
	}
	user, err := actions.CreateUser(r, form.Name, hash)
	if errors.Is(err, actions.ErrDuplicateName) {
		invalid := &lweb.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{uimessages.MessageText(form.lang, "AuthNameTaken")}}}}
		return redirectRegisterInvalid(r, invalid, form, next)
	}
	if err != nil {
		return lweb.Fail(err)
	}
	if err := laravelauth.Login(r, user, false); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
}

func LoginForm(r *lweb.Request) *lweb.Response {
	next := authflow.SafeNext(r.URL.Query().Get("next"))
	page := page(r, next)
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}

	return lweb.View("auth.login", page)
}

func Login(r *lweb.Request) *lweb.Response {
	form := loginInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}
	next := authflow.SafeNext(form.Next)

	user, err := actions.AuthenticateUser(r, form.Name, form.Password)
	if errors.Is(err, actions.ErrInvalidCredentials) {
		time.Sleep(authflow.FailedLoginDelay)
		return lweb.Invalid("name", uimessages.MessageText(form.lang, "AuthLoginFailed"))
	}
	if err != nil {
		return lweb.Fail(err)
	}

	if err := laravelauth.Login(r, user, form.Remember); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
}

func Logout(r *lweb.Request) *lweb.Response {
	if err := laravelauth.Logout(r); err != nil {
		return lweb.Fail(err)
	}

	return lweb.Redirect("/issues").WithStatus(http.StatusSeeOther)
}

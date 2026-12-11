package auth

import (
	"fmt"
	"net/http"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/support/authflow"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

func inertiaOldString(r *lweb.Request, key string) string {
	value, ok := r.Session().OldInput(key)
	if !ok {
		return ""
	}
	return fmt.Sprint(value)
}

func inertiaOldBool(r *lweb.Request, key string) bool {
	value, ok := r.Session().OldInput(key)
	if !ok {
		return false
	}
	switch value := value.(type) {
	case bool:
		return value
	case string:
		return value == "1" || value == "true" || value == "on"
	default:
		return false
	}
}

func inertiaAuthPage(r *lweb.Request, component string, register bool) *lweb.Response {
	lang := i18n.StateFrom(r.Context()).Lang
	next := authflow.SafeNext(r.URL.Query().Get("next"))
	page := page(r, next)
	if page.User != nil {
		return lweb.Redirect(next).WithStatus(http.StatusSeeOther)
	}

	actionName := "login.store"
	formName := "login"
	switchName := "register"
	titleKey := "AuthLogin"
	if register {
		actionName = "register.store"
		formName = "register"
		switchName = "login"
		titleKey = "AuthRegisterHeading"
	}
	action, err := routepath.Path(r, actionName, "next", next)
	if err != nil {
		return lweb.Fail(err)
	}
	switchURL, err := routepath.Path(r, switchName, "next", next)
	if err != nil {
		return lweb.Fail(err)
	}

	head.Merge(r, head.Head{Title: uimessages.MessageText(lang, titleKey)})
	return inertia.Render(component, inertia.Props{
		"next": next,
		"input": map[string]any{
			"name":     inertiaOldString(r, "name"),
			"remember": inertiaOldBool(r, "remember"),
		},
		"urls": map[string]string{
			"action": action,
			"switch": switchURL,
			"form":   formName,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"AuthLogin", "AuthRegister", "AuthRegisterHeading", "AuthName", "AuthPassword", "AuthPasswordHint",
			"AuthRememberMe", "AuthOtherLogin", "AuthOtherRegister",
		),
	})
}

func LoginFormInertia(r *lweb.Request) *lweb.Response {
	return inertiaAuthPage(r, "Auth/Login", false)
}

func RegisterFormInertia(r *lweb.Request) *lweb.Response {
	return inertiaAuthPage(r, "Auth/Register", true)
}

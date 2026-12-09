package web

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

// The message catalog, locale negotiation, and locale-bound display helpers
// are owned by support/uimessages. This file keeps the classic web package's
// frozen store-shaped compatibility wrappers in one place.

type messages = uimessages.Messages

var messagesEN = uimessages.MessagesEN
var messagesJA = uimessages.MessagesJA
var supportedLangs = uimessages.SupportedLangs

const langCookieName = uimessages.LangCookieName

func messagesFor(lang string) *messages {
	return uimessages.CatalogFor(lang)
}

// messageFuncs registers the catalog functions and then adds the classic
// store-shaped author helper. The catalog package deliberately does not know
// the frozen store.User DTO.
func messageFuncs(funcs template.FuncMap, lang string) {
	uimessages.MessageFuncs(funcs, lang)
	funcs["authorName"] = func(u *store.User) string { return authorNameFor(lang, u) }
}

// MessageFuncs registers the locale-bound message template funcs for another
// renderer in this module.
func MessageFuncs(funcs template.FuncMap, lang string) {
	messageFuncs(funcs, lang)
}

// DynamicMessageFuncs registers message template funcs that resolve lang every
// time they are called.
func DynamicMessageFuncs(funcs template.FuncMap, lang func() string) {
	uimessages.DynamicMessageFuncs(funcs, lang)
}

func MessageText(lang, name string) string          { return uimessages.MessageText(lang, name) }
func FieldLabel(lang, field string) string          { return uimessages.FieldLabel(lang, field) }
func FmtTimeFor(lang string, t time.Time) string    { return uimessages.FmtTimeFor(lang, t) }
func HideReasonLabelFor(lang, code string) string   { return uimessages.HideReasonLabelFor(lang, code) }
func NounFor(lang, key string) string               { return uimessages.NounFor(lang, key) }
func NounTitleFor(lang, key string) string          { return uimessages.NounTitleFor(lang, key) }
func RepliesClauseText(lang string, n int) string   { return uimessages.RepliesClauseText(lang, n) }
func LabelKindText(lang, kind string) string        { return uimessages.LabelKindText(lang, kind) }
func LabelScopeText(lang string, wsID int64) string { return uimessages.LabelScopeText(lang, wsID) }
func JSDictFor(lang string) template.HTMLAttr       { return uimessages.JSDictFor(lang) }

func jsDictFor(lang string) template.HTMLAttr { return uimessages.JSDictFor(lang) }
func fieldLabelFor(lang, field string) string { return uimessages.FieldLabel(lang, field) }

// AuthorNameFor renders a post's author for renderers outside the legacy
// template set; a nil author is an anonymous post.
func AuthorNameFor(lang string, u *store.User) string {
	return authorNameFor(lang, u)
}

func authorNameFor(lang string, u *store.User) string {
	if u == nil {
		return uimessages.AnonymousName(lang)
	}
	return u.Name
}

type LocaleResolution = uimessages.LocaleResolution

func ResolveLocale(r *http.Request) LocaleResolution { return uimessages.ResolveLocale(r) }
func LangCookie(lang string) *http.Cookie            { return uimessages.LangCookie(lang) }
func NormalizeLang(lang string) string               { return uimessages.NormalizeLang(lang) }

func localeFromContext(ctx context.Context) string { return uimessages.LangFromContext(ctx) }

func msgFor(r *http.Request) *messages {
	return messagesFor(localeFromContext(r.Context()))
}

func withLocale(next http.Handler) http.Handler        { return uimessages.WithLocale(next) }
func setLocale(w http.ResponseWriter, r *http.Request) { uimessages.SetLocale(w, r) }
func wantsJapanese(header string) bool                 { return uimessages.WantsJapanese(header) }

// fieldErrText renders a frozen store validation failure for the page's
// locale. A zero FieldError yields "". Unknown codes fall back to the store's
// English message (the JSON API keeps using it directly).
func fieldErrText(lang, field string, fe store.FieldError) string {
	if fe.Code == "" {
		return ""
	}
	m := messagesFor(lang)
	switch fe.Code {
	case store.ErrCodeRequired:
		switch field {
		case "title":
			return m.TitleRequired
		case "body":
			return m.BodyRequired
		case "category":
			return m.CategoryRequired
		case "name":
			return m.NameRequired
		case "color":
			return m.ColorRequired
		case "slug":
			return m.SlugRequired
		case "password":
			return m.PasswordRequired
		case "base":
			return m.ErrBaseRefRequired
		case "head":
			return m.ErrHeadRefRequired
		}
	case store.ErrCodeTooLong:
		return fmt.Sprintf(m.ErrTooLong, fieldLabelFor(lang, field), fe.Limit)
	case store.ErrCodeSlugPattern:
		return fmt.Sprintf(m.ErrSlugPattern, store.WorkspaceSlugPattern())
	case store.ErrCodeHexColor:
		return m.ErrColorHex
	}
	return fe.Message
}

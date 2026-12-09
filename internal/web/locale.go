package web

import (
	"context"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"strings"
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

func ResolveLocale(r *http.Request) LocaleResolution {
	return uimessages.ResolveLocaleForRoute(r, r.URL.Path == "/locale")
}
func LangCookie(lang string) *http.Cookie { return uimessages.LangCookie(lang) }
func NormalizeLang(lang string) string    { return uimessages.NormalizeLang(lang) }

type localeContextKey struct{}

func localeFromContext(ctx context.Context) string {
	if lang, ok := ctx.Value(localeContextKey{}).(string); ok {
		return lang
	}
	return supportedLangs[0]
}

func msgFor(r *http.Request) *messages {
	return messagesFor(localeFromContext(r.Context()))
}

// withLocale resolves the display language for the request. An explicit
// ?lang=<code> persists to a cookie and redirects to the same URL without
// the parameter (303, so every method ends on a clean GET); otherwise the
// cookie wins, then Accept-Language, then the default locale.
func withLocale(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		resolution := ResolveLocale(r)
		if resolution.RedirectTarget != "" {
			http.SetCookie(w, LangCookie(resolution.Lang))
			http.Redirect(w, r, resolution.RedirectTarget, http.StatusSeeOther)
			return
		}
		r = r.WithContext(context.WithValue(r.Context(), localeContextKey{}, resolution.Lang))
		next.ServeHTTP(w, r)
	})
}

// setLocale handles GET /locale?lang=<code>: the language-switcher link's
// target. Unlike the ?lang= middleware path, which cannot know the
// referer's query (a template never sees the current URL), this endpoint
// redirects back to the Referer so filters like ?q= survive the switch.
// The Referer is sanitized to a same-origin absolute path — anything else
// falls back to the root.
func setLocale(w http.ResponseWriter, r *http.Request) {
	lang := NormalizeLang(r.URL.Query().Get("lang"))
	http.SetCookie(w, LangCookie(lang))
	target := "/"
	if ref, err := url.Parse(r.Referer()); err == nil && (ref.Host == "" || ref.Host == r.Host) {
		if t := ref.RequestURI(); strings.HasPrefix(t, "/") && !strings.HasPrefix(t, "//") {
			target = t
		}
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}
func wantsJapanese(header string) bool { return uimessages.WantsJapanese(header) }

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

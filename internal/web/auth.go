// Account routes: register, login, logout. Authentication here is
// identification only — every page stays usable while logged out, and no
// handler below ever denies access for a missing session.
package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/podhmo/go-classic-mpa-sample/internal/auth"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

const (
	// maxNameRunes caps the account name (login name = display name).
	maxNameRunes = 100
	// minPasswordRunes is the only password complexity rule — a local app
	// needs no more (docs/sketch/ja/accounts.md).
	minPasswordRunes = 8
	// maxPasswordBytes is bcrypt's input limit. rule.Max counts characters,
	// so this byte limit is checked separately.
	maxPasswordBytes = 72
	// failedLoginDelay slows online brute-forcing and reduces the timing
	// gap between "no such user" and "wrong password". A real rate limit
	// is out of scope.
	failedLoginDelay = 200 * time.Millisecond
	// FailedLoginDelay is exported for the Laravel auth slice so both
	// implementations keep the same online brute-force slowdown.
	FailedLoginDelay = failedLoginDelay
	// MaxAuthNameRunes caps the account name in both auth implementations.
	MaxAuthNameRunes = maxNameRunes
	// MinAuthPasswordRunes is the minimum password length in both auth implementations.
	MinAuthPasswordRunes = minPasswordRunes
	// MaxAuthPasswordBytes is the maximum password size in both auth implementations.
	MaxAuthPasswordBytes = maxPasswordBytes
)

// authFormPage is the shared view model for the register and login forms.
type authFormPage struct {
	Title         string
	Heading       string
	Action        string
	SubmitLabel   string
	Name          string // preserved draft of the name field
	Next          string // sanitized ?next= target
	NewPassword   bool   // register → autocomplete="new-password"
	Error         string // top-level failure (bad credentials)
	NameError     string
	PasswordError string
	OtherLabel    string // footer link: "Log in" ↔ "Register"
	OtherURL      string
	Workspace     *store.Workspace
	Section       string
	User          *store.User
}

func (p authFormPage) anyError() bool {
	return p.Error != "" || p.NameError != "" || p.PasswordError != ""
}

// AuthURL carries the sanitized return target across the login/register
// footer link so switching account modes does not lose it.
func AuthURL(path, next string) string {
	return path + "?next=" + url.QueryEscape(next)
}

// SafeNext limits the post-login redirect to same-site paths; anything
// else falls back to /issues. Backslashes are rejected because browsers
// normalize "/\host" to "//host", which again resolves off-site.
func SafeNext(raw string) string {
	if raw != "" && strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.ContainsRune(raw, '\\') {
		return raw
	}
	return "/issues"
}

func safeNext(raw string) string { return SafeNext(raw) }

// SessionCookie returns the session cookie. Secure is deliberately
// absent — the app runs on plain-HTTP localhost (record it if TLS ever
// lands); HttpOnly + SameSite=Lax are the meaningful attributes here.
func SessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, SessionCookie(token))
}

// ExpiredSessionCookie expires the session cookie.
func ExpiredSessionCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, ExpiredSessionCookie())
}

// registerForm renders GET /register; logged-in users are sent back.
func (h *handler) registerForm(w http.ResponseWriter, r *http.Request) {
	if userFromContext(r.Context()) != nil {
		http.Redirect(w, r, SafeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
		return
	}
	h.r.renderAuthForm(w, http.StatusOK, authFormPage{
		Title:       msgFor(r).AuthRegister,
		Heading:     msgFor(r).AuthRegisterHeading,
		Action:      AuthURL("/register", SafeNext(r.URL.Query().Get("next"))),
		SubmitLabel: msgFor(r).AuthRegister,
		Next:        SafeNext(r.URL.Query().Get("next")),
		NewPassword: true,
		OtherLabel:  msgFor(r).AuthOtherLogin,
		OtherURL:    AuthURL("/login", SafeNext(r.URL.Query().Get("next"))),
	}, localeFromContext(r.Context()))

}

// register validates POST /register, creates the account and logs the new
// user in immediately.
func (h *handler) register(w http.ResponseWriter, r *http.Request) {
	if !h.parseForm(w, r) {
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	password := r.PostFormValue("password")
	next := SafeNext(r.PostFormValue("next"))

	page := authFormPage{
		Title:       msgFor(r).AuthRegister,
		Heading:     msgFor(r).AuthRegisterHeading,
		Action:      AuthURL("/register", next),
		SubmitLabel: msgFor(r).AuthRegister,
		Name:        name,
		Next:        next,
		NewPassword: true,
		OtherLabel:  msgFor(r).AuthOtherLogin,
		OtherURL:    AuthURL("/login", next),
	}
	switch {
	case name == "":
		page.NameError = msgFor(r).NameRequired
	case utf8.RuneCountInString(name) > maxNameRunes:
		page.NameError = fmt.Sprintf(msgFor(r).AuthNameTooLong, maxNameRunes)
	}
	switch {
	case password == "":
		page.PasswordError = msgFor(r).PasswordRequired
	case utf8.RuneCountInString(password) < minPasswordRunes:
		page.PasswordError = fmt.Sprintf(msgFor(r).AuthPasswordShort, minPasswordRunes)
	case len(password) > maxPasswordBytes:
		page.PasswordError = msgFor(r).AuthPasswordTooLong
	}
	if page.anyError() {
		h.r.renderAuthForm(w, http.StatusUnprocessableEntity, page, localeFromContext(r.Context()))
		return
	}

	hash, err := auth.HashBcryptPassword(password)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	userID, err := h.store.CreateUser(r.Context(), name, hash)
	if errors.Is(err, store.ErrDuplicateName) {
		page.NameError = msgFor(r).AuthNameTaken
		h.r.renderAuthForm(w, http.StatusUnprocessableEntity, page, localeFromContext(r.Context()))
		return
	}
	if err != nil {
		h.internalError(w, r, err)
		return
	}

	// Registration logs the user in: issue a fresh session immediately.
	token, err := h.store.CreateSession(r.Context(), userID, sessionTTL)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	setSessionCookie(w, token)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// loginForm renders GET /login; logged-in users are sent back.
func (h *handler) loginForm(w http.ResponseWriter, r *http.Request) {
	if userFromContext(r.Context()) != nil {
		http.Redirect(w, r, SafeNext(r.URL.Query().Get("next")), http.StatusSeeOther)
		return
	}
	h.r.renderAuthForm(w, http.StatusOK, authFormPage{
		Title:       msgFor(r).AuthLogin,
		Heading:     msgFor(r).AuthLogin,
		Action:      AuthURL("/login", SafeNext(r.URL.Query().Get("next"))),
		SubmitLabel: msgFor(r).AuthLogin,
		Next:        SafeNext(r.URL.Query().Get("next")),
		OtherLabel:  msgFor(r).AuthOtherRegister,
		OtherURL:    AuthURL("/register", SafeNext(r.URL.Query().Get("next"))),
	}, localeFromContext(r.Context()))

}

// login validates POST /login: on success it issues a fresh session token
// (the old cookie value is simply unreferenced — session fixation needs a
// pre-existing anonymous session, which this app never creates).
func (h *handler) login(w http.ResponseWriter, r *http.Request) {
	if !h.parseForm(w, r) {
		return
	}
	name := strings.TrimSpace(r.PostFormValue("name"))
	password := r.PostFormValue("password")
	next := SafeNext(r.PostFormValue("next"))

	page := authFormPage{
		Title:       msgFor(r).AuthLogin,
		Heading:     msgFor(r).AuthLogin,
		Action:      AuthURL("/login", next),
		SubmitLabel: msgFor(r).AuthLogin,
		Name:        name,
		Next:        next,
		OtherLabel:  msgFor(r).AuthOtherRegister,
		OtherURL:    AuthURL("/register", next),
	}
	if name == "" {
		page.NameError = msgFor(r).NameRequired
	}
	if password == "" {
		page.PasswordError = msgFor(r).PasswordRequired
	}
	if page.anyError() {
		h.r.renderAuthForm(w, http.StatusUnprocessableEntity, page, localeFromContext(r.Context()))
		return
	}

	user, err := h.store.AuthenticateUser(r.Context(), name, password)
	if errors.Is(err, store.ErrInvalidCredentials) {
		time.Sleep(failedLoginDelay)
		// Deliberately vague: never reveal which of name/password failed.
		page.Error = msgFor(r).AuthLoginFailed
		h.r.renderAuthForm(w, http.StatusUnprocessableEntity, page, localeFromContext(r.Context()))
		return
	}
	if err != nil {
		h.internalError(w, r, err)
		return
	}

	token, err := h.store.CreateSession(r.Context(), user.ID, sessionTTL)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	setSessionCookie(w, token)
	http.Redirect(w, r, next, http.StatusSeeOther)
}

// logout handles POST /logout: delete the session row and expire the
// cookie. It is a POST on purpose — a GET logout could be triggered by a
// prefetch or an <img> on a foreign page.
func (h *handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		if err := h.store.DeleteSession(r.Context(), c.Value); err != nil {
			h.internalError(w, r, err)
			return
		}
	}
	clearSessionCookie(w)
	http.Redirect(w, r, "/issues", http.StatusSeeOther)
}

// sessionCookieName is the cookie carrying the opaque session token.
const sessionCookieName = "session"

// sessionTTL is the server-side session lifetime. The cookie itself is a
// browser-session cookie (no Max-Age): the cap lives in the sessions table
// and renews slidingly while the browser stays open, so closing the
// browser still drops the session.
const sessionTTL = 30 * 24 * time.Hour

// SessionTTL is the server-side session lifetime used by both the legacy
// handler and the Laravel auth slice.
const SessionTTL = sessionTTL

// context keys are distinct empty-struct types per key: keys compare by
// (type, value), so separate types can never collide the way a shared
// iota-numbered type can.
type userContextKey struct{}

// ResolveSessionUser resolves the legacy session cookie on r to its user.
// Missing, unknown, and expired sessions are anonymous; only unexpected store
// failures are returned as errors.
func ResolveSessionUser(ctx context.Context, st interface {
	SessionUser(context.Context, string, time.Duration) (*store.User, error)
}, r *http.Request) (*store.User, error) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil {
		return nil, nil
	}
	u, err := st.SessionUser(ctx, c.Value, SessionTTL)
	if errors.Is(err, store.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return u, nil
}

// userFromContext returns the logged-in user resolved by withUser, or nil
// for an anonymous request.
func userFromContext(ctx context.Context) *store.User {
	u, _ := ctx.Value(userContextKey{}).(*store.User)
	return u
}

// authorIDFromContext maps the logged-in user to the author_id recorded on
// new posts; 0 means anonymous.
func authorIDFromContext(ctx context.Context) int64 {
	if u := userFromContext(ctx); u != nil {
		return u.ID
	}
	return 0
}

// withUser is the authentication middleware: production fallback rendering
// uses the injected outer resolver, while the classic application resolves
// its own session cookie to a *store.User. Anonymous access is fully
// supported — a nil user simply means "not logged in", and only an
// unknown/expired session resolves that way. A lookup that fails for any
// other reason (e.g. a transient DB error) is a 500 instead: proceeding
// anonymously there would silently record an authored post with no author.
func withUser(h *handler, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var u *store.User
		if h.userResolver != nil {
			u = h.userResolver(r.Context())
		} else if h.store != nil {
			var err error
			u, err = ResolveSessionUser(r.Context(), h.store, r)
			if err != nil {
				h.renderError(w, r, http.StatusInternalServerError,
					msgFor(r).ErrInternalH, msgFor(r).ErrSessionVerify)
				return
			}
		}
		if u != nil {
			r = r.WithContext(context.WithValue(r.Context(), userContextKey{}, u))
		}
		next.ServeHTTP(w, r)
	})
}

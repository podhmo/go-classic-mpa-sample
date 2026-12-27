//declscope:shared

package web

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

const (
	// MaxFormBytes caps POST request bodies (forms only send a few fields).
	MaxFormBytes = 1 << 20 // 1 MiB
	// maxFormBytes caps POST request bodies (forms only send a few fields).
	maxFormBytes = MaxFormBytes
	perPage      = 20
)

// shortRef renders a full ref name for display: refs/heads/main → main.
func shortRef(ref string) string {
	return strings.TrimPrefix(strings.TrimPrefix(ref, "refs/heads/"), "refs/")
}

// renderPathWriter carries the request path+query to the shared layout
// without changing every typed render method. Unwrap keeps
// http.ResponseController (used by SSE flush) working through the wrapper.
type renderPathWriter struct {
	http.ResponseWriter
	req *http.Request
}

func (w renderPathWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// renderPath is lazy: computing it while dispatching would parse the POST
// body before parseForm installs its size cap.
func (w renderPathWriter) renderPath() string { return renderCurrentPath(w.req) }

// renderCurrentPath avoids nesting one auth redirect inside another when
// the header is rendered on the login/register page itself.
func renderCurrentPath(r *http.Request) string {
	if (r.URL.Path == "/login" || r.URL.Path == "/register") && r.URL.Query().Get("next") != "" {
		return safeNext(r.URL.Query().Get("next"))
	}
	if r.Method == http.MethodPost {
		// Never trigger parsing here: withUser hands handlers a shallow request
		// copy, so this original request can still have an uncapped unread body.
		// Auth forms put next in their action query; PostForm is only a no-read
		// convenience when the handler already parsed the same request object.
		if r.PostForm != nil {
			if next := r.PostForm.Get("next"); next != "" {
				return safeNext(next)
			}
		}
		// Validation errors are rendered from POST-only mutation URLs. Use the
		// submitting page as the return destination; without it there is no
		// meaningful page to go back to.
		if ref := r.Referer(); ref != "" {
			if u, err := url.Parse(ref); err == nil && u.Host == r.Host && (u.Scheme == "http" || u.Scheme == "https") {
				return safeNext(u.RequestURI())
			}
		}
		return "/issues"
	}
	return r.URL.RequestURI()
}

// contentSecurityPolicy is the enforced CSP for every response. The app
// serves every byte itself — one stylesheet plus a data: favicon — so the
// policy can be near-default-deny. script-src is 'self' rather than 'none':
// JavaScript is allowed once its behavior is verifiable via the storybook
// (see docs/ja/decisions.md), but only from same-origin files under
// /static/ — inline <script> stays blocked.
//
// The one deliberate hole is style-src-attr 'unsafe-inline': label badges
// carry their DB-driven color in a style="--label-color: ..." attribute, and
// CSP offers no nonce/hash mechanism for style attribute values. The hole is
// narrow — <style> elements stay blocked under style-src 'self', and CSS
// url() loads can't exfiltrate because img-src allows no remote origin.
// Browsers too old for style-src-attr fall back to style-src for the
// attribute and simply render badges in the muted fallback color instead of
// breaking layout.
//
// prefetch-src is deliberately absent: Chromium does not implement that
// draft directive (it logs "Unrecognized Content-Security-Policy
// directive"), and same-origin document prefetches triggered by the
// Speculation-Rules header are not blocked by default-src 'none' —
// verified in real Chromium on the issue list.
//
// img-src is 'self' data: on purpose: goldmark renders user-posted
// ![i](https://...) as <img>, and remote images in user content are a
// tracking-pixel channel. data: is needed only for our own favicon.
//
// Deliberately absent: require-trusted-types-for (the app has no DOM
// script sinks to guard), upgrade-insecure-requests (the app is served over
// plain HTTP and the directive would rewrite every URL to https), report-to
// (no reporting endpoint exists), and HSTS (ignored over HTTP; this is a
// localhost app with no TLS).
//
// connect-src 'self' covers the fetch() calls partial-submit.js makes for
// comment posting; without it the request is blocked before reaching the
// network (fetch obeys connect-src, not script-src).
//
//declscope:private
const contentSecurityPolicy = "default-src 'none'; " +
	"script-src 'self'; " +
	"connect-src 'self'; " +
	"style-src 'self'; " +
	// style-src-elem 'unsafe-inline' allows inline <style> elements: layout.html
	// carries the @view-transition navigation:auto opt-in there because Chrome
	// may check the opt-in before the external stylesheet finishes loading,
	// and Chrome also materializes a transition's capture styles as <style>
	// at runtime. Attribute styles stay governed by style-src-attr below.
	"style-src-elem 'self' 'unsafe-inline'; " +
	"style-src-attr 'unsafe-inline'; " +
	"img-src 'self' data:; " +
	"object-src 'none'; " +
	"base-uri 'none'; " +
	"form-action 'self'; " +
	"frame-ancestors 'none'"

// permissionsPolicy denies powerful features the app never uses; CSP has no
// directive covering them.
//
//declscope:private
const permissionsPolicy = "accelerometer=(), camera=(), geolocation=(), " +
	"gyroscope=(), magnetometer=(), microphone=(), payment=(), usb=()"

// ApplySecurityHeaders writes the application's defense-in-depth response
// headers. Vary is left to the caller: the standard net/http middleware adds
// it, while Laravel fallback responses already receive it from the legacy
// handler itself.
func ApplySecurityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", contentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin-allow-popups")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", permissionsPolicy)
}

// securityHeaders adds defense-in-depth response headers. Vary mirrors the
// request headers CrossOriginProtection inspects so shared caches cannot
// serve a response keyed on another request's fetch metadata.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		ApplySecurityHeaders(h)
		h.Add("Vary", "Sec-Fetch-Site")
		h.Add("Vary", "Origin")
		// First-visit locale resolution reads Accept-Language, so shared caches
		// must not serve a ja-negotiated page to an en client (or vice versa).
		h.Add("Vary", "Accept-Language")
		next.ServeHTTP(w, r)
	})
}

// handler bundles the dependencies shared by all route handlers.
type handler struct {
	workspaces     WorkspaceRegistry
	auth           AuthStore
	resources      ResourceLocator
	categories     DiscussionCategoryStore
	pullRequest    PullRequestStore
	workspaceStore WorkspaceStoreFactory
	r              *renderer
	hub            *events.Hub
	repo           *gitrepo.Repo
	clock          func() time.Time
}

// dict builds a map from alternating key/value pairs so templates can pass
// several values into one {{template}} call (the detail pages use it to
// hand page-level state into fragment defines).
func dict(pairs ...any) map[string]any {
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i+1 < len(pairs); i += 2 {
		key, _ := pairs[i].(string)
		m[key] = pairs[i+1]
	}
	return m
}

// wantsPartial reports whether the client asked for an HTML fragment
// response: partial-submit.js sets X-Partial on its fetch. Everything else
// gets the classic full-page PRG behavior.
func wantsPartial(r *http.Request) bool {
	return r.Header.Get("X-Partial") == "1"
}

// fmtTime renders a timestamp in a compact human-readable form.
func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("Jan 2, 2006 15:04")
}

// authorName renders a post's author; a nil author is an anonymous post.
func authorName(u *store.User) string {
	if u == nil {
		return "anonymous"
	}
	return u.Name
}

// renderError renders the styled error page carrying the request's user so
// the header keeps the logged-in state.
func (h *handler) renderError(w http.ResponseWriter, r *http.Request, status int, heading, message string) {
	h.r.renderErrorFor(w, status, heading, message, userFromContext(r.Context()), localeFromContext(r.Context()))
}

// notFound serves the styled 404 page. It is registered as a route handler for
// the catch-all patterns, so it keeps the http.HandlerFunc signature; the
// request itself is only used to resolve the current user.
func (h *handler) notFound(w http.ResponseWriter, r *http.Request) {
	msg := msgFor(r)
	h.renderError(w, r, http.StatusNotFound, msg.ErrNotFoundH, msg.ErrNotFoundM)
}

// internalError logs the underlying error but renders a generic page so no
// internals leak to the client.
func (h *handler) internalError(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("web: %s %s: %v", r.Method, r.URL.Path, err)
	msg := msgFor(r)
	h.renderError(w, r, http.StatusInternalServerError, msg.ErrInternalH, msg.ErrInternalM)
}

// formVersion reads the hidden optimistic-concurrency token. Empty means
// an unconditional update, matching the API's absent If-Match; malformed
// values are treated as absent because they can only come from a crafted
// form post, while normal browsers submit the server-rendered value.
func formVersion(r *http.Request) int64 {
	v, _ := strconv.ParseInt(r.PostFormValue("version"), 10, 64)
	if v < 1 {
		return 0
	}
	return v
}

func (h *handler) versionConflict(w http.ResponseWriter, r *http.Request) {
	msg := msgFor(r)
	h.renderError(w, r, http.StatusConflict, msg.ErrVersionConflictH, msg.ErrVersionConflictM)
}

// parseForm installs a body size cap and parses the submitted form. On
// failure it writes the error response itself and reports false.
func (h *handler) parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	// ParseForm marks r.Form parsed without reading a multipart body, so a
	// later PostFormValue would never trigger ParseMultipartForm and every
	// field would read "". Dispatch on the media type instead.
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	var err error
	if mediaType == "multipart/form-data" {
		err = r.ParseMultipartForm(maxFormBytes)
	} else {
		err = r.ParseForm()
	}
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			msg := msgFor(r)
			h.renderError(w, r, http.StatusRequestEntityTooLarge, msg.ErrFormTooLargeH, msg.ErrFormTooLargeM)
			return false
		}
		h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH, msgFor(r).ErrFormReadM)
		return false
	}
	return true
}

// redirectSeeOther completes a successful classic form POST. When the form
// carried the client-generated draft key, echo it in a short-lived cookie so
// markdown-editor.js can delete exactly that local draft after the PRG
// redirect; validation failures render in place and therefore never set it.
func redirectSeeOther(w http.ResponseWriter, r *http.Request, target string) {
	if key := r.PostFormValue("draft_key"); key != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     "zatudan_draft_posted",
			Value:    url.QueryEscape(key),
			Path:     "/",
			MaxAge:   30,
			SameSite: http.SameSiteLaxMode,
		})
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

// writeMarkdown serves an exported markdown document. The copy-as-markdown
// button fetches these endpoints, so Content-Disposition stays inline — the
// body is clipboard input, not a download.
func writeMarkdown(w http.ResponseWriter, filename, doc string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	io.WriteString(w, doc)
}

// parseID extracts the {id} path value. Non-numeric or non-positive IDs are
// reported as "not found" by the caller.
func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, false
	}
	return id, true
}

// home redirects the bare root to the default workspace's issue list.
// Defined in workspaces.go with the other workspace helpers.

// parseSubID extracts a secondary id path value ({cid}, {tid}); like
// parseID, malformed values report false for a 404.
func parseSubID(r *http.Request, name string) (int64, bool) {
	v, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || v < 1 {
		return 0, false
	}
	return v, true
}

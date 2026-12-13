// Package web implements the HTTP layer of the issue tracker: a classic
// multi-page application rendered server-side with html/template and no
// JavaScript. All state changes happen through HTML forms following the
// POST → Redirect → GET (PRG) pattern.
package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"mime"
	"net/http"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

//go:embed static
var staticFS embed.FS

type staticAsset struct {
	body        []byte
	gzipBody    []byte
	etag        string
	gzipETag    string
	contentType string
}

var staticAssets sync.Map

var staticManifest struct {
	once    sync.Once
	version string
	jsNames []string
	imports map[string][]string
}

// loadStaticManifest hashes every embedded asset into one deployment
// version. Entrypoint URLs use that version in a query string; keeping the
// file path stable preserves the storybook's live /static/ overlay, while
// changing any asset still busts the browser cache for the whole module
// graph.
func loadStaticManifest() {
	entries, err := staticFS.ReadDir("static")
	if err != nil {
		panic(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	h := sha256.New()
	jsNames := make([]string, 0, len(names))
	bodies := make(map[string][]byte, len(names))
	for _, name := range names {
		body, err := staticFS.ReadFile("static/" + name)
		if err != nil {
			panic(err)
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write(body)
		h.Write([]byte{0})
		if path.Ext(name) == ".js" {
			jsNames = append(jsNames, name)
			bodies[name] = body
		}
	}
	imports := make(map[string][]string, len(jsNames))
	for _, name := range jsNames {
		seen := map[string]bool{}
		for _, line := range slices.Collect(bytes.SplitSeq(bodies[name], []byte("\n"))) {
			line = bytes.TrimSpace(line)
			if !bytes.HasPrefix(line, []byte("import ")) && !bytes.HasPrefix(line, []byte("export ")) {
				continue
			}
			for _, dep := range jsNames {
				if name == dep || seen[dep] {
					continue
				}
				if bytes.Contains(line, []byte(`"./`+dep+`"`)) || bytes.Contains(line, []byte(`'./`+dep+`'`)) {
					seen[dep] = true
					imports[name] = append(imports[name], dep)
				}
			}
		}
	}
	sum := h.Sum(nil)
	staticManifest.version = hex.EncodeToString(sum[:8])
	staticManifest.jsNames = jsNames
	staticManifest.imports = imports
}

// modulePreloads returns the direct and transitive relative imports of an
// entry module in deterministic dependency-first order. The static directory
// is flat, so matching embedded "./name.js" specifiers is enough for the
// module graph this app serves.
//
//declscope:shared
func modulePreloads(entry string) []string {
	staticBuildVersion()
	seen := map[string]bool{}
	var out []string
	var visit func(string)
	visit = func(name string) {
		for _, dep := range staticManifest.imports[name] {
			if seen[dep] {
				continue
			}
			seen[dep] = true
			visit(dep)
			out = append(out, dep)
		}
	}
	visit(entry)
	return out
}

func staticBuildVersion() string {
	staticManifest.once.Do(loadStaticManifest)
	return staticManifest.version
}

//declscope:shared
func staticURL(name string) string {
	return "/static/" + name + "?v=" + staticBuildVersion()
}

func versionedStaticBody(name string, body []byte) []byte {
	if path.Ext(name) != ".js" {
		return body
	}
	staticBuildVersion()
	out := append([]byte(nil), body...)
	for _, dep := range staticManifest.jsNames {
		for _, quote := range []string{`"`, `'`} {
			plain := quote + "./" + dep + quote
			versioned := quote + "./" + dep + "?v=" + staticManifest.version + quote
			out = bytes.ReplaceAll(out, []byte(plain), []byte(versioned))
		}
	}
	return out
}

// loadStaticAsset reads and pre-compresses an embedded static file once.
// The embedded files change only across deploys, so their hashes are stable
// strong ETags for the process lifetime. Versioned module entrypoints get
// version-pinned imports; unversioned fallback URLs keep the raw source so
// an old cached fallback graph cannot start requesting rejected stale
// versions after a deploy.
func loadStaticAsset(name string, versioned bool) (*staticAsset, error) {
	cacheKey := name
	if versioned {
		cacheKey += "\x00versioned"
	}
	if cached, ok := staticAssets.Load(cacheKey); ok {
		return cached.(*staticAsset), nil
	}
	body, err := staticFS.ReadFile("static/" + name)
	if err != nil {
		return nil, err
	}
	if versioned {
		body = versionedStaticBody(name, body)
	}
	sum := sha256.Sum256(body)
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	if _, err := zw.Write(body); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	gzipSum := sha256.Sum256(compressed.Bytes())
	asset := &staticAsset{
		body:        body,
		gzipBody:    compressed.Bytes(),
		etag:        `"` + hex.EncodeToString(sum[:16]) + `"`,
		gzipETag:    `"` + hex.EncodeToString(gzipSum[:16]) + `"`,
		contentType: mime.TypeByExtension(path.Ext(name)),
	}
	staticAssets.Store(cacheKey, asset)
	return asset, nil
}

func acceptsGzip(header string) bool {
	for part := range strings.SplitSeq(header, ",") {
		name, params, _ := strings.Cut(part, ";")
		if !strings.EqualFold(strings.TrimSpace(name), "gzip") {
			continue
		}
		q := 1.0
		for param := range strings.SplitSeq(params, ";") {
			k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.EqualFold(k, "q") {
				parsed, err := strconv.ParseFloat(v, 64)
				if err != nil {
					q = 0
				} else {
					q = parsed
				}
			}
		}
		if q > 0 {
			return true
		}
	}
	return false
}

func ifNoneMatch(header, etag string) bool {
	for part := range strings.SplitSeq(header, ",") {
		candidate := strings.TrimSpace(part)
		candidate = strings.TrimPrefix(candidate, "W/")
		if candidate == "*" || candidate == etag {
			return true
		}
	}
	return false
}

// Store is the persistence contract the web layer depends on. It matches the
// methods of *store.Store, which satisfies this interface automatically.
// Tests provide an in-memory implementation instead.
type Store interface {
	ListIssues(ctx context.Context, wsID int64, f store.ListFilter) ([]*store.Issue, int, error)
	GetIssue(ctx context.Context, id int64) (*store.Issue, error)
	GetIssueInWorkspace(ctx context.Context, wsID, id int64) (*store.Issue, error)
	CreateIssue(ctx context.Context, wsID int64, in store.IssueInput, authorID int64) (int64, error)
	UpdateIssue(ctx context.Context, id int64, in store.IssueInput) error
	PatchIssueInWorkspace(ctx context.Context, wsID, id int64, patch store.IssuePatch) error
	SetIssueStatus(ctx context.Context, id int64, status string) error
	DeleteIssue(ctx context.Context, id int64) error
	ListComments(ctx context.Context, issueID int64) ([]*store.Comment, error)
	GetComment(ctx context.Context, issueID, commentID int64) (*store.Comment, error)
	CreateComment(ctx context.Context, issueID int64, body string, authorID int64) (int64, error)
	UpdateComment(ctx context.Context, issueID, commentID int64, body string) error
	UpdateCommentVersion(ctx context.Context, issueID, commentID int64, body string, expectedVersion int64) error
	DeleteComment(ctx context.Context, issueID, commentID int64) error
	SetCommentHidden(ctx context.Context, issueID, commentID int64, reason string) error
	ListLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	ListArchivedLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	LabelByName(ctx context.Context, wsID int64, kind, name string) (*store.Label, error)
	CreateLabel(ctx context.Context, wsID int64, kind string, in store.LabelInput) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
	ListDiscussions(ctx context.Context, wsID int64, f store.DiscussionListFilter) ([]*store.Discussion, int, error)
	GetDiscussion(ctx context.Context, id int64) (*store.Discussion, error)
	CreateDiscussion(ctx context.Context, wsID int64, in store.DiscussionInput, authorID int64) (int64, error)
	UpdateDiscussion(ctx context.Context, id int64, in store.DiscussionInput) error
	DeleteDiscussion(ctx context.Context, id int64) error
	ListDiscussionThreads(ctx context.Context, discussionID int64) ([]*store.DiscussionThread, error)
	CreateDiscussionThread(ctx context.Context, discussionID int64, body string, authorID int64) (int64, error)
	CreateDiscussionComment(ctx context.Context, discussionID, threadID int64, body string, authorID int64) (int64, error)
	SetThreadAnswer(ctx context.Context, discussionID, threadID int64, answer bool) error
	UpdateDiscussionThread(ctx context.Context, discussionID, threadID int64, body string) error
	UpdateDiscussionThreadVersion(ctx context.Context, discussionID, threadID int64, body string, expectedVersion int64) error
	DeleteDiscussionThread(ctx context.Context, discussionID, threadID int64) error
	SetDiscussionThreadHidden(ctx context.Context, discussionID, threadID int64, reason string) error
	UpdateDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64, body string) error
	UpdateDiscussionCommentVersion(ctx context.Context, discussionID, threadID, commentID int64, body string, expectedVersion int64) error
	DeleteDiscussionComment(ctx context.Context, discussionID, threadID, commentID int64) error
	SetDiscussionCommentHidden(ctx context.Context, discussionID, threadID, commentID int64, reason string) error
	ListDiscussionCategories(ctx context.Context) ([]*store.DiscussionCategory, error)
	ListWorkspaces(ctx context.Context) ([]*store.Workspace, error)
	WorkspaceRefBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	WorkspaceBySlug(ctx context.Context, slug string) (*store.Workspace, error)
	WorkspaceByID(ctx context.Context, id int64) (*store.Workspace, error)
	CreateWorkspace(ctx context.Context, in store.WorkspaceInput) (int64, error)
	DeleteWorkspace(ctx context.Context, slug string) error
	CreateUser(ctx context.Context, name, passwordHash string) (int64, error)
	AuthenticateUser(ctx context.Context, name, password string) (*store.User, error)
	CreateSession(ctx context.Context, userID int64, ttl time.Duration) (string, error)
	SessionUser(ctx context.Context, token string, ttl time.Duration) (*store.User, error)
	DeleteSession(ctx context.Context, token string) error
	APITokenUser(ctx context.Context, token string) (*store.User, error)
	// Pull requests (docs/sketch/ja/pull-requests.md) — workspace-independent;
	// used only when the repo was resolved at startup.
	ListPullRequests(ctx context.Context, f store.PRListFilter) ([]*store.PullRequest, int, error)
	GetPullRequest(ctx context.Context, id int64) (*store.PullRequest, error)
	CreatePullRequest(ctx context.Context, in store.PRInput, authorID int64, pin func(prID int64) error) (int64, error)
	UpdatePullRequest(ctx context.Context, id int64, in store.PRInput) error
	DeletePullRequest(ctx context.Context, id int64) error
	ClosePullRequest(ctx context.Context, id int64, headSHA, mergeBaseSHA string) error
	ReopenPullRequest(ctx context.Context, id int64) error
	MarkMerged(ctx context.Context, id int64, info store.PRMergeInfo) error
	ReserveMerge(ctx context.Context, id int64) (int64, error)
	ReleaseMerge(ctx context.Context, id int64, token int64) error
	MarkMergedWithReservation(ctx context.Context, id int64, info store.PRMergeInfo, token int64) error
	ListPRComments(ctx context.Context, prID int64) ([]*store.PRComment, error)
	GetPRComment(ctx context.Context, prID, commentID int64) (*store.PRComment, error)
	CreatePRComment(ctx context.Context, prID int64, in store.PRCommentInput, authorID int64) (int64, error)
	UpdatePRComment(ctx context.Context, prID, commentID int64, body string) error
	UpdatePRCommentVersion(ctx context.Context, prID, commentID int64, body string, expectedVersion int64) error
	DeletePRComment(ctx context.Context, prID, commentID int64) error
	SetPRCommentHidden(ctx context.Context, prID, commentID int64, reason string) error
}

// Option configures New.
type Option func(*config)

type config struct {
	apiToken   string
	apiEnabled bool
	hub        *events.Hub
	repo       *gitrepo.Repo
	clock      func() time.Time
}

// WithAPIToken mounts the JSON API (docs/sketch/ja/cli-and-web-api.md)
// under /api/v1 guarded by the given shared Bearer token. A non-empty
// token also enables the API; per-user api_tokens credentials work
// alongside it. An empty token alone keeps /api/v1 unmounted — the API is
// fail-closed: no usable credential, no endpoint.
func WithAPIToken(token string) Option {
	return func(c *config) {
		c.apiToken = token
		if token != "" {
			c.apiEnabled = true
		}
	}
}

// WithAPIEnabled mounts /api/v1 even without a shared token, for the case
// where per-user api_tokens rows are the only credential. Callers decide
// this once at startup (e.g. store.HasAPITokens); a token issued later
// while the server runs does not remount the API.
func WithAPIEnabled(on bool) Option {
	return func(c *config) { c.apiEnabled = on }
}

// WithHub supplies the change hub the /{issues,discussions}/{id}/events
// SSE endpoints broadcast from. It must be the same hub the store's
// change watcher publishes to — main wires both sides via
// (*store.Store).WatchChanges(ctx, watermark, hub.Publish). Callers that skip the
// option (tests, the storybook) get a private quiet hub: the endpoints
// exist but never emit.
func WithHub(hub *events.Hub) Option {
	return func(c *config) { c.hub = hub }
}

// withClock overrides the wall clock used for response-only entities.
// Tests and storybook replays use it to keep rendered fragments deterministic.
//
//declscope:shared
func withClock(clock func() time.Time) Option {
	return func(c *config) { c.clock = clock }
}

// WithRepo enables the pull-requests feature (docs/sketch/ja/pull-requests.md):
// a nil repo mounts no /pulls routes and hides the nav link — the feature
// simply does not exist without a repository.
func WithRepo(repo *gitrepo.Repo) Option {
	return func(c *config) { c.repo = repo }
}

// New returns the root http.Handler for the application.
func New(st Store, opts ...Option) http.Handler {
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.hub == nil {
		cfg.hub = events.NewHub()
	}
	if cfg.clock == nil {
		cfg.clock = time.Now
	}
	h := &handler{store: st, r: newRendererWithPulls(cfg.repo != nil), hub: cfg.hub, repo: cfg.repo, clock: cfg.clock}

	mux := http.NewServeMux()
	h.registerAuthRoutes(mux)
	h.registerPreviewRoutes(mux)
	h.registerWorkspaceRoutes(mux)
	h.registerIssueRoutes(mux)
	h.registerCommentRoutes(mux)
	h.registerLabelRoutes(mux)
	h.registerDiscussionRoutes(mux)
	h.registerEventRoutes(mux)
	if h.repo != nil {
		h.registerPullRoutes(mux)
	}
	// Canonical resource URLs live under /w/{slug}; the workspace-less
	// /issues and /discussions paths stay as redirects at the bottom.
	if cfg.apiEnabled {
		// Method-scoped subtree patterns: a method-less "/api/v1/" would
		// conflict with the catch-all "GET /" (more general path, fewer
		// methods). Other verbs (PUT, OPTIONS, ...) keep the mux's 405.
		apiHandler := api.New(st, cfg.apiToken, cfg.repo)
		for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
			mux.Handle(method+" /api/v1/", apiHandler)
		}
	}
	// Static files: explicit per-file routes — a bare "GET /static/" file
	// server would expose a directory listing and unstyled plaintext 404s.
	// Rendered pages reference them with ?v=<content hash> and those URLs
	// are immutable. Unversioned URLs remain as compatibility fallbacks
	// with the older one-hour cache lifetime.
	staticMux := http.NewServeMux()
	staticPaths := map[string]bool{}
	serveStatic := func(name, contentType string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			version := r.URL.Query().Get("v")
			if version != "" && version != staticBuildVersion() {
				http.NotFound(w, r)
				return
			}
			versioned := version == staticBuildVersion()
			asset, err := loadStaticAsset(name, versioned)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			body := asset.body
			etag := asset.etag
			useGzip := acceptsGzip(r.Header.Get("Accept-Encoding"))
			if useGzip {
				body = asset.gzipBody
				etag = asset.gzipETag
			}
			cacheControl := "public, max-age=3600"
			if versioned {
				cacheControl = "public, max-age=31536000, immutable"
			}
			h := w.Header()
			h.Set("Cache-Control", cacheControl)
			h.Set("ETag", etag)
			h.Add("Vary", "Accept-Encoding")
			ct := contentType
			if ct == "" {
				ct = asset.contentType
			}
			if ct != "" {
				h.Set("Content-Type", ct)
			}
			if ifNoneMatch(r.Header.Get("If-None-Match"), etag) {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if useGzip {
				h.Set("Content-Encoding", "gzip")
			}
			http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(body))
		}
	}
	registerStatic := func(route, name string, contentTypes ...string) {
		contentType := ""
		if len(contentTypes) > 0 {
			contentType = contentTypes[0]
		}
		staticPaths[route] = true
		staticMux.HandleFunc("GET "+route, serveStatic(name, contentType))
	}
	registerStatic("/static/app.css", "app.css")
	registerStatic("/static/i18n.js", "i18n.js")
	// External speculation rules for the issue list (Speculation-Rules
	// response header). The spec requires this exact media type; .json's
	// application/json default would make the browser ignore the file.
	registerStatic("/static/speculation-rules.json", "speculation-rules.json", "application/speculationrules+json")
	// Search-term highlighting on the list page (CSS Custom Highlight API).
	registerStatic("/static/search-highlight.js", "search-highlight.js")
	// Comment permalink copy buttons on the detail page.
	registerStatic("/static/copy-permalink.js", "copy-permalink.js")
	// "Copy as markdown" action on the article rows (imported by
	// page-detail.js).
	registerStatic("/static/copy-markdown.js", "copy-markdown.js")
	// Shared clipboard write + tip feedback used by the copy-* modules
	// (imported, not loaded as a script tag).
	registerStatic("/static/clipboard.js", "clipboard.js")
	// Ctrl/Cmd+Enter form submission from textareas.
	registerStatic("/static/enter-submit.js", "enter-submit.js")
	// Direction-tagging for cross-document view transitions between
	// paginated list pages.
	registerStatic("/static/pagination-transition.js", "pagination-transition.js")
	registerStatic("/static/nav-menu.js", "nav-menu.js")
	// aria-invalid ↔ :user-invalid sync + polite error announcements on
	// pages with forms (detail comment form, issue create/edit form).
	registerStatic("/static/form-errors.js", "form-errors.js")
	// Shared polite live region used by the form-error and partial-submit
	// modules (imported, not loaded as a script tag).
	registerStatic("/static/announcer.js", "announcer.js")
	// Comment forms' partial-update submission (fetch → fragment → DOM
	// swap) on the issue/discussion detail pages.
	registerStatic("/static/partial-submit.js", "partial-submit.js")
	// Visual toast notifications shown on partial-post success (imported
	// by partial-submit.js, not loaded as a script tag).
	registerStatic("/static/toast.js", "toast.js")
	// Disable comment submit buttons while the textarea is empty (module;
	// also imported by partial-submit.js to re-sync after a partial post).
	registerStatic("/static/comment-submit-disabled.js", "comment-submit-disabled.js")
	// beforeunload guard against losing unsaved form input.
	registerStatic("/static/leave-guard.js", "leave-guard.js")
	registerStatic("/static/markdown-editor.js", "markdown-editor.js")
	// Shared element-lifecycle registry (attach/detach on DOM mutations) —
	// a module, fetched only as an import dependency.
	registerStatic("/static/dom-hooks.js", "dom-hooks.js")
	// Fragment parsing + scoped-transition helpers shared by
	// partial-submit.js and live-updates.js (imported, not a script tag).
	registerStatic("/static/fragments.js", "fragments.js")
	// EventSource client that refetches fragments on pushed change hints
	// (imported by page-detail.js).
	registerStatic("/static/live-updates.js", "live-updates.js")
	// Per-page-type module entries: the single <script type="module"> tag
	// on the detail pages and the create/edit form pages.
	registerStatic("/static/page-detail.js", "page-detail.js")
	registerStatic("/static/page-form.js", "page-form.js")
	// Catch-alls: unknown GET/POST paths render the styled 404 page instead
	// of the mux's plaintext default. They are method-scoped on purpose — a
	// method-less "/" pattern would match PUT/DELETE too and swallow the
	// mux's automatic 405 Method Not Allowed.
	mux.HandleFunc("GET /locale", setLocale)
	mux.HandleFunc("GET /", h.notFound)
	mux.HandleFunc("POST /", h.notFound)

	// Static files bypass withUser: embedded public assets must not pay a
	// session lookup for every stylesheet/module. Dynamic requests still run
	// under withUser, then the stdlib CrossOriginProtection middleware
	// rejects cross-site state-changing browser requests (CSRF) via
	// Sec-Fetch-Site / Origin headers. withLocale sits outside them so the
	// ?lang= switcher redirect needs neither a session nor CSRF checks (it's
	// a plain GET).
	authedMux := withUser(h, mux)
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if staticPaths[r.URL.Path] {
			staticMux.ServeHTTP(w, r)
			return
		}
		authedMux.ServeHTTP(renderPathWriter{ResponseWriter: w, req: r}, r)
	})
	return securityHeaders(withLocale(http.NewCrossOriginProtection().Handler(root)))
}

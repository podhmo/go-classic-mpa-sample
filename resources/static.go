package resources

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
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
		for _, line := range bytes.Split(bodies[name], []byte("\n")) {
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
func ModulePreloads(entry string) []string {
	StaticBuildVersion()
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

func StaticBuildVersion() string {
	staticManifest.once.Do(loadStaticManifest)
	return staticManifest.version
}

func StaticURL(name string) string {
	return "/static/" + name + "?v=" + StaticBuildVersion()
}

func versionedStaticBody(name string, body []byte) []byte {
	if path.Ext(name) != ".js" {
		return body
	}
	StaticBuildVersion()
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

func serveStatic(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		version := r.URL.Query().Get("v")
		if version != "" && version != StaticBuildVersion() {
			http.NotFound(w, r)
			return
		}
		versioned := version == StaticBuildVersion()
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

var staticRoutes = map[string]bool{}
var staticRouteList []string
var staticMux = http.NewServeMux()

func registerStatic(route, name string, contentTypes ...string) {
	contentType := ""
	if len(contentTypes) > 0 {
		contentType = contentTypes[0]
	}
	staticRoutes[route] = true
	staticRouteList = append(staticRouteList, route)
	staticMux.HandleFunc("GET "+route, serveStatic(name, contentType))
}

func init() {
	// Explicit per-file routes — a bare "GET /static/" file server would
	// expose a directory listing and unstyled plaintext 404s. Rendered pages
	// reference them with ?v=<content hash> and those URLs are immutable.
	// Unversioned URLs remain as compatibility fallbacks with the older
	// one-hour cache lifetime.
	registerStatic("/static/app.css", "app.css")
	registerStatic("/static/i18n.js", "i18n.js")
	// External speculation rules for the issue list (Speculation-Rules
	// response header). The spec requires this exact media type; .json's
	// application/json default would make the browser ignore the file.
	registerStatic("/static/speculation-rules.json", "speculation-rules.json", "application/speculationrules+json")
	registerStatic("/static/search-highlight.js", "search-highlight.js")
	registerStatic("/static/copy-permalink.js", "copy-permalink.js")
	registerStatic("/static/copy-markdown.js", "copy-markdown.js")
	registerStatic("/static/clipboard.js", "clipboard.js")
	registerStatic("/static/enter-submit.js", "enter-submit.js")
	registerStatic("/static/pagination-transition.js", "pagination-transition.js")
	registerStatic("/static/nav-menu.js", "nav-menu.js")
	registerStatic("/static/form-errors.js", "form-errors.js")
	registerStatic("/static/announcer.js", "announcer.js")
	registerStatic("/static/partial-submit.js", "partial-submit.js")
	registerStatic("/static/toast.js", "toast.js")
	registerStatic("/static/comment-submit-disabled.js", "comment-submit-disabled.js")
	registerStatic("/static/leave-guard.js", "leave-guard.js")
	registerStatic("/static/markdown-editor.js", "markdown-editor.js")
	registerStatic("/static/dom-hooks.js", "dom-hooks.js")
	registerStatic("/static/fragments.js", "fragments.js")
	registerStatic("/static/live-updates.js", "live-updates.js")
	registerStatic("/static/live-workspaces.js", "live-workspaces.js")
	registerStatic("/static/live-list.js", "live-list.js")
	registerStatic("/static/live-issues.js", "live-issues.js")
	registerStatic("/static/live-discussions.js", "live-discussions.js")
	registerStatic("/static/page-detail.js", "page-detail.js")
	registerStatic("/static/page-form.js", "page-form.js")
}

// IsStaticPath reports whether path is an exact public asset route.
func IsStaticPath(path string) bool { return staticRoutes[path] }

// StaticPaths returns the exact public asset routes in registration order.
func StaticPaths() []string { return append([]string(nil), staticRouteList...) }

// StaticHandler serves the embedded public asset routes.
func StaticHandler() http.Handler { return staticMux }

type buildAsset struct {
	body        []byte
	gzipBody    []byte
	etag        string
	gzipETag    string
	contentType string
	modTime     time.Time
	size        int64
	useGzip     bool
}

type buildAssetRoot struct {
	path string
	mu   sync.Mutex
	root *os.Root
}

func (r *buildAssetRoot) get() (*os.Root, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.root != nil {
		return r.root, nil
	}
	root, err := os.OpenRoot(r.path)
	if err != nil {
		return nil, err
	}
	r.root = root
	return root, nil
}

var buildAssets sync.Map

func buildFileName(name string) (string, bool) {
	if name == "" || strings.ContainsRune(name, 0) {
		return "", false
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == ".." {
			return "", false
		}
	}
	cleaned := path.Clean("/" + name)
	if cleaned == "/" {
		return "", false
	}
	return filepath.FromSlash(strings.TrimPrefix(cleaned, "/")), true
}

// loadBuildAsset caches by file metadata because the experimental build is
// disk-backed even though its hashed asset filenames are immutable. A local
// rebuild can therefore replace files without restarting the dev process.
func loadBuildAsset(root *buildAssetRoot, name string) (*buildAsset, error) {
	filename, ok := buildFileName(name)
	if !ok {
		return nil, os.ErrNotExist
	}
	filesystem, err := root.get()
	if err != nil {
		return nil, err
	}
	info, err := filesystem.Stat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, os.ErrNotExist
	}
	cacheKey := root.path + "\x00" + filename
	if cached, ok := buildAssets.Load(cacheKey); ok {
		asset := cached.(*buildAsset)
		if asset.modTime.Equal(info.ModTime()) && asset.size == info.Size() {
			return asset, nil
		}
	}
	body, err := filesystem.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(body)
	var compressed bytes.Buffer
	zw, err := gzip.NewWriterLevel(&compressed, gzip.BestCompression)
	if err != nil {
		return nil, err
	}
	if _, err := zw.Write(body); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	gzipSum := sha256.Sum256(compressed.Bytes())
	contentType := mime.TypeByExtension(path.Ext(name))
	if contentType == "" {
		contentType = http.DetectContentType(body)
	}
	asset := &buildAsset{
		body:        body,
		gzipBody:    compressed.Bytes(),
		useGzip:     compressed.Len() < len(body),
		etag:        `"` + hex.EncodeToString(sum[:16]) + `"`,
		gzipETag:    `"` + hex.EncodeToString(gzipSum[:16]) + `"`,
		contentType: contentType,
		modTime:     info.ModTime(),
		size:        info.Size(),
	}
	buildAssets.Store(cacheKey, asset)
	return asset, nil
}

func serveBuildAsset(root *buildAssetRoot, name string, immutable bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		asset, err := loadBuildAsset(root, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		body := asset.body
		etag := asset.etag
		useGzip := asset.useGzip && acceptsGzip(r.Header.Get("Accept-Encoding"))
		if useGzip {
			body = asset.gzipBody
			etag = asset.gzipETag
		}
		h := w.Header()
		if immutable {
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		h.Set("ETag", etag)
		h.Add("Vary", "Accept-Encoding")
		if asset.contentType != "" {
			h.Set("Content-Type", asset.contentType)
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

// BuildHandler serves the experimental Vite production build. Unlike the
// embedded classic assets these files are deployment artifacts on disk; the
// prototype uses them only when ZATUDAN_FRONTEND=inertia is enabled.
func BuildHandler() http.Handler {
	return buildHandler("public/build")
}

func buildHandler(rootPath string) http.Handler {
	root := &buildAssetRoot{path: rootPath}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/build/")
		if name == r.URL.Path {
			http.NotFound(w, r)
			return
		}
		immutable := strings.HasPrefix(r.URL.Path, "/build/assets/")
		serveBuildAsset(root, name, immutable).ServeHTTP(w, r)
	})
}

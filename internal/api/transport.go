//declscope:shared

package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

const (
	// maxBodyBytes caps JSON request bodies, matching the HTML form limit.
	//declscope:private
	maxBodyBytes = 1 << 20 // 1 MiB
	// defaultPerPage matches the HTML list's fixed page size.
	defaultPerPage = 20
	maxPerPage     = 100
)

// routeTable is one feature's path-to-methods registration. Feature files
// own their tables; New only assembles them.
type routeTable map[string]map[string]http.HandlerFunc

func addRouteTable(mux *http.ServeMux, table routeTable) {
	for path, methods := range table {
		mux.HandleFunc(path, methodDispatch(methods))
	}
}

// methodDispatch runs the handler registered for r.Method, or answers 405
// with an Allow header when the path exists but not the method.
//
//declscope:private
func methodDispatch(methods map[string]http.HandlerFunc) http.HandlerFunc {
	var names []string
	for m := range methods {
		names = append(names, m)
	}
	// HEAD is accepted wherever GET is (mapped below) — list it like the
	// std mux does so the Allow header tells the truth.
	if _, ok := methods[http.MethodGet]; ok {
		names = append(names, http.MethodHead)
	}
	slices.Sort(names)
	allow := strings.Join(names, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		// HEAD rides on GET, like the std mux's method-scoped patterns;
		// the server strips the body on the way out.
		m := r.Method
		if m == http.MethodHead {
			m = http.MethodGet
		}
		if fn, ok := methods[m]; ok {
			fn(w, r)
			return
		}
		w.Header().Set("Allow", allow)
		writeError(w, http.StatusMethodNotAllowed, "Method not allowed.", nil)
	}
}

// bearerAuth rejects requests whose Authorization header is not
// "Bearer <token>". The shared env token is compared in constant time and
// authenticates as anonymous (actor id 0); anything else is looked up in
// api_tokens, where the row's user becomes the request's actor. The header
// check is case-insensitive per RFC 9110 field-name and auth-scheme rules.
func bearerAuth(envToken string, st Store, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || got == "" {
			writeError(w, http.StatusUnauthorized, "Unauthorized.", nil)
			return
		}
		var actorID int64
		if envToken != "" && subtle.ConstantTimeCompare([]byte(got), []byte(envToken)) == 1 {
			actorID = 0 // shared token: no user identity, writes stay anonymous
		} else {
			u, err := st.APITokenUser(r.Context(), got)
			if err != nil {
				if errors.Is(err, store.ErrNotFound) {
					writeError(w, http.StatusUnauthorized, "Unauthorized.", nil)
				} else {
					writeError(w, http.StatusInternalServerError, "Internal server error.", nil)
				}
				return
			}
			actorID = u.ID
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), actorKey{}, actorID)))
	})
}

// actorKey is the context key under which bearerAuth stores the resolved
// user id (0 = anonymous).
//
//declscope:private
type actorKey struct{}

// actorID returns the authenticated user id for the request, or 0 when the
// request used the shared env token (anonymous writes).
func actorID(r *http.Request) int64 {
	id, _ := r.Context().Value(actorKey{}).(int64)
	return id
}

type handler struct {
	store Store
	repo  *gitrepo.Repo // nil → /api/v1/pulls* unmounted
}

// writeJSON answers with a JSON body. All API responses use the same
// envelope style: resources under their plural name, errors under "error".
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// writeMarkdown answers a text/markdown document — the thread export from
// internal/export, the API's one non-JSON representation. Errors keep the
// JSON envelope; only 200s carry markdown.
func writeMarkdown(w http.ResponseWriter, filename, doc string) {
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	io.WriteString(w, doc)
}

// writeError emits {"error":{"message":..., "fields":{...}}} where fields
// is only present for per-field validation failures.
func writeError(w http.ResponseWriter, status int, message string, fields map[string]string) {
	e := map[string]any{"message": message}
	if len(fields) > 0 {
		e["fields"] = fields
	}
	writeJSON(w, status, map[string]any{"error": e})
}

// deref reads an optional JSON string field as a plain string.
func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// decodeBody reads a JSON object body; oversized or malformed bodies are a
// 400.
func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.", nil)
		return false
	}
	// A valid first object must be the whole body — extra JSON or garbage
	// after it is rejected rather than silently dropped.
	if dec.More() {
		writeError(w, http.StatusBadRequest, "Invalid JSON body.", nil)
		return false
	}
	return true
}

// pathID parses a {id}-style path value; non-numeric or non-positive ids
// are a 404, matching the HTML handlers' treatment of parseID failures.
func (h *handler) pathID(w http.ResponseWriter, r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id < 1 {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return 0, false
	}
	return id, true
}

// parseIfMatch reads the optional update precondition. The API exposes
// versions as strong integer entity tags; absent or "*" means
// unconditional. Weak or malformed tags are rejected rather than silently
// downgraded to an unconditional write.
func parseIfMatch(w http.ResponseWriter, r *http.Request) (int64, bool) {
	h := strings.TrimSpace(r.Header.Get("If-Match"))
	if h == "" || h == "*" {
		return 0, true
	}
	if strings.Contains(h, ",") || strings.HasPrefix(h, "W/") || len(h) < 2 || h[0] != '"' || h[len(h)-1] != '"' {
		writeError(w, http.StatusBadRequest, "If-Match must be one strong version tag.", nil)
		return 0, false
	}
	v, err := strconv.ParseInt(h[1:len(h)-1], 10, 64)
	if err != nil || v < 1 {
		writeError(w, http.StatusBadRequest, "If-Match must be one strong version tag.", nil)
		return 0, false
	}
	return v, true
}

// queryInt reads a positive int query parameter with a default.
func queryInt(r *http.Request, name string, def int) int {
	if v, err := strconv.Atoi(r.URL.Query().Get(name)); err == nil && v > 0 {
		return v
	}
	return def
}

// queryPage reads a page number; absurd values fall back to page 1.
func queryPage(r *http.Request) int {
	if v, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && v > 0 && v <= store.MaxListPage {
		return v
	}
	return 1
}

// scoped resolves the {ws} path segment into its workspace (a JSON 404 on
// a miss) and calls fn with it.
func (h *handler) scoped(fn func(http.ResponseWriter, *http.Request, *store.Workspace)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ws, err := h.store.WorkspaceRefBySlug(r.Context(), r.PathValue("ws"))
		if err != nil {
			h.storeError(w, err)
			return
		}
		fn(w, r, ws)
	}
}

// requireScope replies 404 when the resource belongs to another
// workspace — the API's slug-mismatch contract (no redirect like HTML).
func (h *handler) requireScope(w http.ResponseWriter, ws *store.Workspace, realWSID int64) bool {
	if realWSID != ws.ID {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return false
	}
	return true
}

// hideReasonField is the shared 422 field map for an out-of-set reason
// — the allowed values ride along so CLI/API callers can self-correct.
func hideReasonField() map[string]string {
	return map[string]string{"reason": "Unknown hide reason. Valid values: " + strings.Join(store.HideReasons, ", ")}
}

// storeError maps store sentinel errors to HTTP statuses.
func (h *handler) storeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "Not found.", nil)
	case errors.Is(err, store.ErrVersionConflict):
		writeError(w, http.StatusPreconditionFailed, "Version conflict.", nil)
	case errors.Is(err, store.ErrDuplicateSlug):
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"slug": "This slug is already taken."})
	case errors.Is(err, store.ErrLastWorkspace):
		writeError(w, http.StatusUnprocessableEntity, "The last remaining workspace cannot be deleted.", nil)
	case errors.Is(err, store.ErrInvalidCategory):
		writeError(w, http.StatusUnprocessableEntity, "Unknown discussion category.", map[string]string{"category": "Unknown category."})
	case errors.Is(err, store.ErrInvalidThread):
		writeError(w, http.StatusUnprocessableEntity, "Replies can only be added to a thread of this discussion.", map[string]string{"thread_id": "Invalid reply target."})
	case errors.Is(err, store.ErrNotAnswerable):
		writeError(w, http.StatusUnprocessableEntity, "This thread cannot be marked as the answer.", nil)
	case errors.Is(err, store.ErrInvalidHideReason):
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", hideReasonField())
	default:
		writeError(w, http.StatusInternalServerError, "Internal server error.", nil)
	}
}

// fields converts store.FieldErrors into the wire map (nil-safe).
func fields(fe store.FieldErrors) map[string]string {
	if len(fe) == 0 {
		return nil
	}
	m := make(map[string]string, len(fe))
	for k, v := range fe {
		m[k] = v.Message
	}
	return m
}

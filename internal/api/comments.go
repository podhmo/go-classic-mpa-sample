// Comment moderation endpoints — PATCH/DELETE on the post itself plus
// hide/unhide action POSTs, for the three comment-like rows (issue
// comments, discussion threads, replies). Each handler resolves the
// (resource, id) chain and the workspace scope first, so an id that
// does not line up is the same 404 as any missing resource.
package api

import (
	"net/http"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// commentRoutes owns the moderation routes for all three comment-like
// resources: issue comments, discussion threads, and discussion replies.
//
//declscope:shared
func (h *handler) commentRoutes() routeTable {
	return routeTable{
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}":        {"PATCH": h.scoped(h.updateComment), "DELETE": h.scoped(h.deleteComment)},
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}/hide":   {"POST": h.scoped(h.hideComment)},
		"/api/v1/w/{ws}/issues/{id}/comments/{cid}/unhide": {"POST": h.scoped(h.unhideComment)},

		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}":                       {"PATCH": h.scoped(h.updateThread), "DELETE": h.scoped(h.deleteThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/hide":                  {"POST": h.scoped(h.hideThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/unhide":                {"POST": h.scoped(h.unhideThread)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}":        {"PATCH": h.scoped(h.updateReply), "DELETE": h.scoped(h.deleteReply)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}/hide":   {"POST": h.scoped(h.hideReply)},
		"/api/v1/w/{ws}/discussions/{id}/threads/{tid}/comments/{cid}/unhide": {"POST": h.scoped(h.unhideReply)},
	}
}

// findIssueComment re-reads one comment after a mutation (the DTO the
// response carries); nil when the list cannot be read or the id is gone.
func (h *handler) findIssueComment(r *http.Request, issueID, commentID int64) *store.Comment {
	c, err := h.store.GetComment(r.Context(), issueID, commentID)
	if err != nil {
		return nil
	}
	return c
}

// requireIssueComment resolves /issues/{id}/comments/{cid}: parent
// issue, workspace scope, and the comment itself. Any failure already
// wrote its response.
func (h *handler) requireIssueComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace) (*store.Comment, bool) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return nil, false
	}
	cid, ok := h.pathID(w, r, "cid")
	if !ok {
		return nil, false
	}
	issue, err := h.store.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return nil, false
	}
	if !h.requireScope(w, ws, issue.WorkspaceID) {
		return nil, false
	}
	c := h.findIssueComment(r, id, cid)
	if c == nil {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return nil, false
	}
	return c, true
}

// requireThread resolves /discussions/{id}/threads/{tid} the same way
// and returns the discussion id for the follow-up store call.
func (h *handler) requireThread(w http.ResponseWriter, r *http.Request, ws *store.Workspace) (int64, *store.DiscussionThread, bool) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return 0, nil, false
	}
	tid, ok := h.pathID(w, r, "tid")
	if !ok {
		return 0, nil, false
	}
	d, err := h.store.GetDiscussion(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return 0, nil, false
	}
	if !h.requireScope(w, ws, d.WorkspaceID) {
		return 0, nil, false
	}
	t := findDiscussionThread(h.store, r, id, tid)
	if t == nil {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return 0, nil, false
	}
	return id, t, true
}

// requireReply resolves /discussions/{id}/threads/{tid}/comments/{cid}.
func (h *handler) requireReply(w http.ResponseWriter, r *http.Request, ws *store.Workspace) (int64, *store.DiscussionComment, bool) {
	id, t, ok := h.requireThread(w, r, ws)
	if !ok {
		return 0, nil, false
	}
	cid, ok := h.pathID(w, r, "cid")
	if !ok {
		return 0, nil, false
	}
	c := findDiscussionComment(t, cid)
	if c == nil {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return 0, nil, false
	}
	return id, c, true
}

// decodeEditBody reads {"body": "..."} for a moderation PATCH.
func decodeEditBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Body string `json:"body"`
	}
	if !decodeBody(w, r, &in) {
		return "", false
	}
	body := strings.TrimSpace(in.Body)
	if fe := store.ValidateCommentBody(body); fe.Code != "" {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"body": fe.Message})
		return "", false
	}
	return body, true
}

// PATCH /api/v1/w/{ws}/issues/{id}/comments/{cid} {"body"} → 200 {"comment"}
// Like updateIssue the body decodes before the resource chain resolves:
// a malformed payload is a 400/422, not a 404.
func (h *handler) updateComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	body, ok := decodeEditBody(w, r)
	if !ok {
		return
	}
	c, ok := h.requireIssueComment(w, r, ws)
	if !ok {
		return
	}
	expected, ok := parseIfMatch(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateCommentVersion(r.Context(), c.IssueID, c.ID, body, expected); err != nil {
		h.storeError(w, err)
		return
	}
	if c := h.findIssueComment(r, c.IssueID, c.ID); c != nil {
		writeJSON(w, http.StatusOK, map[string]any{"comment": commentDTO(c)})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/v1/w/{ws}/issues/{id}/comments/{cid} → 204
func (h *handler) deleteComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	c, ok := h.requireIssueComment(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.DeleteComment(r.Context(), c.IssueID, c.ID); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST .../comments/{cid}/hide {"reason"} → 200 {"comment"}
func (h *handler) hideComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setCommentHidden(w, r, ws, true)
}

// POST .../comments/{cid}/unhide → 200 {"comment"}
func (h *handler) unhideComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setCommentHidden(w, r, ws, false)
}

func (h *handler) setCommentHidden(w http.ResponseWriter, r *http.Request, ws *store.Workspace, hide bool) {
	reason := ""
	if hide {
		var ok bool
		if reason, ok = decodeHideBody(w, r); !ok {
			return
		}
	}
	c, ok := h.requireIssueComment(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.SetCommentHidden(r.Context(), c.IssueID, c.ID, reason); err != nil {
		h.storeError(w, err)
		return
	}
	if c := h.findIssueComment(r, c.IssueID, c.ID); c != nil {
		writeJSON(w, http.StatusOK, map[string]any{"comment": commentDTO(c)})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PATCH /api/v1/w/{ws}/discussions/{id}/threads/{tid} {"body"} → 200 {"thread"}
func (h *handler) updateThread(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	body, ok := decodeEditBody(w, r)
	if !ok {
		return
	}
	id, t, ok := h.requireThread(w, r, ws)
	if !ok {
		return
	}
	expected, ok := parseIfMatch(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateDiscussionThreadVersion(r.Context(), id, t.ID, body, expected); err != nil {
		h.storeError(w, err)
		return
	}
	if t := findDiscussionThread(h.store, r, id, t.ID); t != nil {
		writeJSON(w, http.StatusOK, map[string]any{"thread": discussionThreadDTO(t)})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /api/v1/w/{ws}/discussions/{id}/threads/{tid} → 204 — the
// thread's replies go with it (ON DELETE CASCADE).
func (h *handler) deleteThread(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	id, t, ok := h.requireThread(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.DeleteDiscussionThread(r.Context(), id, t.ID); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST .../threads/{tid}/hide {"reason"} → 200 {"thread"}
func (h *handler) hideThread(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setThreadHidden(w, r, ws, true)
}

// POST .../threads/{tid}/unhide → 200 {"thread"}
func (h *handler) unhideThread(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setThreadHidden(w, r, ws, false)
}

func (h *handler) setThreadHidden(w http.ResponseWriter, r *http.Request, ws *store.Workspace, hide bool) {
	reason := ""
	if hide {
		var ok bool
		if reason, ok = decodeHideBody(w, r); !ok {
			return
		}
	}
	id, t, ok := h.requireThread(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.SetDiscussionThreadHidden(r.Context(), id, t.ID, reason); err != nil {
		h.storeError(w, err)
		return
	}
	if t := findDiscussionThread(h.store, r, id, t.ID); t != nil {
		writeJSON(w, http.StatusOK, map[string]any{"thread": discussionThreadDTO(t)})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PATCH .../threads/{tid}/comments/{cid} {"body"} → 200 {"comment"}
func (h *handler) updateReply(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	body, ok := decodeEditBody(w, r)
	if !ok {
		return
	}
	id, c, ok := h.requireReply(w, r, ws)
	if !ok {
		return
	}
	expected, ok := parseIfMatch(w, r)
	if !ok {
		return
	}
	if err := h.store.UpdateDiscussionCommentVersion(r.Context(), id, c.ThreadID, c.ID, body, expected); err != nil {
		h.storeError(w, err)
		return
	}
	if t := findDiscussionThread(h.store, r, id, c.ThreadID); t != nil {
		if c := findDiscussionComment(t, c.ID); c != nil {
			writeJSON(w, http.StatusOK, map[string]any{"comment": discussionCommentDTO(c)})
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE .../threads/{tid}/comments/{cid} → 204
func (h *handler) deleteReply(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	id, c, ok := h.requireReply(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.DeleteDiscussionComment(r.Context(), id, c.ThreadID, c.ID); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST .../threads/{tid}/comments/{cid}/hide {"reason"} → 200 {"comment"}
func (h *handler) hideReply(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setReplyHidden(w, r, ws, true)
}

// POST .../threads/{tid}/comments/{cid}/unhide → 200 {"comment"}
func (h *handler) unhideReply(w http.ResponseWriter, r *http.Request, ws *store.Workspace) {
	h.setReplyHidden(w, r, ws, false)
}

func (h *handler) setReplyHidden(w http.ResponseWriter, r *http.Request, ws *store.Workspace, hide bool) {
	reason := ""
	if hide {
		var ok bool
		if reason, ok = decodeHideBody(w, r); !ok {
			return
		}
	}
	id, c, ok := h.requireReply(w, r, ws)
	if !ok {
		return
	}
	if err := h.store.SetDiscussionCommentHidden(r.Context(), id, c.ThreadID, c.ID, reason); err != nil {
		h.storeError(w, err)
		return
	}
	if t := findDiscussionThread(h.store, r, id, c.ThreadID); t != nil {
		if c := findDiscussionComment(t, c.ID); c != nil {
			writeJSON(w, http.StatusOK, map[string]any{"comment": discussionCommentDTO(c)})
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

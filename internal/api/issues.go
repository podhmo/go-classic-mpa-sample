package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/export"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// issueRoutes owns the issue resource registration. Comment mutation
// routes live with the moderation implementation in comments.go.
//
//declscope:shared
func (h *handler) issueRoutes() routeTable {
	return routeTable{
		"/api/v1/w/{ws}/issues":               {"GET": h.scopedIssues(h.listIssues), "POST": h.scopedIssues(h.createIssue)},
		"/api/v1/w/{ws}/issues/{id}":          {"GET": h.scopedIssues(h.getIssue), "PATCH": h.scopedIssues(h.updateIssue), "DELETE": h.scopedIssues(h.deleteIssue)},
		"/api/v1/w/{ws}/issues/{id}/status":   {"POST": h.scopedIssues(h.setIssueStatus)},
		"/api/v1/w/{ws}/issues/{id}/comments": {"POST": h.scopedIssueComments(h.createComment)},
		"/api/v1/w/{ws}/issues/{id}/markdown": {"GET": h.scopedIssues(h.issueMarkdown)},
	}
}

// GET /api/v1/issues?status=&q=&label=&label_id=&sort=&page=&per_page=
// Response: {"issues": [...], "total": N, "page": P, "per_page": PP}
// label_id filters by exact label id (preferred); label filters by name
// and is ambiguous when shared and workspace labels share a name. q supports
// the shared issue syntax: is:open|is:closed, label:NAME, author:NAME,
// and space-separated text terms, all ANDed.
func (h *handler) listIssues(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	q := r.URL.Query()
	f := store.ListFilter{
		Status:  q.Get("status"),
		Query:   strings.TrimSpace(q.Get("q")),
		Sort:    q.Get("sort"),
		Page:    queryPage(r),
		PerPage: min(queryInt(r, "per_page", defaultPerPage), maxPerPage),
	}
	if lid := q.Get("label_id"); lid != "" {
		f.LabelID = int64(queryInt(r, "label_id", 0))
	} else if name := q.Get("label"); name != "" {
		label, err := st.LabelByName(r.Context(), store.KindLabelIssue, name)
		if err == store.ErrNotFound {
			writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"label": "Unknown label: " + name})
			return
		}
		if err != nil {
			h.storeError(w, err)
			return
		}
		f.LabelID = label.ID
	}
	issues, total, err := st.ListIssues(r.Context(), f)
	if err != nil {
		h.storeError(w, err)
		return
	}
	out := []Issue{}
	for _, i := range issues {
		out = append(out, issueDTO(i))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issues": out, "total": total, "page": f.Page, "per_page": f.PerPage,
	})
}

// GET /api/v1/issues/{id} — one call returns the issue with labels plus
// its comments, matching the HTML detail page's shape.
func (h *handler) getIssue(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	issue, err := st.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	comments, err := st.ListComments(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	out := []Comment{}
	for _, c := range comments {
		out = append(out, commentDTO(c))
	}
	writeJSON(w, http.StatusOK, map[string]any{"issue": issueDTO(issue), "comments": out})
}

// GET /api/v1/w/{ws}/issues/{id}/markdown → text/markdown — the issue
// with all comments rendered by internal/export. The HTML app's "Copy as
// markdown" cannot use this endpoint (Bearer only), so /w/{ws}/issues/
// {id}/markdown serves the same document on the cookie session.
func (h *handler) issueMarkdown(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	issue, err := st.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	comments, err := st.ListComments(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeMarkdown(w, fmt.Sprintf("issue-%d.md", id), export.IssueMarkdown(issue, comments, ws.Slug))
}

type issueBody struct {
	Title    *string  `json:"title"`
	Body     *string  `json:"body"`
	LabelIDs []int64  `json:"label_ids"`
	Labels   []string `json:"labels"` // label names, resolved to ids before validation
}

// POST /api/v1/issues {"title", "body", "label_ids"|"labels"} → 201
func (h *handler) createIssue(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	var in issueBody
	if !decodeBody(w, r, &in) {
		return
	}
	title := strings.TrimSpace(deref(in.Title))
	body := strings.TrimSpace(deref(in.Body))
	labelIDs, ferr, err := h.resolveLabelIDs(st, r, store.KindLabelIssue, in.LabelIDs, in.Labels)
	if err != nil {
		h.storeError(w, err)
		return
	}
	if ferr != nil {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", ferr)
		return
	}
	input := store.IssueInput{Title: title, Body: body, LabelIDs: labelIDs}
	if fe := store.ValidateIssueInput(input); fe.Any() {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", fields(fe))
		return
	}
	id, err := st.CreateIssue(r.Context(), input, actorID(r))
	if err != nil {
		h.storeError(w, err)
		return
	}
	issue, err := st.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"issue": issueDTO(issue)})
}

// PATCH /api/v1/issues/{id} — only fields present in the body are updated;
// absent fields keep their current values. Validation happens before the
// scoped update, so an invalid body can be a 422 even when the id is missing.
func (h *handler) updateIssue(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	var in issueBody
	if !decodeBody(w, r, &in) {
		return
	}
	expected, ok := parseIfMatch(w, r)
	if !ok {
		return
	}
	patch := store.IssuePatch{ExpectedVersion: expected}
	validation := store.IssueInput{Title: "x"}
	if in.Title != nil {
		title := strings.TrimSpace(*in.Title)
		patch.Title = &title
		validation.Title = title
	}
	if in.Body != nil {
		body := strings.TrimSpace(*in.Body)
		patch.Body = &body
		validation.Body = body
	}
	if in.LabelIDs != nil || len(in.Labels) > 0 {
		labelIDs, ferr, err := h.resolveLabelIDs(st, r, store.KindLabelIssue, in.LabelIDs, in.Labels)
		if err != nil {
			h.storeError(w, err)
			return
		}
		if ferr != nil {
			writeError(w, http.StatusUnprocessableEntity, "Validation failed.", ferr)
			return
		}
		patch.LabelIDs = labelIDs
		patch.SetLabels = true
	}
	if fe := store.ValidateIssueInput(validation); fe.Any() {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", fields(fe))
		return
	}
	if err := st.PatchIssue(r.Context(), id, patch); err != nil {
		h.storeError(w, err)
		return
	}
	issue, err := st.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issue": issueDTO(issue)})
}

// POST /api/v1/issues/{id}/status {"status": "open"|"closed"} → 200.
// Status change stays a POST (not PATCH) so the wire mirrors the HTML app's
// explicit action endpoint.
func (h *handler) setIssueStatus(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Status string `json:"status"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	if in.Status != store.StatusOpen && in.Status != store.StatusClosed {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"status": "Status must be \"open\" or \"closed\"."})
		return
	}
	if err := st.SetIssueStatus(r.Context(), id, in.Status); err != nil {
		h.storeError(w, err)
		return
	}
	issue, err := st.GetIssue(r.Context(), id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"issue": issueDTO(issue)})
}

// DELETE /api/v1/issues/{id} → 204
func (h *handler) deleteIssue(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueWorkspaceStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	if err := st.DeleteIssue(r.Context(), id); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/v1/issues/{id}/comments {"body"} → 201
func (h *handler) createComment(w http.ResponseWriter, r *http.Request, ws *store.Workspace, st issueCommentStore) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	body := strings.TrimSpace(in.Body)
	if fe := store.ValidateCommentBody(body); fe.Code != "" {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"body": fe.Message})
		return
	}
	cid, err := st.CreateComment(r.Context(), id, body, actorID(r))
	if err != nil {
		h.storeError(w, err)
		return
	}
	c, err := st.GetComment(r.Context(), id, cid)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"comment": commentDTO(c)})
}

type Label struct {
	ID          int64  `json:"id"`
	Version     int64  `json:"version"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Kind        string `json:"kind"`
	WorkspaceID *int64 `json:"workspace_id"` // null = shared master label
	Archived    bool   `json:"archived"`
}

type Issue struct {
	ID        int64   `json:"id"`
	Version   int64   `json:"version"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	Status    string  `json:"status"`
	Labels    []Label `json:"labels"`
	Author    *User   `json:"author"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type Comment struct {
	ID        int64  `json:"id"`
	Version   int64  `json:"version"`
	Body      string `json:"body"`
	Author    *User  `json:"author"`
	CreatedAt string `json:"created_at"`
	Moderation
}

func issueDTO(i *store.Issue) Issue {
	out := Issue{
		ID: i.ID, Version: i.Version, Title: i.Title, Body: i.Body, Status: i.Status,
		Author: userDTO(i.Author), CreatedAt: fmtTime(i.CreatedAt), UpdatedAt: fmtTime(i.UpdatedAt),
		Labels: []Label{},
	}
	for _, l := range i.Labels {
		out.Labels = append(out.Labels, labelDTO(l))
	}
	return out
}

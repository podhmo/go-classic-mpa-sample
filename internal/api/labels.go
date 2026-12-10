// Label endpoints under /api/v1/w/{ws}/labels. Labels are workspace-scoped
// like issues and discussions: the union of shared master rows and the
// workspace's own. Deleting archives the row rather than removing it —
// the label stays attached to the issues/discussions that carry it.
package api

import (
	"net/http"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
)

// GET /api/v1/w/{ws}/labels?kind=issue|discussion → {"labels": [...]}
// kind filters; absent returns both kinds.
func (h *handler) listLabels(w http.ResponseWriter, r *http.Request, ws *legacycontract.Workspace) {
	kind := r.URL.Query().Get("kind")
	out := []Label{}
	kinds := []string{kind}
	if kind == "" {
		kinds = []string{legacycontract.KindLabelIssue, legacycontract.KindLabelDiscussion}
	}
	for _, k := range kinds {
		if k != legacycontract.KindLabelIssue && k != legacycontract.KindLabelDiscussion {
			writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"kind": "Kind must be \"issue\" or \"discussion\"."})
			return
		}
		labels, err := h.labelsRead(r, ws.ID, k)
		if err != nil {
			h.storeError(w, err)
			return
		}
		for _, l := range labels {
			out = append(out, labelDTO(*l))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"labels": out})
}

type labelBody struct {
	Name   *string `json:"name"`
	Color  *string `json:"color"`
	Kind   string  `json:"kind"`
	Shared bool    `json:"shared"` // true creates a master label visible in every workspace
}

// POST /api/v1/w/{ws}/labels {"name","color","kind","shared"} → 201
func (h *handler) createLabel(w http.ResponseWriter, r *http.Request, ws *legacycontract.Workspace) {
	var in labelBody
	if !decodeBody(w, r, &in) {
		return
	}
	kind := in.Kind
	if kind == "" {
		kind = legacycontract.KindLabelIssue
	}
	if kind != legacycontract.KindLabelIssue && kind != legacycontract.KindLabelDiscussion {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"kind": "Kind must be \"issue\" or \"discussion\"."})
		return
	}
	input := legacycontract.LabelInput{
		Name:  strings.TrimSpace(deref(in.Name)),
		Color: strings.TrimSpace(deref(in.Color)),
	}
	if fe := legacycontract.ValidateLabelInput(input); len(fe) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", fields(fe))
		return
	}
	wsID := ws.ID
	if in.Shared {
		wsID = 0
	}
	id, err := h.createLabelWrite(r, wsID, kind, input)
	if err != nil {
		h.labelStoreError(w, err)
		return
	}
	l, err := h.labelByIDRead(r, id)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"label": labelDTO(*l)})
}

// PATCH /api/v1/w/{ws}/labels/{id} {"name","color"} → 200. Kind and
// workspace scope are immutable.
func (h *handler) updateLabel(w http.ResponseWriter, r *http.Request, ws *legacycontract.Workspace) {
	l, ok := h.labelInScope(w, r, ws)
	if !ok {
		return
	}
	var in labelBody
	if !decodeBody(w, r, &in) {
		return
	}
	expected, ok := parseIfMatch(w, r)
	if !ok {
		return
	}
	input := legacycontract.LabelInput{Name: l.Name, Color: l.Color, ExpectedVersion: expected}
	if in.Name != nil {
		input.Name = strings.TrimSpace(*in.Name)
	}
	if in.Color != nil {
		input.Color = strings.TrimSpace(*in.Color)
	}
	if fe := legacycontract.ValidateLabelInput(input); len(fe) > 0 {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", fields(fe))
		return
	}
	if err := h.updateLabelWrite(r, l.ID, input); err != nil {
		h.labelStoreError(w, err)
		return
	}
	l, err := h.labelByIDRead(r, l.ID)
	if err != nil {
		h.storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"label": labelDTO(*l)})
}

// DELETE /api/v1/w/{ws}/labels/{id} → 204. Archives the label: it leaves
// pickers and filters but stays attached to existing issues/discussions.
func (h *handler) deleteLabel(w http.ResponseWriter, r *http.Request, ws *legacycontract.Workspace) {
	l, ok := h.labelInScope(w, r, ws)
	if !ok {
		return
	}
	if err := h.archiveLabelWrite(r, l.ID, true); err != nil {
		h.storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// labelInScope loads the {id} label and applies the same scope rule the
// HTML handlers use: master labels anywhere, workspace labels only in
// their own workspace.
func (h *handler) labelInScope(w http.ResponseWriter, r *http.Request, ws *legacycontract.Workspace) (*legacycontract.Label, bool) {
	id, ok := h.pathID(w, r, "id")
	if !ok {
		return nil, false
	}
	l, err := h.labelByIDRead(r, id)
	if err != nil {
		h.storeError(w, err)
		return nil, false
	}
	if l.WorkspaceID != 0 && l.WorkspaceID != ws.ID {
		writeError(w, http.StatusNotFound, "Not found.", nil)
		return nil, false
	}
	return l, true
}

// labelStoreError maps label-specific store errors; everything else falls
// through to storeError.
func (h *handler) labelStoreError(w http.ResponseWriter, err error) {
	if isEither(err, actions.ErrDuplicateLabel, legacycontract.ErrDuplicateLabel) {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", map[string]string{"name": "A label with this name already exists in that scope."})
		return
	}
	h.storeError(w, err)
}

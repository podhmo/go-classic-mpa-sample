//declscope:shared

package api

import (
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// Moderation is the moderation triple embedded inline in the three
// post DTOs: edited_at appears once the body changed, hidden +
// hidden_reason describe the minimized state. Exported so the CLI's
// --json views can build the same wire shape from store rows.
type Moderation struct {
	EditedAt     *string `json:"edited_at,omitempty"`
	Hidden       bool    `json:"hidden"`
	HiddenReason string  `json:"hidden_reason,omitempty"`
}

func moderationDTO(m store.Moderation) Moderation {
	var out Moderation
	if m.Edited() {
		s := fmtTime(m.EditedAt)
		out.EditedAt = &s
	}
	out.Hidden = m.Hidden
	out.HiddenReason = m.HiddenReason
	return out
}

// decodeHideBody reads {"reason": "..."} for a hide POST; an invalid
// reason is a 422 — the store would also reject it, but the wire error
// names the field.
func decodeHideBody(w http.ResponseWriter, r *http.Request) (string, bool) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return "", false
	}
	if !store.ValidHideReason(in.Reason) {
		writeError(w, http.StatusUnprocessableEntity, "Validation failed.", hideReasonField())
		return "", false
	}
	return in.Reason, true
}

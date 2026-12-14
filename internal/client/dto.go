//declscope:shared

package client

import (
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/api"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// moderationFromDTO maps the shared moderation triple the DTOs carry
// inline (edited_at / hidden / hidden_reason) onto store.Moderation.
func moderationFromDTO(hidden bool, reason string, editedAt *string) store.Moderation {
	m := store.Moderation{Hidden: hidden, HiddenReason: reason}
	if editedAt != nil {
		m.EditedAt = parseAPITime(*editedAt)
	}
	return m
}

func userFromDTO(u *api.User) *store.User {
	if u == nil {
		return nil
	}
	return &store.User{ID: u.ID, Name: u.Name, CreatedVia: u.CreatedVia, AvatarKey: u.AvatarKey}
}

func parseAPITime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func labelFromDTO(l api.Label) store.Label {
	out := store.Label{ID: l.ID, Version: l.Version, Name: l.Name, Color: l.Color, Kind: l.Kind, Archived: l.Archived}
	if l.WorkspaceID != nil {
		out.WorkspaceID = *l.WorkspaceID
	}
	return out
}

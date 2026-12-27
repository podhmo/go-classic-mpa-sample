//declscope:shared

package api

import (
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

type User struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CreatedVia string `json:"created_via"`
	AvatarKey  string `json:"avatar_key"`
}

func userDTO(u *store.User) *User {
	if u == nil {
		return nil
	}
	return &User{ID: u.ID, Name: u.Name, CreatedVia: u.CreatedVia, AvatarKey: u.AvatarKey}
}

func fmtTime(t time.Time) string { return t.Format(time.RFC3339) }

func labelDTO(l store.Label) Label {
	out := Label{ID: l.ID, Version: l.Version, Name: l.Name, Color: l.Color, Kind: l.Kind, Archived: l.Archived}
	if l.WorkspaceID != 0 {
		id := l.WorkspaceID
		out.WorkspaceID = &id
	}
	return out
}

func commentDTO(c *store.Comment) Comment {
	return Comment{
		ID: c.ID, Version: c.Version, Body: c.Body, Author: userDTO(c.Author), CreatedAt: fmtTime(c.CreatedAt),
		Moderation: moderationDTO(c.Moderation),
	}
}
func discussionThreadDTO(t *store.DiscussionThread) DiscussionThread {
	out := DiscussionThread{
		ID: t.ID, Version: t.Version, IsAnswer: t.IsAnswer, Body: t.Body,
		Author: userDTO(t.Author), CreatedAt: fmtTime(t.CreatedAt),
		Moderation: moderationDTO(t.Moderation),
	}
	for _, c := range t.Comments {
		out.Comments = append(out.Comments, discussionCommentDTO(c))
	}
	return out
}

func discussionCommentDTO(c *store.DiscussionComment) DiscussionComment {
	return DiscussionComment{
		ID: c.ID, Version: c.Version, Body: c.Body,
		Author: userDTO(c.Author), CreatedAt: fmtTime(c.CreatedAt),
		Moderation: moderationDTO(c.Moderation),
	}
}

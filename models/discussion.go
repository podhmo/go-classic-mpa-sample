package models

import "time"

// Discussion is a workspace-scoped discussion. It currently backs workspace
// count projections; discussion read/write handlers migrate onto it separately.
type Discussion struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	CategoryID  int64     `json:"category_id"`
	AuthorID    *int64    `json:"author_id"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Version     int64     `json:"version" db:",default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

package models

import "time"

// Issue is a workspace-scoped issue. It currently backs workspace count
// projections; issue read/write handlers migrate onto it separately.
type Issue struct {
	ID          int64     `json:"id"`
	WorkspaceID int64     `json:"workspace_id"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	Status      string    `json:"status"`
	Version     int64     `json:"version" db:",default"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	AuthorID    *int64    `json:"author_id"`
}

package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	IssueStatusOpen   = "open"
	IssueStatusClosed = "closed"
)

// Issue is a workspace-scoped issue backing browser list/detail projections
// and issue write actions.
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

	Workspace *Workspace `json:"workspace,omitzero" model:"belongs_to"`
	Author    *User      `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
	Labels    []Label    `json:"labels,omitzero" model:"belongs_to_many,table=issue_labels"`
	Comments  []Comment  `json:"comments,omitzero" model:"has_many"`
}

// IssueTitleOrBodyContains keeps rows whose title or body contains term using
// SQLite's ASCII-only lower semantics. Builder.Scope groups the OR.
func IssueTitleOrBodyContains(term string) func(*model.Builder[Issue]) *model.Builder[Issue] {
	return func(q *model.Builder[Issue]) *model.Builder[Issue] {
		return q.WhereRaw("instr(lower(title), lower(?)) > 0", term).
			OrWhereRaw("instr(lower(body), lower(?)) > 0", term)
	}
}

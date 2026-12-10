package models

import (
	"time"

	"go.laravel.com/model"
)

// Discussion is a workspace-scoped discussion backing browser projections
// and discussion write actions.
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

	Workspace     *Workspace          `json:"workspace,omitzero" model:"belongs_to"`
	Category      *DiscussionCategory `json:"category,omitzero" model:"belongs_to"`
	Author        *User               `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
	Labels        []Label             `json:"labels,omitzero" model:"belongs_to_many,table=discussion_labels"`
	Threads       []DiscussionThread  `json:"threads,omitzero" model:"has_many"`
	AnswerThreads []DiscussionThread  `json:"answer_threads,omitzero" model:"has_many,scope=Answered"`
	Answered      bool                `json:"answered,omitzero" model:"exists=answer_threads"`
}

// DiscussionTitleOrBodyContains keeps rows whose title or body contains term
// using SQLite's ASCII-only lower semantics. Builder.Scope groups
// the OR.
func DiscussionTitleOrBodyContains(term string) func(*model.Builder[Discussion]) *model.Builder[Discussion] {
	return func(q *model.Builder[Discussion]) *model.Builder[Discussion] {
		return q.WhereRaw("instr(lower(title), lower(?)) > 0", term).
			OrWhereRaw("instr(lower(body), lower(?)) > 0", term)
	}
}

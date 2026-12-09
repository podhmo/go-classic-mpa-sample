package models

import "time"

// Comment is the Laravel model for an issue comment row.
type Comment struct {
	ID           int64      `json:"id"`
	IssueID      int64      `json:"issue_id"`
	AuthorID     *int64     `json:"author_id"`
	Body         string     `json:"body"`
	Version      int64      `json:"version" db:",default"`
	CreatedAt    time.Time  `json:"created_at"`
	EditedAt     *time.Time `json:"edited_at"`
	HiddenAt     *time.Time `json:"hidden_at"`
	HiddenReason *string    `json:"hidden_reason"`

	Issue  *Issue `json:"issue,omitzero" model:"belongs_to"`
	Author *User  `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

// Hidden reports whether moderation minimized the comment.
func (c Comment) Hidden() bool { return c.HiddenAt != nil }

// Edited reports whether the body changed after creation.
func (c Comment) Edited() bool { return c.EditedAt != nil }

package models

import "time"

// DiscussionComment is a reply inside a discussion thread.
type DiscussionComment struct {
	ID           int64      `json:"id"`
	ThreadID     int64      `json:"thread_id"`
	AuthorID     *int64     `json:"author_id"`
	Body         string     `json:"body"`
	Version      int64      `json:"version" db:",default"`
	CreatedAt    time.Time  `json:"created_at"`
	EditedAt     *time.Time `json:"edited_at"`
	HiddenAt     *time.Time `json:"hidden_at"`
	HiddenReason *string    `json:"hidden_reason"`

	Thread *DiscussionThread `json:"thread,omitzero" model:"belongs_to"`
	Author *User             `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

// Hidden reports whether moderation minimized the comment.
func (c DiscussionComment) Hidden() bool { return c.HiddenAt != nil }

// Edited reports whether the body changed after creation.
func (c DiscussionComment) Edited() bool { return c.EditedAt != nil }

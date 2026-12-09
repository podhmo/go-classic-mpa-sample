package models

import "time"

// DiscussionThread is an opening post inside a discussion.
type DiscussionThread struct {
	ID           int64      `json:"id"`
	DiscussionID int64      `json:"discussion_id"`
	AuthorID     *int64     `json:"author_id"`
	IsAnswer     bool       `json:"is_answer" db:",default"`
	Body         string     `json:"body"`
	Version      int64      `json:"version" db:",default"`
	CreatedAt    time.Time  `json:"created_at"`
	EditedAt     *time.Time `json:"edited_at"`
	HiddenAt     *time.Time `json:"hidden_at"`
	HiddenReason *string    `json:"hidden_reason"`

	Author *User `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

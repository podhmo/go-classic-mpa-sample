package models

import (
	"time"

	"go.laravel.com/model"
)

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

	Discussion *Discussion         `json:"discussion,omitzero" model:"belongs_to"`
	Author     *User               `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
	Comments   []DiscussionComment `json:"comments,omitzero" model:"has_many,foreign_key=thread_id"`
}

// DiscussionThreadAnswered is the query scope behind answer aggregates and
// answer-mark write queries.
func DiscussionThreadAnswered(q *model.Builder[DiscussionThread]) *model.Builder[DiscussionThread] {
	return q.WhereEq("is_answer", true)
}

// Answered is the relationship scope behind a discussion's answer aggregate.
func (DiscussionThread) Answered(q *model.Builder[DiscussionThread]) *model.Builder[DiscussionThread] {
	return DiscussionThreadAnswered(q)
}

// Hidden reports whether moderation minimized the thread.
func (c DiscussionThread) Hidden() bool { return c.HiddenAt != nil }

// Edited reports whether the body changed after creation.
func (c DiscussionThread) Edited() bool { return c.EditedAt != nil }

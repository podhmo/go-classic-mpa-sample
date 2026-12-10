package models

import "time"

// PullComment is one conversation or anchored review comment on a pull.
type PullComment struct {
	ID           int64      `json:"id"`
	PRID         int64      `json:"pr_id" db:"pr_id"`
	Path         *string    `json:"path"`
	Line         *int64     `json:"line"`
	Side         string     `json:"side" db:",default"`
	AnchorSHA    *string    `json:"anchor_sha"`
	DiffSnippet  *string    `json:"diff_snippet"`
	Body         string     `json:"body"`
	Version      int64      `json:"version" db:",default"`
	AuthorID     *int64     `json:"author_id"`
	EditedAt     *time.Time `json:"edited_at"`
	HiddenAt     *time.Time `json:"hidden_at"`
	HiddenReason *string    `json:"hidden_reason"`
	CreatedAt    time.Time  `json:"created_at"`

	PullRequest *PullRequest `json:"pull_request,omitzero" model:"belongs_to,foreign_key=pr_id"`
	Author      *User        `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
}

func (PullComment) TableName() string { return "pr_comments" }

// Anchored reports whether the comment belongs to a diff line rather than
// only to the pull conversation.
func (c PullComment) Anchored() bool { return c.PathValue() != "" }

func (c PullComment) PathValue() string { return nullableString(c.Path) }

func (c PullComment) LineValue() int {
	if c.Line == nil {
		return 0
	}
	return int(*c.Line)
}

func (c PullComment) AnchorSHAValue() string   { return nullableString(c.AnchorSHA) }
func (c PullComment) DiffSnippetValue() string { return nullableString(c.DiffSnippet) }
func (c PullComment) HiddenReasonValue() string {
	return nullableString(c.HiddenReason)
}

// Hidden reports whether moderation minimized the comment.
func (c PullComment) Hidden() bool { return c.HiddenAt != nil }

// Edited reports whether the body changed after creation.
func (c PullComment) Edited() bool { return c.EditedAt != nil }

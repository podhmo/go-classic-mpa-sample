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

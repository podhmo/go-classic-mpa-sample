package models

import "time"

// PullRequest is the database identity of a pull request; commit/diff data
// remains derived from git at render time.
type PullRequest struct {
	ID             int64      `json:"id"`
	BaseRef        string     `json:"base_ref"`
	HeadRef        string     `json:"head_ref"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	Status         string     `json:"status"`
	Version        int64      `json:"version" db:",default"`
	AuthorID       *int64     `json:"author_id"`
	BaseSHA        *string    `json:"base_sha"`
	HeadSHA        *string    `json:"head_sha"`
	MergeBaseSHA   *string    `json:"merge_base_sha"`
	MergeSHA       *string    `json:"merge_sha"`
	MergeMethod    *string    `json:"merge_method"`
	MergeToken     *int64     `json:"merge_token"`
	MergeExpiresAt *time.Time `json:"merge_expires_at"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	ClosedAt       *time.Time `json:"closed_at"`

	Author   *User         `json:"author,omitzero" model:"belongs_to,foreign_key=author_id"`
	Comments []PullComment `json:"comments,omitzero" model:"has_many,foreign_key=pr_id"`
}

func (PullRequest) TableName() string { return "pull_requests" }

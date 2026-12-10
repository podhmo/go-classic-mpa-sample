package models

import (
	"time"

	"go.laravel.com/model"
)

const (
	PullStatusOpen   = "open"
	PullStatusClosed = "closed"
	PullStatusMerged = "merged"
)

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

// Open reports whether the pull accepts comments and a merge.
func (p PullRequest) Open() bool { return p.Status == PullStatusOpen }

// PullRequestOpen keeps rows in the mutable open state. Closed and merged
// remain ordinary status filters because callers use them as list values or
// transition sources rather than as the shared capability predicate.
func PullRequestOpen(q *model.Builder[PullRequest]) *model.Builder[PullRequest] {
	return q.WhereEq("status", PullStatusOpen)
}

// PullRequestMergeLeaseInactive keeps rows whose merge reservation lease is
// absent or expired at at. Status and reservation-token ownership stay outside
// the scope because callers combine them differently.
func PullRequestMergeLeaseInactive(at time.Time) func(*model.Builder[PullRequest]) *model.Builder[PullRequest] {
	return func(q *model.Builder[PullRequest]) *model.Builder[PullRequest] {
		return q.WhereNull("merge_expires_at").OrWhereLe("merge_expires_at", at)
	}
}

// PullRequestMergeReservationOwnedBy keeps rows whose merge reservation token
// belongs to the current merge owner. Open state and lease expiry stay outside
// the scope because release and merge completion combine them differently.
func PullRequestMergeReservationOwnedBy(token int64) func(*model.Builder[PullRequest]) *model.Builder[PullRequest] {
	return func(q *model.Builder[PullRequest]) *model.Builder[PullRequest] {
		return q.WhereEq("merge_token", token)
	}
}

// PullRequestTitleOrBodyContains keeps rows whose title or body contains term
// using SQLite's ASCII-only lower semantics. Builder.Scope groups
// the OR.
func PullRequestTitleOrBodyContains(term string) func(*model.Builder[PullRequest]) *model.Builder[PullRequest] {
	return func(q *model.Builder[PullRequest]) *model.Builder[PullRequest] {
		return q.WhereRaw("instr(lower(title), lower(?)) > 0", term).
			OrWhereRaw("instr(lower(body), lower(?)) > 0", term)
	}
}

func nullableString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func (p PullRequest) BaseSHAValue() string      { return nullableString(p.BaseSHA) }
func (p PullRequest) HeadSHAValue() string      { return nullableString(p.HeadSHA) }
func (p PullRequest) MergeBaseSHAValue() string { return nullableString(p.MergeBaseSHA) }
func (p PullRequest) MergeSHAValue() string     { return nullableString(p.MergeSHA) }
func (p PullRequest) MergeMethodValue() string  { return nullableString(p.MergeMethod) }

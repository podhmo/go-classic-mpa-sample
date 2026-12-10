package models

import (
	"time"

	"go.laravel.com/model"
)

// DefaultWorkspaceSlug is the slug of the bootstrap workspace created by
// database seeders when no workspace exists.
const DefaultWorkspaceSlug = "default"

// Workspace is a container of issues and discussions. Issue/discussion
// counts are relationship aggregates rather than workspace columns.
type Workspace struct {
	ID          int64     `json:"id"`
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`

	Issues           []Issue      `json:"issues,omitzero" model:"has_many"`
	IssuesCount      int          `json:"issues_count,omitzero" model:"count"`
	Discussions      []Discussion `json:"discussions,omitzero" model:"has_many"`
	DiscussionsCount int          `json:"discussions_count,omitzero" model:"count"`
	Labels           []Label      `json:"labels,omitzero" model:"has_many"`
}

// RouteKeyName makes workspace URLs and route lookup use the public slug
// rather than the numeric surrogate key.
func (Workspace) RouteKeyName() string { return "slug" }

// WorkspaceWithSlug keeps rows owned by one exact public slug. Route lookup
// still uses FromRoute; this scope is for explicit non-route identity reads.
func WorkspaceWithSlug(slug string) func(*model.Builder[Workspace]) *model.Builder[Workspace] {
	return func(q *model.Builder[Workspace]) *model.Builder[Workspace] {
		return q.WhereEq("slug", slug)
	}
}

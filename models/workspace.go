package models

import "time"

// Workspace is a container of issues and discussions. Counted list/detail
// views still use store queries during the persistence migration because
// those counts are read projections rather than workspace columns.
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
}

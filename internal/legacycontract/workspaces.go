// Package legacycontract owns the frozen vocabulary shared by the classic
// store, /api/v1 compatibility surface, and zatu CLI. Production Laravel code
// converts to and from these shapes only at machine compatibility boundaries.
package legacycontract

import (
	"errors"
	"time"
)

// ErrDuplicateSlug reports a workspace slug that is already taken (slugs
// are unique — they are the URL path segment of the workspace).
var ErrDuplicateSlug = errors.New("store: workspace slug already taken")

// ErrLastWorkspace reports a delete attempt on the only remaining
// workspace — a tracker with no container cannot accept content.
var ErrLastWorkspace = errors.New("store: cannot delete the last workspace")

// DefaultWorkspaceSlug is the slug of the workspace the schema creates
// and EnsureDefaultWorkspace re-creates when no workspace exists.
const DefaultWorkspaceSlug = "default"

// Workspace is a container of issues and discussions. IssueCount and
// DiscussionCount are populated only by ListWorkspaces and the BySlug/ByID
// lookups — 0 on a freshly created workspace or a WorkspaceRefBySlug lookup.
type Workspace struct {
	ID              int64
	Slug            string
	Name            string
	Description     string
	CreatedAt       time.Time
	IssueCount      int
	DiscussionCount int
}

// WorkspaceInput carries validated form values for creation. An empty Name
// falls back to the slug (it is the display name, not the identity).
type WorkspaceInput struct {
	Slug        string
	Name        string
	Description string
}

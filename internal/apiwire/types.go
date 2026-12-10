// Package apiwire owns the frozen JSON response shapes shared by the
// /api/v1 compatibility server, remote client, and zatu JSON output.
// Keeping these types separate from the server implementation lets clients
// depend on the wire contract without importing the classic store adapter.
package apiwire

// Workspace is one workspace in list/detail responses.
type Workspace struct {
	ID              int64  `json:"id"`
	Slug            string `json:"slug"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	IssueCount      int    `json:"issue_count"`
	DiscussionCount int    `json:"discussion_count"`
	CreatedAt       string `json:"created_at"`
}

// Label is issue/discussion metadata in API responses. WorkspaceID is null
// for shared master labels.
type Label struct {
	ID          int64  `json:"id"`
	Version     int64  `json:"version"`
	Name        string `json:"name"`
	Color       string `json:"color"`
	Kind        string `json:"kind"`
	WorkspaceID *int64 `json:"workspace_id"`
	Archived    bool   `json:"archived"`
}

// User is the public author projection embedded in post responses.
type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Moderation is the moderation state embedded inline in post DTOs.
type Moderation struct {
	EditedAt     *string `json:"edited_at,omitempty"`
	Hidden       bool    `json:"hidden"`
	HiddenReason string  `json:"hidden_reason,omitempty"`
}

// Issue is one issue response.
type Issue struct {
	ID        int64   `json:"id"`
	Version   int64   `json:"version"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	Status    string  `json:"status"`
	Labels    []Label `json:"labels"`
	Author    *User   `json:"author"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

// Comment is one issue comment response.
type Comment struct {
	ID        int64  `json:"id"`
	Version   int64  `json:"version"`
	Body      string `json:"body"`
	Author    *User  `json:"author"`
	CreatedAt string `json:"created_at"`
	Moderation
}

// DiscussionCategory is a seed-defined discussion classification.
type DiscussionCategory struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Format      string `json:"format"`
}

// Discussion is one discussion response.
type Discussion struct {
	ID        int64              `json:"id"`
	Version   int64              `json:"version"`
	Title     string             `json:"title"`
	Body      string             `json:"body"`
	Category  DiscussionCategory `json:"category"`
	Labels    []Label            `json:"labels"`
	Author    *User              `json:"author"`
	Answered  bool               `json:"answered"`
	CreatedAt string             `json:"created_at"`
	UpdatedAt string             `json:"updated_at"`
}

// DiscussionThread is one top-level discussion post response.
type DiscussionThread struct {
	ID        int64               `json:"id"`
	Version   int64               `json:"version"`
	IsAnswer  bool                `json:"is_answer"`
	Body      string              `json:"body"`
	Author    *User               `json:"author"`
	CreatedAt string              `json:"created_at"`
	Comments  []DiscussionComment `json:"comments,omitempty"`
	Moderation
}

// DiscussionComment is one nested discussion reply response.
type DiscussionComment struct {
	ID        int64  `json:"id"`
	Version   int64  `json:"version"`
	Body      string `json:"body"`
	Author    *User  `json:"author"`
	CreatedAt string `json:"created_at"`
	Moderation
}

// PullRequest is one pull request response.
type PullRequest struct {
	ID          int64   `json:"id"`
	Version     int64   `json:"version"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	Status      string  `json:"status"`
	Base        string  `json:"base"`
	Head        string  `json:"head"`
	Author      *User   `json:"author"`
	HeadSHA     string  `json:"head_sha,omitempty"`
	MergeSHA    string  `json:"merge_sha,omitempty"`
	MergeMethod string  `json:"merge_method,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	ClosedAt    *string `json:"closed_at,omitempty"`
}

// PRComment is one pull conversation or anchored review comment response.
type PRComment struct {
	ID          int64  `json:"id"`
	Version     int64  `json:"version"`
	Body        string `json:"body"`
	Path        string `json:"path,omitempty"`
	Line        int    `json:"line,omitempty"`
	Side        string `json:"side,omitempty"`
	AnchorSHA   string `json:"anchor_sha,omitempty"`
	DiffSnippet string `json:"diff_snippet,omitempty"`
	Author      *User  `json:"author"`
	CreatedAt   string `json:"created_at"`
	Moderation
}

// PRCommit is one head-side commit in a pull detail response.
type PRCommit struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	Date    string `json:"date"`
}

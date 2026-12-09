package legacycontract

import "time"

const (
	StatusOpen   = "open"
	StatusClosed = "closed"
)

// Issue is a single tracker entry belonging to one workspace. Labels is
// populated by read methods. Author is the posting account, or nil for an
// anonymous post.
type Issue struct {
	ID          int64
	WorkspaceID int64
	Title       string
	Body        string
	Status      string // StatusOpen or StatusClosed
	Version     int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
	Labels      []Label
	Author      *User
}

// Comment is a plaintext comment on an issue, shown in chronological order.
type Comment struct {
	ID        int64
	IssueID   int64
	Body      string
	Version   int64
	CreatedAt time.Time
	Author    *User
	Moderation
}

// IssueInput carries validated form values for create/update.
type IssueInput struct {
	Title    string
	Body     string
	LabelIDs []int64
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the update conditional on the row still carrying that version.
	ExpectedVersion int64
}

// ListFilter controls ListIssues. Zero values apply the defaults documented
// per field.
type ListFilter struct {
	Status  string // "" means StatusOpen; "all" disables status filtering
	Query   string // case-insensitive substring match on title OR body
	LabelID int64  // 0 means no label filter
	Sort    string // "newest" (default, created_at DESC) or "oldest" (ASC)
	Page    int    // 1-based; invalid or absurd values fall back to 1
	PerPage int    // <= 0 defaults to 20; absurd values are capped
}

// IssuePatch is a partial issue update. Nil Title/Body leave the stored
// value unchanged; SetLabels controls whether LabelIDs replaces the label
// set (including with an empty slice).
type IssuePatch struct {
	Title     *string
	Body      *string
	LabelIDs  []int64
	SetLabels bool
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the patch conditional on the row still carrying that version.
	ExpectedVersion int64
}

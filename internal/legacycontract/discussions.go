package legacycontract

import (
	"errors"
	"time"
)

// ErrInvalidCategory reports a discussion input referencing a category
// that does not exist (e.g. a hand-crafted POST).
var ErrInvalidCategory = errors.New("store: unknown discussion category")

// ErrInvalidThread reports a comment reply whose target thread is missing
// or belongs to another discussion.
var ErrInvalidThread = errors.New("store: reply target is not a thread of this discussion")

// ErrNotAnswerable reports an answer mark on a thread of a discussion
// whose category is not qa-format.
var ErrNotAnswerable = errors.New("store: thread cannot be marked as answer")

const (
	CategoryFormatOpen = "open"
	CategoryFormatQA   = "qa"
)

// DiscussionCategory is a seed-defined classification; every discussion
// belongs to exactly one. Format "qa" makes its discussions answerable.
type DiscussionCategory struct {
	ID          int64
	Name        string
	Slug        string // used in ?category= URLs
	Description string
	Format      string // CategoryFormatOpen or CategoryFormatQA
}

// Discussion is one conversation. Answered reports whether any of
// its threads is marked as the answer (only meaningful for qa categories).
type Discussion struct {
	ID          int64
	WorkspaceID int64
	Title       string
	Body        string
	CreatedAt   time.Time
	Version     int64
	UpdatedAt   time.Time
	Category    DiscussionCategory
	Author      *User // nil for an anonymous post
	Answered    bool
	Labels      []Label // populated by ListDiscussions and GetDiscussion
}

// DiscussionThread is one conversation thread inside a discussion. The
// thread itself is the opening post (body/author/is_answer live here);
// Comments holds its replies, populated by ListDiscussionThreads. Only
// threads — never replies — can be marked as the answer, so the schema
// keeps one level of nesting by construction.
type DiscussionThread struct {
	ID           int64
	DiscussionID int64
	IsAnswer     bool
	Body         string
	Version      int64
	CreatedAt    time.Time
	Author       *User // nil for an anonymous post
	Comments     []*DiscussionComment
	Moderation
}

// DiscussionComment is a reply inside a thread.
type DiscussionComment struct {
	ID        int64
	ThreadID  int64
	Body      string
	Version   int64
	CreatedAt time.Time
	Author    *User // nil for an anonymous post
	Moderation
}

// DiscussionInput carries validated form values for create/update.
type DiscussionInput struct {
	Title      string
	Body       string
	CategoryID int64
	LabelIDs   []int64
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the update conditional on the row still carrying that version.
	ExpectedVersion int64
}

// DiscussionListFilter controls ListDiscussions. Zero values apply the
// defaults documented per field.
type DiscussionListFilter struct {
	CategorySlug string // "" means all categories
	Answered     string // "", "yes" (has an answer thread), or "no"
	Query        string // case-insensitive substring match on title OR body
	Sort         string // "newest" (default, created_at DESC) or "oldest" (ASC)
	Page         int    // 1-based; invalid or absurd values fall back to 1
	PerPage      int    // <= 0 defaults to 20
}

// ValidateDiscussionInput validates a DiscussionInput value. A discussion
// must belong to exactly one category; the caller checks the category
// exists via the store.
func ValidateDiscussionInput(in DiscussionInput) FieldErrors {
	errs := ValidateIssueInput(IssueInput{Title: in.Title, Body: in.Body})
	if in.CategoryID == 0 {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["category"] = required("Category is required.")
	}
	return errs
}

package legacycontract

import (
	"errors"
	"time"
)

// Pull request statuses — the status column's CHECK mirrors them.
const (
	PRStatusOpen   = "open"
	PRStatusClosed = "closed"
	PRStatusMerged = "merged"
)

var (
	// ErrDuplicatePR reports a create that would open a second PR for the
	// same (base, head) pair — raised by the partial unique index.
	ErrDuplicatePR = errors.New("store: an open pull request already exists for this base/head")
	// ErrInvalidPRTransition reports a status change the PR lifecycle
	// forbids: merged is terminal (GitHub-like), closed only reopens,
	// and only an open PR can close or merge.
	ErrInvalidPRTransition = errors.New("store: invalid pull request status transition")
	// ErrMergeInProgress reports a merge attempt while another process owns
	// the pull request's unexpired merge reservation.
	ErrMergeInProgress = errors.New("store: pull request merge already in progress")
	// ErrPinFailed marks a created pull request whose git pin callback failed
	// after the database row committed. The id remains valid; callers should
	// treat this as a warning and offer pin repair rather than rolling back.
	ErrPinFailed = errors.New("store: pull request pin failed")
	// ErrSameRef reports a create whose base and head normalized to the
	// same ref — a PR with an empty range is meaningless.
	ErrSameRef = errors.New("store: base and head are the same ref")
	// ErrInvalidAnchor reports a review comment whose anchor fields are
	// inconsistent — path and line must be set together or both empty.
	ErrInvalidAnchor = errors.New("store: inconsistent comment anchor")
)

// PullRequest is one PR row. The sha fields are "" until recorded:
// BaseSHA is resolved at create (display aid), HeadSHA/MergeBaseSHA at
// close or merge, MergeSHA/MergeMethod at merge only.
type PullRequest struct {
	ID           int64
	BaseRef      string // normalized ref name or sha
	HeadRef      string
	Title        string
	Body         string
	Status       string // PRStatus*
	Author       *User  // nil for an anonymous post
	BaseSHA      string
	HeadSHA      string
	MergeBaseSHA string
	MergeSHA     string
	MergeMethod  string
	CreatedAt    time.Time
	Version      int64
	UpdatedAt    time.Time
	ClosedAt     *time.Time
}

// Open reports whether the PR accepts comments and a merge.
func (p *PullRequest) Open() bool { return p.Status == PRStatusOpen }

// PRComment is one conversation entry on a PR. A zero anchor (Path "")
// is a plain comment; a set anchor (Path+Line, plus Side/AnchorSHA/
// DiffSnippet) is a review comment on a specific diff line.
type PRComment struct {
	ID          int64
	PRID        int64
	Path        string // "" = conversation comment
	Line        int    // 1-based line of AnchorSHA's blob; 0 with Path ""
	Side        string // "right" (new side) or "left" (old/deleted side)
	AnchorSHA   string
	DiffSnippet string
	Body        string
	Version     int64
	CreatedAt   time.Time
	Author      *User
	Moderation
}

// Anchored reports whether the comment is a review comment.
func (c *PRComment) Anchored() bool { return c.Path != "" }

// PRInput carries validated values for create/update. BaseRef/HeadRef are
// already normalized (symbolic-full-name or sha) by the caller — the
// store never runs git. BaseSHA/HeadSHA are the create-time resolutions
// recorded for display.
type PRInput struct {
	BaseRef string
	HeadRef string
	BaseSHA string
	HeadSHA string
	Title   string
	Body    string
	// ExpectedVersion is 0 for an unconditional update; positive values
	// make the update conditional on the row still carrying that version.
	ExpectedVersion int64
}

// PRCommentInput carries a new comment; anchor fields are "" / 0 for a
// plain conversation comment.
type PRCommentInput struct {
	Path        string
	Line        int
	Side        string // "" defaults to "right"
	AnchorSHA   string
	DiffSnippet string
	Body        string
}

// PRListFilter controls ListPullRequests. Zero values apply the defaults
// documented per field.
type PRListFilter struct {
	Status  string // "open" (default), "closed", "merged", or "all"
	Query   string // case-insensitive substring match on title OR body
	Sort    string // "newest" (default) or "oldest"
	Page    int    // 1-based; invalid or absurd values fall back to 1
	PerPage int    // <= 0 defaults to 20; absurd values are capped
}

// MergeGitTimeout bounds the git-side merge operation. It stays well
// below the classic merge lease so a live merge does not lose its reservation.
const MergeGitTimeout = 2 * time.Minute

// PRMergeInfo records the git-side merge result the caller already
// performed (gitrepo.Merge ran before this write).
type PRMergeInfo struct {
	MergeSHA     string
	MergeMethod  string
	HeadSHA      string
	MergeBaseSHA string
}

// ValidatePullRequestInput validates a PRInput value: title rules are the
// issue/discussion ones, and both refs are required (already normalized
// by the caller — sameness is a store error, not a field error).
func ValidatePullRequestInput(in PRInput) FieldErrors {
	errs := ValidateIssueInput(IssueInput{Title: in.Title, Body: in.Body})
	if in.BaseRef == "" {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["base"] = required("Base ref is required.")
	}
	if in.HeadRef == "" {
		if errs == nil {
			errs = FieldErrors{}
		}
		errs["head"] = required("Head ref is required.")
	}
	return errs
}

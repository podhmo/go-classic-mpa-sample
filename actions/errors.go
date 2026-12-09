package actions

import "errors"

// Production domain errors. The legacy store keeps its own frozen sentinels
// for the classic comparison implementation; these are the errors Laravel-side
// actions return and production handlers map to browser/API responses.
var (
	ErrVersionConflict     = errors.New("actions: version conflict")
	ErrInvalidCategory     = errors.New("actions: unknown discussion category")
	ErrInvalidThread       = errors.New("actions: reply target is not a thread of this discussion")
	ErrNotAnswerable       = errors.New("actions: thread cannot be marked as answer")
	ErrDuplicateLabel      = errors.New("actions: label already exists")
	ErrDuplicatePR         = errors.New("actions: an open pull request already exists for this base/head")
	ErrInvalidPRTransition = errors.New("actions: invalid pull request status transition")
	ErrMergeInProgress     = errors.New("actions: pull request merge already in progress")
	ErrPinFailed           = errors.New("actions: pull request pin failed")
	ErrSameRef             = errors.New("actions: base and head are the same ref")
	ErrInvalidAnchor       = errors.New("actions: inconsistent comment anchor")
	ErrDuplicateName       = errors.New("actions: user name already taken")
	ErrInvalidCredentials  = errors.New("actions: invalid name or password")
	ErrDuplicateSlug       = errors.New("actions: workspace slug already taken")
	ErrLastWorkspace       = errors.New("actions: cannot delete the last workspace")
	ErrInvalidHideReason   = errors.New("actions: invalid hide reason")
)

// Package moderation owns the production hide-reason vocabulary shared by
// issue, discussion, and pull comments.
package moderation

import "slices"

const (
	HideReasonSpam       = "spam"
	HideReasonAbuse      = "abuse"
	HideReasonOffTopic   = "off-topic"
	HideReasonOutdated   = "outdated"
	HideReasonDuplicate  = "duplicate"
	HideReasonResolved   = "resolved"
	HideReasonLowQuality = "low-quality"
)

var HideReasons = []string{
	HideReasonSpam,
	HideReasonAbuse,
	HideReasonOffTopic,
	HideReasonOutdated,
	HideReasonDuplicate,
	HideReasonResolved,
	HideReasonLowQuality,
}

// ValidHideReason reports whether s names a hide reason; "" is invalid
// because a hidden post must carry why it was minimized.
func ValidHideReason(s string) bool {
	return slices.Contains(HideReasons, s)
}

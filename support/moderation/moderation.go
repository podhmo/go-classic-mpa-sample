// Package moderation owns the production hide-reason vocabulary shared by
// issue, discussion, and pull comments.
package moderation

import (
	"slices"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
)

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

// HideForm is the request body shared by hide endpoints. Validation owns the
// same finite vocabulary as ValidHideReason; handlers translate failures into
// the legacy stable 400 response instead of rendering generic input errors.
type HideForm struct {
	Reason string `json:"reason"`
}

func (f *HideForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Reason, rule.Required, rule.In(HideReasons...)))
}

// ValidHideReason reports whether s names a hide reason; "" is invalid
// because a hidden post must carry why it was minimized.
func ValidHideReason(s string) bool {
	return slices.Contains(HideReasons, s)
}

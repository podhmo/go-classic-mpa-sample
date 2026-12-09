package legacycontract

import (
	"errors"
	"slices"
	"time"
)

// Hide reasons — the fixed set a minimizer picks from. The values are
// part of the schema CHECK constraint, the HTML <select>, the API and
// the zatu --reason flag, so they live here once (user request; mirrors
// GitHub's minimize reasons plus outdated/low-quality).
const (
	HideReasonSpam       = "spam"
	HideReasonAbuse      = "abuse"
	HideReasonOffTopic   = "off-topic"
	HideReasonOutdated   = "outdated"
	HideReasonDuplicate  = "duplicate"
	HideReasonResolved   = "resolved"
	HideReasonLowQuality = "low-quality"
)

// HideReasons lists every valid reason in display order — the web form
// iterates it, the store and the API validate against it.
var HideReasons = []string{
	HideReasonSpam,
	HideReasonAbuse,
	HideReasonOffTopic,
	HideReasonOutdated,
	HideReasonDuplicate,
	HideReasonResolved,
	HideReasonLowQuality,
}

// ErrInvalidHideReason reports a Set*Hidden call carrying a reason
// outside HideReasons (a hand-crafted request — the form only offers
// valid ones). Handlers map it to a 400/422.
var ErrInvalidHideReason = errors.New("store: invalid hide reason")

// ValidHideReason reports whether s names a hide reason; "" is invalid —
// a hidden post must carry why it was minimized.
func ValidHideReason(s string) bool {
	return slices.Contains(HideReasons, s)
}

// Moderation carries the edit/hide state shared by the three post types.
// It stays embedded (anonymous) so templates and DTOs reach .Edited() /
// .Hidden / .HiddenReason identically on Comment, DiscussionThread and
// DiscussionComment (templates spell it .C.Moderation.Hidden — minigo
// can't resolve promoted members, see docs/ja/pitfalls.md). The
// hidden_at timestamp lives only in the schema —
// the domain keeps the flag; the reason string is the visible audit.
type Moderation struct {
	EditedAt     time.Time // zero = never edited
	Hidden       bool
	HiddenReason string // a HideReason* value, valid only when Hidden
}

// Edited reports whether the body changed after creation.
func (m Moderation) Edited() bool { return !m.EditedAt.IsZero() }

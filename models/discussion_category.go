package models

const (
	DiscussionFormatOpen = "open"
	DiscussionFormatQA   = "qa"
)

// DiscussionCategory is a seed-defined discussion classification.
type DiscussionCategory struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	Format      string `json:"format"`
}

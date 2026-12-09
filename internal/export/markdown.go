// Package export renders Laravel model projections as standalone markdown
// documents — the thread export served by GET .../{id}/markdown on the HTML
// app (the "Copy as markdown" fetch target). Legacy wrappers keep the frozen
// store-shaped classic/API/CLI boundary explicit.
package export

import (
	"fmt"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// IssueMarkdown renders an issue and its comments as one markdown
// document. wsSlug identifies the owning workspace in the metadata block.
// Bodies are embedded verbatim — they are already markdown, so escaping
// would corrupt them; a body carrying headings simply takes its place in
// the document outline.
func IssueMarkdown(i *models.Issue, comments []*models.Comment, wsSlug string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", oneLine(i.Title))
	fmt.Fprintf(&b, "- **Issue**: #%d\n", i.ID)
	fmt.Fprintf(&b, "- **Workspace**: %s\n", wsSlug)
	fmt.Fprintf(&b, "- **Status**: %s\n", i.Status)
	fmt.Fprintf(&b, "- **Author**: %s\n", author(i.Author))
	if len(i.Labels) > 0 {
		fmt.Fprintf(&b, "- **Labels**: %s\n", labelNames(i.Labels))
	}
	fmt.Fprintf(&b, "- **Created**: %s\n", rfc3339(i.CreatedAt))
	fmt.Fprintf(&b, "- **Updated**: %s\n", rfc3339(i.UpdatedAt))
	body(&b, i.Body)
	if len(comments) > 0 {
		b.WriteString("\n## Comments\n")
		for _, c := range comments {
			fmt.Fprintf(&b, "\n### Comment by %s · %s%s\n", author(c.Author), rfc3339(c.CreatedAt), moderationSuffix(c.EditedAt, c.HiddenAt, c.HiddenReason))
			body(&b, c.Body)
		}
	}
	return b.String()
}

// DiscussionMarkdown renders a discussion with its threads and replies as
// one markdown document — the issue counterpart with one nesting level
// more. Threads carry "###", their replies "####", and the answer mark
// rides the thread heading as a "· answer" suffix. The Answered metadata
// line only appears for qa categories, where the mark is meaningful.
func DiscussionMarkdown(d *models.Discussion, threads []models.DiscussionThread, wsSlug string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", oneLine(d.Title))
	fmt.Fprintf(&b, "- **Discussion**: #%d\n", d.ID)
	fmt.Fprintf(&b, "- **Workspace**: %s\n", wsSlug)
	fmt.Fprintf(&b, "- **Category**: %s\n", oneLine(categoryName(d.Category)))
	fmt.Fprintf(&b, "- **Author**: %s\n", author(d.Author))
	if len(d.Labels) > 0 {
		fmt.Fprintf(&b, "- **Labels**: %s\n", labelNames(d.Labels))
	}
	if d.Category != nil && d.Category.Format == models.DiscussionFormatQA {
		fmt.Fprintf(&b, "- **Answered**: %s\n", yesNo(d.Answered))
	}
	fmt.Fprintf(&b, "- **Created**: %s\n", rfc3339(d.CreatedAt))
	fmt.Fprintf(&b, "- **Updated**: %s\n", rfc3339(d.UpdatedAt))
	body(&b, d.Body)
	if len(threads) > 0 {
		b.WriteString("\n## Threads\n")
		for i := range threads {
			t := &threads[i]
			answer := ""
			if t.IsAnswer {
				answer = " · answer"
			}
			fmt.Fprintf(&b, "\n### Thread by %s · %s%s%s\n", author(t.Author), rfc3339(t.CreatedAt), answer, moderationSuffix(t.EditedAt, t.HiddenAt, t.HiddenReason))
			body(&b, t.Body)
			for j := range t.Comments {
				c := &t.Comments[j]
				fmt.Fprintf(&b, "\n#### Reply by %s · %s%s\n", author(c.Author), rfc3339(c.CreatedAt), moderationSuffix(c.EditedAt, c.HiddenAt, c.HiddenReason))
				body(&b, c.Body)
			}
		}
	}
	return b.String()
}

// LegacyIssueMarkdown is the classic/API/CLI compatibility wrapper for the
// frozen store-shaped export contract.
func LegacyIssueMarkdown(i *store.Issue, comments []*store.Comment, wsSlug string) string {
	return IssueMarkdown(issueModel(i), commentModels(comments), wsSlug)
}

// LegacyDiscussionMarkdown is the classic/API/CLI compatibility wrapper for
// the frozen store-shaped export contract.
func LegacyDiscussionMarkdown(d *store.Discussion, threads []*store.DiscussionThread, wsSlug string) string {
	return DiscussionMarkdown(discussionModel(d), threadModels(threads), wsSlug)
}

// moderationSuffix renders the edited/hidden markers on a post heading
// — "· edited" and "· hidden (spam)". A hidden post keeps its body in
// the export (it is still the record); the marker says it is minimized.
func moderationSuffix(editedAt, hiddenAt *time.Time, hiddenReason *string) string {
	var s string
	if editedAt != nil {
		s += " · edited"
	}
	if hiddenAt != nil {
		reason := ""
		if hiddenReason != nil {
			reason = *hiddenReason
		}
		s += " · hidden (" + reason + ")"
	}
	return s
}

// body writes a verbatim markdown block separated by one blank line; an
// empty body adds nothing.
func body(b *strings.Builder, s string) {
	if s == "" {
		return
	}
	b.WriteString("\n")
	b.WriteString(s)
	if !strings.HasSuffix(s, "\n") {
		b.WriteString("\n")
	}
}

// oneLine keeps the title a single H1 line even when it contains line
// breaks (they would inject stray paragraphs into the header).
func oneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

func author(u *models.User) string {
	if u == nil {
		return "anonymous"
	}
	// Names are only length-validated — an interior newline would inject
	// a fake line into the metadata block, same as a multiline title.
	return "@" + oneLine(u.Name)
}

func categoryName(category *models.DiscussionCategory) string {
	if category == nil {
		return ""
	}
	return category.Name
}

func rfc3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func labelNames(labels []models.Label) string {
	names := make([]string, 0, len(labels))
	for _, l := range labels {
		names = append(names, oneLine(l.Name))
	}
	return strings.Join(names, ", ")
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func userModel(user *store.User) *models.User {
	if user == nil {
		return nil
	}
	return &models.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

func labelModels(labels []store.Label) []models.Label {
	out := make([]models.Label, 0, len(labels))
	for _, label := range labels {
		var workspaceID *int64
		if label.WorkspaceID != 0 {
			id := label.WorkspaceID
			workspaceID = &id
		}
		out = append(out, models.Label{
			ID:          label.ID,
			WorkspaceID: workspaceID,
			Kind:        label.Kind,
			Name:        label.Name,
			Color:       label.Color,
			Version:     label.Version,
			Archived:    label.Archived,
		})
	}
	return out
}

func moderationModel(m store.Moderation) (editedAt, hiddenAt *time.Time, hiddenReason *string) {
	if m.Edited() {
		edited := m.EditedAt
		editedAt = &edited
	}
	if m.Hidden {
		hidden := time.Time{}
		hiddenAt = &hidden
	}
	if m.HiddenReason != "" {
		reason := m.HiddenReason
		hiddenReason = &reason
	}
	return editedAt, hiddenAt, hiddenReason
}

func issueModel(issue *store.Issue) *models.Issue {
	if issue == nil {
		return nil
	}
	return &models.Issue{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
		Title:       issue.Title,
		Body:        issue.Body,
		Status:      issue.Status,
		Version:     issue.Version,
		CreatedAt:   issue.CreatedAt,
		UpdatedAt:   issue.UpdatedAt,
		Author:      userModel(issue.Author),
		Labels:      labelModels(issue.Labels),
	}
}

func commentModel(comment *store.Comment) *models.Comment {
	if comment == nil {
		return nil
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
	return &models.Comment{
		ID:           comment.ID,
		IssueID:      comment.IssueID,
		Body:         comment.Body,
		Version:      comment.Version,
		CreatedAt:    comment.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(comment.Author),
	}
}

func commentModels(comments []*store.Comment) []*models.Comment {
	out := make([]*models.Comment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, commentModel(comment))
	}
	return out
}

func discussionModel(discussion *store.Discussion) *models.Discussion {
	if discussion == nil {
		return nil
	}
	return &models.Discussion{
		ID:          discussion.ID,
		WorkspaceID: discussion.WorkspaceID,
		CategoryID:  discussion.Category.ID,
		Title:       discussion.Title,
		Body:        discussion.Body,
		Version:     discussion.Version,
		CreatedAt:   discussion.CreatedAt,
		UpdatedAt:   discussion.UpdatedAt,
		Category: &models.DiscussionCategory{
			ID:          discussion.Category.ID,
			Name:        discussion.Category.Name,
			Slug:        discussion.Category.Slug,
			Description: discussion.Category.Description,
			Format:      discussion.Category.Format,
		},
		Author:   userModel(discussion.Author),
		Answered: discussion.Answered,
		Labels:   labelModels(discussion.Labels),
	}
}

func threadModel(thread *store.DiscussionThread) models.DiscussionThread {
	if thread == nil {
		return models.DiscussionThread{}
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(thread.Moderation)
	out := models.DiscussionThread{
		ID:           thread.ID,
		DiscussionID: thread.DiscussionID,
		IsAnswer:     thread.IsAnswer,
		Body:         thread.Body,
		Version:      thread.Version,
		CreatedAt:    thread.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(thread.Author),
	}
	for _, comment := range thread.Comments {
		if comment == nil {
			continue
		}
		editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
		out.Comments = append(out.Comments, models.DiscussionComment{
			ID:           comment.ID,
			ThreadID:     comment.ThreadID,
			Body:         comment.Body,
			Version:      comment.Version,
			CreatedAt:    comment.CreatedAt,
			EditedAt:     editedAt,
			HiddenAt:     hiddenAt,
			HiddenReason: hiddenReason,
			Author:       userModel(comment.Author),
		})
	}
	return out
}

func threadModels(threads []*store.DiscussionThread) []models.DiscussionThread {
	out := make([]models.DiscussionThread, 0, len(threads))
	for _, thread := range threads {
		out = append(out, threadModel(thread))
	}
	return out
}

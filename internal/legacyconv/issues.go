// Package legacyconv converts Laravel model projections to frozen legacy DTOs
// for machine-facing compatibility boundaries.
package legacyconv

import (
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

func User(user *models.User) *legacycontract.User {
	if user == nil {
		return nil
	}
	return &legacycontract.User{ID: user.ID, Name: user.Name, CreatedAt: user.CreatedAt}
}

// UserLike converts either production or already-legacy user projections at
// template/API compatibility boundaries.
func UserLike(user any) *legacycontract.User {
	switch value := user.(type) {
	case *models.User:
		return User(value)
	case *legacycontract.User:
		return value
	default:
		return nil
	}
}

func Label(label models.Label) legacycontract.Label {
	var workspaceID int64
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return legacycontract.Label{
		ID:          label.ID,
		WorkspaceID: workspaceID,
		Kind:        label.Kind,
		Name:        label.Name,
		Color:       label.Color,
		Version:     label.Version,
		Archived:    label.Archived,
	}
}

func Issue(issue *models.Issue) *legacycontract.Issue {
	if issue == nil {
		return nil
	}
	out := &legacycontract.Issue{
		ID:          issue.ID,
		WorkspaceID: issue.WorkspaceID,
		Title:       issue.Title,
		Body:        issue.Body,
		Status:      issue.Status,
		Version:     issue.Version,
		CreatedAt:   issue.CreatedAt,
		UpdatedAt:   issue.UpdatedAt,
		Author:      User(issue.Author),
	}
	for _, label := range issue.Labels {
		out.Labels = append(out.Labels, Label(label))
	}
	return out
}

func Issues(issues []*models.Issue) []*legacycontract.Issue {
	out := make([]*legacycontract.Issue, 0, len(issues))
	for _, issue := range issues {
		out = append(out, Issue(issue))
	}
	return out
}

func Comment(comment *models.Comment) *legacycontract.Comment {
	if comment == nil {
		return nil
	}
	out := &legacycontract.Comment{
		ID:        comment.ID,
		IssueID:   comment.IssueID,
		Body:      comment.Body,
		Version:   comment.Version,
		CreatedAt: comment.CreatedAt,
		Author:    User(comment.Author),
	}
	if comment.EditedAt != nil {
		out.EditedAt = *comment.EditedAt
	}
	out.Hidden = comment.HiddenAt != nil
	if comment.HiddenReason != nil {
		out.HiddenReason = *comment.HiddenReason
	}
	return out
}

func Comments(comments []*models.Comment) []*legacycontract.Comment {
	out := make([]*legacycontract.Comment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, Comment(comment))
	}
	return out
}

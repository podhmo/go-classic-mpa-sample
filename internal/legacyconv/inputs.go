package legacyconv

import (
	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/discussionload"
	"github.com/podhmo/go-classic-mpa-sample/support/issueload"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

// IssueFilter converts the frozen legacy list filter at API/CLI boundaries
// to the production issue query input.
func IssueFilter(f legacycontract.ListFilter) issueload.ListFilter {
	return issueload.ListFilter{
		Status: f.Status, Query: f.Query, LabelID: f.LabelID,
		Sort: f.Sort, Page: f.Page, PerPage: f.PerPage,
	}
}

// DiscussionFilter converts the frozen legacy discussion list filter at
// API/CLI boundaries to the production query input.
func DiscussionFilter(f legacycontract.DiscussionListFilter) discussionload.ListFilter {
	return discussionload.ListFilter{
		CategorySlug: f.CategorySlug, Answered: f.Answered, Query: f.Query,
		Sort: f.Sort, Page: f.Page, PerPage: f.PerPage,
	}
}

// IssueInput converts the frozen legacy write input to the production action
// input.
func IssueInput(input legacycontract.IssueInput) actions.IssueInput {
	return actions.IssueInput{
		Title: input.Title, Body: input.Body, LabelIDs: input.LabelIDs,
		ExpectedVersion: input.ExpectedVersion,
	}
}

// IssuePatch converts the frozen legacy patch input to the production action
// input.
func IssuePatch(patch legacycontract.IssuePatch) actions.IssuePatch {
	return actions.IssuePatch{
		Title: patch.Title, Body: patch.Body, LabelIDs: patch.LabelIDs,
		SetLabels: patch.SetLabels, ExpectedVersion: patch.ExpectedVersion,
	}
}

// DiscussionInput converts the frozen legacy write input to the production
// action input.
func DiscussionInput(input legacycontract.DiscussionInput) actions.DiscussionInput {
	return actions.DiscussionInput{
		Title: input.Title, Body: input.Body, CategoryID: input.CategoryID,
		LabelIDs: input.LabelIDs, ExpectedVersion: input.ExpectedVersion,
	}
}

// PullFilter converts the frozen legacy pull list filter at API/CLI
// boundaries to the production query input.
func PullFilter(f store.PRListFilter) pullload.ListFilter {
	return pullload.ListFilter{
		Status: f.Status, Query: f.Query, Sort: f.Sort,
		Page: f.Page, PerPage: f.PerPage,
	}
}

// PullInput converts the frozen legacy pull write input to the production
// action input.
func PullInput(input store.PRInput) actions.PullInput {
	return actions.PullInput{
		BaseRef: input.BaseRef, HeadRef: input.HeadRef,
		BaseSHA: input.BaseSHA, HeadSHA: input.HeadSHA,
		Title: input.Title, Body: input.Body,
		ExpectedVersion: input.ExpectedVersion,
	}
}

// PullCommentInput converts the frozen legacy pull comment input to the
// production action input.
func PullCommentInput(input store.PRCommentInput) actions.PullCommentInput {
	return actions.PullCommentInput{
		Body: input.Body, Path: input.Path, Line: input.Line, Side: input.Side,
		AnchorSHA: input.AnchorSHA, DiffSnippet: input.DiffSnippet,
	}
}

// PullMergeInfo converts the frozen legacy merge metadata to the production
// action input.
func PullMergeInfo(info store.PRMergeInfo) actions.PullMergeInfo {
	return actions.PullMergeInfo{
		MergeSHA: info.MergeSHA, MergeMethod: info.MergeMethod,
		HeadSHA: info.HeadSHA, MergeBaseSHA: info.MergeBaseSHA,
	}
}

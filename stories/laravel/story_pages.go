//go:build story

// Stories for the Laravel Go browser slice. minigo interprets only this
// thin story layer; the application and fixtures stay compiled behind
// internal/laravelstory because Laravel's dependency graph uses low-level
// host facilities that source interpretation does not need to cover here.
package laravelstories

import (
	"fmt"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/internal/laravelstory"
)

// StoryLaravelRegister renders the migrated account registration form.
//
//storybook:rendergroup renderLaravelRegister
func StoryLaravelRegister() {
	fmt.Print(laravelstory.RenderPage("/register?next=%2Fw%2Fdefault%2Fissues", "default"))
}

// StoryLaravelLogin renders the migrated login form.
//
//storybook:rendergroup renderLaravelLogin
func StoryLaravelLogin() {
	fmt.Print(laravelstory.RenderPage("/login?next=%2Fw%2Fdefault%2Fissues", "default"))
}

// StoryLaravelLabelList renders migrated label management with workspace,
// shared, and archived labels.
//
//storybook:rendergroup renderLaravelLabelIndex
func StoryLaravelLabelList() {
	fmt.Print(laravelstory.RenderPage("/w/default/labels", "default"))
}

// StoryLaravelLabelEdit renders the migrated label edit form.
//
//storybook:rendergroup renderLaravelLabelEdit
func StoryLaravelLabelEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/labels/11/edit", "default"))
}

// StoryLaravelIssueList renders the migrated issue list with open rows,
// filters, and live-update wiring.
//
//storybook:rendergroup renderLaravelIssueIndex
func StoryLaravelIssueList() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues", "default"))
}

// StoryLaravelIssueListClosed renders the status-filtered empty state.
//
//storybook:rendergroup renderLaravelIssueIndex
func StoryLaravelIssueListClosed() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues?q=missing", "default"))
}

// StoryLaravelIssueCreate renders the migrated create form.
//
//storybook:rendergroup renderLaravelIssueCreate
func StoryLaravelIssueCreate() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/new", "default"))
}

// StoryLaravelIssueDetail renders the migrated detail page with markdown,
// moderation controls, the status toggle, and the comment composer.
//
//storybook:rendergroup renderLaravelIssueDetail
func StoryLaravelIssueDetail() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/101", "default"))
}

// StoryLaravelIssueEdit renders the migrated edit form with versioned input.
//
//storybook:rendergroup renderLaravelIssueEdit
func StoryLaravelIssueEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/101/edit", "default"))
}

// StoryLaravelIssueCommentEdit renders the migrated comment edit form.
//
//storybook:rendergroup renderLaravelIssueCommentEdit
func StoryLaravelIssueCommentEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/101/comments/301/edit", "default"))
}

// StoryLaravelIssueCommentDelete renders the migrated comment delete confirmation.
//
//storybook:rendergroup renderLaravelIssueCommentDelete
func StoryLaravelIssueCommentDelete() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/101/comments/301/delete", "default"))
}

// StoryLaravelIssueDelete renders the migrated delete confirmation.
//
//storybook:rendergroup renderLaravelIssueDelete
func StoryLaravelIssueDelete() {
	fmt.Print(laravelstory.RenderPage("/w/default/issues/101/delete", "default"))
}

// StoryLaravelDiscussionList renders the migrated discussion list with
// category/answer filters, labels, and live-update wiring.
//
//storybook:rendergroup renderLaravelDiscussionIndex
func StoryLaravelDiscussionList() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions", "default"))
}

// StoryLaravelDiscussionCreate renders the migrated creation form.
//
//storybook:rendergroup renderLaravelDiscussionCreate
func StoryLaravelDiscussionCreate() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/new", "default"))
}

// StoryLaravelDiscussionDetail renders the migrated threaded detail page with
// markdown, moderation controls, answer state, reply composer, and live wiring.
//
//storybook:rendergroup renderLaravelDiscussionDetail
func StoryLaravelDiscussionDetail() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201", "default"))
}

// StoryLaravelDiscussionQADetail renders the answer-marked qa detail state.
//
//storybook:rendergroup renderLaravelDiscussionDetail
func StoryLaravelDiscussionQADetail() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/202", "default"))
}

// StoryLaravelDiscussionThreadEdit renders the migrated thread edit form.
//
//storybook:rendergroup renderLaravelDiscussionThreadEdit
func StoryLaravelDiscussionThreadEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/threads/401/edit", "default"))
}

// StoryLaravelDiscussionThreadDelete renders the migrated thread delete confirmation.
//
//storybook:rendergroup renderLaravelDiscussionThreadDelete
func StoryLaravelDiscussionThreadDelete() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/threads/401/delete", "default"))
}

// StoryLaravelDiscussionReplyEdit renders the migrated reply edit form.
//
//storybook:rendergroup renderLaravelDiscussionReplyEdit
func StoryLaravelDiscussionReplyEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/threads/401/comments/501/edit", "default"))
}

// StoryLaravelDiscussionReplyDelete renders the migrated reply delete confirmation.
//
//storybook:rendergroup renderLaravelDiscussionReplyDelete
func StoryLaravelDiscussionReplyDelete() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/threads/401/comments/501/delete", "default"))
}

// StoryLaravelDiscussionEdit renders the migrated edit form with versioned input.
//
//storybook:rendergroup renderLaravelDiscussionEdit
func StoryLaravelDiscussionEdit() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/edit", "default"))
}

// StoryLaravelDiscussionDelete renders the migrated delete confirmation.
//
//storybook:rendergroup renderLaravelDiscussionDelete
func StoryLaravelDiscussionDelete() {
	fmt.Print(laravelstory.RenderPage("/w/default/discussions/201/delete", "default"))
}

// StoryLaravelPullList renders the migrated pull request list with refs,
// status filters, and pagination metadata.
//
//storybook:rendergroup renderLaravelPullIndex
func StoryLaravelPullList() {
	fmt.Print(laravelstory.RenderPage("/pulls?status=all", "default"))
}

// StoryLaravelPullCreate renders the migrated pull creation form.
//
//storybook:rendergroup renderLaravelPullCreate
func StoryLaravelPullCreate() {
	fmt.Print(laravelstory.RenderPage("/pulls/new", "default"))
}

// StoryLaravelPullEdit renders the migrated pull edit form with immutable refs.
//
//storybook:rendergroup renderLaravelPullEdit
func StoryLaravelPullEdit() {
	fmt.Print(laravelstory.RenderPage("/pulls/601/edit", "default"))
}

// StoryLaravelPullDetail renders live merge state, pinned-commit warning
// placement, conversation comments, anchors, and moderation controls.
//
//storybook:rendergroup renderLaravelPullDetail
func StoryLaravelPullDetail() {
	fmt.Print(laravelstory.RenderPage("/pulls/601", "default"))
}

// StoryLaravelPullFiles renders per-file diff rows, an open line-comment
// form, and anchored review comments.
//
//storybook:rendergroup renderLaravelPullFiles
func StoryLaravelPullFiles() {
	fmt.Print(laravelstory.RenderPage("/pulls/601/files?path=internal/live/client.js&line=11&side=right", "default"))
}

// StoryLaravelPullMerge renders the merge confirmation page with the clean
// merge preview and the method radio choices.
//
//storybook:rendergroup renderLaravelPullMerge
func StoryLaravelPullMerge() {
	fmt.Print(laravelstory.RenderPage("/pulls/601/merge", "default"))
}

// StoryLaravelWorkspaceList renders the migrated workspace index with
// several rows, counts, and the live-update fragment/script wiring.
//
//storybook:rendergroup renderLaravelWorkspaceIndex
func StoryLaravelWorkspaceList() {
	fmt.Print(laravelstory.RenderPage("/workspaces", "default"))
}

// StoryLaravelWorkspaceListEmpty renders the empty state that the same
// workspace-list fragment must be able to swap in after the last removable
// workspace disappears.
//
//storybook:rendergroup renderLaravelWorkspaceIndex
func StoryLaravelWorkspaceListEmpty() {
	fmt.Print(laravelstory.RenderPage("/workspaces", "empty"))
}

// StoryLaravelWorkspaceCreate renders the migrated creation form.
//
//storybook:rendergroup renderLaravelWorkspaceCreate
func StoryLaravelWorkspaceCreate() {
	fmt.Print(laravelstory.RenderPage("/workspaces/new", "default"))
}

// StoryLaravelWorkspaceDelete renders the delete confirmation state.
//
//storybook:rendergroup renderLaravelWorkspaceDelete
func StoryLaravelWorkspaceDelete() {
	fmt.Print(laravelstory.RenderPage("/w/labs/delete", "default"))
}

// StoryHttpLaravelWorkspaceListFragment replays the fragment endpoint that
// live-workspaces.js refetches after an SSE invalidation hint.
func StoryHttpLaravelWorkspaceListFragment(w http.ResponseWriter, r *http.Request) {
	laravelstory.ServeFragment(w, r)
}

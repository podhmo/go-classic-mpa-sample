// Package discussionload resolves discussion route models shared by the
// discussion resource and its nested post sub-resources.
package discussionload

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Store interface {
	layout.UserStore
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
	WorkspaceByID(context.Context, int64) (*store.Workspace, error)
	GetDiscussion(context.Context, int64) (*store.Discussion, error)
	ListDiscussionThreads(context.Context, int64) ([]*store.DiscussionThread, error)
}

type Detail struct {
	layout.Base
	Discussion *store.Discussion
	Threads    []*store.DiscussionThread
	Thread     *store.DiscussionThread
	Comment    *store.DiscussionComment
	Comments   []*store.DiscussionComment
}

func URL(ws *store.Workspace, discussion *store.Discussion) string {
	return fmt.Sprintf("/w/%s/discussions/%d", ws.Slug, discussion.ID)
}

func Load(r *lweb.Request, st Store) (Detail, error) {
	base, err := layout.Resolve(r, st)
	if err != nil {
		return Detail{}, err
	}
	ws, err := st.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return Detail{}, err
	}
	base.Section = "discussions"
	base.Workspace = ws

	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return Detail{}, store.ErrNotFound
	}
	discussion, err := st.GetDiscussion(r, id)
	if err != nil {
		return Detail{}, err
	}
	if discussion.WorkspaceID != ws.ID {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			return Detail{}, store.ErrNotFound
		}
		real, err := st.WorkspaceByID(r, discussion.WorkspaceID)
		if err != nil {
			return Detail{}, err
		}
		return Detail{}, &workspace.CanonicalRedirect{Target: workspace.RebasePath(r, "/w/"+real.Slug)}
	}
	threads, err := st.ListDiscussionThreads(r, discussion.ID)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Base: base, Discussion: discussion, Threads: threads}, nil
}

func FindThread(threads []*store.DiscussionThread, id int64) *store.DiscussionThread {
	for _, thread := range threads {
		if thread.ID == id {
			return thread
		}
	}
	return nil
}

func FindReply(thread *store.DiscussionThread, id int64) *store.DiscussionComment {
	if thread == nil {
		return nil
	}
	for _, comment := range thread.Comments {
		if comment.ID == id {
			return comment
		}
	}
	return nil
}

func LoadThread(r *lweb.Request, st Store) (Detail, error) {
	page, err := Load(r, st)
	if err != nil {
		return page, err
	}
	threadID, err := strconv.ParseInt(r.PathValue("tid"), 10, 64)
	if err != nil || threadID <= 0 {
		return page, store.ErrNotFound
	}
	page.Thread = FindThread(page.Threads, threadID)
	if page.Thread == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

func LoadReply(r *lweb.Request, st Store) (Detail, error) {
	page, err := LoadThread(r, st)
	if err != nil {
		return page, err
	}
	commentID, err := strconv.ParseInt(r.PathValue("cid"), 10, 64)
	if err != nil || commentID <= 0 {
		return page, store.ErrNotFound
	}
	page.Comment = FindReply(page.Thread, commentID)
	if page.Comment == nil {
		return page, store.ErrNotFound
	}
	return page, nil
}

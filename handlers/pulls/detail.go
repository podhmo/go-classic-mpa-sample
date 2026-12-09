package pulls

import (
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
)

type pullDetailPage struct {
	layout.Base
	PR             *models.PullRequest
	Commits        []gitrepo.Commit
	Merge          *gitrepo.MergeCheck
	PinNeedsRepair bool
	PinRepairable  bool
	Comments       []*models.PullComment
	Comment        *models.PullComment
	CommentDraft   string
	CommentError   string
}

func requirePull(r *lweb.Request) (*models.PullRequest, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return nil, sql.ErrNoRows
	}
	return pullload.PullByID(r, id)
}

func loadPullView(r *lweb.Request, pr *models.PullRequest) (commits []gitrepo.Commit, check *gitrepo.MergeCheck) {
	repo := services.From(r).Pulls
	from, to := pullgit.DiffRange(pr)
	open := pr.Open()
	if open {
		baseSHA, headSHA, err := repo.RevParsePair(r.Context(), pr.BaseRef, pr.HeadRef)
		if err != nil {
			log.Printf("laravelapp: pulls: resolve refs #%d: %v", pr.ID, err)
			return nil, nil
		}
		from, to = baseSHA, headSHA
	}
	if c, err := repo.Log(r.Context(), from, to); err == nil {
		commits = c
	} else {
		log.Printf("laravelapp: pulls: log %s..%s: %v", from, to, err)
	}
	if open {
		if mc, err := repo.CheckMergeResolved(r.Context(), from, to); err == nil {
			check = mc
		} else {
			log.Printf("laravelapp: pulls: check merge #%d: %v", pr.ID, err)
		}
	}
	return commits, check
}

func pinRepairState(r *lweb.Request, pr *models.PullRequest) (needs, repairable bool) {
	repo := services.From(r).Pulls
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHAValue()
	}
	needs, _, err := repo.PinRepairState(r.Context(), pr.ID, expected)
	if err != nil || !needs {
		return needs, false
	}
	if pr.Open() {
		_, err = repo.RevParse(r.Context(), pr.HeadRef)
		return true, err == nil
	}
	return true, expected != ""
}

func detailPage(r *lweb.Request) (pullDetailPage, error) {
	base, err := page(r)
	if err != nil {
		return pullDetailPage{}, err
	}
	pr, err := requirePull(r)
	if err != nil {
		return pullDetailPage{}, err
	}
	comments, err := pullload.ListComments(r, pr.ID)
	if err != nil {
		return pullDetailPage{}, err
	}
	commits, check := loadPullView(r, pr)
	pinNeeds, pinRepairable := pinRepairState(r, pr)
	return pullDetailPage{
		Base:           base,
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		Comments:       comments,
	}, nil
}

func Show(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.show", page)
}

func ArticleFragment(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.show", page).Fragment("pr_article")
}

func parsePullCommentIDs(r *lweb.Request) (map[int64]bool, error) {
	raw, present := r.URL.Query()["ids"]
	if !present {
		return nil, nil
	}
	ids := map[int64]bool{}
	for _, part := range strings.Split(strings.Join(raw, ","), ",") {
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id < 1 {
			return nil, fmt.Errorf("invalid comment id %q", part)
		}
		ids[id] = true
	}
	return ids, nil
}

func filterPRComments(comments []*models.PullComment, ids map[int64]bool) []*models.PullComment {
	if ids == nil {
		return comments
	}
	out := comments[:0]
	for _, comment := range comments {
		if ids[comment.ID] {
			out = append(out, comment)
		}
	}
	return out
}

func CommentsFragment(r *lweb.Request) *lweb.Response {
	pr, err := requirePull(r)
	if err != nil {
		return pullerror.Error(err)
	}
	ids, err := parsePullCommentIDs(r)
	if err != nil {
		return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrInvalidIDs", nil)
	}
	comments, err := pullload.ListComments(r, pr.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	base, err := page(r)
	if err != nil {
		return pullerror.Error(err)
	}
	return lweb.View("pulls.show", pullDetailPage{
		Base:     base,
		PR:       pr,
		Comments: filterPRComments(comments, ids),
	}).Fragment("pr_comments_update")
}

func DetailEvents(r *lweb.Request) *lweb.Response {
	hub := services.From(r).Hub
	if hub == nil {
		return lweb.Abort(http.StatusNotFound)
	}
	pr, err := requirePull(r)
	if err != nil {
		return pullerror.Error(err)
	}
	ch, unsub := hub.Subscribe(events.PullRequestTopic(pr.ID))
	return lweb.EventStream{
		KeepAlive: 25 * time.Second,
		Stream: func(send func(lweb.Event) error) error {
			defer unsub()
			for {
				select {
				case <-r.Done():
					return nil
				case change := <-ch:
					if err := send(lweb.Event{Name: change.Kind, Data: change, ID: strconv.FormatInt(change.Seq, 10)}); err != nil {
						return err
					}
				}
			}
		},
	}.Response()
}

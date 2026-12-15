// Pull requests (docs/sketch/ja/pull-requests.md): PR rows are
// workspace-independent DB records whose code data (commits, diffs,
// mergeability) is computed live from the git repo while they are open.
// These routes mount only when web.New got a *gitrepo.Repo — repo-less
// deployments answer 404 via the catch-all and the nav link stays hidden.
//
//declscope:namespace pull

package web

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// pullListPage is the /pulls view model — the same filter-bar + pagination
// structure as the issue list, minus labels.
//
//declscope:shared
type pullListPage struct {
	Title           string
	Section         string
	Filter          store.PRListFilter
	Pulls           []*store.PullRequest
	Total           int
	Page            int
	TotalPages      int
	Pager           pagerData
	RangeStart      int
	RangeEnd        int
	HasActiveFilter bool
	Workspace       *store.Workspace // nav only — PRs have no workspace
	User            *store.User
}

// pullDetailPage is GET /pulls/{id}: conversation data from the DB plus
// live git data (commits, mergeability) computed while the PR is open.
//
//declscope:shared
type pullDetailPage struct {
	Title          string
	Section        string
	PR             *store.PullRequest
	Commits        []gitrepo.Commit
	Merge          *gitrepo.MergeCheck // nil when the probe could not run
	Comments       []*store.PRComment
	CommentDraft   string
	CommentError   string
	PinNeedsRepair bool
	PinRepairable  bool
	Workspace      *store.Workspace
	User           *store.User
}

// pullFormPage backs both /pulls/new (base/head selects editable) and
// /pulls/{id}/edit (title/body only — the ref pair is immutable, so the
// selects render as static text when PR is non-nil).
//
//declscope:shared
type pullFormPage struct {
	Title     string
	Heading   string
	Action    string
	Section   string
	PR        *store.PullRequest
	Refs      []gitrepo.RefName
	Current   string // repo's current branch — the create form's head default
	Input     store.PRInput
	Errors    pullFormErrors
	Workspace *store.Workspace
	User      *store.User
}

// pullFormErrors is the form's per-field error view — the store's
// FieldErrors map keeps lowercase keys while the template reads Title /
// Body / Refs, matching the issue/discussion form adapters.
type pullFormErrors struct {
	Title string
	Body  string
	Refs  string
}

func (e pullFormErrors) any() bool { return e.Title != "" || e.Body != "" || e.Refs != "" }

// pullMergePage is GET /pulls/{id}/merge — the confirmation page carrying
// the live mergeability probe; a failed POST re-renders it with Error.
//
//declscope:shared
type pullMergePage struct {
	Title     string
	Section   string
	PR        *store.PullRequest
	Check     *gitrepo.MergeCheck
	Error     string
	Workspace *store.Workspace
	User      *store.User
}

// pullFilesPage is GET /pulls/{id}/files — per-file diffs with per-line
// review-comment forms, plus the comments already anchored there.
//
//declscope:shared
type pullFilesPage struct {
	Title     string
	Section   string
	PR        *store.PullRequest
	Files     []pullFileView
	Open      *openLineComment // the single server-rendered line-comment form
	Error     string           // set when the diff could not be computed (e.g. refs gone)
	Workspace *store.Workspace
	User      *store.User
}

// openLineComment identifies the one row whose comment form is rendered.
// Keeping the form server-rendered avoids one hidden form per diff line.
//
//declscope:shared
type openLineComment struct {
	Path string
	Line int
	Side string
}

// pullFileView is one changed file: its diff split into numbered lines,
// the anchored review comments, and a sanitized anchor id for #links.
//
//declscope:shared
type pullFileView struct {
	Change       gitrepo.FileChange
	CommentPath  string // NewPath, or OldPath for deletions
	StatusLetter string // first letter of the name-status ("M","A","D","R")
	Anchor       string
	Binary       bool
	Truncated    bool // the captured patch prefix ended at gitrepo's output cap
	Lines        []diffLine
	Comments     []*store.PRComment
}

// diffLine is one parsed unified-diff row; Kind drives the CSS class and
// which side's line number the comment form anchors to.
//
//declscope:shared
type diffLine struct {
	Kind         string // "meta" | "hunk" | "ctx" | "add" | "del"
	OldNo        int
	NewNo        int
	Text         string
	CommentURL   string // GET that asks the server to render this row's form
	CommentPath  string
	CommentLine  int
	CommentSide  string
	CommentLabel string
	RowID        string
	OpenComment  bool
}

// parseUnifiedDiff splits a per-file diff into numbered lines. Numbers
// track the hunk headers: add/ctx carry the new (right) line number, del
// the old (left) one — the sides review comments anchor to.
func parseUnifiedDiff(diff string) []diffLine {
	var out []diffLine
	oldNo, newNo := 0, 0
	inHunks := false
	for line := range strings.Lines(diff) {
		line = strings.TrimRight(line, "\n")
		if strings.HasPrefix(line, "@@") {
			f := strings.Fields(line)
			if len(f) >= 3 {
				oldNo = hunkStart(f[1]) - 1
				newNo = hunkStart(f[2]) - 1
			}
			inHunks = true
			out = append(out, diffLine{Kind: "hunk", Text: line})
			continue
		}
		if !inHunks {
			out = append(out, diffLine{Kind: "meta", Text: line})
			continue
		}
		switch {
		case strings.HasPrefix(line, "+"):
			newNo++
			out = append(out, diffLine{Kind: "add", NewNo: newNo, Text: line})
		case strings.HasPrefix(line, "-"):
			oldNo++
			out = append(out, diffLine{Kind: "del", OldNo: oldNo, Text: line})
		case strings.HasPrefix(line, `\`):
			out = append(out, diffLine{Kind: "meta", Text: line})
		default:
			oldNo++
			newNo++
			out = append(out, diffLine{Kind: "ctx", OldNo: oldNo, NewNo: newNo, Text: line})
		}
	}
	return out
}

// hunkStart parses the start line of a "-a,b" or "+c,d" hunk range.
func hunkStart(field string) int {
	s := strings.TrimPrefix(strings.TrimPrefix(field, "-"), "+")
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(s)
	return n
}

// canonicalDiffPath is the path under which a file entry is displayed and
// right-side comments are anchored.
func canonicalDiffPath(ch gitrepo.FileChange) string {
	if ch.NewPath != "" {
		return ch.NewPath
	}
	return ch.OldPath
}

// splitUnifiedDiffs splits one whole-patch git diff into per-file patches.
// The whole patch is one git invocation; splitting it here avoids one git
// subprocess per changed file. Entry headers are matched against the known
// ChangedFiles set, which keeps paths containing spaces unambiguous.
func splitUnifiedDiffs(patch string, changes []gitrepo.FileChange) map[string]string {
	type candidate struct {
		header string
		path   string
	}
	var candidates []candidate
	for _, ch := range changes {
		oldPath := ch.OldPath
		newPath := ch.NewPath
		if oldPath == "" {
			oldPath = newPath
		}
		if newPath == "" {
			newPath = oldPath
		}
		candidates = append(candidates, candidate{
			header: "diff --git a/" + oldPath + " b/" + newPath,
			path:   canonicalDiffPath(ch),
		})
	}
	out := map[string]string{}
	var cur strings.Builder
	curPath := ""
	flush := func() {
		if curPath != "" {
			out[curPath] = cur.String()
		}
		cur.Reset()
	}
	fallback := 0
	for line := range strings.Lines(patch) {
		if strings.HasPrefix(line, "diff --git ") {
			flush()
			curPath = ""
			header := strings.TrimRight(line, "\n")
			for _, c := range candidates {
				if header == c.header {
					curPath = c.path
					break
				}
			}
			// Quoted or otherwise unusual paths still appear in the same
			// diff order as ChangedFiles; use that order as a fallback.
			if curPath == "" && fallback < len(changes) {
				curPath = canonicalDiffPath(changes[fallback])
			}
			fallback++
		}
		if curPath != "" {
			cur.WriteString(line)
		}
	}
	flush()
	return out
}

// parseOpenLineComment reads the GET parameters selecting the one row whose
// form this page render expands. Invalid input simply renders no form.
func parseOpenLineComment(q url.Values) *openLineComment {
	path := q.Get("path")
	line, _ := strconv.Atoi(q.Get("line"))
	side := q.Get("side")
	if side == "" {
		side = "right"
	}
	if path == "" || line < 1 || (side != "right" && side != "left") {
		return nil
	}
	return &openLineComment{Path: path, Line: line, Side: side}
}

// annotateDiffLines adds the per-row GET link and marks the selected row.
// The POST still carries path/line/side in hidden fields; only presentation
// of the form is controlled by the GET.
//
//declscope:shared
func annotateDiffLines(lines []diffLine, prID int64, ch gitrepo.FileChange, commentPath, anchor string, open *openLineComment, m *messages) {
	for i := range lines {
		line := &lines[i]
		path := commentPath
		lineNo := line.NewNo
		side := "right"
		labelFmt := m.CommentLinePh
		switch line.Kind {
		case "del":
			lineNo = line.OldNo
			side = "left"
			labelFmt = m.CommentLinePhLeft
			if ch.OldPath != "" {
				path = ch.OldPath
			}
		case "ctx", "add":
		default:
			continue
		}
		if lineNo < 1 {
			continue
		}
		q := url.Values{}
		q.Set("path", path)
		q.Set("line", strconv.Itoa(lineNo))
		q.Set("side", side)
		line.CommentURL = fmt.Sprintf("/pulls/%d/files?%s#%s", prID, q.Encode(), line.RowID)
		line.CommentPath = path
		line.CommentLine = lineNo
		line.CommentSide = side
		line.CommentLabel = fmt.Sprintf(labelFmt, path, lineNo)
		line.RowID = fmt.Sprintf("%s-L%d-%s", anchor, lineNo, side)
		line.OpenComment = open != nil && open.Path == path && open.Line == lineNo && open.Side == side
	}
}

// fileAnchor makes a stable element id for a file card so #links and
// post-comment redirects can land on it.
func fileAnchor(path string) string {
	var b strings.Builder
	for _, r := range path {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return "f-" + b.String()
}

// pullError maps store errors to responses — same shape as issueError.
func (h *handler) pullError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		h.notFound(w, r)
	case errors.Is(err, store.ErrVersionConflict):
		h.versionConflict(w, r)
	case errors.Is(err, store.ErrInvalidPRTransition):
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrPRTransitionH,
			msgFor(r).ErrPRTransitionM)
	case errors.Is(err, store.ErrMergeInProgress):
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrNotMergeableH,
			msgFor(r).ErrMergeInProgress)
	case errors.Is(err, store.ErrDuplicatePR):
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrDupPRH,
			msgFor(r).ErrDupPRM)
	case errors.Is(err, store.ErrSameRef):
		h.renderError(w, r, http.StatusUnprocessableEntity, msgFor(r).ErrSameRefH,
			msgFor(r).ErrSameRefM)
	default:
		h.internalError(w, r, err)
	}
}

// requirePull resolves /pulls/{id}; any failure already wrote a response.
func (h *handler) requirePull(w http.ResponseWriter, r *http.Request) (*store.PullRequest, bool) {
	id, ok := parseID(r)
	if !ok {
		h.notFound(w, r)
		return nil, false
	}
	pr, err := h.pullRequest.GetPullRequest(r.Context(), id)
	if err != nil {
		h.pullError(w, r, err)
		return nil, false
	}
	return pr, true
}

// pinRepairState detects a missing/stale pin without letting git probe
// failures take down the detail page. repairable is false when there is no
// commit left that a repair could point at.
func (h *handler) pinRepairState(ctx context.Context, pr *store.PullRequest) (needs, repairable bool, current string) {
	expected := ""
	if !pr.Open() {
		expected = pr.HeadSHA
	}
	needs, current, err := h.repo.PinRepairState(ctx, pr.ID, expected)
	if err != nil || !needs {
		return needs, false, current
	}
	if pr.Open() {
		_, err = h.repo.RevParse(ctx, pr.HeadRef)
		return true, err == nil, current
	}
	return true, expected != "", current
}

// pinRepairTarget resolves the commit a repair should protect.
func (h *handler) pinRepairTarget(ctx context.Context, pr *store.PullRequest) (string, error) {
	if pr.Open() {
		return h.repo.RevParse(ctx, pr.HeadRef)
	}
	return pr.HeadSHA, nil
}

// diffRange names the revisions a PR's code view covers: open PRs are live
// (the refs themselves), closed/merged ones are pinned to the SHAs recorded
// at close/merge so the view survives branch deletion.
func (h *handler) diffRange(pr *store.PullRequest) (from, to string) {
	if pr.Open() {
		return pr.BaseRef, pr.HeadRef
	}
	from, to = pr.MergeBaseSHA, pr.HeadSHA
	if from == "" {
		from = pr.BaseRef
	}
	if to == "" {
		to = gitrepo.PinRef(pr.ID)
	}
	return from, to
}

// filesRange is diffRange with GitHub's three-dot semantics for open
// pull requests: base-side commits that land after the merge-base are
// not part of what the head adds. pullFiles renders this range, so
// anchored-comment validation must accept exactly the same file set.
func (h *handler) filesRange(ctx context.Context, pr *store.PullRequest) (from, to string) {
	from, to = h.diffRange(pr)
	if pr.Open() {
		if mb, err := h.repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef); err == nil && mb != "" {
			from = mb
		}
	}
	return from, to
}

// listPulls serves GET /pulls with the same tab + filter-bar structure as
// the issue list (status open|closed|merged|all, q, sort, pagination).
func (h *handler) listPulls(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	filter := store.PRListFilter{
		Status: q.Get("status"),
		Query:  strings.TrimSpace(q.Get("q")),
		Sort:   q.Get("sort"),
	}
	switch filter.Status {
	case "open", "closed", "merged", "all":
	case "":
		filter.Status = "open"
	default:
		h.notFound(w, r)
		return
	}
	if filter.Sort != "oldest" {
		filter.Sort = "newest"
	}
	filter.Page = parsePageQuery(q.Get("page"))
	filter.PerPage = perPage
	pulls, total, err := h.pullRequest.ListPullRequests(r.Context(), filter)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	totalPages := (total + perPage - 1) / perPage
	if total > 0 && filter.Page > totalPages {
		filter.Page = totalPages
		pulls, total, err = h.pullRequest.ListPullRequests(r.Context(), filter)
		if err != nil {
			h.internalError(w, r, err)
			return
		}
	}
	page := pullListPage{
		Title:           msgFor(r).PullsTitle,
		Section:         "pulls",
		Filter:          filter,
		Pulls:           pulls,
		Total:           total,
		Page:            filter.Page,
		TotalPages:      totalPages,
		Pager:           newPager(filter.Page, totalPages, func(page int) string { return pullsURL(filter, page) }),
		RangeStart:      (filter.Page-1)*perPage + 1,
		RangeEnd:        (filter.Page-1)*perPage + len(pulls),
		HasActiveFilter: filter.Query != "" || filter.Status != "open" || filter.Sort != "newest",
		Workspace:       h.navWorkspace(r),
		User:            userFromContext(r.Context()),
	}
	h.r.renderPullList(w, http.StatusOK, page, localeFromContext(r.Context()))
}

// pullsURL keeps the pull-list filter but moves to another page. Empty
// optional parameters stay out of the URL instead of leaking `q=`.
func pullsURL(f store.PRListFilter, page int) string {
	f.Page = page
	v := url.Values{}
	v.Set("status", f.Status)
	if f.Query != "" {
		v.Set("q", f.Query)
	}
	v.Set("sort", f.Sort)
	if f.Page > 1 {
		v.Set("page", strconv.Itoa(f.Page))
	}
	return "/pulls?" + v.Encode()
}

// newPullForm serves GET /pulls/new with the repo's branches as base/head
// select options (head defaults to the current branch).
func (h *handler) newPullForm(w http.ResponseWriter, r *http.Request) {
	refs, err := h.repo.Refs(r.Context())
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	current, _ := h.repo.CurrentBranch(r.Context())
	var in store.PRInput
	// Base defaults to the conventional trunk rather than the first ref
	// alphabetically; head already defaults to the current branch.
	for _, want := range []string{"refs/heads/main", "refs/heads/master"} {
		for _, ref := range refs {
			if ref.Name == want {
				in.BaseRef = want
			}
		}
		if in.BaseRef != "" {
			break
		}
	}
	h.r.renderPullForm(w, http.StatusOK, pullFormPage{
		Title:     msgFor(r).NewPull,
		Heading:   msgFor(r).NewPull,
		Action:    "/pulls",
		Section:   "pulls",
		Refs:      refs,
		Current:   current,
		Input:     in,
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// createPull validates POST /pulls: both refs must exist in the repo, the
// head tip is pinned immediately (refs/zatudan/pr/<id>/head), and a
// duplicate open pair or a same-ref pair surfaces as its mapped error.
func (h *handler) createPull(w http.ResponseWriter, r *http.Request) {
	if !h.parseForm(w, r) {
		return
	}
	ctx := r.Context()
	in := store.PRInput{
		Title: strings.TrimSpace(r.PostFormValue("title")),
		Body:  strings.TrimSpace(r.PostFormValue("body")),
	}
	base, head := r.PostFormValue("base"), r.PostFormValue("head")
	var baseErr, headErr error
	if in.BaseRef, baseErr = h.repo.NormalizeRef(ctx, base); baseErr != nil {
		in.BaseRef = base
	}
	if in.HeadRef, headErr = h.repo.NormalizeRef(ctx, head); headErr != nil {
		in.HeadRef = head
	}
	normErr := errors.Join(baseErr, headErr)
	var ferrs pullFormErrors
	if fe := store.ValidatePullRequestInput(in); fe != nil {
		lang := localeFromContext(r.Context())
		ferrs.Title = fieldErrText(lang, "title", fe["title"])
		ferrs.Body = fieldErrText(lang, "body", fe["body"])
		ferrs.Refs = strings.TrimSpace(strings.Join([]string{fieldErrText(lang, "base", fe["base"]), fieldErrText(lang, "head", fe["head"])}, " "))
	}
	for _, err := range []error{baseErr, headErr} {
		if err != nil && !errors.Is(err, gitrepo.ErrBadRef) {
			h.internalError(w, r, err)
			return
		}
	}
	if normErr != nil {
		ferrs.Refs = msgFor(r).ErrRefsInvalid
	}
	if ferrs.any() {
		h.renderPullFormErr(w, r, http.StatusUnprocessableEntity, in, ferrs)
		return
	}
	var shaErr error
	if in.BaseSHA, shaErr = h.repo.RevParse(ctx, in.BaseRef); shaErr != nil {
		h.internalError(w, r, shaErr)
		return
	}
	if in.HeadSHA, shaErr = h.repo.RevParse(ctx, in.HeadRef); shaErr != nil {
		h.internalError(w, r, shaErr)
		return
	}
	var authorID int64
	if u := userFromContext(ctx); u != nil {
		authorID = u.ID
	}
	headSHA := in.HeadSHA
	id, err := h.pullRequest.CreatePullRequest(ctx, in, authorID, func(prID int64) error {
		return h.repo.PinHead(ctx, prID, headSHA)
	})
	if err != nil {
		if id == 0 || !errors.Is(err, store.ErrPinFailed) {
			h.pullError(w, r, err)
			return
		}
		log.Printf("web: pulls: pin #%d on create: %v", id, err)
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", id))
}

// renderPullFormErr re-renders the create/edit form with field errors.
func (h *handler) renderPullFormErr(w http.ResponseWriter, r *http.Request, status int, in store.PRInput, errs pullFormErrors) {
	refs, _ := h.repo.Refs(r.Context())
	h.r.renderPullForm(w, status, pullFormPage{
		Title:     msgFor(r).NewPull,
		Heading:   msgFor(r).NewPull,
		Action:    "/pulls",
		Section:   "pulls",
		Refs:      refs,
		Input:     in,
		Errors:    errs,
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// loadPullView gathers the live git data the detail/files pages need:
// commits and (for open PRs) the mergeability probe. Git failures degrade
// to empty results — a deleted head branch must not take the page down.
func (h *handler) loadPullView(r *http.Request, pr *store.PullRequest) (commits []gitrepo.Commit, check *gitrepo.MergeCheck) {
	from, to := h.diffRange(pr)
	open := pr.Open()
	if open {
		baseSHA, headSHA, err := h.repo.RevParsePair(r.Context(), pr.BaseRef, pr.HeadRef)
		if err != nil {
			log.Printf("web: pulls: resolve refs #%d: %v", pr.ID, err)
			return nil, nil
		}
		from, to = baseSHA, headSHA
	}
	if c, err := h.repo.Log(r.Context(), from, to); err == nil {
		commits = c
	} else {
		log.Printf("web: pulls: log %s..%s: %v", from, to, err)
	}
	if open {
		if mc, err := h.repo.CheckMergeResolved(r.Context(), from, to); err == nil {
			check = mc
		} else {
			log.Printf("web: pulls: check merge #%d: %v", pr.ID, err)
		}
	}
	return commits, check
}

// pullDetail serves GET /pulls/{id} — the PR card plus the comment
// timeline with live-update wiring.
func (h *handler) pullDetail(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	commits, check := h.loadPullView(r, pr)
	pinNeeds, pinRepairable, _ := h.pinRepairState(r.Context(), pr)
	h.r.renderPullDetail(w, http.StatusOK, pullDetailPage{
		Title:          pr.Title,
		Section:        "pulls",
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		Comments:       comments,
		Workspace:      h.navWorkspace(r),
		User:           userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// editPullForm serves GET /pulls/{id}/edit — title/body only; the base/head
// pair is part of the PR's identity and immutable.
func (h *handler) editPullForm(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	h.r.renderPullForm(w, http.StatusOK, pullFormPage{
		Title:     fmt.Sprintf(msgFor(r).EditPull, pr.ID),
		Heading:   fmt.Sprintf(msgFor(r).EditPull, pr.ID),
		Action:    fmt.Sprintf("/pulls/%d/edit", pr.ID),
		Section:   "pulls",
		PR:        pr,
		Input:     store.PRInput{Title: pr.Title, Body: pr.Body, ExpectedVersion: pr.Version},
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// updatePull applies the edit and returns to the detail page.
func (h *handler) updatePull(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	in := store.PRInput{
		BaseRef:         pr.BaseRef,
		HeadRef:         pr.HeadRef,
		Title:           strings.TrimSpace(r.PostFormValue("title")),
		Body:            strings.TrimSpace(r.PostFormValue("body")),
		ExpectedVersion: formVersion(r),
	}
	if fe := store.ValidatePullRequestInput(in); len(fe) > 0 {
		lang := localeFromContext(r.Context())
		ferrs := pullFormErrors{Title: fieldErrText(lang, "title", fe["title"]), Body: fieldErrText(lang, "body", fe["body"]),
			Refs: strings.TrimSpace(strings.Join([]string{fieldErrText(lang, "base", fe["base"]), fieldErrText(lang, "head", fe["head"])}, " "))}
		h.r.renderPullForm(w, http.StatusUnprocessableEntity, pullFormPage{
			Title:     fmt.Sprintf(msgFor(r).EditPull, pr.ID),
			Heading:   fmt.Sprintf(msgFor(r).EditPull, pr.ID),
			Action:    fmt.Sprintf("/pulls/%d/edit", pr.ID),
			Section:   "pulls",
			PR:        pr,
			Input:     in,
			Errors:    ferrs,
			Workspace: h.navWorkspace(r),
			User:      userFromContext(r.Context()),
		}, localeFromContext(r.Context()))

		return
	}
	if err := h.pullRequest.UpdatePullRequest(r.Context(), pr.ID, in); err != nil {
		h.pullError(w, r, err)
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
}

// pullFiles serves GET /pulls/{id}/files — the changed-files view with
// per-line comment forms.
func (h *handler) pullFiles(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	byPath := map[string][]*store.PRComment{}
	for _, c := range comments {
		if c.Anchored() {
			byPath[c.Path] = append(byPath[c.Path], c)
		}
	}
	page := pullFilesPage{
		Title:     fmt.Sprintf(msgFor(r).FilesChangedTitle, pr.Title),
		Section:   "pulls",
		PR:        pr,
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}
	from, to := h.filesRange(r.Context(), pr)
	changed, err := h.repo.ChangedFiles(r.Context(), from, to)
	if err != nil {
		// A deleted head (or an empty recorded range) degrades the page
		// to a notice rather than a 500 — the conversation still reads.
		log.Printf("web: pulls: changed files #%d: %v", pr.ID, err)
		page.Error = msgFor(r).ErrDiffCompute
		h.r.renderPullFiles(w, http.StatusOK, page, localeFromContext(r.Context()))
		return
	}
	open := parseOpenLineComment(r.URL.Query())
	page.Open = open
	patch, truncated, diffErr := h.repo.Diff(r.Context(), from, to)
	if diffErr != nil {
		log.Printf("web: pulls: diff #%d: %v", pr.ID, diffErr)
	}
	diffs := splitUnifiedDiffs(patch, changed)
	truncatedFiles := map[string]bool{}
	if truncated {
		// The combined patch shares gitrepo's 8 MiB output cap across all
		// files. Falling back to per-file patches preserves the old behavior
		// for very large PRs; the normal path still uses one git invocation.
		log.Printf("web: pulls: diff #%d: combined output truncated; using per-file diffs", pr.ID)
		diffs = map[string]string{}
		for _, ch := range changed {
			path := canonicalDiffPath(ch)
			paths := []string{path}
			if ch.OldPath != "" && ch.OldPath != path {
				paths = append(paths, ch.OldPath)
			}
			diff, fileTruncated, err := h.repo.Diff(r.Context(), from, to, paths...)
			if err != nil {
				log.Printf("web: pulls: diff #%d %s: %v", pr.ID, path, err)
				continue
			}
			diffs[path] = diff
			truncatedFiles[path] = fileTruncated
		}
	}
	m := msgFor(r)
	for _, ch := range changed {
		path := canonicalDiffPath(ch)
		fv := pullFileView{
			Change:       ch,
			CommentPath:  path,
			StatusLetter: strings.ToUpper(string(ch.Status[0])),
			Anchor:       fileAnchor(path),
			Truncated:    truncatedFiles[path],
			Comments:     byPath[path],
		}
		// Left-side comments on a renamed file carry its old path;
		// merging the two lists must keep the timeline chronological.
		if ch.OldPath != "" && ch.OldPath != path {
			fv.Comments = append(fv.Comments, byPath[ch.OldPath]...)
			slices.SortFunc(fv.Comments, func(a, b *store.PRComment) int {
				return a.CreatedAt.Compare(b.CreatedAt)
			})
		}
		diff := diffs[path]
		if strings.Contains(diff, "\nBinary files ") {
			fv.Binary = true
		} else {
			fv.Lines = parseUnifiedDiff(diff)
			annotateDiffLines(fv.Lines, pr.ID, ch, path, fv.Anchor, open, m)
		}
		page.Files = append(page.Files, fv)
	}
	h.r.renderPullFiles(w, http.StatusOK, page, localeFromContext(r.Context()))
}

// createPRComment posts to /pulls/{id}/comments — a plain conversation
// comment, or a review comment when path/line/side fields are set (the
// anchor sha + surrounding snippet are snapshotted so the reference
// survives later pushes and gc).
func (h *handler) createPRComment(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	ctx := r.Context()
	in := store.PRCommentInput{Body: strings.TrimSpace(r.PostFormValue("body"))}
	if fe := store.ValidateCommentBody(in.Body); fe.Code != "" {
		h.renderPullDetailErr(w, r, http.StatusUnprocessableEntity, pr, in.Body, fieldErrText(localeFromContext(r.Context()), "body", fe))
		return
	}
	if path := r.PostFormValue("path"); path != "" {
		line, _ := strconv.Atoi(r.PostFormValue("line"))
		side := r.PostFormValue("side")
		if err := gitrepo.ValidatePath(path); err != nil || line < 1 ||
			(side != "" && side != "right" && side != "left") {
			h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH,
				msgFor(r).ErrAnchorInvalid)
			return
		}
		if side == "" {
			side = "right"
		}
		// The comment must anchor to a file the PR touches — accepting
		// any repo path would let anyone post snippets of unrelated files.
		from, to := h.filesRange(ctx, pr)
		changes, cherr := h.repo.ChangedFiles(ctx, from, to)
		inDiff := false
		if cherr == nil {
			for _, c := range changes {
				if c.NewPath == path || c.OldPath == path {
					inDiff = true
					break
				}
			}
		}
		if cherr != nil || !inDiff {
			h.renderError(w, r, http.StatusUnprocessableEntity, msgFor(r).ErrUnprocessableH,
				msgFor(r).ErrAnchorPath)
			return
		}
		in.Path, in.Line, in.Side = path, line, side
		// Anchor to the head tip: live ref while open (branches still
		// move), the recorded sha once closed/merged.
		anchorSHA := pr.HeadSHA
		if pr.Open() {
			if sha, err := h.repo.RevParse(ctx, pr.HeadRef); err == nil {
				anchorSHA = sha
			}
		}
		in.AnchorSHA = anchorSHA
		// The snippet comes from the blob the comment anchors to: the
		// head side for "right", the merge-base (old) side for "left".
		snippetSHA := anchorSHA
		if side == "left" {
			snippetSHA = pr.MergeBaseSHA
			if pr.Open() {
				if mb, err := h.repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef); err == nil {
					snippetSHA = mb
				}
			}
		}
		if snippetSHA != "" {
			if snippet, _, err := h.repo.Snippet(ctx, snippetSHA, path, line, 2); err == nil {
				in.DiffSnippet = snippet
			}
		}
	}
	var authorID int64
	if u := userFromContext(ctx); u != nil {
		authorID = u.ID
	}
	id, err := h.pullRequest.CreatePRComment(ctx, pr.ID, in, authorID)
	if err != nil {
		if errors.Is(err, store.ErrInvalidAnchor) {
			h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH,
				msgFor(r).ErrAnchorInvalid)
			return
		}
		h.pullError(w, r, err)
		return
	}
	if wantsPartial(r) {
		h.renderPullCommentAppend(w, r, pr, id)
		return
	}
	if in.Path != "" || r.PostFormValue("back") == "files" {
		redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d/files#comment-%d", pr.ID, id))
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, id))
}

// renderPullDetailErr re-renders the detail page with the comment form's
// error — mirroring the issue page's CommentDraft/CommentError flow.
func (h *handler) renderPullDetailErr(w http.ResponseWriter, r *http.Request, status int, pr *store.PullRequest, draft, msg string) {
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	commits, check := h.loadPullView(r, pr)
	pinNeeds, pinRepairable, _ := h.pinRepairState(r.Context(), pr)
	h.r.renderPullDetail(w, status, pullDetailPage{
		Title:          pr.Title,
		Section:        "pulls",
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		Comments:       comments,
		CommentDraft:   draft,
		CommentError:   msg,
		Workspace:      h.navWorkspace(r),
		User:           userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// renderPullCommentAppend answers a partial comment POST with the append
// fragment: header meta (updated_at bumped) plus the new comment <li>.
func (h *handler) renderPullCommentAppend(w http.ResponseWriter, r *http.Request, pr *store.PullRequest, commentID int64) {
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	var c *store.PRComment
	for _, x := range comments {
		if x.ID == commentID {
			c = x
			break
		}
	}
	if c == nil {
		h.notFound(w, r)
		return
	}
	h.r.renderFragment(w, "pull_detail", "pr_comment_append", http.StatusOK, dict("PR", pr, "Comment", c, "Workspace", h.navWorkspace(r)), localeFromContext(r.Context()))

}

// requirePRComment resolves /pulls/{id}/comments/{cid}.
func (h *handler) requirePRComment(w http.ResponseWriter, r *http.Request) (*store.PullRequest, *store.PRComment, bool) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return nil, nil, false
	}
	cid, ok := parseSubID(r, "cid")
	if !ok {
		h.notFound(w, r)
		return nil, nil, false
	}
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return nil, nil, false
	}
	for _, c := range comments {
		if c.ID == cid {
			return pr, c, true
		}
	}
	h.notFound(w, r)
	return nil, nil, false
}

// editPRCommentForm renders the comment's edit page (shared comment_edit
// template; the URLs point back into /pulls).
func (h *handler) editPRCommentForm(w http.ResponseWriter, r *http.Request) {
	pr, c, ok := h.requirePRComment(w, r)
	if !ok {
		return
	}
	h.r.renderCommentEdit(w, http.StatusOK, commentEditPage{
		Title:     fmt.Sprintf(msgFor(r).EditComment, c.ID),
		Heading:   fmt.Sprintf(msgFor(r).EditComment, c.ID),
		Action:    fmt.Sprintf("/pulls/%d/comments/%d/edit", pr.ID, c.ID),
		CancelURL: fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, c.ID),
		Body:      c.Body,
		Version:   c.Version,
		Section:   "pulls",
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// updatePRComment applies the edit and returns to the comment's anchor.
func (h *handler) updatePRComment(w http.ResponseWriter, r *http.Request) {
	pr, c, ok := h.requirePRComment(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	body := strings.TrimSpace(r.PostFormValue("body"))
	cancelURL := fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, c.ID)
	if fe := store.ValidateCommentBody(body); fe.Code != "" {
		h.r.renderCommentEdit(w, http.StatusUnprocessableEntity, commentEditPage{
			Title:     fmt.Sprintf(msgFor(r).EditComment, c.ID),
			Heading:   fmt.Sprintf(msgFor(r).EditComment, c.ID),
			Action:    fmt.Sprintf("/pulls/%d/comments/%d/edit", pr.ID, c.ID),
			CancelURL: cancelURL,
			Body:      body,
			Version:   formVersion(r),
			Error:     fieldErrText(localeFromContext(r.Context()), "body", fe),
			Section:   "pulls",
			Workspace: h.navWorkspace(r),
			User:      userFromContext(r.Context()),
		}, localeFromContext(r.Context()))

		return
	}
	if err := h.pullRequest.UpdatePRCommentVersion(r.Context(), pr.ID, c.ID, body, formVersion(r)); err != nil {
		h.pullError(w, r, err)
		return
	}
	redirectSeeOther(w, r, cancelURL)
}

// confirmDeletePRComment renders the delete confirmation page.
func (h *handler) confirmDeletePRComment(w http.ResponseWriter, r *http.Request) {
	pr, c, ok := h.requirePRComment(w, r)
	if !ok {
		return
	}
	h.r.renderCommentDelete(w, http.StatusOK, commentDeletePage{
		Title:     fmt.Sprintf(msgFor(r).DeleteComment, c.ID),
		Heading:   fmt.Sprintf(msgFor(r).DeleteComment, c.ID),
		Noun:      "comment",
		Preview:   excerpt(c.Body),
		Action:    fmt.Sprintf("/pulls/%d/comments/%d/delete", pr.ID, c.ID),
		CancelURL: fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, c.ID),
		Section:   "pulls",
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// deletePRComment removes the row and returns to the detail page.
func (h *handler) deletePRComment(w http.ResponseWriter, r *http.Request) {
	pr, c, ok := h.requirePRComment(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	if err := h.pullRequest.DeletePRComment(r.Context(), pr.ID, c.ID); err != nil {
		h.pullError(w, r, err)
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
}

func (h *handler) hidePRComment(w http.ResponseWriter, r *http.Request) {
	h.setPRCommentHidden(w, r, true)
}

func (h *handler) unhidePRComment(w http.ResponseWriter, r *http.Request) {
	h.setPRCommentHidden(w, r, false)
}

// setPRCommentHidden is the shared body of hide/unhide — the <li>
// re-renders for the partial swap like every other comment kind.
func (h *handler) setPRCommentHidden(w http.ResponseWriter, r *http.Request, hide bool) {
	pr, c, ok := h.requirePRComment(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	reason := ""
	if hide {
		reason = r.PostFormValue("reason")
		if !store.ValidHideReason(reason) {
			h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH, msgFor(r).ErrHideReason)
			return
		}
	}
	if err := h.pullRequest.SetPRCommentHidden(r.Context(), pr.ID, c.ID, reason); err != nil {
		h.pullError(w, r, err)
		return
	}
	if wantsPartial(r) {
		comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
		if err != nil {
			h.internalError(w, r, err)
			return
		}
		var nc *store.PRComment
		for _, x := range comments {
			if x.ID == c.ID {
				nc = x
				break
			}
		}
		if nc == nil {
			h.notFound(w, r)
			return
		}
		h.r.renderFragment(w, "pull_detail", "pr_comment", http.StatusOK, dict("C", nc, "PR", pr), localeFromContext(r.Context()))

		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d#comment-%d", pr.ID, c.ID))
}

// updatePullStatus applies POST /pulls/{id}/status — close records the
// final head/merge-base resolution (and pins the head) so a closed PR's
// diff view survives branch deletion; reopen clears it back.
func (h *handler) updatePullStatus(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	ctx := r.Context()
	switch r.PostFormValue("status") {
	case "closed":
		if !pr.Open() {
			// Stale resubmission: reject before touching git so a reused
			// head branch cannot repoint the archived pin (the store
			// would reject the transition only afterward).
			h.renderError(w, r, http.StatusConflict, msgFor(r).ErrPRTransitionH,
				msgFor(r).ErrCloseOnlyM)
			return
		}
		headSHA, err := h.repo.RevParse(ctx, pr.HeadRef)
		if err != nil {
			headSHA = "" // head may be deleted already — close anyway
		}
		if headSHA != "" {
			// The pin is what keeps the recorded commits reachable; a
			// failed update means closing would archive the wrong sha.
			if err := h.repo.UpdatePin(ctx, pr.ID, headSHA); err != nil {
				h.pullError(w, r, err)
				return
			}
		}
		mergeBase, _ := h.repo.MergeBase(ctx, pr.BaseRef, pr.HeadRef)
		if err := h.pullRequest.ClosePullRequest(ctx, pr.ID, headSHA, mergeBase); err != nil {
			h.pullError(w, r, err)
			return
		}
	case "open":
		if err := h.pullRequest.ReopenPullRequest(ctx, pr.ID); err != nil {
			h.pullError(w, r, err)
			return
		}
	default:
		h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH, msgFor(r).ErrUnknownStatus)
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
}

// repairPullPin applies POST /pulls/{id}/repair-pin. It is idempotent:
// a healthy pin redirects without a git write.
func (h *handler) repairPullPin(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	ctx := r.Context()
	needs, _, current := h.pinRepairState(ctx, pr)
	if !needs {
		redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
		return
	}
	target, err := h.pinRepairTarget(ctx, pr)
	if err != nil || target == "" {
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrNotMergeableH, msgFor(r).ErrPinUnrepairable)
		return
	}
	if err := h.repo.RepairPin(ctx, pr.ID, target, current); err != nil {
		if errors.Is(err, gitrepo.ErrConcurrentUpdate) {
			h.renderError(w, r, http.StatusConflict, msgFor(r).ErrNotMergeableH, msgFor(r).ErrPinConflict)
			return
		}
		h.pullError(w, r, err)
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
}

// mergePullForm serves GET /pulls/{id}/merge — the confirmation page with
// the live conflict preview and the merge-method choice.
func (h *handler) mergePullForm(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !pr.Open() {
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrNotMergeableH,
			msgFor(r).ErrMergeOnlyM)
		return
	}
	check, err := h.repo.CheckMerge(r.Context(), pr.BaseRef, pr.HeadRef)
	if err != nil {
		check = nil // probe failure still shows the page — degraded
		log.Printf("web: pulls: check merge #%d: %v", pr.ID, err)
	}
	h.r.renderPullMerge(w, http.StatusOK, pullMergePage{
		Title:     fmt.Sprintf(msgFor(r).MergePull, pr.ID),
		Section:   "pulls",
		PR:        pr,
		Check:     check,
		Workspace: h.navWorkspace(r),
		User:      userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// mergePull applies POST /pulls/{id}/merge: git-side merge first (all
// pre-flight checks live in gitrepo.Merge), then the DB records the
// result. Conflicts and concurrent updates re-render the confirm page.
func (h *handler) mergePull(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	if !h.parseForm(w, r) {
		return
	}
	ctx := r.Context()
	if !pr.Open() {
		h.renderError(w, r, http.StatusConflict, msgFor(r).ErrNotMergeableH,
			msgFor(r).ErrMergeOnlyM)
		return
	}
	method := gitrepo.MergeMethod(r.PostFormValue("method"))
	if !method.Valid() {
		h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH, msgFor(r).ErrUnknownMethod)
		return
	}
	msg := ""
	if method == gitrepo.MethodSquash {
		msg = fmt.Sprintf("%s (#%d)", pr.Title, pr.ID)
	}
	token, err := h.pullRequest.ReserveMerge(ctx, pr.ID)
	if err != nil {
		h.pullError(w, r, err)
		return
	}
	defer func() {
		releaseCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.pullRequest.ReleaseMerge(releaseCtx, pr.ID, token); err != nil {
			log.Printf("web: pulls: release merge reservation #%d: %v", pr.ID, err)
		}
	}()
	mergeCtx, stopMerge := context.WithTimeout(ctx, store.MergeGitTimeout)
	res, err := h.repo.Merge(mergeCtx, pr.BaseRef, pr.HeadRef, method, msg)
	stopMerge()
	if err != nil {
		var ce *gitrepo.ConflictError
		var de *gitrepo.DirtyWorktreeError
		errMsg := ""
		switch {
		case errors.As(err, &ce):
			errMsg = fmt.Sprintf(msgFor(r).ErrMergeConflict, strings.Join(ce.Files, ", "))
		case errors.As(err, &de):
			errMsg = msgFor(r).ErrDirtyWorktree
		case errors.Is(err, gitrepo.ErrConcurrentUpdate):
			errMsg = msgFor(r).ErrBaseMoved
		default:
			h.internalError(w, r, err)
			return
		}
		check, _ := h.repo.CheckMerge(ctx, pr.BaseRef, pr.HeadRef)
		h.r.renderPullMerge(w, http.StatusConflict, pullMergePage{
			Title:     fmt.Sprintf(msgFor(r).MergePull, pr.ID),
			Section:   "pulls",
			PR:        pr,
			Check:     check,
			Error:     errMsg,
			Workspace: h.navWorkspace(r),
			User:      userFromContext(r.Context()),
		}, localeFromContext(r.Context()))

		return
	}
	// Pin the head tip Merge resolved — squash/rebase leave the head
	// commits dangling on the feature branch and the pin is what keeps
	// them reachable once that branch is deleted. The merge itself is
	// already committed to git at this point, so a pin failure is
	// logged rather than reported as a failed merge.
	if err := h.repo.UpdatePin(ctx, pr.ID, res.HeadSHA); err != nil {
		log.Printf("web: pulls: pin #%d on merge: %v", pr.ID, err)
	}
	if err := h.pullRequest.MarkMergedWithReservation(ctx, pr.ID, store.PRMergeInfo{
		MergeSHA:     res.MergeSHA,
		MergeMethod:  string(res.Method),
		HeadSHA:      res.HeadSHA,
		MergeBaseSHA: res.MergeBaseSHA,
	}, token); err != nil {
		h.pullError(w, r, err)
		return
	}
	redirectSeeOther(w, r, fmt.Sprintf("/pulls/%d", pr.ID))
}

// pullEvents streams changes for one pull request as text/event-stream.
func (h *handler) pullEvents(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	h.streamEvents(w, r, events.PullRequestTopic(pr.ID))
}

// pullCommentsFragment serves GET /pulls/{id}/fragments/comments — ?ids=
// picks a subset, no parameter returns the whole timeline (resync).
func (h *handler) pullCommentsFragment(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	ids, err := parseIDSet(r)
	if err != nil {
		h.renderError(w, r, http.StatusBadRequest, msgFor(r).ErrBadRequestH, msgFor(r).ErrInvalidIDs)
		return
	}
	comments, err := h.pullRequest.ListPRComments(r.Context(), pr.ID)
	if err != nil {
		h.internalError(w, r, err)
		return
	}
	out := filterByID(comments, ids, func(c *store.PRComment) int64 { return c.ID })
	h.r.renderFragment(w, "pull_detail", "pr_comments_update", http.StatusOK, dict("PR", pr, "Comments", out), localeFromContext(r.Context()))

}

// pullArticleFragment serves GET /pulls/{id}/fragments/article — the whole
// PR card for status/edit live swaps.
func (h *handler) pullArticleFragment(w http.ResponseWriter, r *http.Request) {
	pr, ok := h.requirePull(w, r)
	if !ok {
		return
	}
	commits, check := h.loadPullView(r, pr)
	pinNeeds, pinRepairable, _ := h.pinRepairState(r.Context(), pr)
	h.r.renderFragment(w, "pull_detail", "pr_article", http.StatusOK, pullDetailPage{
		PR:             pr,
		Commits:        commits,
		Merge:          check,
		PinNeedsRepair: pinNeeds,
		PinRepairable:  pinRepairable,
		User:           userFromContext(r.Context()),
	}, localeFromContext(r.Context()))

}

// registerPullRoutes owns this feature's route registration. New assembles feature
// registration entrypoints without knowing each handler method.
//
//declscope:shared
func (h *handler) registerPullRoutes(mux *http.ServeMux) {
	// Pull requests — workspace-independent, mounted only with a repo.
	mux.HandleFunc("GET /pulls", h.listPulls)
	mux.HandleFunc("GET /pulls/new", h.newPullForm)
	mux.HandleFunc("POST /pulls", h.createPull)
	mux.HandleFunc("GET /pulls/{id}", h.pullDetail)
	mux.HandleFunc("GET /pulls/{id}/edit", h.editPullForm)
	mux.HandleFunc("POST /pulls/{id}/edit", h.updatePull)
	mux.HandleFunc("GET /pulls/{id}/files", h.pullFiles)
	mux.HandleFunc("POST /pulls/{id}/comments", h.createPRComment)
	mux.HandleFunc("GET /pulls/{id}/comments/{cid}/edit", h.editPRCommentForm)
	mux.HandleFunc("POST /pulls/{id}/comments/{cid}/edit", h.updatePRComment)
	mux.HandleFunc("GET /pulls/{id}/comments/{cid}/delete", h.confirmDeletePRComment)
	mux.HandleFunc("POST /pulls/{id}/comments/{cid}/delete", h.deletePRComment)
	mux.HandleFunc("POST /pulls/{id}/comments/{cid}/hide", h.hidePRComment)
	mux.HandleFunc("POST /pulls/{id}/comments/{cid}/unhide", h.unhidePRComment)
	mux.HandleFunc("POST /pulls/{id}/status", h.updatePullStatus)
	mux.HandleFunc("POST /pulls/{id}/repair-pin", h.repairPullPin)
	mux.HandleFunc("GET /pulls/{id}/merge", h.mergePullForm)
	mux.HandleFunc("POST /pulls/{id}/merge", h.mergePull)
	mux.HandleFunc("GET /pulls/{id}/events", h.pullEvents)
	mux.HandleFunc("GET /pulls/{id}/fragments/comments", h.pullCommentsFragment)
	mux.HandleFunc("GET /pulls/{id}/fragments/article", h.pullArticleFragment)
}

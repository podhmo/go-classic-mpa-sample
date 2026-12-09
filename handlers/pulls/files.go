package pulls

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/support/apperror"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
)

type pullFilesPage struct {
	layout.Base
	PR    *store.PullRequest
	Files []pullFileView
	Open  *openLineComment
	Error string
}

type openLineComment struct {
	Path string
	Line int
	Side string
}

type pullFileView struct {
	Change       gitrepo.FileChange
	CommentPath  string
	StatusLetter string
	Anchor       string
	Binary       bool
	Truncated    bool
	Lines        []diffLine
	Comments     []*store.PRComment
}

type diffLine struct {
	Kind         string
	OldNo        int
	NewNo        int
	Text         string
	CommentURL   string
	CommentPath  string
	CommentLine  int
	CommentSide  string
	CommentLabel string
	RowID        string
	OpenComment  bool
}

type pullCommentInput struct {
	Body string `json:"body"`
	Path string `json:"path"`
	Line string `json:"line"`
	Side string `json:"side"`
	Back string `json:"back"`

	lang string
}

func (f *pullCommentInput) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Body,
			rule.Required.Message(legacyweb.MessageText(f.lang, "BodyRequired")),
			rule.Max(store.MaxBodyRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "body"), store.MaxBodyRunes)),
		),
	)
}

func (h *Handlers) filesRange(r *lweb.Request, pr *store.PullRequest) (from, to string) {
	from, to = pullDiffRange(pr)
	if pr.Open() {
		if mb, err := h.repo.MergeBase(r.Context(), pr.BaseRef, pr.HeadRef); err == nil && mb != "" {
			from = mb
		}
	}
	return from, to
}

func (h *Handlers) Files(r *lweb.Request) *lweb.Response {
	base, err := h.page(r)
	if err != nil {
		return pullerror.Error(err)
	}
	pr, err := h.requirePull(r)
	if err != nil {
		return pullerror.Error(err)
	}
	comments, err := h.store.ListPRComments(r, pr.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	byPath := map[string][]*store.PRComment{}
	for _, comment := range comments {
		if comment.Anchored() {
			byPath[comment.Path] = append(byPath[comment.Path], comment)
		}
	}
	page := pullFilesPage{Base: base, PR: pr}
	from, to := h.filesRange(r, pr)
	changed, err := h.repo.ChangedFiles(r.Context(), from, to)
	lang := i18n.StateFrom(r.Context()).Lang
	if err != nil {
		log.Printf("laravelapp: pulls: changed files #%d: %v", pr.ID, err)
		page.Error = legacyweb.MessageText(lang, "ErrDiffCompute")
		return lweb.View("pulls.files", page)
	}
	open := parseOpenLineComment(r.URL.Query())
	page.Open = open
	patch, truncated, diffErr := h.repo.Diff(r.Context(), from, to)
	if diffErr != nil {
		log.Printf("laravelapp: pulls: diff #%d: %v", pr.ID, diffErr)
	}
	diffs := splitUnifiedDiffs(patch, changed)
	truncatedFiles := map[string]bool{}
	if truncated {
		log.Printf("laravelapp: pulls: diff #%d: combined output truncated; using per-file diffs", pr.ID)
		diffs = map[string]string{}
		for _, ch := range changed {
			path := canonicalDiffPath(ch)
			paths := []string{path}
			if ch.OldPath != "" && ch.OldPath != path {
				paths = append(paths, ch.OldPath)
			}
			diff, fileTruncated, err := h.repo.Diff(r.Context(), from, to, paths...)
			if err != nil {
				log.Printf("laravelapp: pulls: diff #%d %s: %v", pr.ID, path, err)
				continue
			}
			diffs[path] = diff
			truncatedFiles[path] = fileTruncated
		}
	}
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
			annotateDiffLines(fv.Lines, pr.ID, ch, path, fv.Anchor, open, lang)
		}
		page.Files = append(page.Files, fv)
	}
	return lweb.View("pulls.files", page)
}

func (h *Handlers) StoreComment(r *lweb.Request) *lweb.Response {
	page, err := h.detailPage(r)
	if err != nil {
		return pullerror.Error(err)
	}
	form := pullCommentInput{lang: i18n.StateFrom(r.Context()).Lang}
	detailURL := fmt.Sprintf("/pulls/%d", page.PR.ID)
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.InvalidForm(r, partial.ValidationInputError(err), map[string]any{"body": form.Body}, func() *lweb.Response {
			page.CommentDraft = form.Body
			return lweb.View("pulls.show", page).Fragment("pr_comment_form")
		}); res != nil {
			return res
		}
		invalid := partial.ValidationInputError(err)
		if invalid == nil {
			return lweb.Fail(err)
		}
		return lweb.Redirect(detailURL + "#comments").WithErrors(invalid).WithInput()
	}

	in := store.PRCommentInput{Body: strings.TrimSpace(form.Body)}
	if form.Path != "" {
		lineNo, _ := strconv.Atoi(form.Line)
		if err := gitrepo.ValidatePath(form.Path); err != nil || lineNo < 1 ||
			(form.Side != "" && form.Side != "right" && form.Side != "left") {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", nil)
		}
		side := form.Side
		if side == "" {
			side = "right"
		}
		from, to := h.filesRange(r, page.PR)
		changes, cherr := h.repo.ChangedFiles(r.Context(), from, to)
		inDiff := false
		if cherr == nil {
			for _, change := range changes {
				if change.NewPath == form.Path || change.OldPath == form.Path {
					inDiff = true
					break
				}
			}
		}
		if cherr != nil || !inDiff {
			return apperror.Failure(http.StatusUnprocessableEntity, "ErrUnprocessableH", "ErrAnchorPath", nil)
		}
		in.Path, in.Line, in.Side = form.Path, lineNo, side
		anchorSHA := page.PR.HeadSHA
		if page.PR.Open() {
			if sha, err := h.repo.RevParse(r.Context(), page.PR.HeadRef); err == nil {
				anchorSHA = sha
			}
		}
		in.AnchorSHA = anchorSHA
		snippetSHA := anchorSHA
		if side == "left" {
			snippetSHA = page.PR.MergeBaseSHA
			if page.PR.Open() {
				if mb, err := h.repo.MergeBase(r.Context(), page.PR.BaseRef, page.PR.HeadRef); err == nil {
					snippetSHA = mb
				}
			}
		}
		if snippetSHA != "" {
			if snippet, _, err := h.repo.Snippet(r.Context(), snippetSHA, form.Path, lineNo, 2); err == nil {
				in.DiffSnippet = snippet
			}
		}
	}

	var authorID int64
	if page.User != nil {
		authorID = page.User.ID
	}
	commentID, err := h.store.CreatePRComment(r, page.PR.ID, in, authorID)
	if err != nil {
		if errors.Is(err, store.ErrInvalidAnchor) {
			return apperror.Failure(http.StatusBadRequest, "ErrBadRequestH", "ErrAnchorInvalid", err)
		}
		return pullerror.Error(err)
	}
	if !partial.Wants(r) {
		if in.Path != "" || form.Back == "files" {
			return lweb.Redirect(fmt.Sprintf("%s/files#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
		}
		return lweb.Redirect(fmt.Sprintf("%s#comment-%d", detailURL, commentID)).WithStatus(http.StatusSeeOther)
	}

	comments, err := h.store.ListPRComments(r, page.PR.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	for _, comment := range comments {
		if comment.ID == commentID {
			page.Comment = comment
			break
		}
	}
	if page.Comment == nil {
		return pullerror.Error(store.ErrNotFound)
	}
	if pr, err := h.store.GetPullRequest(r, page.PR.ID); err == nil {
		page.PR = pr
	}
	return lweb.View("pulls.show", page).Fragment("pr_comment_append")
}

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

func hunkStart(field string) int {
	s := strings.TrimPrefix(strings.TrimPrefix(field, "-"), "+")
	if i := strings.IndexByte(s, ','); i >= 0 {
		s = s[:i]
	}
	n, _ := strconv.Atoi(s)
	return n
}

func canonicalDiffPath(ch gitrepo.FileChange) string {
	if ch.NewPath != "" {
		return ch.NewPath
	}
	return ch.OldPath
}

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

func annotateDiffLines(lines []diffLine, prID int64, ch gitrepo.FileChange, commentPath, anchor string, open *openLineComment, lang string) {
	for i := range lines {
		line := &lines[i]
		path := commentPath
		lineNo := line.NewNo
		side := "right"
		labelKey := "CommentLinePh"
		switch line.Kind {
		case "del":
			lineNo = line.OldNo
			side = "left"
			labelKey = "CommentLinePhLeft"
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
		line.RowID = fmt.Sprintf("%s-L%d-%s", anchor, lineNo, side)
		line.CommentURL = fmt.Sprintf("/pulls/%d/files?%s#%s", prID, q.Encode(), line.RowID)
		line.CommentPath = path
		line.CommentLine = lineNo
		line.CommentSide = side
		line.CommentLabel = fmt.Sprintf(legacyweb.MessageText(lang, labelKey), path, lineNo)
		line.OpenComment = open != nil && open.Path == path && open.Line == lineNo && open.Side == side
	}
}

func fileAnchor(path string) string {
	const hex = "0123456789abcdef"
	var b strings.Builder
	b.Grow(len(path)*2 + 2)
	b.WriteString("f-")
	for i := 0; i < len(path); i++ {
		c := path[i]
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
			continue
		}
		// Escape every non-alphanumeric byte, including '-' itself. Raw hyphens
		// therefore occur only as escape markers, making the encoding injective.
		b.WriteByte('-')
		b.WriteByte(hex[c>>4])
		b.WriteByte(hex[c&0x0f])
	}
	return b.String()
}

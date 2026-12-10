package pullfiles

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/gitrepo"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/pullerror"
	"github.com/podhmo/go-classic-mpa-sample/support/pullgit"
	"github.com/podhmo/go-classic-mpa-sample/support/pullload"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
)

type pullFilesPage struct {
	layout.Base
	PR    *models.PullRequest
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
	Comments     []*models.PullComment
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

func Index(r *lweb.Request) *lweb.Response {
	svc := services.From(r)
	loaded, err := pullload.Load(r)
	if err != nil {
		return pullerror.Error(err)
	}
	base, pr := loaded.Base, loaded.PR
	comments, err := pullload.ListComments(r, pr.ID)
	if err != nil {
		return pullerror.Error(err)
	}
	byPath := map[string][]*models.PullComment{}
	for _, comment := range comments {
		if comment.Anchored() {
			path := comment.PathValue()
			byPath[path] = append(byPath[path], comment)
		}
	}
	page := pullFilesPage{Base: base, PR: pr}
	from, to := pullgit.FilesRange(r.Context(), svc.Pulls, pr)
	changed, err := svc.Pulls.ChangedFiles(r.Context(), from, to)
	lang := i18n.StateFrom(r.Context()).Lang
	if err != nil {
		log.Printf("laravelapp: pulls: changed files #%d: %v", pr.ID, err)
		page.Error = uimessages.MessageText(lang, "ErrDiffCompute")
		return lweb.View("pulls.files", page)
	}
	open := parseOpenLineComment(r)
	page.Open = open
	patch, truncated, diffErr := svc.Pulls.Diff(r.Context(), from, to)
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
			diff, fileTruncated, err := svc.Pulls.Diff(r.Context(), from, to, paths...)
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
			slices.SortFunc(fv.Comments, func(a, b *models.PullComment) int {
				return a.CreatedAt.Compare(b.CreatedAt)
			})
		}
		diff := diffs[path]
		if strings.Contains(diff, "\nBinary files ") {
			fv.Binary = true
		} else {
			fv.Lines = parseUnifiedDiff(diff)
			annotateDiffLines(r, pr.ID, fv.Lines, ch, path, fv.Anchor, open, lang)
		}
		page.Files = append(page.Files, fv)
	}
	return lweb.View("pulls.files", page)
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

type openLineCommentQuery struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Side string `json:"side"`
}

func (q *openLineCommentQuery) Rules() validation.Rules {
	return validation.For(q,
		rule.Field(&q.Line, rule.Min(1)),
		rule.Field(&q.Side, rule.In("right", "left")),
	)
}

func parseOpenLineComment(r *lweb.Request) *openLineComment {
	var query openLineCommentQuery
	if err := r.QueryInto(&query); err != nil {
		return nil
	}
	// Invalid optional values are forgiven back to zero by QueryInto. A
	// submitted but invalid side must close the form like the legacy parser;
	// only a truly absent/blank side defaults to the right side.
	if rawSide := r.URL.Query().Get("side"); rawSide != "" && query.Side == "" {
		return nil
	}
	if query.Side == "" {
		query.Side = "right"
	}
	if query.Path == "" || query.Line < 1 {
		return nil
	}
	return &openLineComment{Path: query.Path, Line: query.Line, Side: query.Side}
}

func annotateDiffLines(ctx context.Context, prID int64, lines []diffLine, ch gitrepo.FileChange, commentPath, anchor string, open *openLineComment, lang string) {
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
		line.RowID = fmt.Sprintf("%s-L%d-%s", anchor, lineNo, side)
		line.CommentURL = routepath.MustPath(ctx, "pulls.files", "id", prID, "path", path, "line", lineNo, "side", side) + "#" + line.RowID
		line.CommentPath = path
		line.CommentLine = lineNo
		line.CommentSide = side
		line.CommentLabel = fmt.Sprintf(uimessages.MessageText(lang, labelKey), path, lineNo)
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

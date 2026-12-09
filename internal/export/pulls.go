package export

import (
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// PRCommit is one head-side commit summary, collected by the caller —
// export stays a pure function over plain values and never runs git.
type PRCommit struct {
	SHA     string
	Subject string
	Author  string
	Date    time.Time
}

// PRMarkdownData is everything PullRequestMarkdown renders: the production
// model projection plus the commit list and comments the caller gathered.
type PRMarkdownData struct {
	PR       *models.PullRequest
	Commits  []PRCommit
	Comments []*models.PullComment
}

// PullRequestMarkdown renders a pull request as one markdown document —
// the export behind GET /pulls/{id}/markdown and `zatu pr view
// --markdown` (docs/sketch/ja/pull-requests.md §7). Review comments carry
// their anchor (`path:L<line>` (side)) and the diff snippet snapshotted
// at post time, so the document stays readable after the anchor commit
// is garbage-collected.
func PullRequestMarkdown(d PRMarkdownData) string {
	pr := d.PR
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", oneLine(pr.Title))
	fmt.Fprintf(&b, "- **Pull request**: #%d\n", pr.ID)
	fmt.Fprintf(&b, "- **Status**: %s\n", pr.Status)
	fmt.Fprintf(&b, "- **Base**: %s\n", pr.BaseRef)
	fmt.Fprintf(&b, "- **Head**: %s\n", pr.HeadRef)
	fmt.Fprintf(&b, "- **Author**: %s\n", author(pr.Author))
	fmt.Fprintf(&b, "- **Created**: %s\n", rfc3339(pr.CreatedAt))
	fmt.Fprintf(&b, "- **Updated**: %s\n", rfc3339(pr.UpdatedAt))
	if pr.Status == models.PullStatusMerged {
		fmt.Fprintf(&b, "- **Merged**: %s (%s)\n", pr.MergeSHAValue(), pr.MergeMethodValue())
	}
	if pr.ClosedAt != nil {
		fmt.Fprintf(&b, "- **Closed**: %s\n", rfc3339(*pr.ClosedAt))
	}
	body(&b, pr.Body)
	if len(d.Commits) > 0 {
		b.WriteString("\n## Commits\n")
		for _, c := range d.Commits {
			sha := c.SHA
			if len(sha) > 12 {
				sha = sha[:12]
			}
			fmt.Fprintf(&b, "\n- `%s` %s — %s · %s", sha, oneLine(c.Subject), oneLine(c.Author), rfc3339(c.Date))
		}
		b.WriteString("\n")
	}
	if len(d.Comments) > 0 {
		b.WriteString("\n## Comments\n")
		for _, c := range d.Comments {
			if c.Anchored() {
				writeReviewComment(&b, c)
			} else {
				fmt.Fprintf(&b, "\n### Comment by %s · %s%s\n", author(c.Author), rfc3339(c.CreatedAt), moderationSuffix(c.EditedAt, c.HiddenAt, c.HiddenReason))
				body(&b, c.Body)
			}
		}
	}
	return b.String()
}

// LegacyPullRequestMarkdown is the classic/API/CLI compatibility wrapper for
// the frozen store-shaped export contract.
func LegacyPullRequestMarkdown(pr *store.PullRequest, commits []PRCommit, comments []*store.PRComment) string {
	return PullRequestMarkdown(PRMarkdownData{PR: pullModel(pr), Commits: commits, Comments: pullCommentModels(comments)})
}

// writeReviewComment renders one anchored comment in the machine-readable
// shape the sketch fixes: a `path:L<anchor>` (side) heading, a
// `path` L<start>-<end> locator, the plain snippet (no line-number
// prefixes — agents miscount them), then the body.
func writeReviewComment(b *strings.Builder, c *models.PullComment) {
	pathValue := c.PathValue()
	line := c.LineValue()
	fmt.Fprintf(b, "\n### Review comment on `%s:L%d` (%s) · %s · %s%s\n",
		pathValue, line, c.Side, author(c.Author), rfc3339(c.CreatedAt), moderationSuffix(c.EditedAt, c.HiddenAt, c.HiddenReason))
	if snippet := c.DiffSnippetValue(); snippet != "" {
		lines := strings.Split(strings.TrimSuffix(snippet, "\n"), "\n")
		start := line - 2 // the capture context, clamped at the blob's top
		if start < 1 {
			start = 1
		}
		fmt.Fprintf(b, "\n`%s` L%d-L%d:\n\n", pathValue, start, start+len(lines)-1)
		fmt.Fprintf(b, "```%s\n%s\n```\n", fenceLang(pathValue), strings.Join(lines, "\n"))
	}
	body(b, c.Body)
}

func pullModel(pr *store.PullRequest) *models.PullRequest {
	if pr == nil {
		return nil
	}
	nullable := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	return &models.PullRequest{
		ID:           pr.ID,
		BaseRef:      pr.BaseRef,
		HeadRef:      pr.HeadRef,
		Title:        pr.Title,
		Body:         pr.Body,
		Status:       pr.Status,
		Author:       userModel(pr.Author),
		BaseSHA:      nullable(pr.BaseSHA),
		HeadSHA:      nullable(pr.HeadSHA),
		MergeBaseSHA: nullable(pr.MergeBaseSHA),
		MergeSHA:     nullable(pr.MergeSHA),
		MergeMethod:  nullable(pr.MergeMethod),
		CreatedAt:    pr.CreatedAt,
		Version:      pr.Version,
		UpdatedAt:    pr.UpdatedAt,
		ClosedAt:     pr.ClosedAt,
	}
}

func pullCommentModel(comment *store.PRComment) *models.PullComment {
	if comment == nil {
		return nil
	}
	nullable := func(value string) *string {
		if value == "" {
			return nil
		}
		return &value
	}
	editedAt, hiddenAt, hiddenReason := moderationModel(comment.Moderation)
	out := &models.PullComment{
		ID:           comment.ID,
		PRID:         comment.PRID,
		Side:         comment.Side,
		Body:         comment.Body,
		Version:      comment.Version,
		CreatedAt:    comment.CreatedAt,
		EditedAt:     editedAt,
		HiddenAt:     hiddenAt,
		HiddenReason: hiddenReason,
		Author:       userModel(comment.Author),
	}
	if comment.Path != "" {
		out.Path = nullable(comment.Path)
		line := int64(comment.Line)
		out.Line = &line
		out.AnchorSHA = nullable(comment.AnchorSHA)
		out.DiffSnippet = nullable(comment.DiffSnippet)
	}
	return out
}

func pullCommentModels(comments []*store.PRComment) []*models.PullComment {
	out := make([]*models.PullComment, 0, len(comments))
	for _, comment := range comments {
		out = append(out, pullCommentModel(comment))
	}
	return out
}

// fenceLang picks a fenced-code language hint from the file extension;
// unknown extensions degrade to a plain fence.
func fenceLang(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".go":
		return "go"
	case ".py":
		return "python"
	case ".js":
		return "javascript"
	case ".ts":
		return "typescript"
	case ".html", ".htm":
		return "html"
	case ".css":
		return "css"
	case ".md":
		return "markdown"
	case ".json":
		return "json"
	case ".sql":
		return "sql"
	case ".yml", ".yaml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".sh":
		return "bash"
	case ".rs":
		return "rust"
	default:
		return ""
	}
}

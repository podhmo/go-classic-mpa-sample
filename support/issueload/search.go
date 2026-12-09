package issueload

import (
	"strings"
	"unicode"

	"github.com/podhmo/go-classic-mpa-sample/models"
)

// ListFilter controls ListIssues. Zero values apply the defaults documented
// per field.
type ListFilter struct {
	Status  string // "" means open; "all" disables status filtering
	Query   string // shared issue search syntax
	LabelID int64  // 0 means no label filter
	Sort    string // "newest" (default, created_at DESC) or "oldest" (ASC)
	Page    int    // 1-based; invalid or absurd values fall back to 1
	PerPage int    // <= 0 defaults to 20; absurd values are capped
}

// SearchQuery is the parsed form of the issue list's shared search syntax.
// Recognized qualifiers are ANDed with the remaining text terms.
type SearchQuery struct {
	Terms    []string
	Statuses []string
	Labels   []string
	Authors  []string
}

// ParseSearchQuery parses `is:open label:bug author:demo foo`. Unknown or
// malformed qualifier tokens stay plain search terms. Quoting a value with
// single or double quotes allows spaces inside it.
func ParseSearchQuery(q string) SearchQuery {
	var out SearchQuery
	for _, token := range searchTokens(q) {
		key, value, ok := strings.Cut(token, ":")
		if !ok || value == "" {
			out.Terms = append(out.Terms, token)
			continue
		}
		switch strings.ToLower(key) {
		case "is":
			if value == models.IssueStatusOpen || value == models.IssueStatusClosed {
				out.Statuses = appendUnique(out.Statuses, value)
			} else {
				out.Terms = append(out.Terms, token)
			}
		case "label":
			out.Labels = appendUnique(out.Labels, value)
		case "author":
			out.Authors = appendUnique(out.Authors, value)
		default:
			out.Terms = append(out.Terms, token)
		}
	}
	return out
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func searchTokens(s string) []string {
	var out []string
	var b strings.Builder
	var quote rune
	emptyQuoted := false
	flush := func() {
		if b.Len() > 0 || emptyQuoted {
			out = append(out, b.String())
			b.Reset()
			emptyQuoted = false
		}
	}
	for _, r := range s {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
		case (r == '\'' || r == '"') && (b.Len() == 0 || strings.HasSuffix(b.String(), ":")):
			quote = r
			if b.Len() == 0 {
				emptyQuoted = true
			}
		case unicode.IsSpace(r):
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

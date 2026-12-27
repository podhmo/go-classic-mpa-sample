//declscope:namespace markdown
//declscope:shared

package export

import (
	"strings"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/avatar"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

// markdownModerationSuffix renders the edited/hidden markers on a post heading
// — "· edited" and "· hidden (spam)". A hidden post keeps its body in
// the export (it is still the record); the marker says it is minimized.
func markdownModerationSuffix(m store.Moderation) string {
	var s string
	if m.Edited() {
		s += " · edited"
	}
	if m.Hidden {
		s += " · hidden (" + m.HiddenReason + ")"
	}
	return s
}

// writeMarkdownBody writes a verbatim markdown block separated by one blank line; an
// empty body adds nothing.
func writeMarkdownBody(b *strings.Builder, s string) {
	if s == "" {
		return
	}
	b.WriteString("\n")
	b.WriteString(s)
	if !strings.HasSuffix(s, "\n") {
		b.WriteString("\n")
	}
}

// markdownOneLine keeps the title a single H1 line even when it contains line
// breaks (they would inject stray paragraphs into the header).
func markdownOneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
}

func markdownAuthor(u *store.User) string {
	if u == nil {
		return "anonymous"
	}
	// Names are only length-validated — an interior newline would inject
	// a fake line into the metadata block, same as a multiline title.
	name := "@" + markdownOneLine(u.Name)
	if entry, ok := avatar.Lookup(u.AvatarKey); ok {
		return entry.Emoji + " " + name
	}
	return name
}

func markdownRFC3339(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

package web

import (
	"html/template"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	"github.com/podhmo/go-classic-mpa-sample/support/markdown"
)

// renderMarkdown renders s as markdown and returns safe HTML for direct
// insertion into templates.
func renderMarkdown(s string) template.HTML {
	return markdown.Render(s)
}

// RenderMarkdownForWorkspace renders markdown with issue-reference links
// scoped to ws for renderers outside the legacy template set.
func RenderMarkdownForWorkspace(ws *store.Workspace, s string) template.HTML {
	return renderMarkdownForWorkspace(ws, s)
}

// RenderMarkdownForWorkspaceSlug is the workspace-scoped markdown entry point
// for renderers that already use Laravel workspace models rather than the
// legacy store DTO.
func RenderMarkdownForWorkspaceSlug(workspace, s string) template.HTML {
	return markdown.RenderForWorkspaceSlug(workspace, s)
}

func renderMarkdownForWorkspace(ws *store.Workspace, s string) template.HTML {
	workspace := ""
	if ws != nil {
		workspace = ws.Slug
	}
	return renderMarkdownForWorkspaceSlug(workspace, s)
}

func renderMarkdownForWorkspaceSlug(workspace, s string) template.HTML {
	return markdown.RenderForWorkspaceSlug(workspace, s)
}

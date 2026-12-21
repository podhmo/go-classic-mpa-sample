//declscope:shared

package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"log"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
)

//go:embed templates/*.html
var templateFS embed.FS

var funcMap = template.FuncMap{
	"fmtTime":          fmtTime,
	"markdown":         renderMarkdown,
	"markdownWS":       renderMarkdownForWorkspace,
	"staticURL":        staticURL,
	"modulePreloads":   modulePreloads,
	"add":              func(a, b int) int { return a + b },
	"sub":              func(a, b int) int { return a - b },
	"isChecked":        isChecked,
	"authorName":       authorName,
	"listURL":          listURL,
	"dListURL":         dListURL,
	"statusURL":        statusURL,
	"labelURL":         labelURL,
	"maxTitleLen":      func() int { return store.MaxTitleRunes },
	"hideReasons":      func() []string { return store.HideReasons },
	"dict":             dict,
	"threadIndexTitle": threadIndexTitle,
	"shortRef":         shortRef,
	"urlquery":         url.QueryEscape,
}

// renderer renders each page template through the shared layout. Handlers call
// the typed renderXxx methods so page templates and their view models stay in
// sync at compile time.
type renderer struct {
	// pagesByLang holds one parsed set per supported locale: each parse
	// binds the message functions and {{lang}} to that locale so templates
	// and the shared layout localize without the view model carrying it.
	pagesByLang map[string]map[string]*template.Template
}

// newRenderer parses the embedded page templates and returns a renderer for
// a server without the pull-requests feature.
func newRenderer() *renderer {
	return newRendererWithPulls(false)
}

// newRendererWithPulls parses the embedded page templates with the nav's
// pull-request link state bound to this renderer. Keeping that state here
// instead of in package state lets one process host repo-backed and repo-less
// handlers at the same time.
func newRendererWithPulls(pullsOn bool) *renderer {
	pages := make(map[string]map[string]*template.Template, len(supportedLangs))
	for _, lang := range supportedLangs {
		pages[lang] = parsePages(lang, pullsOn)
	}
	return &renderer{pagesByLang: pages}
}

// parsePages builds one template set per page for the given locale. Each set
// contains the shared layout plus a single page template that defines the
// "content" block. ParseFS works the same when this package is interpreted
// (e.g. by minigo for the storybook preview): the bound template's ParseFS
// proxies a script-side embed.FS through fs.FS.
//
//declscope:private
func parsePages(lang string, pullsOn bool) map[string]*template.Template {
	names := []string{"issues", "issue_detail", "issue_form", "issue_delete", "error", "auth_form",
		"discussions", "discussion_detail", "discussion_form", "discussion_delete",
		"workspaces", "workspace_form", "workspace_delete", "labels", "label_form",
		"comment_edit", "comment_delete",
		"pulls", "pull_detail", "pull_form", "pull_files", "pull_merge"}
	// Per-locale bindings: every messages field becomes a same-named
	// function ({{IssuesTitle}}, {{IssuesCount args...}}), so a typo'd call
	// is a parse error. {{lang}} prints the locale (<html lang>). jsDict is
	// marshaled once per locale rather than once per page render.
	funcs := maps.Clone(funcMap)
	messageFuncs(funcs, lang)
	funcs["lang"] = func() string { return lang }
	jsDict := jsDictFor(lang)
	funcs["jsDict"] = func() template.HTMLAttr { return jsDict }
	funcs["pullsOn"] = func() bool { return pullsOn }

	// Parse the shared layout once per locale, then clone it for each page.
	// Keep fragment files selective: html/template.Clone copies parse trees
	// (unlike text/template's shallow copy), so putting every fragment in
	// the shared set would duplicate unused trees into every page.
	fragments := map[string][]string{
		"issue_detail":      {"templates/fragments.html"},
		"discussion_detail": {"templates/fragments.html"},
		// pull_detail needs both: its own defines plus the shared
		// comment_actions it borrows for moderation controls.
		"pull_detail": {"templates/pull_fragments.html", "templates/fragments.html"},
	}
	partials := map[string][]string{
		"issues":            {"templates/partials.html"},
		"discussions":       {"templates/partials.html"},
		"pulls":             {"templates/partials.html"},
		"issue_delete":      {"templates/partials.html"},
		"discussion_delete": {"templates/partials.html"},
	}
	shared := template.Must(template.New("shared").Funcs(funcs).ParseFS(templateFS, "templates/layout.html"))
	pages := make(map[string]*template.Template, len(names))
	for _, name := range names {
		page := template.Must(shared.Clone())
		files := []string{"templates/" + name + ".html"}
		files = append(files, fragments[name]...)
		files = append(files, partials[name]...)
		pages[name] = template.Must(page.ParseFS(templateFS, files...))
	}
	return pages
}

// layoutData separates layout-only request state from the page view model.
// The content/head templates still receive Data unchanged, while the shared
// layout can build auth links that return to the current path+query.
//
//declscope:private
type layoutData struct {
	Data        any
	CurrentPath string
}

//declscope:private
type renderPathProvider interface {
	renderPath() string
}

// executeLang renders the named page template through the shared layout.
// Unknown locales fall back to the default set so a half-localized page stays
// renderable. The body is rendered into a buffer first so template failures
// cannot produce a half-written response.
//
//declscope:private
func (r *renderer) executeLang(w http.ResponseWriter, page, lang string, status int, data any) {
	currentPath := "/issues"
	if provider, ok := w.(renderPathProvider); ok {
		currentPath = safeNext(provider.renderPath())
	}
	data = layoutData{Data: data, CurrentPath: currentPath}
	pages := r.pagesByLang[lang]
	if pages == nil {
		pages = r.pagesByLang[supportedLangs[0]]
	}
	var buf bytes.Buffer
	if err := pages[page].ExecuteTemplate(&buf, "layout", data); err != nil {
		log.Printf("web: render %q: %v", page, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// renderFragment renders one named define from a page's template set and
// writes it as a standalone response — the partial-update fragment contract
// (X-Partial request header; see docs/sketch/ja/partial-updates.md). Like
// execute it buffers first so a template failure can't half-write a reply.
func (r *renderer) renderFragment(w http.ResponseWriter, page, name string, status int, data any, lang string) {
	pages := r.pagesByLang[lang]
	if pages == nil {
		pages = r.pagesByLang[supportedLangs[0]]
	}
	var buf bytes.Buffer
	if err := pages[page].ExecuteTemplate(&buf, name, data); err != nil {
		log.Printf("web: render fragment %q in %q: %v", name, page, err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

// renderIssueList renders GET /issues. The one prototype-localized page
// takes the request locale; every other page renders with the default set.
func (r *renderer) renderIssueList(w http.ResponseWriter, status int, data issueListPage, lang string) {
	r.executeLang(w, "issues", lang, status, data)
}

// renderIssueDetail renders GET /issues/{id}.
func (r *renderer) renderIssueDetail(w http.ResponseWriter, status int, data issueDetailPage, lang string) {
	r.executeLang(w, "issue_detail", lang, status, data)
}

// renderIssueForm renders the new-issue and edit-issue forms.
func (r *renderer) renderIssueForm(w http.ResponseWriter, status int, data issueFormPage, lang string) {
	r.executeLang(w, "issue_form", lang, status, data)
}

// renderIssueDelete renders the delete confirmation page.
func (r *renderer) renderIssueDelete(w http.ResponseWriter, status int, data issueDeletePage, lang string) {
	r.executeLang(w, "issue_delete", lang, status, data)
}

// renderAuthForm renders the register and login forms.
func (r *renderer) renderAuthForm(w http.ResponseWriter, status int, data authFormPage, lang string) {
	r.executeLang(w, "auth_form", lang, status, data)
}

// renderDiscussionList renders GET /discussions.
func (r *renderer) renderDiscussionList(w http.ResponseWriter, status int, data discussionListPage, lang string) {
	r.executeLang(w, "discussions", lang, status, data)
}

// renderDiscussionDetail renders GET /discussions/{id}.
func (r *renderer) renderDiscussionDetail(w http.ResponseWriter, status int, data discussionDetailPage, lang string) {
	r.executeLang(w, "discussion_detail", lang, status, data)
}

// renderDiscussionForm renders the new-discussion and edit-discussion forms.
func (r *renderer) renderDiscussionForm(w http.ResponseWriter, status int, data discussionFormPage, lang string) {
	r.executeLang(w, "discussion_form", lang, status, data)
}

// renderDiscussionDelete renders the delete confirmation page.
func (r *renderer) renderDiscussionDelete(w http.ResponseWriter, status int, data discussionDeletePage, lang string) {
	r.executeLang(w, "discussion_delete", lang, status, data)
}

// renderWorkspaceList renders GET /workspaces.
func (r *renderer) renderWorkspaceList(w http.ResponseWriter, status int, data workspaceListPage, lang string) {
	r.executeLang(w, "workspaces", lang, status, data)
}

// renderWorkspaceForm renders the new-workspace form.
func (r *renderer) renderWorkspaceForm(w http.ResponseWriter, status int, data workspaceFormPage, lang string) {
	r.executeLang(w, "workspace_form", lang, status, data)
}

// renderLabels renders GET /w/{ws}/labels.
func (r *renderer) renderLabels(w http.ResponseWriter, status int, data labelsPage, lang string) {
	r.executeLang(w, "labels", lang, status, data)
}

// renderLabelForm renders the label edit form.
func (r *renderer) renderLabelForm(w http.ResponseWriter, status int, data labelFormPage, lang string) {
	r.executeLang(w, "label_form", lang, status, data)
}

// renderWorkspaceDelete renders the workspace delete confirmation page.
func (r *renderer) renderWorkspaceDelete(w http.ResponseWriter, status int, data workspaceDeletePage, lang string) {
	r.executeLang(w, "workspace_delete", lang, status, data)
}

// renderCommentEdit renders the shared comment edit page (issue
// comments, threads and replies all use it).
func (r *renderer) renderCommentEdit(w http.ResponseWriter, status int, data commentEditPage, lang string) {
	r.executeLang(w, "comment_edit", lang, status, data)
}

// renderCommentDelete renders the shared comment delete confirmation.
func (r *renderer) renderCommentDelete(w http.ResponseWriter, status int, data commentDeletePage, lang string) {
	r.executeLang(w, "comment_delete", lang, status, data)
}

// renderPullList renders GET /pulls.
func (r *renderer) renderPullList(w http.ResponseWriter, status int, data pullListPage, lang string) {
	r.executeLang(w, "pulls", lang, status, data)
}

// renderPullDetail renders GET /pulls/{id}.
func (r *renderer) renderPullDetail(w http.ResponseWriter, status int, data pullDetailPage, lang string) {
	r.executeLang(w, "pull_detail", lang, status, data)
}

// renderPullForm renders the new/edit pull request form.
func (r *renderer) renderPullForm(w http.ResponseWriter, status int, data pullFormPage, lang string) {
	r.executeLang(w, "pull_form", lang, status, data)
}

// renderPullFiles renders GET /pulls/{id}/files.
func (r *renderer) renderPullFiles(w http.ResponseWriter, status int, data pullFilesPage, lang string) {
	r.executeLang(w, "pull_files", lang, status, data)
}

// renderPullMerge renders GET /pulls/{id}/merge.
func (r *renderer) renderPullMerge(w http.ResponseWriter, status int, data pullMergePage, lang string) {
	r.executeLang(w, "pull_merge", lang, status, data)
}

//declscope:private
type errorPageData struct {
	Title     string
	Code      int
	Heading   string
	Message   string
	Workspace *store.Workspace
	Section   string
	User      *store.User
}

// renderError renders the error page with an anonymous header; callers
// holding the request should use renderErrorFor so a logged-in user keeps
// their logged-in header on error pages too.
func (r *renderer) renderError(w http.ResponseWriter, status int, heading, message string) {
	r.renderErrorFor(w, status, heading, message, nil, supportedLangs[0])
}

func (r *renderer) renderErrorFor(w http.ResponseWriter, status int, heading, message string, user *store.User, lang string) {
	r.executeLang(w, "error", lang, status, errorPageData{
		Title:   fmt.Sprintf("%d %s", status, heading),
		Code:    status,
		Heading: heading,
		Message: message,
		User:    user,
	})
}

// excerpt bounds the delete-confirm preview to one short line — the
// body itself stays in the store, the page only needs enough of it to
// recognize the post.
func excerpt(s string) string {
	const max = 160
	r := []rune(strings.Join(strings.Fields(s), " "))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

// isChecked reports whether id is among the selected label IDs.
func isChecked(id int64, ids []int64) bool {
	return slices.Contains(ids, id)
}

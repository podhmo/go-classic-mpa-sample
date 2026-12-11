package issues

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/forminput"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inertiaexp"
	"github.com/podhmo/go-classic-mpa-sample/support/moderation"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type inertiaLabelProps struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type inertiaIssueSummaryProps struct {
	ID         int64               `json:"id"`
	Title      string              `json:"title"`
	Status     string              `json:"status"`
	CreatedAt  time.Time           `json:"createdAt"`
	AuthorName string              `json:"authorName"`
	Labels     []inertiaLabelProps `json:"labels"`
	URL        string              `json:"url"`
}

type inertiaIssueDetailProps struct {
	ID         int64               `json:"id"`
	Title      string              `json:"title"`
	Body       string              `json:"body"`
	Status     string              `json:"status"`
	Version    int64               `json:"version"`
	CreatedAt  time.Time           `json:"createdAt"`
	UpdatedAt  time.Time           `json:"updatedAt"`
	AuthorName string              `json:"authorName"`
	Labels     []inertiaLabelProps `json:"labels"`
}

type inertiaCommentURLs struct {
	Update  string `json:"update"`
	Destroy string `json:"destroy"`
	Hide    string `json:"hide"`
	Unhide  string `json:"unhide"`
}

type inertiaCommentProps struct {
	ID               int64              `json:"id"`
	Body             string             `json:"body"`
	Version          int64              `json:"version"`
	CreatedAt        time.Time          `json:"createdAt"`
	EditedAt         *time.Time         `json:"editedAt"`
	AuthorName       string             `json:"authorName"`
	Hidden           bool               `json:"hidden"`
	HiddenReason     string             `json:"hiddenReason"`
	HiddenReasonText string             `json:"hiddenReasonText"`
	URLs             inertiaCommentURLs `json:"urls"`
}

type inertiaHideReasonProps struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

func inertiaAuthorName(lang string, user *models.User) string {
	if user != nil {
		return user.Name
	}
	return uimessages.AnonymousName(lang)
}

func inertiaLabels(labels []models.Label) []inertiaLabelProps {
	out := make([]inertiaLabelProps, 0, len(labels))
	for _, label := range labels {
		out = append(out, inertiaLabelProps{ID: label.ID, Name: label.Name, Color: label.Color})
	}
	return out
}

func inertiaIssueSummary(r *lweb.Request, lang string, ws *models.Workspace, issue *models.Issue) (inertiaIssueSummaryProps, error) {
	url, err := routepath.Path(r, "issues.show", "workspace", ws, "id", issue.ID)
	if err != nil {
		return inertiaIssueSummaryProps{}, err
	}
	return inertiaIssueSummaryProps{
		ID:         issue.ID,
		Title:      issue.Title,
		Status:     issue.Status,
		CreatedAt:  issue.CreatedAt,
		AuthorName: inertiaAuthorName(lang, issue.Author),
		Labels:     inertiaLabels(issue.Labels),
		URL:        url,
	}, nil
}

func inertiaLang(r *lweb.Request) string {
	return i18n.StateFrom(r.Context()).Lang
}

func IndexInertia(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := inertiaLang(r)
	items := make([]inertiaIssueSummaryProps, 0, len(page.Issues))
	for _, issue := range page.Issues {
		item, err := inertiaIssueSummary(r, lang, page.Workspace, issue)
		if err != nil {
			return lweb.Fail(err)
		}
		items = append(items, item)
	}
	labels := make([]inertiaLabelProps, 0, len(page.Labels))
	for _, label := range page.Labels {
		labels = append(labels, inertiaLabelProps{ID: label.ID, Name: label.Name, Color: label.Color})
	}
	indexURL, err := routepath.Path(r, "issues.index", "workspace", page.Workspace)
	if err != nil {
		return lweb.Fail(err)
	}
	createURL, err := routepath.Path(r, "issues.create", "workspace", page.Workspace)
	if err != nil {
		return lweb.Fail(err)
	}
	eventsURL, err := routepath.Path(r, "issues.events", "workspace", page.Workspace)
	if err != nil {
		return lweb.Fail(err)
	}

	head.Merge(r, head.Head{Title: uimessages.MessageText(lang, "IssuesTitle")})
	return inertia.Render("Issues/Index", inertia.Props{
		"workspace": inertiaexp.Workspace(r, page.Workspace),
		"issues":    items,
		"labels":    labels,
		"filter": map[string]any{
			"status":         page.Filter.Status,
			"query":          page.Filter.Query,
			"sort":           page.Filter.Sort,
			"labelId":        page.Filter.LabelID,
			"page":           page.Page,
			"statusExplicit": page.StatusExplicit,
		},
		"pagination": map[string]any{
			"page":       page.Page,
			"totalPages": page.TotalPages,
			"total":      page.Total,
			"rangeStart": page.RangeStart,
			"rangeEnd":   page.RangeEnd,
			"prevUrl":    page.Pager.PrevURL,
			"nextUrl":    page.Pager.NextURL,
		},
		"urls": map[string]string{
			"index":  indexURL,
			"create": createURL,
			"events": eventsURL,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"IssuesTitle", "TabsStatusAria", "TabOpen", "TabClosed", "TabAll",
			"FilterSearch", "FilterSearchPh", "IssuesFilterAria", "IssuesFilterLabel", "IssuesFilterAllLabels",
			"FilterSort", "SortNewest", "SortOldest", "FilterApply", "FilterClear",
			"IssuesCount", "IssuesEmptyFiltered", "IssuesEmptyNone", "IssuesEmptyCreate",
			"EmptyTryPre", "EmptyClearLink", "EmptyTryTail", "PagerAria", "PagerPrev", "PagerNext", "PagerInfo",
			"OpenedAt", "StatusOpen", "StatusClosed", "LayoutNavNewIssue",
		),
	})
}

func inertiaIssueDetail(r *lweb.Request, lang string, issue *models.Issue) inertiaIssueDetailProps {
	return inertiaIssueDetailProps{
		ID:         issue.ID,
		Title:      issue.Title,
		Body:       issue.Body,
		Status:     issue.Status,
		Version:    issue.Version,
		CreatedAt:  issue.CreatedAt,
		UpdatedAt:  issue.UpdatedAt,
		AuthorName: inertiaAuthorName(lang, issue.Author),
		Labels:     inertiaLabels(issue.Labels),
	}
}

func inertiaComment(r *lweb.Request, lang string, ws *models.Workspace, issueID int64, comment *models.Comment) (inertiaCommentProps, error) {
	reason := ""
	if comment.HiddenReason != nil {
		reason = *comment.HiddenReason
	}
	params := []any{"workspace", ws, "id", issueID, "cid", comment.ID}
	updateURL, err := routepath.Path(r, "issues.comments.update", params...)
	if err != nil {
		return inertiaCommentProps{}, err
	}
	destroyURL, err := routepath.Path(r, "issues.comments.destroy", params...)
	if err != nil {
		return inertiaCommentProps{}, err
	}
	hideURL, err := routepath.Path(r, "issues.comments.hide", params...)
	if err != nil {
		return inertiaCommentProps{}, err
	}
	unhideURL, err := routepath.Path(r, "issues.comments.unhide", params...)
	if err != nil {
		return inertiaCommentProps{}, err
	}
	return inertiaCommentProps{
		ID:               comment.ID,
		Body:             comment.Body,
		Version:          comment.Version,
		CreatedAt:        comment.CreatedAt,
		EditedAt:         comment.EditedAt,
		AuthorName:       inertiaAuthorName(lang, comment.Author),
		Hidden:           comment.Hidden(),
		HiddenReason:     reason,
		HiddenReasonText: uimessages.HideReasonLabelFor(lang, reason),
		URLs: inertiaCommentURLs{
			Update:  updateURL,
			Destroy: destroyURL,
			Hide:    hideURL,
			Unhide:  unhideURL,
		},
	}, nil
}

func inertiaHideReasons(lang string) []inertiaHideReasonProps {
	reasons := make([]inertiaHideReasonProps, 0, len(moderation.HideReasons))
	for _, reason := range moderation.HideReasons {
		reasons = append(reasons, inertiaHideReasonProps{
			Value: reason,
			Label: uimessages.HideReasonLabelFor(lang, reason),
		})
	}
	return reasons
}

func ShowInertia(r *lweb.Request) *lweb.Response {
	page, err := detailPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	lang := inertiaLang(r)
	comments := make([]inertiaCommentProps, 0, len(page.Comments))
	for _, comment := range page.Comments {
		item, err := inertiaComment(r, lang, page.Workspace, page.Issue.ID, comment)
		if err != nil {
			return lweb.Fail(err)
		}
		comments = append(comments, item)
	}

	indexURL, err := routepath.Path(r, "issues.index", "workspace", page.Workspace)
	if err != nil {
		return lweb.Fail(err)
	}
	editURL, err := routepath.Path(r, "issues.edit", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	statusURL, err := routepath.Path(r, "issues.status.update", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	destroyURL, err := routepath.Path(r, "issues.destroy", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	markdownURL, err := routepath.Path(r, "issues.markdown", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	commentsURL, err := routepath.Path(r, "issues.comments.store", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	eventsURL, err := routepath.Path(r, "issues.events.detail", "workspace", page.Workspace, "id", page.Issue.ID)
	if err != nil {
		return lweb.Fail(err)
	}
	zeroIssueURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", 0)
	if err != nil {
		return lweb.Fail(err)
	}
	issueURLTemplate := strings.TrimSuffix(zeroIssueURL, "/0") + "/__ID__"

	head.Merge(r, head.Head{Title: fmt.Sprintf("#%d %s", page.Issue.ID, page.Issue.Title)})
	return inertia.Render("Issues/Show", inertia.Props{
		"workspace":   inertiaexp.Workspace(r, page.Workspace),
		"issue":       inertiaIssueDetail(r, lang, page.Issue),
		"comments":    comments,
		"hideReasons": inertiaHideReasons(lang),
		"nouns": map[string]string{
			"comment":      uimessages.NounFor(lang, "comment"),
			"commentTitle": uimessages.NounTitleFor(lang, "comment"),
		},
		"urls": map[string]string{
			"index":            indexURL,
			"edit":             editURL,
			"status":           statusURL,
			"destroy":          destroyURL,
			"markdown":         markdownURL,
			"comments":         commentsURL,
			"events":           eventsURL,
			"issueUrlTemplate": issueURLTemplate,
		},
		"pageMessages": inertiaexp.MessageMap(lang,
			"BreadcrumbAria", "LayoutNavIssues", "StatusOpen", "StatusClosed", "NoDescription",
			"BtnEdit", "IssueClose", "IssueReopen", "CopyMarkdown", "BtnDelete", "BtnCancel", "BtnSaveChanges",
			"CommentsHeading", "CommentsEmpty", "CommentFormLabel", "FieldComment", "BodyRequired", "MarkdownHint",
			"PostingAs", "PostingAnonPre", "LoginLink", "PostingAnonTail", "BtnComment",
			"Commented", "Edited", "MetaOpenedBy", "MetaLastUpdated", "BackToTop", "BackToTopAria",
			"CopyLink", "PermalinkPost",
			"MarkedAs", "ShowNoun", "ActHide", "ActUnhide", "AriaEditNoun", "AriaHideNoun", "AriaUnhideNoun",
			"AriaDeleteNoun", "HideReasonLabel", "HideSelect", "HideNounSubmit", "DeleteNounConfirm",
			"DeleteNounWarn", "BtnDeleteNoun", "EditComment", "DeleteComment", "JSVersionConflict",
			"DialogDeleteIssueT", "IssueDeleteWarn", "BtnDeleteIssue",
			"JSNounIssue", "JSNounDeleted", "JSBackTo", "JSListIssues", "JSEntityUpdated", "JSNewComment",
			"JSCopied", "JSCopyFailed",
		),
	})
}

func inertiaIssueOldInput(r *lweb.Request, input actions.IssueInput) actions.IssueInput {
	if _, ok := r.Session().OldInput("title"); ok {
		input.Title = inertiaexp.OldInputString(r, "title")
	}
	if _, ok := r.Session().OldInput("body"); ok {
		input.Body = inertiaexp.OldInputString(r, "body")
	}
	if value, ok := r.Session().OldInput("label_id"); ok {
		if encoded, err := json.Marshal(value); err == nil {
			var ids []forminput.QuietPositiveID
			if json.Unmarshal(encoded, &ids) == nil {
				input.LabelIDs = forminput.PositiveIDs(ids)
			}
		}
	}
	if value, ok := r.Session().OldInput("version"); ok {
		if version, err := strconv.ParseInt(fmt.Sprint(value), 10, 64); err == nil {
			input.ExpectedVersion = version
		}
	}
	return input
}

func inertiaFormProps(r *lweb.Request, page issueFormPage, component string) *lweb.Response {
	lang := inertiaLang(r)
	inputLabelIDs := make([]int64, len(page.Input.LabelIDs))
	copy(inputLabelIDs, page.Input.LabelIDs)
	labels := make([]inertiaLabelProps, 0, len(page.Labels))
	for _, label := range page.Labels {
		labels = append(labels, inertiaLabelProps{ID: label.ID, Name: label.Name, Color: label.Color})
	}
	indexURL, err := routepath.Path(r, "issues.index", "workspace", page.Workspace)
	if err != nil {
		return lweb.Fail(err)
	}
	zeroIssueURL, err := routepath.Path(r, "issues.show", "workspace", page.Workspace, "id", 0)
	if err != nil {
		return lweb.Fail(err)
	}
	issueURLTemplate := strings.TrimSuffix(zeroIssueURL, "/0") + "/__ID__"

	head.Merge(r, head.Head{Title: page.Heading})
	return inertia.Render(component, inertia.Props{
		"workspace": inertiaexp.Workspace(r, page.Workspace),
		"input": map[string]any{
			"title":           page.Input.Title,
			"body":            page.Input.Body,
			"labelIds":        inputLabelIDs,
			"expectedVersion": page.Input.ExpectedVersion,
		},
		"labels": labels,
		"urls": map[string]string{
			"action":           page.Action,
			"index":            indexURL,
			"detail":           page.DetailURL,
			"issueUrlTemplate": issueURLTemplate,
		},
		"heading":     page.Heading,
		"submitLabel": page.SubmitLabel,
		"pageMessages": inertiaexp.MessageMap(lang,
			"FieldTitle", "FieldBody", "TitleRequired", "MarkdownHintBreaks", "LayoutNavLabels",
			"BtnCancel", "FormNoteHTML",
		),
	})
}

func CreateInertia(r *lweb.Request) *lweb.Response {
	lang := inertiaLang(r)
	action, err := issueCollectionPath(r)
	if err != nil {
		return lweb.Fail(err)
	}
	page, err := formPage(r, inertiaIssueOldInput(r, actions.IssueInput{}), uimessages.MessageText(lang, "NewIssue"), action, uimessages.MessageText(lang, "CreateIssue"), "")
	if err != nil {
		return workspace.Error(err)
	}
	return inertiaFormProps(r, page, "Issues/Form")
}

func EditInertia(r *lweb.Request) *lweb.Response {
	page, _, err := editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	page.Input = inertiaIssueOldInput(r, page.Input)
	return inertiaFormProps(r, page, "Issues/Form")
}

package labels

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/podhmo/go-classic-mpa-sample/models"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/inputlimits"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/routepath"
	"github.com/podhmo/go-classic-mpa-sample/support/uimessages"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type labelsPage struct {
	layout.Base
	IssueLabels      []*models.Label
	DiscussionLabels []*models.Label
	ArchivedLabels   []*models.Label
}

type labelEditPage struct {
	layout.Base
	Label  *models.Label
	Action string
}

type labelInput struct {
	Name    string `json:"name"`
	Color   string `json:"color"`
	Kind    string `json:"kind"`
	Scope   string `json:"scope"`
	Version int64  `json:"version"`

	lang             string
	routeWorkspaceID int64
	editing          bool
	fixedKind        string
	fixedWorkspaceID *int64
	ignoreLabelID    int64
}

func (f *labelInput) uniqueNameRule() model.UniqueRule[models.Label] {
	kind := f.Kind
	var workspaceID *int64
	if f.editing {
		kind = f.fixedKind
		workspaceID = f.fixedWorkspaceID
	} else if f.Scope != "shared" {
		id := f.routeWorkspaceID
		workspaceID = &id
	}

	unique := model.Unique[models.Label]().
		Where("kind", kind).
		Where("workspace_id", workspaceID)
	if !f.editing {
		unique = unique.Where("archived", false)
	}
	if f.ignoreLabelID != 0 {
		unique = unique.Ignore(f.ignoreLabelID)
	}
	return unique.Message(uimessages.MessageText(f.lang, "ErrLabelDup"))
}

func (f *labelInput) Rules() validation.Rules {
	if f.Scope != "shared" {
		f.Scope = "workspace"
	}

	return validation.For(f,
		rule.Field(&f.Name,
			rule.Required.Message(uimessages.MessageText(f.lang, "NameRequired")),
			rule.Max(inputlimits.MaxLabelNameRunes).Message(fmt.Sprintf(uimessages.MessageText(f.lang, "ErrTooLong"), uimessages.FieldLabel(f.lang, "name"), inputlimits.MaxLabelNameRunes)),
			f.uniqueNameRule(),
		),
		rule.Field(&f.Color,
			rule.Required.Message(uimessages.MessageText(f.lang, "ColorRequired")),
			rule.Regex(`^#[0-9a-fA-F]{6}$`).Message(uimessages.MessageText(f.lang, "ErrColorHex")),
		),
		rule.Field(&f.Kind,
			rule.In(models.LabelKindIssue, models.LabelKindDiscussion).Message(uimessages.MessageText(f.lang, "ErrLabelKind")),
		),
	)
}

func page(r *lweb.Request) (labelsPage, error) {
	base := layout.Resolve(r)
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return labelsPage{}, err
	}
	return labelsPage{Base: layout.Base{Section: "labels", Workspace: ws, User: base.User}}, nil
}

func listPage(r *lweb.Request) (labelsPage, error) {
	page, err := page(r)
	if err != nil {
		return labelsPage{}, err
	}
	wsID := page.Workspace.ID
	if page.IssueLabels, err = labelload.Visible(r, wsID, models.LabelKindIssue, false); err != nil {
		return labelsPage{}, err
	}
	if page.DiscussionLabels, err = labelload.Visible(r, wsID, models.LabelKindDiscussion, false); err != nil {
		return labelsPage{}, err
	}
	archivedIssues, err := labelload.Visible(r, wsID, models.LabelKindIssue, true)
	if err != nil {
		return labelsPage{}, err
	}
	archivedDiscussions, err := labelload.Visible(r, wsID, models.LabelKindDiscussion, true)
	if err != nil {
		return labelsPage{}, err
	}
	page.ArchivedLabels = append(archivedIssues, archivedDiscussions...)
	return page, nil
}

func Index(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("labels.index", page)
}

func labelOldInput(form labelInput) map[string]any {
	return map[string]any{
		"name":  form.Name,
		"color": form.Color,
		"kind":  form.Kind,
		"scope": form.Scope,
	}
}

func createFormFragment(r *lweb.Request) *lweb.Response {
	page, err := listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("labels.index", page).Fragment("label-create-form")
}

func createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form labelInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, labelOldInput(form), func() *lweb.Response {
		return createFormFragment(r)
	})
}

func Store(r *lweb.Request) *lweb.Response {
	ws, err := workspace.FromRoute(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := labelInput{lang: i18n.StateFrom(r.Context()).Lang, routeWorkspaceID: ws.ID}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := partial.ValidationInputError(err); invalid != nil && partial.Wants(r) {
			return createFormInvalid(r, invalid, form)
		}
		return lweb.Fail(err)
	}
	createWsID := ws.ID
	if form.Scope == "shared" {
		createWsID = 0
	}
	_, err = actions.CreateLabel(r, createWsID, form.Kind, actions.LabelInput{Name: form.Name, Color: form.Color})
	if errors.Is(err, actions.ErrDuplicateLabel) {
		message := uimessages.MessageText(form.lang, "ErrLabelDup")
		if partial.Wants(r) {
			return createFormInvalid(r, partial.InputError("name", message), form)
		}
		return lweb.Invalid("name", message)
	}
	if err != nil {
		return lweb.Fail(err)
	}
	if partial.Wants(r) {
		page, err := listPage(r)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("labels.index", page).Fragment("labels-content")
	}
	labelsURL, err := routepath.Path(r, "labels.index", "workspace", ws.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(labelsURL).WithStatus(http.StatusSeeOther)
}

func editPage(r *lweb.Request) (labelEditPage, error) {
	page, err := page(r)
	if err != nil {
		return labelEditPage{}, err
	}
	label, err := labelload.FromRouteVisible(r, page.Workspace.ID)
	if err != nil {
		return labelEditPage{}, err
	}
	id := label.ID
	action, err := routepath.Path(r, "labels.update", "workspace", page.Workspace.Slug, "id", id)
	if err != nil {
		return labelEditPage{}, err
	}
	return labelEditPage{
		Base:   page.Base,
		Label:  label,
		Action: action,
	}, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	page, err := editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("labels.edit", page)
}

func Update(r *lweb.Request) *lweb.Response {
	page, err := editPage(r)
	if err != nil {
		return workspace.Error(err)
	}
	form := labelInput{
		lang:             i18n.StateFrom(r.Context()).Lang,
		editing:          true,
		fixedKind:        page.Label.Kind,
		fixedWorkspaceID: page.Label.WorkspaceID,
		ignoreLabelID:    page.Label.ID,
	}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	err = actions.UpdateLabel(r, page.Label.ID, actions.LabelInput{
		Name:            form.Name,
		Color:           form.Color,
		ExpectedVersion: form.Version,
	})
	switch {
	case errors.Is(err, actions.ErrDuplicateLabel):
		return lweb.Invalid("name", uimessages.MessageText(form.lang, "ErrLabelDup"))
	case errors.Is(err, actions.ErrVersionConflict):
		return lweb.Abort(http.StatusConflict)
	case err != nil:
		return workspace.Error(err)
	}
	labelsURL, err := routepath.Path(r, "labels.index", "workspace", page.Workspace.Slug)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.Redirect(labelsURL).WithStatus(http.StatusSeeOther)
}

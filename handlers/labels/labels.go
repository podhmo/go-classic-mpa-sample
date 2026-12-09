package labels

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/services"
	"github.com/podhmo/go-classic-mpa-sample/support/i18n"
	"github.com/podhmo/go-classic-mpa-sample/support/layout"
	"github.com/podhmo/go-classic-mpa-sample/support/partial"
	"github.com/podhmo/go-classic-mpa-sample/support/workspace"
)

type Persistence interface {
	WorkspaceBySlug(context.Context, string) (*store.Workspace, error)
}

type labelsPage struct {
	layout.Base
	IssueLabels      []*store.Label
	DiscussionLabels []*store.Label
	ArchivedLabels   []*store.Label
}

type labelEditPage struct {
	layout.Base
	Label  *store.Label
	Action string
}

type labelInput struct {
	Name    string `json:"name"`
	Color   string `json:"color"`
	Kind    string `json:"kind"`
	Scope   string `json:"scope"`
	Version int64  `json:"version"`

	lang string
}

func (f *labelInput) Rules() validation.Rules {
	f.Name = strings.TrimSpace(f.Name)
	f.Color = strings.TrimSpace(f.Color)
	if f.Scope != "shared" {
		f.Scope = "workspace"
	}

	return validation.For(f,
		rule.Field(&f.Name,
			rule.Required.Message(legacyweb.MessageText(f.lang, "NameRequired")),
			rule.Max(store.MaxLabelNameRunes).Message(fmt.Sprintf(legacyweb.MessageText(f.lang, "ErrTooLong"), legacyweb.FieldLabel(f.lang, "name"), store.MaxLabelNameRunes)),
		),
		rule.Field(&f.Color,
			rule.Required.Message(legacyweb.MessageText(f.lang, "ColorRequired")),
			rule.Regex(`^#[0-9a-fA-F]{6}$`).Message(legacyweb.MessageText(f.lang, "ErrColorHex")),
		),
		rule.Field(&f.Kind,
			rule.In(store.KindLabelIssue, store.KindLabelDiscussion).Message(legacyweb.MessageText(f.lang, "ErrLabelKind")),
		),
	)
}

func page(r *lweb.Request, st Persistence) (labelsPage, error) {
	base := layout.Resolve(r)
	ws, err := st.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return labelsPage{}, err
	}
	return labelsPage{Base: layout.Base{Section: "labels", Workspace: ws, User: base.User}}, nil
}

func legacyLabel(label models.Label) *store.Label {
	workspaceID := int64(0)
	if label.WorkspaceID != nil {
		workspaceID = *label.WorkspaceID
	}
	return &store.Label{
		ID:          label.ID,
		WorkspaceID: workspaceID,
		Kind:        label.Kind,
		Name:        label.Name,
		Color:       label.Color,
		Version:     label.Version,
		Archived:    label.Archived,
	}
}

func visibleLabels(r *lweb.Request, wsID int64, kind string, archived bool) ([]*store.Label, error) {
	labels, err := model.Query[models.Label]().
		Where("kind", "=", kind).
		Where("archived", "=", archived).
		WhereGroup(func(q *model.Builder[models.Label]) *model.Builder[models.Label] {
			return q.WhereNull("workspace_id").OrWhere("workspace_id", "=", wsID)
		}).
		OrderBy("name").
		Get(r)
	if err != nil {
		return nil, err
	}
	out := make([]*store.Label, 0, len(labels))
	for _, label := range labels {
		out = append(out, legacyLabel(label))
	}
	return out, nil
}

func labelByID(r *lweb.Request, id int64) (*store.Label, error) {
	label, err := model.Find[models.Label](r, id)
	if db.IsNotFound(err) {
		return nil, store.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return legacyLabel(label), nil
}

func listPage(r *lweb.Request, st Persistence) (labelsPage, error) {
	page, err := page(r, st)
	if err != nil {
		return labelsPage{}, err
	}
	wsID := page.Workspace.ID
	if page.IssueLabels, err = visibleLabels(r, wsID, store.KindLabelIssue, false); err != nil {
		return labelsPage{}, err
	}
	if page.DiscussionLabels, err = visibleLabels(r, wsID, store.KindLabelDiscussion, false); err != nil {
		return labelsPage{}, err
	}
	archivedIssues, err := visibleLabels(r, wsID, store.KindLabelIssue, true)
	if err != nil {
		return labelsPage{}, err
	}
	archivedDiscussions, err := visibleLabels(r, wsID, store.KindLabelDiscussion, true)
	if err != nil {
		return labelsPage{}, err
	}
	page.ArchivedLabels = append(archivedIssues, archivedDiscussions...)
	return page, nil
}

func Index(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := listPage(r, st)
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

func createFormFragment(r *lweb.Request, st Persistence) *lweb.Response {
	page, err := listPage(r, st)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("labels.index", page).Fragment("label-create-form")
}

func createFormInvalid(r *lweb.Request, st Persistence, invalid *lweb.InputError, form labelInput) *lweb.Response {
	return partial.InvalidForm(r, invalid, labelOldInput(form), func() *lweb.Response {
		return createFormFragment(r, st)
	})
}

func Store(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	form := labelInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := partial.ValidationInputError(err); invalid != nil && partial.Wants(r) {
			return createFormInvalid(r, st, invalid, form)
		}
		return lweb.Fail(err)
	}
	ws, err := st.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspace.Error(err)
	}
	wsID := ws.ID
	if form.Scope == "shared" {
		wsID = 0
	}
	createWsID := wsID
	if form.Scope == "shared" {
		createWsID = 0
	}
	_, err = actions.CreateLabel(r, createWsID, form.Kind, store.LabelInput{Name: form.Name, Color: form.Color})
	if errors.Is(err, store.ErrDuplicateLabel) {
		message := legacyweb.MessageText(form.lang, "ErrLabelDup")
		if partial.Wants(r) {
			return createFormInvalid(r, st, partial.InputError("name", message), form)
		}
		return lweb.Invalid("name", message)
	}
	if err != nil {
		return lweb.Fail(err)
	}
	if partial.Wants(r) {
		page, err := listPage(r, st)
		if err != nil {
			return lweb.Fail(err)
		}
		return lweb.View("labels.index", page).Fragment("labels-content")
	}
	return lweb.Redirect("/w/" + ws.Slug + "/labels").WithStatus(http.StatusSeeOther)
}

func labelID(r *lweb.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id, err == nil && id > 0
}

func labelInScope(l *store.Label, ws *store.Workspace) bool {
	return l.WorkspaceID == 0 || l.WorkspaceID == ws.ID
}

func editPage(r *lweb.Request, st Persistence) (labelEditPage, error) {
	page, err := page(r, st)
	if err != nil {
		return labelEditPage{}, err
	}
	id, ok := labelID(r)
	if !ok {
		return labelEditPage{}, store.ErrNotFound
	}
	label, err := labelByID(r, id)
	if err != nil {
		return labelEditPage{}, err
	}
	if !labelInScope(label, page.Workspace) {
		return labelEditPage{}, store.ErrNotFound
	}
	return labelEditPage{
		Base:   page.Base,
		Label:  label,
		Action: fmt.Sprintf("/w/%s/labels/%d/edit", page.Workspace.Slug, id),
	}, nil
}

func Edit(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := editPage(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	return lweb.View("labels.edit", page)
}

func Update(r *lweb.Request) *lweb.Response {
	st := services.From(r).Store
	page, err := editPage(r, st)
	if err != nil {
		return workspace.Error(err)
	}
	form := labelInput{lang: i18n.StateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if res := partial.MissingVersionConflict(form.Version); res != nil {
			return res
		}
		return lweb.Fail(err)
	}
	if res := partial.MissingVersionConflict(form.Version); res != nil {
		return res
	}
	err = actions.UpdateLabel(r, page.Label.ID, store.LabelInput{
		Name:            form.Name,
		Color:           form.Color,
		ExpectedVersion: form.Version,
	})
	switch {
	case errors.Is(err, store.ErrDuplicateLabel):
		return lweb.Invalid("name", legacyweb.MessageText(form.lang, "ErrLabelDup"))
	case errors.Is(err, store.ErrVersionConflict):
		return lweb.Abort(http.StatusConflict)
	case err != nil:
		return workspace.Error(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/labels").WithStatus(http.StatusSeeOther)
}

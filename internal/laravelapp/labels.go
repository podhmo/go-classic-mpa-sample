package laravelapp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	lweb "go.laravel.com/web"

	"github.com/podhmo/go-classic-mpa-sample/internal/store"
	legacyweb "github.com/podhmo/go-classic-mpa-sample/internal/web"
)

type labelStore interface {
	workspaceStore
	ListLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	ListArchivedLabels(ctx context.Context, wsID int64, kind string) ([]*store.Label, error)
	GetLabel(ctx context.Context, id int64) (*store.Label, error)
	CreateLabel(ctx context.Context, wsID int64, kind string, in store.LabelInput) (int64, error)
	UpdateLabel(ctx context.Context, id int64, in store.LabelInput) error
	ArchiveLabel(ctx context.Context, id int64, archived bool) error
}

type Labels struct {
	store labelStore
}

type labelsPage struct {
	workspacePage
	IssueLabels      []*store.Label
	DiscussionLabels []*store.Label
	ArchivedLabels   []*store.Label
}

type labelEditPage struct {
	workspacePage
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

func (h *Labels) page(r *lweb.Request) (labelsPage, error) {
	base, err := (&Workspaces{store: h.store}).page(r)
	if err != nil {
		return labelsPage{}, err
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return labelsPage{}, err
	}
	return labelsPage{workspacePage: workspacePage{Section: "labels", Workspace: ws, User: base.User}}, nil
}

func (h *Labels) listPage(r *lweb.Request) (labelsPage, error) {
	page, err := h.page(r)
	if err != nil {
		return labelsPage{}, err
	}
	wsID := page.Workspace.ID
	if page.IssueLabels, err = h.store.ListLabels(r, wsID, store.KindLabelIssue); err != nil {
		return labelsPage{}, err
	}
	if page.DiscussionLabels, err = h.store.ListLabels(r, wsID, store.KindLabelDiscussion); err != nil {
		return labelsPage{}, err
	}
	archivedIssues, err := h.store.ListArchivedLabels(r, wsID, store.KindLabelIssue)
	if err != nil {
		return labelsPage{}, err
	}
	archivedDiscussions, err := h.store.ListArchivedLabels(r, wsID, store.KindLabelDiscussion)
	if err != nil {
		return labelsPage{}, err
	}
	page.ArchivedLabels = append(archivedIssues, archivedDiscussions...)
	return page, nil
}

func (h *Labels) Index(r *lweb.Request) *lweb.Response {
	page, err := h.listPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("labels.index", page)
}

func wantsPartial(r *lweb.Request) bool {
	return r.Header.Get("X-Partial") == "1"
}

func labelOldInput(form labelInput) map[string]any {
	return map[string]any{
		"name":  form.Name,
		"color": form.Color,
		"kind":  form.Kind,
		"scope": form.Scope,
	}
}

func validationInputError(err error) *lweb.InputError {
	var inputErr *lweb.InputError
	if errors.As(err, &inputErr) {
		return inputErr
	}
	return nil
}

func (h *Labels) createFormInvalid(r *lweb.Request, invalid *lweb.InputError, form labelInput) *lweb.Response {
	r.Session().FlashInput(labelOldInput(form))
	page, err := h.listPage(r)
	if err != nil {
		return lweb.Fail(err)
	}
	return lweb.View("labels.index", page).
		Fragment("label-create-form").
		WithErrors(invalid).
		WithStatus(http.StatusUnprocessableEntity)
}

func (h *Labels) Store(r *lweb.Request) *lweb.Response {
	form := labelInput{lang: localeStateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		if invalid := validationInputError(err); invalid != nil && wantsPartial(r) {
			return h.createFormInvalid(r, invalid, form)
		}
		return lweb.Fail(err)
	}
	ws, err := h.store.WorkspaceBySlug(r, r.PathValue("workspace"))
	if err != nil {
		return workspaceError(err)
	}
	wsID := ws.ID
	if form.Scope == "shared" {
		wsID = 0
	}
	createWsID := wsID
	if form.Scope == "shared" {
		createWsID = 0
	}
	_, err = h.store.CreateLabel(r, createWsID, form.Kind, store.LabelInput{Name: form.Name, Color: form.Color})
	if errors.Is(err, store.ErrDuplicateLabel) {
		message := legacyweb.MessageText(form.lang, "ErrLabelDup")
		if wantsPartial(r) {
			invalid := &lweb.InputError{Fields: validation.Errors{{Field: "name", Messages: []string{message}}}}
			return h.createFormInvalid(r, invalid, form)
		}
		return lweb.Invalid("name", message)
	}
	if err != nil {
		return lweb.Fail(err)
	}
	if wantsPartial(r) {
		page, err := h.listPage(r)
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

func (h *Labels) editPage(r *lweb.Request) (labelEditPage, error) {
	page, err := h.page(r)
	if err != nil {
		return labelEditPage{}, err
	}
	id, ok := labelID(r)
	if !ok {
		return labelEditPage{}, store.ErrNotFound
	}
	label, err := h.store.GetLabel(r, id)
	if err != nil {
		return labelEditPage{}, err
	}
	if !labelInScope(label, page.Workspace) {
		return labelEditPage{}, store.ErrNotFound
	}
	return labelEditPage{
		workspacePage: page.workspacePage,
		Label:         label,
		Action:        fmt.Sprintf("/w/%s/labels/%d/edit", page.Workspace.Slug, id),
	}, nil
}

func (h *Labels) Edit(r *lweb.Request) *lweb.Response {
	page, err := h.editPage(r)
	if err != nil {
		return workspaceError(err)
	}
	return lweb.View("labels.edit", page)
}

func (h *Labels) Update(r *lweb.Request) *lweb.Response {
	page, err := h.editPage(r)
	if err != nil {
		return workspaceError(err)
	}
	form := labelInput{lang: localeStateFrom(r.Context()).Lang}
	if err := r.ValidateInto(&form); err != nil {
		return lweb.Fail(err)
	}
	err = h.store.UpdateLabel(r, page.Label.ID, store.LabelInput{
		Name:            form.Name,
		Color:           form.Color,
		ExpectedVersion: form.Version,
	})
	switch {
	case errors.Is(err, store.ErrDuplicateLabel):
		return lweb.Invalid("name", legacyweb.MessageText(form.lang, "ErrLabelDup"))
	case errors.Is(err, store.ErrVersionConflict):
		return lweb.Invalid("name", legacyweb.MessageText(form.lang, "ErrStaleObject"))
	case err != nil:
		return workspaceError(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/labels").WithStatus(http.StatusSeeOther)
}

func (h *Labels) Archive(r *lweb.Request) *lweb.Response {
	page, err := h.editPage(r)
	if err != nil {
		return workspaceError(err)
	}
	archivedValue := r.FormValue("archived")
	var archived bool
	switch archivedValue {
	case "1":
		archived = true
	case "0":
	default:
		return lweb.Abort(http.StatusBadRequest)
	}
	if err := h.store.ArchiveLabel(r, page.Label.ID, archived); err != nil {
		return workspaceError(err)
	}
	return lweb.Redirect("/w/" + page.Workspace.Slug + "/labels").WithStatus(http.StatusSeeOther)
}

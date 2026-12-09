package laravelapi

import (
	"context"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/actions"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacycontract"
	"github.com/podhmo/go-classic-mpa-sample/internal/legacyconv"
	"github.com/podhmo/go-classic-mpa-sample/models"
	"github.com/podhmo/go-classic-mpa-sample/support/labelload"
)

// Labels adapts production label actions and read models to the frozen
// /api/v1 backend shape.
type Labels struct {
	database *db.DB
}

func NewLabels(database *db.DB) *Labels {
	return &Labels{database: database}
}

func legacyLabelModel(label *models.Label) *legacycontract.Label {
	if label == nil {
		return nil
	}
	converted := legacyconv.Label(*label)
	return &converted
}

func legacyLabelValue(label *models.Label, err error) (*legacycontract.Label, error) {
	if err != nil {
		return nil, err
	}
	return legacyLabelModel(label), nil
}

func actionLabelInput(input legacycontract.LabelInput) actions.LabelInput {
	return actions.LabelInput{Name: input.Name, Color: input.Color, ExpectedVersion: input.ExpectedVersion}
}

func (s *Labels) ListLabels(ctx context.Context, wsID int64, kind string) ([]*legacycontract.Label, error) {
	labels, err := labelload.Visible(s.database.Context(ctx), wsID, kind, false)
	if err != nil {
		return nil, err
	}
	out := make([]*legacycontract.Label, 0, len(labels))
	for _, label := range labels {
		out = append(out, legacyLabelModel(label))
	}
	return out, nil
}

func (s *Labels) GetLabel(ctx context.Context, id int64) (*legacycontract.Label, error) {
	return legacyLabelValue(labelload.ByID(s.database.Context(ctx), id))
}

func (s *Labels) LabelByName(ctx context.Context, wsID int64, kind, name string) (*legacycontract.Label, error) {
	return legacyLabelValue(labelload.ByName(s.database.Context(ctx), wsID, kind, name))
}

func (s *Labels) CreateLabel(ctx context.Context, wsID int64, kind string, input legacycontract.LabelInput) (int64, error) {
	label, err := actions.CreateLabel(s.database.Context(ctx), wsID, kind, actionLabelInput(input))
	if err != nil {
		return 0, err
	}
	return label.ID, nil
}

func (s *Labels) UpdateLabel(ctx context.Context, id int64, input legacycontract.LabelInput) error {
	return actions.UpdateLabel(s.database.Context(ctx), id, actionLabelInput(input))
}

func (s *Labels) ArchiveLabel(ctx context.Context, id int64, archived bool) error {
	return actions.ArchiveLabel(s.database.Context(ctx), id, archived)
}

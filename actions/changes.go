package actions

import (
	"context"
	"time"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// RecordChange writes one invalidation hint. Call it inside the same
// transaction as the mutation it describes; watchers poll the changes table
// after commit.
func RecordChange(ctx context.Context, change events.Change) error {
	_, err := db.Exec(ctx,
		"INSERT INTO changes(topic, kind, target, parent, created_at) VALUES(?, ?, ?, ?, ?)",
		change.Topic, change.Kind, change.Target, change.Parent, time.Now().UTC())
	return err
}

//declscope:shared

package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/podhmo/go-classic-mpa-sample/internal/events"
)

// commitTx records the change hints inside tx, then commits. Writing the
// rows in the same transaction keeps hint and mutation atomic: a commit
// means the event rows exist, a rollback loses both. Mutators use it in
// place of tx.Commit() wherever a hint must be emitted.
func (s *Store) commitTx(ctx context.Context, tx *sql.Tx, changes ...events.Change) error {
	for _, c := range changes {
		if _, err := tx.ExecContext(ctx,
			"INSERT INTO changes(topic, kind, target, parent, created_at) VALUES(?, ?, ?, ?, ?)",
			c.Topic, c.Kind, c.Target, c.Parent, time.Now().UTC().Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// workspaceCountsChange invalidates workspace list rows whose issue or
// discussion count changed. It is deliberately separate from the resource
// topic: list subscribers need one workspace-scoped hint, not knowledge of
// the issue/discussion id.
func workspaceCountsChange(wsID int64) events.Change {
	return events.Change{Topic: events.WorkspacesTopic, Kind: events.KindEdit, Target: wsID}
}

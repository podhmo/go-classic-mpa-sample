package actions

import (
	"context"
	"log"
	"time"

	"go.laravel.com/model"

	"github.com/podhmo/go-classic-mpa-sample/liveupdates"
	"github.com/podhmo/go-classic-mpa-sample/models"
)

// RecordChange writes one invalidation hint. Call it inside the same
// transaction as the mutation it describes; watchers poll the changes table
// after commit.
func RecordChange(ctx context.Context, change liveupdates.Change) error {
	var cause *string
	if change.Cause != "" {
		cause = &change.Cause
	}
	stored := models.Change{
		Topic:  change.Topic,
		Kind:   change.Kind,
		Target: change.Target,
		Parent: change.Parent,
		Cause:  cause,
	}
	return model.Create(ctx, &stored)
}

const (
	watchInterval   = 250 * time.Millisecond
	changeRetention = 5 * time.Minute
	purgeInterval   = time.Minute
)

// LatestChangeSeq returns the high-water mark of the changes table — the
// seq a fresh watcher starts from so it does not replay backlog.
func LatestChangeSeq(ctx context.Context) (int64, error) {
	seq, err := model.Query[models.Change]().Max[*int64](ctx, "seq")
	if err != nil || seq == nil {
		return 0, err
	}
	return *seq, nil
}

// ListChanges returns the recorded changes with seq > after, in seq order.
// The returned Seq is the table's position, distinct from the hub's
// in-process sequence assigned on publish.
func ListChanges(ctx context.Context, after int64) ([]liveupdates.Change, error) {
	rows, err := model.Query[models.Change]().
		WhereGt("seq", after).
		OrderBy("seq").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	changes := make([]liveupdates.Change, len(rows))
	for i, row := range rows {
		changes[i] = liveupdates.Change{Seq: row.ID, Topic: row.Topic, Kind: row.Kind, Target: row.Target, Parent: row.Parent}
		if row.Cause != nil {
			changes[i].Cause = *row.Cause
		}
	}
	return changes, nil
}

// PurgeChanges deletes change rows recorded before before.
func PurgeChanges(ctx context.Context, before time.Time) error {
	_, err := model.Query[models.Change]().WhereLt("created_at", before.UTC()).Delete(ctx)
	return err
}

// WatchChanges polls the changes table and calls fn for every row with
// seq > after until ctx is done — how the server's SSE hub learns about
// writes made by other processes. The caller supplies the start watermark
// via a synchronous LatestChangeSeq call: sampling inside the goroutine
// would let a commit slip between goroutine start and its first read.
// Poll errors are logged and retried on the next tick; a dying database
// makes the loop noisy but not dead.
func WatchChanges(ctx context.Context, after int64, fn func(liveupdates.Change)) {
	watchChanges(ctx, watchInterval, after, fn)
}

func watchChanges(ctx context.Context, interval time.Duration, after int64, fn func(liveupdates.Change)) {
	last := after
	tick := time.NewTicker(interval)
	defer tick.Stop()
	lastPurge := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		changes, err := ListChanges(ctx, last)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("actions: watch changes: %v", err)
			continue
		}
		for _, c := range changes {
			fn(c)
			last = c.Seq
		}
		if time.Since(lastPurge) > purgeInterval {
			lastPurge = time.Now()
			if err := PurgeChanges(ctx, lastPurge.Add(-changeRetention)); err != nil && ctx.Err() == nil {
				log.Printf("actions: purge changes: %v", err)
			}
		}
	}
}

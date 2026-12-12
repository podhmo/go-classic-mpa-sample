package models

import "time"

// Change is one durable invalidation hint read by the cross-process SSE
// watcher. ID is the database seq column; the public event type keeps the
// Seq name because seq is ordering semantics rather than an entity key.
type Change struct {
	ID        int64     `json:"seq" db:"seq"`
	Topic     string    `json:"topic"`
	Kind      string    `json:"kind"`
	Target    int64     `json:"target"`
	Parent    int64     `json:"parent"`
	Cause     *string   `json:"cause"`
	CreatedAt time.Time `json:"created_at"`
}

func (Change) TableName() string { return "changes" }

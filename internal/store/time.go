package store

import (
	"database/sql"
	"fmt"
	"time"
)

const sqliteTimeLayout = "2006-01-02 15:04:05.999999999"

var sqliteTimeLayouts = []string{
	sqliteTimeLayout,
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04",
	"2006-01-02T15:04",
	time.DateOnly,
}

func formatSQLiteTime(t time.Time) string {
	return t.UTC().Format(sqliteTimeLayout)
}

func sqliteNow() string {
	return formatSQLiteTime(time.Now().UTC())
}

func parseSQLiteTime(text string) (time.Time, error) {
	for _, layout := range sqliteTimeLayouts {
		if t, err := time.ParseInLocation(layout, text, time.UTC); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("store: %q isn't a SQLite datetime", text)
}

type nullSQLiteTime struct {
	Time  time.Time
	Valid bool
}

func (n *nullSQLiteTime) Scan(src any) error {
	if src == nil {
		n.Time, n.Valid = time.Time{}, false
		return nil
	}
	n.Valid = true
	switch src := src.(type) {
	case time.Time:
		n.Time = src.UTC()
		return nil
	case int64:
		// Transitional legacy encoding: every business timestamp was Unix
		// seconds before the datetime-text migration.
		n.Time = time.Unix(src, 0).UTC()
		return nil
	case string:
		t, err := parseSQLiteTime(src)
		n.Time = t
		return err
	case []byte:
		t, err := parseSQLiteTime(string(src))
		n.Time = t
		return err
	default:
		return fmt.Errorf("store: cannot scan %T as SQLite datetime", src)
	}
}

var _ sql.Scanner = (*nullSQLiteTime)(nil)

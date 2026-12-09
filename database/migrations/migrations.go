// Package migrations lists zatudan's Laravel-managed schema migrations.
package migrations

import (
	"go.laravel.com/db"
	"go.laravel.com/session"
)

var All = []db.Migration{
	{Name: "2026_12_09_000000_create_laravel_sessions_table", Run: session.CreateTable},
}

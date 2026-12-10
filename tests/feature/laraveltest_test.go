package feature_test

import (
	"testing"

	"go.laravel.com/db"

	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestLaravelTestHarnessServesSeededWorkspaces(t *testing.T) {
	client := tests.New(t)
	client.AssertDatabaseHas("workspaces", db.Values{"slug": "default"})
	client.Get("/workspaces").AssertOK().AssertSee("default")
}

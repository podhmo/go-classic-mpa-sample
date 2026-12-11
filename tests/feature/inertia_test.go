package feature_test

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/podhmo/go-classic-mpa-sample/tests"
)

func TestInertiaIssuePages(t *testing.T) {
	t.Setenv("ZATUDAN_FRONTEND", "inertia")
	client := tests.New(t, laraveltest.SeedOnce("demo"))

	client.Get("/w/default/issues").AssertOK().
		AssertInertia("Issues/Index").
		AssertProp("workspace.slug", "default").
		AssertProp("urls.index", "/w/default/issues")

	client.Get("/w/default/issues/1").AssertOK().
		AssertInertia("Issues/Show").
		AssertProp("issue.id", 1).
		AssertProp("urls.events", "/w/default/issues/1/events")

	client.Get("/w/default/issues/new").AssertOK().
		AssertInertia("Issues/Form").
		AssertProp("workspace.slug", "default")
}

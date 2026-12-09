// Package tests builds zatudan's upstream-style Laravel test clients.
package tests

import (
	"testing"

	"go.laravel.com/laraveltest"

	"github.com/podhmo/go-classic-mpa-sample/bootstrap"
)

// New returns a feature-test client with an isolated migrated database and
// zatudan's required master data. Per-test options can override services or
// subsystem fakes without changing this baseline.
func New(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{
			"APP_ENV":           "testing",
			"BCRYPT_ROUNDS":     "4",
			"DATABASE_URL":      "sqlite::memory:",
			"OTEL_SDK_DISABLED": "true",
		}),
		laraveltest.RefreshDatabase,
		laraveltest.SeedOnce("master"),
	}, with...)
	return laraveltest.New(t, bootstrap.Options(), with...)
}

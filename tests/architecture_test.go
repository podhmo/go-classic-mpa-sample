package tests

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func moduleRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Dir(filepath.Dir(file))
}

func dependencyList(t *testing.T, packages ...string) []string {
	t.Helper()
	args := append([]string{"list", "-deps"}, packages...)
	cmd := exec.Command("go", args...)
	cmd.Dir = moduleRoot(t)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.Fields(string(out))
}

func TestProductionPackagesDoNotDependOnInternalCompatibility(t *testing.T) {
	packages := []string{
		"./actions",
		"./database/demoseed",
		"./database/seeders",
		"./export",
		"./gitrepo",
		"./handlers/...",
		"./liveupdates",
		"./models",
		"./resources",
		"./routes",
		"./services",
		"./support/...",
	}
	for _, dep := range dependencyList(t, packages...) {
		if strings.HasPrefix(dep, "github.com/podhmo/go-classic-mpa-sample/internal/") {
			t.Errorf("production package dependency reaches internal compatibility package %s", dep)
		}
	}
}

func TestBootstrapDoesNotDependOnClassicStoreOrWeb(t *testing.T) {
	for _, dep := range dependencyList(t, "./bootstrap") {
		switch dep {
		case "github.com/podhmo/go-classic-mpa-sample/internal/store",
			"github.com/podhmo/go-classic-mpa-sample/internal/web":
			t.Errorf("bootstrap dependency reaches frozen classic package %s", dep)
		}
	}
}

func TestSupportPackagesDoNotDependOnHandlers(t *testing.T) {
	for _, dep := range dependencyList(t, "./support/...") {
		if strings.HasPrefix(dep, "github.com/podhmo/go-classic-mpa-sample/handlers") {
			t.Errorf("support package dependency reaches handler package %s", dep)
		}
	}
}

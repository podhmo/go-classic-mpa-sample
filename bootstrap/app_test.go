package bootstrap

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPersistentAppKeySurvivesReloads(t *testing.T) {
	t.Setenv("APP_KEY", "")
	dbPath := filepath.Join(t.TempDir(), "app.db")
	first, err := persistentAppKey("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("first key: %v", err)
	}
	second, err := persistentAppKey("sqlite:" + dbPath)
	if err != nil {
		t.Fatalf("second key: %v", err)
	}
	if first == "" || first != second {
		t.Fatalf("keys differ: first=%q second=%q", first, second)
	}
	info, err := os.Stat(dbPath + ".key")
	if err != nil {
		t.Fatalf("key file: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %o, want 600", info.Mode().Perm())
	}
}

func TestPersistentAppKeyUsesEnvironmentOverride(t *testing.T) {
	t.Setenv("APP_KEY", "base64:test-override")
	key, err := persistentAppKey("sqlite::memory:")
	if err != nil {
		t.Fatal(err)
	}
	if key != "base64:test-override" {
		t.Fatalf("key = %q, want APP_KEY override", key)
	}
	if !strings.HasPrefix(key, "base64:") {
		t.Fatalf("key = %q, want base64 prefix", key)
	}
}

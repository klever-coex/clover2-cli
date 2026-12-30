package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncNpmLock(t *testing.T) {
	root := t.TempDir()
	const manifest = `{"name":"test","metadata":{"version":"8.8.8"},"version":"0.1.0"}`
	const lock = `{ "lockfileVersion": 3, "packages": {"node_modules/dep":{"version":"8.8.8"},"":{"version":"0.1.0"}}, "version":"0.1.0" }`
	files := map[string]string{"package.json": manifest, "package-lock.json": lock}
	for file, data := range files {
		if err := os.WriteFile(filepath.Join(root, file), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	stores, err := DiscoverStrict(root, nil)
	if err != nil || len(stores) != 3 {
		t.Fatalf("stores %v: %v", stores, err)
	}
	if err = Sync(stores, mkVersion(0, 3, 0)); err != nil {
		t.Fatal(err)
	}
	for file, data := range files {
		got, err := os.ReadFile(filepath.Join(root, file))
		if err != nil || string(got) != strings.ReplaceAll(data, "0.1.0", "0.3.0") {
			t.Fatalf("%s: %s %v", file, got, err)
		}
	}
}

func TestDiscoverStrict(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"version":"bad"}`), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverStrict(root, nil); err == nil {
		t.Fatal("malformed version skipped")
	}
}

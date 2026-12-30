package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
)

func writeFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
}

func expectContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != want {
		t.Fatalf("%s: got %s, want %s (%v)", path, got, want, err)
	}
	leftovers, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".clover2-version-*"))
	if err != nil || len(leftovers) > 0 {
		t.Fatalf("staging directories left: %v (%v)", leftovers, err)
	}
}

func TestInvalidManifestPreventsUpdate(t *testing.T) {
	for _, tc := range []struct{ file, data string }{
		{"package.json", `{"version":`},
		{"package.xml", "<package>\n<version>1.2.3</version>\n"},
		{"package-lock.json", `{"lockfileVersion":3,"version":"1.2.3","packages":{}}`},
		{"package-lock.json", `{"lockfileVersion":3,"version":"bad"}`},
	} {
		t.Run(tc.file, func(t *testing.T) {
			root := t.TempDir()
			const config = `{"project":{"version":"1.2.3"}}`
			const npm = `{"name":"ui","version":"1.2.0"}`
			writeFixture(t, cliapp.ConfigPath(root), config)
			first := filepath.Join(root, "a", "package.json")
			writeFixture(t, first, npm)
			if tc.file == "package-lock.json" {
				writeFixture(t, filepath.Join(root, "z", "package.json"), npm)
			}
			broken := filepath.Join(root, "z", tc.file)
			writeFixture(t, broken, tc.data)
			cfg := mustCfg(t, root)
			if _, err := Bump(root, cfg, "patch"); err == nil {
				t.Fatal("bump accepted malformed store")
			}
			if _, err := Set(root, cfg, mkVersion(2, 0, 0)); err == nil {
				t.Fatal("set accepted malformed store")
			}
			expectContents(t, cliapp.ConfigPath(root), config)
			expectContents(t, first, npm)
			expectContents(t, broken, tc.data)
		})
	}
}

func TestBatchRollback(t *testing.T) {
	root := t.TempDir()
	a, b, c := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	var edits batch
	defer edits.cleanup()
	for _, path := range []string{a, b, c} {
		writeFixture(t, path, "original")
		if err := os.Chmod(path, 0640); err != nil {
			t.Fatal(err)
		}
		next, err := edits.stage(path, false)
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, next, "updated")
	}
	// The third destination changes after staging. The first two renames
	// must be undone without overwriting the concurrent edit.
	writeFixture(t, c, "user edit")
	if err := edits.commit(); err == nil || !strings.Contains(err.Error(), "changed during") {
		t.Fatalf("expected concurrent edit error, got %v", err)
	}
	edits.cleanup()
	for _, path := range []string{a, b} {
		expectContents(t, path, "original")
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0640 {
			t.Fatalf("mode not restored: %v %v", info, err)
		}
	}
	expectContents(t, c, "user edit")
}

func TestReadOnlyCanonDoesNotChangeStores(t *testing.T) {
	root := t.TempDir()
	const config = `{"project":{"version":"0.2.2"}}`
	const manifest = `{"version":"0.2.2"}`
	path := cliapp.ConfigPath(root)
	writeFixture(t, path, config)
	writeFixture(t, filepath.Join(root, "package.json"), manifest)
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	if _, err := Set(root, mustCfg(t, root), mkVersion(0, 3, 0)); err == nil {
		t.Fatal("wrote read-only config")
	}
	expectContents(t, path, config)
	expectContents(t, filepath.Join(root, "package.json"), manifest)
}

func TestSetPreservesMetadataAndSkipsUnchangedFiles(t *testing.T) {
	root := t.TempDir()
	const config = `{"custom":9007199254740993, "project": {"name":"x","version":"0.2.2"}}`
	const xml = "<package>\n<!--\n<version>7.0.0</version>\n-->\n<version>0.2.2</version>\n<export><version>4.0.0</version></export>\n</package>\n"
	path := filepath.Join(root, "package.xml")
	writeFixture(t, cliapp.ConfigPath(root), config)
	writeFixture(t, path, xml)
	for i := 0; i < 2; i++ {
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		changed, err := Set(root, mustCfg(t, root), mkVersion(0, 3, 0))
		if err != nil || len(changed) != 1-i {
			t.Fatalf("iteration %d: %v %v", i, changed, err)
		}
		expectContents(t, path, strings.Replace(xml, "0.2.2", "0.3.0", 1))
		expectContents(t, cliapp.ConfigPath(root), strings.Replace(config, "0.2.2", "0.3.0", 1))
		after, err := os.Stat(path)
		if err != nil || (i == 1 && !os.SameFile(before, after)) {
			t.Fatalf("unchanged file replaced: %v", err)
		}
	}
}

func TestCommitFailureRestoresOriginalFiles(t *testing.T) {
	root := t.TempDir()
	var edits batch
	defer edits.cleanup()
	for _, name := range []string{"first", "last"} {
		path := filepath.Join(root, name)
		writeFixture(t, path, "original")
		next, err := edits.stage(path, false)
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, next, "new contents")
		if name == "last" {
			if err := os.Remove(next); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := edits.commit(); err == nil {
		t.Fatal("committed without the last staged file")
	}
	edits.cleanup()
	for _, name := range []string{"first", "last"} {
		expectContents(t, filepath.Join(root, name), "original")
	}
}

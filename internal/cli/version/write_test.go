package version

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
)

func TestInvalidOutputLeavesProjectUntouched(t *testing.T) {
	root := t.TempDir()
	t.Setenv(cliapp.RootEnv, root)
	if err := os.Mkdir(filepath.Join(root, "tooling"), 0755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tooling/tooling.json": `{"project":{"version":"1.2.3"}}`,
		"package.json":         `{"name":"demo","version":"1.2.0"}`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"set", "2.0.0"}, {"bump", "minor"}, {"sync"}} {
		for _, flags := range [][]string{{"--json", "--field", "unknown"}, {"--field", "unknown"}} {
			cmd := Command()
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			cmd.SetArgs(append(args, flags...))
			var coded *cliapp.Error
			if err := cmd.Execute(); !errors.As(err, &coded) || coded.Code != cliapp.ExitBadArgument {
				t.Fatalf("%v %v: unexpected error %v", args, flags, err)
			}
			for name, want := range files {
				got, err := os.ReadFile(filepath.Join(root, name))
				if err != nil || string(got) != want {
					t.Fatalf("%v %v changed %s: %s (%v)", args, flags, name, got, err)
				}
			}
		}
	}
}

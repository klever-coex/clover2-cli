package version

import "testing"

func TestBumpArguments(t *testing.T) {
	cmd := bumpCmd()
	for _, field := range []string{"major", "minor", "patch"} {
		if err := cmd.ValidateArgs([]string{field}); err != nil {
			t.Errorf("bump %s: %v", field, err)
		}
	}
	for _, args := range [][]string{nil, {"rc"}, {"minor", "patch"}} {
		if err := cmd.ValidateArgs(args); err == nil {
			t.Errorf("bump accepted %q", args)
		}
	}
	if cmd.Flags().Lookup("base") != nil {
		t.Error("bump still exposes --base")
	}
}

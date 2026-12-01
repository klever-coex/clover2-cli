package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
	"testing"

	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
)

// runRobot executes 'clover2 robot args...' and returns stdout plus the
// exit code (0 on success).
func runRobot(t *testing.T, args ...string) (string, int) {
	t.Helper()

	var buf bytes.Buffer
	cliapp.SetOutput(&buf)
	t.Cleanup(func() { cliapp.SetOutput(os.Stdout) })

	root := &cobra.Command{Use: "clover2", SilenceErrors: true, SilenceUsage: true}
	root.SetOut(io.Discard)
	root.AddCommand(robotCommand())
	root.SetArgs(append([]string{"robot"}, args...))

	err := root.Execute()
	if err == nil {
		return buf.String(), 0
	}

	var coded *cliapp.Error
	if !errors.As(err, &coded) {
		t.Fatalf("robot %v: %v", args, err)
	}

	return buf.String(), int(coded.Code)
}

func TestRobotDispatch(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	// nothing listens on the default port: proves the name became
	// http://<name>:7550 and the request was attempted
	if _, code := runRobot(t, "robot-1234", "info"); code != int(cliapp.ExitNetwork) {
		t.Fatalf("info: code %d", code)
	}

	if _, code := runRobot(t, "robot-1234", "bogus"); code != int(cliapp.ExitBadArgument) {
		t.Fatalf("bogus: code %d", code)
	}

	if _, code := runRobot(t, "robot-1234", "info", "--agent", "http://127.0.0.1:1", "--token-file", "/nonexistent"); code != int(cliapp.ExitNetwork) {
		t.Fatalf("flag override: code %d", code)
	}
}

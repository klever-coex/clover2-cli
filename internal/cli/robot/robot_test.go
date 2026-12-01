package robotcmd

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/klever-coex/clover2-cli/internal/agent"
	"github.com/klever-coex/clover2-cli/internal/cliapp"
	"github.com/klever-coex/clover2-cli/internal/robot"

	"github.com/klever-coex/clover2-cli/robot/protocol"
)

const testToken = "secret"

// run executes 'args' against the commands built by opener and returns
// stdout plus the exit code (0 on success).
func run(t *testing.T, opener Opener, args ...string) (string, int) {
	t.Helper()

	var buf bytes.Buffer
	cliapp.SetOutput(&buf)
	t.Cleanup(func() { cliapp.SetOutput(os.Stdout) })

	root := &cobra.Command{Use: "clover2", SilenceErrors: true, SilenceUsage: true}
	RemoteFlags(root)
	root.AddCommand(Commands(opener)...)
	root.SetArgs(args)
	root.SetOut(io.Discard)

	err := root.Execute()
	if err == nil {
		return buf.String(), 0
	}

	var coded *cliapp.Error
	if !errors.As(err, &coded) {
		t.Fatalf("args %v: %v", args, err)
	}

	return buf.String(), int(coded.Code)
}

// remoteRobot1 supplies the robot name the way 'clover2 robot <name>' does.
func remoteRobot1(cmd *cobra.Command, _ string) (protocol.Caller, error) {
	return Remote(cmd, "robot-1")
}

func newAgent(t *testing.T, token string) string {
	t.Helper()

	srv := httptest.NewServer(agent.New(
		agent.Options{Token: []byte(token), Log: slog.New(slog.NewTextHandler(io.Discard, nil))},
		robot.NewDispatch(robot.Options{AgentVersion: "agent-9.9"}),
	).Handler())
	t.Cleanup(srv.Close)

	return srv.URL
}

func TestLocalCommands(t *testing.T) {
	out, code := run(t, Local, "info", "--json")
	if code != 0 || !strings.Contains(out, `"agentVersion":"dev"`) || !strings.Contains(out, `"capabilities":{`) {
		t.Fatalf("code %d, out %s", code, out)
	}

	if out, code = run(t, Local, "hostname", "get"); code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("code %d, out %q", code, out)
	}
}

func TestRemoteDefaultTokenFile(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	// trailing newline must be tolerated
	path := filepath.Join(configDir, "clover2", "robots", "robot-1.token")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(testToken+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	url := newAgent(t, testToken)

	out, code := run(t, remoteRobot1, "health", "--agent", url)
	if code != 0 || !strings.Contains(out, "agentVersion: agent-9.9") {
		t.Fatalf("code %d, out %q", code, out)
	}

	if out, code = run(t, remoteRobot1, "hostname", "get", "--agent", url, "--token-file", filepath.Join(t.TempDir(), "missing.token")); code != 1 || out != "" {
		t.Fatalf("no token: code %d, out %q", code, out)
	}

	if _, code = run(t, remoteRobot1, "info", "--agent", url, "--token-file", t.TempDir()); code != int(cliapp.ExitBadArgument) {
		t.Fatalf("unreadable token: code %d", code)
	}
}

func TestRemoteErrors(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	if _, code := run(t, remoteRobot1, "info", "--agent", "http://127.0.0.1:1"); code != int(cliapp.ExitNetwork) {
		t.Fatalf("unreachable: code %d", code)
	}

	url := newAgent(t, testToken)
	if _, code := run(t, remoteRobot1, "info", "--agent", url, "--token-file", filepath.Join(t.TempDir(), "none")); code != 1 {
		t.Fatalf("wrong token: code %d", code)
	}
}

func TestTextOutput(t *testing.T) {
	out, code := run(t, Local, "info")
	if code != 0 {
		t.Fatalf("code %d", code)
	}

	for _, key := range []string{"agentVersion:", "arch:", "capabilities: {", "disk: {"} {
		if !strings.Contains(out, key) {
			t.Fatalf("out %q lacks %q", out, key)
		}
	}

	if out, code = run(t, Local, "info", "--format", "yaml"); code != 0 || !strings.Contains(out, "hostname:") {
		t.Fatalf("code %d, out %q", code, out)
	}
}

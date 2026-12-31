package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
)

type fixture struct {
	*testing.T
	Planner
}

func (f fixture) git(args ...string) string {
	f.Helper()
	c := exec.Command("git", args...)
	c.Dir = f.root
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull)
	data, err := c.CombinedOutput()
	if err != nil {
		f.Fatalf("git %v: %v: %s", args, err, data)
	}
	return strings.TrimSpace(string(data))
}

func (f fixture) advance(branch, version string) string {
	f.Helper()
	path := cliapp.ConfigPath(f.root)
	if err := os.WriteFile(path, []byte(fmt.Sprintf(`{"project":{"version":%q}}`, version)), 0644); err != nil {
		f.Fatal(err)
	}
	f.git("add", "tooling/tooling.json")
	f.git("commit", "-qm", version, "--allow-empty")
	f.git("update-ref", "refs/remotes/origin/"+branch, "HEAD")
	return f.git("rev-parse", "HEAD")
}

func setup(t *testing.T) fixture {
	t.Helper()
	f := fixture{t, New(t.TempDir(), cliapp.ReleaseConfig{})}
	f.git("init", "-q", "-b", "master")
	f.git("config", "user.name", "Test")
	f.git("config", "user.email", "test@example.invalid")
	if err := os.Mkdir(filepath.Join(f.root, "tooling"), 0755); err != nil {
		t.Fatal(err)
	}
	f.advance("master", "0.2.2")
	f.git("tag", "v0.2.2")
	f.advance("release/0.3", "0.3.0")
	return f
}

func TestPlanReadOnly(t *testing.T) {
	f := setup(t)
	before := f.git("show-ref")
	p, err := f.Prepare("0.4.0")
	if err != nil || !p.CreateBranch || !p.UpdateStores || p.SHA != f.git("rev-parse", "v0.2.2") || p.Branch != "release/0.4" {
		t.Fatalf("%+v: %v", p, err)
	}
	dev, err := f.Development("0.4.0")
	if err != nil || dev.CreateBranch || dev.Branch != "master" {
		t.Fatalf("%+v: %v", dev, err)
	}
	if _, err = f.Prepare("0.2.3"); err == nil {
		t.Fatal("bootstrapped patch from master")
	}
	if _, err = f.Candidate("0.3.0", "v0.3.0-rc.2"); err == nil {
		t.Fatal("skipped an RC")
	}
	if before != f.git("show-ref") || f.git("status", "--porcelain") != "" {
		t.Fatal("planning modified repository")
	}
}

func TestPromoteAnnotatedCandidate(t *testing.T) {
	f := setup(t)
	rc, err := f.Candidate("0.3.0", "")
	if err != nil || rc.Tag != "v0.3.0-rc.1" || rc.Mode != "pre-release" {
		t.Fatalf("%+v: %v", rc, err)
	}
	f.git("tag", "-a", rc.Tag, "-m", "rc")
	f.advance("release/0.3", "0.3.0")
	f.advance("master", "0.4.0")
	p, err := f.Promote(rc.Tag)
	if err != nil || p.Tag != "v0.3.0" || p.SHA != rc.SHA || p.PreviousStable != "v0.2.2" || p.Mode != "release" {
		t.Fatalf("%+v: %v", p, err)
	}
	f.git("tag", p.Tag, p.SHA)
	if _, err = f.Candidate("0.3.0", ""); err == nil {
		t.Fatal("advanced a closed series")
	}
	if _, err = f.Promote(rc.Tag); err == nil {
		t.Fatal("repeated stable")
	}
}

func TestMaintenance(t *testing.T) {
	f := setup(t)
	f.git("tag", "v0.3.0")
	f.git("switch", "--detach", "v0.2.2")
	f.advance("release/0.2", "0.2.3")
	f.git("tag", "v0.2.3-rc.1")
	p, err := f.Promote("v0.2.3-rc.1")
	if err != nil || p.Mode != "maintenance" || p.PreviousStable != "v0.2.2" {
		t.Fatalf("%+v: %v", p, err)
	}
}

func TestSequence(t *testing.T) {
	f := setup(t)
	f.git("tag", "v0.3.0-rc.9")
	f.git("tag", "v0.3.0-rc.10")
	if _, err := f.Candidate("0.3.0", ""); err == nil {
		t.Fatal("unchanged tree")
	}
	if _, err := f.Promote("v0.3.0-rc.9"); err == nil {
		t.Fatal("stale candidate")
	}
	f.advance("release/0.3", "0.3.0")
	p, err := f.Candidate("0.3.0", "v0.3.0-rc.11")
	if err != nil || p.RCNumber != 11 || p.PreviousRC != "v0.3.0-rc.10" {
		t.Fatalf("%+v: %v", p, err)
	}
}

func TestInvalidCandidate(t *testing.T) {
	f := setup(t)
	f.advance("master", "0.3.0")
	f.git("tag", "v0.3.0-rc.1")
	for _, tag := range []string{"v0.3.0-rc.1", "v0.3.0", "v0.3.0-rc.0", "v0.3.0-rc.01", "v0.3.0-rc.1\nextra=bad", "v0.3.0-rc.2"} {
		if _, err := f.Promote(tag); err == nil {
			t.Errorf("accepted %q", tag)
		}
	}
	for _, v := range []string{"0.4.0", "0.3.1", "0.3.0-dev.1", "0.3.0+meta", "0.3.00"} {
		if _, err := f.Candidate(v, ""); err == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestConfiguredRefsAndWorktree(t *testing.T) {
	f := setup(t)
	f.git("update-ref", "refs/remotes/upstream/support/0.3", "HEAD")
	dir := filepath.Join(t.TempDir(), "work")
	f.git("worktree", "add", "--detach", dir, "HEAD")
	p := New(dir, cliapp.ReleaseConfig{Remote: "upstream", BranchPrefix: "support/", TagPrefix: "rel-"})
	got, err := p.Candidate("0.3.0", "")
	if err != nil || got.Tag != "rel-0.3.0-rc.1" || got.Branch != "support/0.3" {
		t.Fatalf("%+v: %v", got, err)
	}
}

func TestPreparePatchRequiresCurrentStable(t *testing.T) {
	f := setup(t)
	f.git("tag", "v0.3.0-rc.1")
	if _, err := f.Prepare("0.3.1"); err == nil || !strings.Contains(err.Error(), "v0.3.0") {
		t.Fatalf("accepted patch before stable or wrong error: %v", err)
	}
	rc, err := f.Promote("v0.3.0-rc.1")
	if err != nil {
		t.Fatal(err)
	}
	f.git("tag", "-a", rc.Tag, "-m", "stable", rc.SHA)
	f.advance("release/0.3", "0.3.0")
	got, err := f.Prepare("0.3.1")
	if err != nil || got.PreviousStable != rc.Tag || !got.UpdateStores || got.CreateBranch {
		t.Fatalf("%+v: %v", got, err)
	}
	f.advance("release/0.3", "0.3.1")
	if _, err = f.Prepare("0.3.2"); err == nil {
		t.Fatal("accepted an older stable as the current release")
	}
}

func TestPreparePatchRejectsUnreachableTag(t *testing.T) {
	f := setup(t)
	f.advance("master", "0.3.0")
	f.git("tag", "v0.3.0")
	if _, err := f.Prepare("0.3.1"); err == nil || !strings.Contains(err.Error(), "reachable") {
		t.Fatalf("expected ancestry error, got %v", err)
	}
}

func TestPrepareMaintenanceWithCustomTagPrefix(t *testing.T) {
	f := setup(t)
	f.git("tag", "rel-0.3.0")
	f.git("tag", "rel-0.2.2", "v0.2.2")
	f.git("switch", "--detach", "v0.2.2")
	f.advance("release/0.2", "0.2.2")
	p := New(f.root, cliapp.ReleaseConfig{TagPrefix: "rel-"})
	got, err := p.Prepare("0.2.3")
	if err != nil || got.PreviousStable != "rel-0.2.2" || got.Branch != "release/0.2" {
		t.Fatalf("%+v: %v", got, err)
	}
}

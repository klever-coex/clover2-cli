// Package release computes a release plan from local Git objects. The caller
// is responsible for fetching refs, checking approval and applying the plan.
package release

import (
	"cmp"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	"github.com/klever-coex/clover2-cli/internal/git"
)

type Plan struct {
	Operation      string `json:"operation"`
	Branch         string `json:"branch"`
	SourceBranch   string `json:"source_branch"`
	SHA            string `json:"sha"`
	BaseVersion    string `json:"base_version"`
	Version        string `json:"version"`
	CreateBranch   bool   `json:"create_branch"`
	UpdateStores   bool   `json:"update_stores"`
	Tag            string `json:"tag,omitempty"`
	SourceTag      string `json:"source_tag,omitempty"`
	Mode           string `json:"mode,omitempty"`
	PreviousStable string `json:"previous_stable"`
	PreviousRC     string `json:"previous_rc,omitempty"`
	RCNumber       uint64 `json:"rc_number,omitempty"`
}

func (p Plan) Data() any { return p }

func (p Plan) Text() string {
	var out strings.Builder
	fmt.Fprintf(&out, "%s %s\nsource: %s (%s)\nbranch: %s", p.Operation, p.Version, p.SourceBranch, p.SHA, p.Branch)
	if p.Tag != "" {
		fmt.Fprintf(&out, "\ntag: %s (%s)\nprevious stable: %s", p.Tag, p.Mode, p.PreviousStable)
	} else {
		fmt.Fprintf(&out, "\ncreate branch: %t\nupdate stores: %t", p.CreateBranch, p.UpdateStores)
	}

	return out.String()
}

type Planner struct {
	root string
	cfg  cliapp.ReleaseConfig
}

func New(root string, cfg cliapp.ReleaseConfig) Planner {
	cfg.Remote = cmp.Or(cfg.Remote, "origin")
	cfg.MainBranch = cmp.Or(cfg.MainBranch, "master")
	cfg.BranchPrefix = cmp.Or(cfg.BranchPrefix, "release/")
	cfg.TagPrefix = cmp.Or(cfg.TagPrefix, "v")

	return Planner{root: root, cfg: cfg}
}

type line struct {
	Plan
	target, current *semver.Version
	latestStable    *semver.Version
}

func base(s string) (*semver.Version, error) {
	v, err := semver.StrictNewVersion(s)
	if err != nil || v.Prerelease() != "" || v.Metadata() != "" {
		return nil, cliapp.ExitErrorf(cliapp.ExitBadArgument, "expected X.Y.Z, got %q", s)
	}

	return v, nil
}

func (r Planner) versionAt(sha string) (*semver.Version, error) {
	data, err := git.FileAt(r.root, sha, cliapp.ConfigDir+"/"+cliapp.ConfigFile)
	if err != nil {
		return nil, err
	}

	var cfg struct{ Project struct{ Version string } }
	if err = json.Unmarshal([]byte(data), &cfg); err != nil {
		return nil, err
	}

	return base(cfg.Project.Version)
}

func (r Planner) branchRef(branch string) string {
	return "refs/remotes/" + r.cfg.Remote + "/" + branch
}

func (r Planner) resolve(op, version string) (line, error) {
	l := line{Plan: Plan{Operation: op, BaseVersion: version, Version: version}}
	v, err := base(version)
	if err != nil {
		return l, err
	}

	if err = git.RequireFullHistory(r.root); err != nil {
		return l, err
	}

	l.target = v
	l.Branch = fmt.Sprintf("%s%d.%d", r.cfg.BranchPrefix, v.Major(), v.Minor())
	if op == "development" {
		l.Branch = r.cfg.MainBranch
	}

	l.SourceBranch = l.Branch
	exists, err := git.RefExists(r.root, r.branchRef(l.Branch))
	if err != nil {
		return l, err
	}

	if !exists {
		if op != "prepare" || v.Patch() != 0 {
			return l, fmt.Errorf("missing remote branch %s", l.Branch)
		}
		l.SourceBranch = r.cfg.MainBranch
		l.CreateBranch = true
	}

	l.SHA, err = git.CommitOf(r.root, r.branchRef(l.SourceBranch))
	if err != nil {
		return l, err
	}

	l.current, err = r.versionAt(l.SHA)
	if err != nil {
		return l, err
	}

	if op == "candidate" || op == "promote" {
		if !l.current.Equal(v) {
			return l, fmt.Errorf("expected %s on %s, got %s", v, l.Branch, l.current)
		}
	}

	err = r.collectTags(&l)
	return l, err
}

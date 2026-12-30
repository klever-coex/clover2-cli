package release

import (
	"fmt"
	"slices"

	"github.com/klever-coex/clover2-cli/internal/git"
)

// Prepare selects a release branch. Development advances the base on master.
func (r Planner) Prepare(version string) (Plan, error)     { return r.prepare("prepare", version) }
func (r Planner) Development(version string) (Plan, error) { return r.prepare("development", version) }

func (r Planner) prepare(op, version string) (Plan, error) {
	l, err := r.resolve(op, version)
	if err != nil {
		return Plan{}, err
	}

	if l.target.LessThan(l.current) || (!l.CreateBranch && l.target.Equal(l.current)) {
		return Plan{}, fmt.Errorf("version must advance %s on %s", l.current, l.Branch)
	}

	if l.target.Patch() != 0 {
		if !sameSeries(l.target, l.current) || op == "development" {
			return Plan{}, fmt.Errorf("patch releases require the matching release branch")
		}

		// Advancing the branch version would make the current RC impossible to promote.
		tag := r.cfg.TagPrefix + l.current.String()
		tags, err := git.TagsMerged(r.root, l.SHA)
		if err != nil {
			return Plan{}, err
		}

		if !slices.Contains(tags, tag) {
			return Plan{}, fmt.Errorf("cannot prepare %s: stable tag %s must be reachable from %s", version, tag, l.Branch)
		}

		l.PreviousStable = tag
	}

	l.UpdateStores = !l.current.Equal(l.target)
	return l.Plan, nil
}

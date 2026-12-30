package release

import (
	"fmt"
	"math"

	"github.com/klever-coex/clover2-cli/internal/git"
)

// Candidate chooses the next RC, optionally requiring the caller's expected tag.
func (r Planner) Candidate(version, expected string) (Plan, error) {
	l, err := r.resolve("candidate", version)
	if err != nil {
		return Plan{}, err
	}
	if l.RCNumber == math.MaxUint64 {
		return Plan{}, fmt.Errorf("RC number overflow")
	}
	l.RCNumber++
	l.Version = fmt.Sprintf("%s-rc.%d", version, l.RCNumber)
	l.Tag = r.cfg.TagPrefix + l.Version
	if expected != "" && expected != l.Tag {
		return Plan{}, fmt.Errorf("expected next tag %s, got %s", l.Tag, expected)
	}
	if l.PreviousRC != "" {
		last, err := git.CommitOf(r.root, "refs/tags/"+l.PreviousRC)
		if err != nil {
			return Plan{}, err
		}
		if last == l.SHA {
			return Plan{}, fmt.Errorf("no changes since %s", l.PreviousRC)
		}
		if err = git.RequireAncestor(r.root, last, l.SHA); err != nil {
			return Plan{}, err
		}
	}
	l.Mode = "pre-release"
	if err = r.previous(&l); err != nil {
		return Plan{}, err
	}
	return l.Plan, nil
}

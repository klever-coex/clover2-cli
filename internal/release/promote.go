package release

import (
	"fmt"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	"github.com/klever-coex/clover2-cli/internal/git"
)

// Promote pins the exact source tag even if the release branch has advanced.
func (r Planner) Promote(tag string) (Plan, error) {
	v, n, ok := r.candidateTag(tag)
	if !ok {
		return Plan{}, cliapp.ExitErrorf(cliapp.ExitBadArgument, "invalid RC tag %q", tag)
	}

	l, err := r.resolve("promote", v)
	if err != nil {
		return Plan{}, err
	}

	if (r.cfg.RequireLatestRC == nil || *r.cfg.RequireLatestRC) && l.PreviousRC != tag {
		return Plan{}, fmt.Errorf("select the latest existing candidate for %s", v)
	}

	sha, err := git.CommitOf(r.root, "refs/tags/"+tag)
	if err != nil {
		return Plan{}, err
	}

	if err = git.RequireAncestor(r.root, sha, l.SHA); err != nil {
		return Plan{}, err
	}

	actual, err := r.versionAt(sha)
	if err != nil {
		return Plan{}, err
	}

	if !actual.Equal(l.target) {
		return Plan{}, fmt.Errorf("candidate %s contains version %s", tag, actual)
	}

	l.SHA, l.SourceTag, l.RCNumber = sha, tag, n
	l.Tag = r.cfg.TagPrefix + v
	l.Mode = "release"
	if l.latestStable != nil && l.latestStable.GreaterThan(l.target) {
		l.Mode = "maintenance"
	}

	if err = r.previous(&l); err != nil {
		return Plan{}, err
	}

	return l.Plan, nil
}

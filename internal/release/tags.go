package release

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/klever-coex/clover2-cli/internal/git"
)

func sameSeries(a, b *semver.Version) bool { return a.Major() == b.Major() && a.Minor() == b.Minor() }

func (r Planner) stable(tag string) *semver.Version {
	raw, ok := strings.CutPrefix(tag, r.cfg.TagPrefix)
	if !ok {
		return nil
	}
	v, _ := base(raw)
	return v
}

func (r Planner) candidateTag(tag string) (string, uint64, bool) {
	raw, ok := strings.CutPrefix(tag, r.cfg.TagPrefix)
	if !ok {
		return "", 0, false
	}
	v, number, ok := strings.Cut(raw, "-rc.")
	if !ok {
		return "", 0, false
	}
	n, err := strconv.ParseUint(number, 10, 64)
	if err != nil || n == 0 || number != strconv.FormatUint(n, 10) {
		return "", 0, false
	}
	_, err = base(v)
	return v, n, err == nil
}

// All tags reserve their names globally. Only reachable stable tags may
// serve as the start of this commit's changelog.
func (r Planner) collectTags(l *line) error {
	tags, err := git.Tags(r.root)
	if err != nil {
		return err
	}
	for _, name := range tags {
		if v := r.stable(name); v != nil {
			if sameSeries(l.target, v) && !v.LessThan(l.target) {
				return fmt.Errorf("version %s closed by %s", l.target, name)
			}
			if l.latestStable == nil || v.GreaterThan(l.latestStable) {
				l.latestStable = v
			}
		}
		if v, n, ok := r.candidateTag(name); ok && v == l.BaseVersion && n > l.RCNumber {
			l.RCNumber = n
			l.PreviousRC = name
		}
	}
	return nil
}

func (r Planner) previous(l *line) error {
	tags, err := git.TagsMerged(r.root, l.SHA)
	if err != nil {
		return err
	}
	var best *semver.Version
	for _, name := range tags {
		v := r.stable(name)
		if v == nil || !v.LessThan(l.target) || (l.target.Patch() != 0 && !sameSeries(v, l.target)) {
			continue
		}
		if best == nil || v.GreaterThan(best) {
			best = v
			l.PreviousStable = name
		}
	}
	if best == nil && l.target.Patch() != 0 {
		return fmt.Errorf("no reachable stable predecessor for patch %s", l.target)
	}
	return nil
}

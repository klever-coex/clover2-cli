// Package git queries the local repository without checking out or fetching refs.
package git

import (
	"fmt"
	"os/exec"
	"strings"
)

// run runs git in dir (git itself searches parent dirs for the repo root).
func run(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if strings.Contains(msg, "not a git repository") {
			return "", ErrNotRepo
		}

		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}

	return strings.TrimSpace(string(out)), nil
}

var ErrNotRepo = fmt.Errorf("not a git repository")

func Tags(dir string) ([]string, error) { return TagsMerged(dir, "") }

// TagsMerged restricts the result to tags reachable from ref, or lists all tags.
func TagsMerged(dir, ref string) ([]string, error) {
	args := []string{"for-each-ref", "--format=%(refname:strip=2)"}
	if ref != "" {
		sha, err := CommitOf(dir, ref)
		if err != nil {
			return nil, err
		}
		args = append(args, "--merged="+sha)
	}
	out, err := run(dir, append(args, "refs/tags")...)
	if err != nil {
		return nil, err
	}

	if out == "" {
		return nil, nil
	}

	return strings.Split(out, "\n"), nil
}

func CommitOf(dir, ref string) (string, error) {
	return run(dir, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
}

func Head(dir string) (string, error) {
	return run(dir, "rev-parse", "HEAD")
}

// CommitsBehind counts commits since the newest v* tag (git describe
// --long); 0 when there are no tags.
func CommitsBehind(dir string) int {
	out, err := run(dir, "describe", "--tags", "--long", "--match", "v*")
	if err != nil {
		return 0
	}

	parts := strings.Split(out, "-")
	if len(parts) < 3 {
		return 0
	}

	var n int
	if _, err := fmt.Sscanf(parts[len(parts)-2], "%d", &n); err != nil {
		return 0
	}

	return n
}

// ExactTag returns the tag directly on HEAD (any name - a non-v tag must
// surface as an error upstream, matching the old CLI), or "".
func ExactTag(dir string) string {
	out, err := run(dir, "describe", "--tags", "--exact-match", "HEAD")
	if err != nil {
		return ""
	}

	return out
}

func IsDirty(dir string) bool {
	out, err := run(dir, "status", "--porcelain")
	return err == nil && out != ""
}

func RefExists(dir, ref string) (bool, error) {
	if _, err := run(dir, "check-ref-format", ref); err != nil {
		return false, err
	}
	names, err := run(dir, "for-each-ref", "--format=%(refname)", ref)
	return strings.Split(names, "\n")[0] == ref, err
}

func FileAt(dir, sha, name string) (string, error) {
	return run(dir, "show", sha+":"+name)
}

func RequireAncestor(dir, sha, branch string) error {
	_, err := run(dir, "merge-base", "--is-ancestor", sha, branch)
	if err != nil {
		return fmt.Errorf("%s is not reachable from %s: %w", sha, branch, err)
	}
	return nil
}

func RequireFullHistory(dir string) error {
	shallow, err := run(dir, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return err
	}
	if shallow == "true" {
		return fmt.Errorf("release planning requires full Git history and tags")
	}
	return nil
}

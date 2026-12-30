package version

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/Masterminds/semver/v3"

	"github.com/klever-coex/clover2-cli/internal/cliapp"
	"github.com/klever-coex/clover2-cli/internal/git"
)

const tagPrefix = "v"

func parseTag(tag string) (semver.Version, error) {
	if !strings.HasPrefix(tag, tagPrefix) {
		return semver.Version{}, fmt.Errorf("tag '%s' must start with 'v'", tag)
	}

	v, err := parseStrict(strings.TrimPrefix(tag, tagPrefix))
	if err != nil {
		return semver.Version{}, fmt.Errorf("tag '%s' is not a valid semver version", tag)
	}

	return v, nil
}

func InitCanon(root string, cfg cliapp.Config, from string) error {
	if cfg.Version != "" {
		return fmt.Errorf("canonical version already set to %s (use 'version set' to change)", cfg.Version)
	}

	stores, err := Discover(root, cfg.Exclude)
	if err != nil {
		return err
	}

	src, err := FindStore(stores, from)
	if err != nil {
		return err
	}

	v, err := src.Read()
	if err != nil {
		return err
	}

	return WriteCanonVersion(root, Bare(v).String())
}

func RequireCanon(cfg cliapp.Config) (semver.Version, error) {
	if cfg.Version == "" {
		return semver.Version{}, fmt.Errorf("no canonical version in tooling.json (project.version); run 'clover2 version init'")
	}
	return parseStrict(cfg.Version)
}

func WriteCanonVersion(root, version string) error {
	path := cliapp.ConfigPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	var b batch
	defer b.cleanup()
	if err := b.stageCanon(path, version, true); err != nil {
		return err
	}
	return b.commit()
}

func (b *batch) stageCanon(path, version string, allowCreate bool) error {
	next, err := b.stage(path, allowCreate)
	if err != nil {
		return err
	}
	data := map[string]json.RawMessage{}
	if orig := b.byPath[path]; orig.existed {
		if err := json.Unmarshal(orig.original, &data); err != nil {
			return fmt.Errorf("%s: invalid JSON: %w", path, err)
		}
		if data == nil {
			return fmt.Errorf("%s: expected JSON object", path)
		}
	}
	project := map[string]json.RawMessage{}
	if raw, ok := data["project"]; ok {
		if err := json.Unmarshal(raw, &project); err != nil || project == nil {
			return fmt.Errorf("%s: expected project object", path)
		}
	}
	if _, ok := project["version"]; ok {
		return writeJSONVersion(next, version, "project", "version")
	}
	project["version"], err = json.Marshal(version)
	if err != nil {
		return err
	}
	data["project"], err = json.Marshal(project)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(next, append(out, '\n'), 0600)
}

// Set updates the canonical version and all discovered stores in one batch.
func Set(root string, cfg cliapp.Config, v semver.Version) ([]string, error) {
	target := Bare(v)
	stores, err := DiscoverStrict(root, cfg.Exclude)
	if err != nil {
		return nil, err
	}
	path := ""
	if cfg.Version != target.String() {
		path = cliapp.ConfigPath(root)
	}
	return update(stores, target, path)
}

// Bump bumps the canonical version and syncs all stores.
func Bump(root string, cfg cliapp.Config, field string) (map[string]any, error) {
	current, err := RequireCanon(cfg)
	if err != nil {
		return nil, err
	}

	target, err := bumpField(current, field)
	if err != nil {
		return nil, err
	}

	if _, err := Set(root, cfg, target); err != nil {
		return nil, err
	}

	return map[string]any{
		"base":           target.String(),
		"tag":            tagPrefix + target.String(),
		"stores_changed": true,
	}, nil
}

func Compose(root string, cfg cliapp.Config, ref, mode string, latestRC, latestStable bool) (map[string]any, error) {
	if _, err := git.Head(root); err != nil {
		return nil, fmt.Errorf("'%s': %w", root, err)
	}

	if latestRC || latestStable {
		return LatestTag(root, latestRC, "", "")
	}

	base, err := RequireCanon(cfg)
	if err != nil {
		return nil, err
	}

	if ref != "" && !strings.HasPrefix(ref, "refs/") {
		if !strings.HasPrefix(ref, tagPrefix) {
			return nil, fmt.Errorf("--ref must be a full git ref or a v-prefixed tag")
		}
		ref = "refs/tags/" + ref
	}

	if ref != "" && strings.HasPrefix(ref, "refs/tags/") {
		tagName := strings.TrimPrefix(ref, "refs/tags/")
		version, err := parseTag(tagName)
		if err != nil {
			return nil, err
		}

		tags, _ := git.Tags(root)
		if !contains(tags, tagName) {
			return nil, fmt.Errorf("tag '%s' not found in repository", tagName)
		}

		hash, err := git.CommitOf(root, "refs/tags/"+tagName)
		if err != nil {
			return nil, err
		}

		buildMode := "release"
		if version.Prerelease() != "" {
			buildMode = "pre-release"
		}

		return map[string]any{
			"base_version": base.String(),
			"git_hash":     short(hash),
			"build_mode":   buildMode,
			"version":      version.String(),
		}, nil
	}

	var hash string
	if ref != "" {
		h, err := git.CommitOf(root, ref)
		if err != nil {
			slog.Warn("ref not found; using HEAD", "ref", ref)
		} else {
			hash = h
		}
	}

	if hash == "" {
		h, err := git.Head(root)
		if err != nil {
			return nil, err
		}
		hash = h
	}

	if mode == "" {
		mode = "develop"
		if ref == "refs/heads/master" {
			mode = "master"
		}
	}

	version, err := versionForMode(root, base, mode, short(hash))
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"base_version": base.String(),
		"git_hash":     short(hash),
		"build_mode":   mode,
		"version":      version,
	}, nil
}

// LatestTag optionally filters tags by the numeric major.minor line and ancestry.
func LatestTag(root string, rc bool, series, ref string) (map[string]any, error) {
	if series != "" {
		v, err := parseStrict(series + ".0")
		if err != nil || fmt.Sprintf("%d.%d", v.Major(), v.Minor()) != series {
			return nil, cliapp.ExitErrorf(cliapp.ExitBadArgument, "invalid series %q", series)
		}
	}
	tags, err := git.TagsMerged(root, ref)
	if err != nil {
		return nil, err
	}
	var best struct {
		name string
		v    semver.Version
	}
	for _, name := range tags {
		if !strings.HasPrefix(name, tagPrefix) {
			continue
		}

		if rc && !strings.Contains(name, "-rc.") {
			continue
		}

		if !rc && strings.Contains(name, "-") {
			continue
		}

		v, err := parseTag(name)
		if err != nil {
			continue
		}

		if series != "" && fmt.Sprintf("%d.%d", v.Major(), v.Minor()) != series {
			continue
		}
		if best.name == "" || v.Compare(&best.v) > 0 {
			best.name, best.v = name, v
		}
	}
	if best.name == "" {
		what := "stable"
		if rc {
			what = "rc"
		}

		return nil, fmt.Errorf("no %s tags found", what)
	}

	version := best.v
	if rc {
		version = Bare(version)
	}

	hash, err := git.CommitOf(root, "refs/tags/"+best.name)
	if err != nil {
		return nil, err
	}

	return map[string]any{
		"tag":     best.name,
		"version": version.String(),
		"commit":  hash,
	}, nil
}

func versionForMode(root string, base semver.Version, mode, hash string) (string, error) {
	if mode == "develop" || mode == "master" {
		build := hash
		if git.IsDirty(root) {
			build += ".dirty"
		}

		return fmt.Sprintf("%s-dev.%d+%s", base, git.CommitsBehind(root), build), nil
	}

	tag := git.ExactTag(root)
	if tag != "" {
		version, err := parseTag(tag)
		if err != nil {
			return "", err
		}

		if (mode == "release") == (version.Prerelease() == "") {
			return version.String(), nil
		}

		slog.Warn("tag does not match mode; using bare base version", "tag", tag, "mode", mode)
	} else {
		slog.Warn("no tag on HEAD; build uses the bare base version", "mode", mode)
	}

	return base.String(), nil
}

func short(hash string) string {
	if len(hash) > 7 {
		return hash[:7]
	}

	return hash
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}

	return false
}

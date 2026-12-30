package version

import (
	"fmt"
	"io/fs"
	"log/slog"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Masterminds/semver/v3"
)

type Store interface {
	Name() string
	// Reference is "<store-type>::<name>", e.g. "ros::clover2".
	Reference() string
	Read() (semver.Version, error)
	Write(semver.Version) error
	file() string
	at(path string) Store
}

var storesByFile = map[string]func(path string) Store{
	"pyproject.toml": newPyProjectStore,
	"package.json":   newNpmStore,
	"galaxy.yml":     newGalaxyStore,
	"package.xml":    newRosStore,
}

var skipDirs = map[string]bool{
	"node_modules": true, ".git": true, "build": true, "dist": true,
	".venv": true, "venv": true, "install": true,
}

func Discover(root string, exclude []string) ([]Store, error) {
	return discover(root, exclude, false)
}

// DiscoverStrict additionally reports malformed project manifests during CI.
func DiscoverStrict(root string, exclude []string) ([]Store, error) {
	return discover(root, exclude, true)
}

func discover(root string, exclude []string, strict bool) ([]Store, error) {
	var stores []Store

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			if path == root {
				return nil
			}
			if skipDirs[d.Name()] || excluded(path, root, exclude) {
				return filepath.SkipDir
			}

			return nil
		}

		newStore, ok := storesByFile[d.Name()]
		if !ok {
			return nil
		}

		s := newStore(path)
		v, err := s.Read()
		if err != nil {
			if strict {
				return fmt.Errorf("%s: %w", path, err)
			}
			slog.Debug("skipping store", "path", path, "reason", err)
			return nil
		}

		slog.Debug("found store", "reference", s.Reference(), "version", v)
		stores = append(stores, s)
		if d.Name() == "package.json" {
			locks, err := lockStores(filepath.Dir(path))
			if err != nil {
				return err
			}
			stores = append(stores, locks...)
		}
		return nil
	})

	return stores, err
}

func excluded(path, root string, exclude []string) bool {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}

	rel = filepath.ToSlash(rel)
	for _, glob := range exclude {
		if ok, _ := filepath.Match(glob, rel); ok {
			return true
		}

		for _, part := range strings.Split(rel, "/") {
			if ok, _ := filepath.Match(glob, part); ok {
				return true
			}
		}
	}

	return false
}

func FindStore(stores []Store, ref string) (Store, error) {
	for _, s := range stores {
		if s.Reference() == ref {
			return s, nil
		}
	}

	return nil, fmt.Errorf("store '%s' not found", ref)
}

// Sync writes the requested version to stores without changing tooling.json.
func Sync(stores []Store, v semver.Version) error {
	_, err := update(stores, Bare(v), "")
	return err
}

// update stages each physical file once, even when multiple stores share it.
func update(stores []Store, target semver.Version, canonPath string) ([]string, error) {
	var b batch
	defer b.cleanup()
	changed := []string{}
	for _, s := range stores {
		old, err := s.Read()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.file(), err)
		}
		if old.String() == target.String() {
			continue
		}
		path, err := b.stage(s.file(), false)
		if err != nil {
			return nil, err
		}
		staged := s.at(path)
		if err := staged.Write(target); err != nil {
			return nil, fmt.Errorf("%s: %w", s.file(), err)
		}
		actual, err := staged.Read()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s.file(), err)
		}
		if actual.String() != target.String() {
			return nil, fmt.Errorf("%s: expected %s after edit, got %s", s.file(), target, actual)
		}
		changed = append(changed, s.Reference())
	}
	if canonPath != "" {
		if err := b.stageCanon(canonPath, target.String(), false); err != nil {
			return nil, err
		}
	}
	if err := b.commit(); err != nil {
		return nil, err
	}
	sort.Strings(changed)
	return changed, nil
}

// Bare strips prerelease/build with a warning: stores keep bare versions only.
func Bare(v semver.Version) semver.Version {
	if v.Prerelease() != "" || v.Metadata() != "" {
		slog.Warn("version carries a suffix; stores keep bare versions only", "version", v)
	}

	return mkVersion(v.Major(), v.Minor(), v.Patch())
}

func mkVersion(major, minor, patch uint64) semver.Version {
	v := semver.MustParse(fmt.Sprintf("%d.%d.%d", major, minor, patch))
	return *v
}

// bumpField clears prerelease/build on the way up (old CLI semantics).
func bumpField(v semver.Version, field string) (semver.Version, error) {
	switch field {
	case "major":
		return mkVersion(v.Major()+1, 0, 0), nil
	case "minor":
		return mkVersion(v.Major(), v.Minor()+1, 0), nil
	case "patch":
		return mkVersion(v.Major(), v.Minor(), v.Patch()+1), nil
	}

	return v, fmt.Errorf("invalid bump field '%s' (want major, minor or patch)", field)
}

func parseStrict(s string) (semver.Version, error) {
	v, err := semver.StrictNewVersion(s)
	if err != nil {
		return semver.Version{}, err
	}

	return *v, nil
}

// ChangedStores returns sorted references whose version differs from canon.
func ChangedStores(stores []Store, canon semver.Version) ([]string, error) {
	changed := []string{}
	for _, s := range stores {
		v, err := s.Read()
		if err != nil {
			return nil, err
		}

		if v.String() != canon.String() {
			changed = append(changed, s.Reference())
		}
	}

	sort.Strings(changed)
	return changed, nil
}

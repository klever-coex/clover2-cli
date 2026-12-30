package version

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Masterminds/semver/v3"
)

// npmLockStore exposes the two independent version fields in npm lockfiles.
// They may drift separately, so each gets its own row in version status.
type npmLockStore struct {
	path   string
	nested bool
}

func (s npmLockStore) Name() string {
	return newNpmStore(filepath.Join(filepath.Dir(s.path), "package.json")).Name()
}

func (s npmLockStore) Reference() string {
	if s.nested {
		return "npm-lock-root::" + s.Name()
	}
	return "npm-lock::" + s.Name()
}

func (s npmLockStore) keys() []string {
	if s.nested {
		return []string{"packages", "", "version"}
	}
	return []string{"version"}
}

// jsonField returns the byte range of an exact object path, skipping unrelated
// values as raw JSON. Never match a dependency's version by textual order.
func jsonField(data []byte, path ...string) (int, int, error) {
	start, end := 0, len(data)
	for _, key := range path {
		dec := json.NewDecoder(bytes.NewReader(data[start:end]))
		if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
			return 0, 0, fmt.Errorf("expected JSON object for %q", key)
		}
		found := false
		for dec.More() {
			name, err := dec.Token()
			if err != nil {
				return 0, 0, err
			}
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return 0, 0, err
			}
			if name == key {
				end = start + int(dec.InputOffset())
				start = end - len(raw)
				found = true
				break
			}
		}
		if !found {
			return 0, 0, fmt.Errorf("missing JSON field %q", key)
		}
	}
	return start, end, nil
}

func (s npmLockStore) Read() (semver.Version, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return semver.Version{}, err
	}
	start, end, err := jsonField(data, s.keys()...)
	if err != nil {
		return semver.Version{}, err
	}
	var raw string
	if err := json.Unmarshal(data[start:end], &raw); err != nil {
		return semver.Version{}, err
	}
	return parseStrict(raw)
}

func writeNpmVersion(path string, v semver.Version, keys ...string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	start, end, err := jsonField(data, keys...)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(Bare(v).String())
	if err != nil {
		return err
	}
	if bytes.Equal(raw, data[start:end]) {
		return nil
	}
	updated := append(data[:start:start], raw...)
	return os.WriteFile(path, append(updated, data[end:]...), 0644)
}

func (s npmLockStore) Write(v semver.Version) error {
	return writeNpmVersion(s.path, v, s.keys()...)
}

func lockStores(dir string) ([]Store, error) {
	path := filepath.Join(dir, "package-lock.json")
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var meta struct {
		Version int `json:"lockfileVersion"`
	}
	if err = json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	stores := []Store{npmLockStore{path: path}}
	if meta.Version >= 2 {
		stores = append(stores, npmLockStore{path: path, nested: true})
	}
	return stores, nil
}

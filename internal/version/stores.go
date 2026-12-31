package version

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Masterminds/semver/v3"
)

type pyProjectStore struct{ path string }

func newPyProjectStore(path string) Store { return pyProjectStore{path} }

func (s pyProjectStore) file() string         { return s.path }
func (s pyProjectStore) at(path string) Store { s.path = path; return s }

func (s pyProjectStore) findKey(header, key string) (string, int, bool) {
	lines := fileLines(s.path)
	inHeader := false

	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}

		if strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]") {
			inHeader = strings.Trim(t, "[]") == strings.Trim(header, "[]")
			continue
		}

		if !inHeader {
			continue
		}

		if m := tomlKeyRe(key).FindStringSubmatch(t); m != nil {
			return m[1], i, true
		}
	}

	return "", -1, false
}

func (s pyProjectStore) versionHeader() string {
	if _, _, ok := s.findKey("[project]", "version"); ok {
		return "[project]"
	}

	return "tool.poetry"
}

func (s pyProjectStore) Name() string {
	if n, _, ok := s.findKey("[project]", "name"); ok && n != "" {
		return n
	}

	if n, _, ok := s.findKey("tool.poetry", "name"); ok && n != "" {
		return n
	}

	return filepath.Base(filepath.Dir(s.path))
}

func (s pyProjectStore) Read() (semver.Version, error) {
	raw, _, ok := s.findKey(s.versionHeader(), "version")
	if !ok {
		return semver.Version{}, fmt.Errorf("no version field in %s", s.path)
	}

	v, err := parseStrict(raw)
	if err != nil {
		return semver.Version{}, fmt.Errorf("invalid version in %s: %s", s.path, raw)
	}

	return v, nil
}

func (s pyProjectStore) Write(v semver.Version) error {
	_, idx, ok := s.findKey(s.versionHeader(), "version")
	if !ok {
		return fmt.Errorf("no version field in %s", s.path)
	}

	return replaceTomlValue(s.path, idx, "version", Bare(v).String())
}

func (s pyProjectStore) Reference() string { return "pyproject::" + s.Name() }

var tomlHeaderRe = regexp.MustCompile(`^\[[^\]]*\]$`)

func tomlKeyRe(key string) *regexp.Regexp {
	return regexp.MustCompile(`^\s*` + key + `\s*=\s*"([^"]*)"`)
}

func replaceTomlValue(path string, idx int, key, newValue string) error {
	lines := fileLines(path)
	if idx < 0 || idx >= len(lines) {
		return fmt.Errorf("%s: line %d out of range", path, idx+1)
	}

	re := regexp.MustCompile(`^(\s*` + key + `\s*=\s*")([^"]*)(")`)
	if !re.MatchString(lines[idx]) {
		return fmt.Errorf("%s: cannot rewrite line %d", path, idx+1)
	}

	lines[idx] = re.ReplaceAllString(lines[idx], `${1}`+newValue+`${3}`)
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

// --- package.json ---

type npmStore struct{ path string }

func newNpmStore(path string) Store { return npmStore{path} }

func (s npmStore) file() string         { return s.path }
func (s npmStore) at(path string) Store { s.path = path; return s }

func (s npmStore) Name() string {
	var data struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(readFile(s.path), &data) == nil && data.Name != "" {
		return data.Name
	}

	return filepath.Base(filepath.Dir(s.path))
}

func (s npmStore) Read() (semver.Version, error) {
	var data struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(readFile(s.path), &data); err != nil {
		return semver.Version{}, fmt.Errorf("invalid JSON in %s: %w", s.path, err)
	}

	if data.Version == "" {
		return semver.Version{}, fmt.Errorf("no version field in %s", s.path)
	}

	v, err := parseStrict(data.Version)
	if err != nil {
		return semver.Version{}, fmt.Errorf("invalid version in %s: %s", s.path, data.Version)
	}

	return v, nil
}

func (s npmStore) Write(v semver.Version) error {
	return writeJSONVersion(s.path, Bare(v).String(), "version")
}

func (s npmStore) Reference() string { return "npm::" + s.Name() }

// --- galaxy.yml (ansible collection) ---

type galaxyStore struct{ path string }

func newGalaxyStore(path string) Store { return galaxyStore{path} }

var (
	galaxyVersionRe = regexp.MustCompile(`(?m)^(version\s*:\s*)("[^"]*"|'[^']*'|[^\s"'#]+)(\s*(?:#.*)?)$`)
	galaxyNameRe    = regexp.MustCompile(`(?m)^name\s*:\s*("[^"]*"|'[^']*'|[^\s"'#]+)`)
)

func yamlQuoteStyle(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') {
		return s[:1]
	}

	return ""
}

func unquoteYaml(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}

	return s
}

func (s galaxyStore) file() string         { return s.path }
func (s galaxyStore) at(path string) Store { s.path = path; return s }

func (s galaxyStore) Name() string {
	if m := galaxyNameRe.FindStringSubmatch(string(readFile(s.path))); m != nil {
		return unquoteYaml(m[1])
	}

	return filepath.Base(filepath.Dir(s.path))
}

func (s galaxyStore) Read() (semver.Version, error) {
	m := galaxyVersionRe.FindStringSubmatch(string(readFile(s.path)))
	if m == nil {
		return semver.Version{}, fmt.Errorf("no version field in %s", s.path)
	}

	raw := unquoteYaml(m[2])
	v, err := parseStrict(raw)
	if err != nil {
		return semver.Version{}, fmt.Errorf("invalid version in %s: %s", s.path, raw)
	}

	return v, nil
}

func (s galaxyStore) Write(v semver.Version) error {
	text := string(readFile(s.path))
	m := galaxyVersionRe.FindStringSubmatch(text)
	if m == nil {
		return fmt.Errorf("no version field in %s", s.path)
	}

	q := yamlQuoteStyle(m[2])
	newText := galaxyVersionRe.ReplaceAllString(text, "${1}"+q+Bare(v).String()+q+"${3}")
	return os.WriteFile(s.path, []byte(newText), 0o644)
}

func (s galaxyStore) Reference() string { return "galaxy::" + s.Name() }

// --- package.xml (ROS) ---

type rosStore struct{ path string }

func newRosStore(path string) Store { return rosStore{path} }

var rosNameRe = regexp.MustCompile(`<name>([^<]*)</name>`)

func (s rosStore) file() string         { return s.path }
func (s rosStore) at(path string) Store { s.path = path; return s }

func (s rosStore) Name() string {
	if m := rosNameRe.FindStringSubmatch(string(readFile(s.path))); m != nil {
		return strings.TrimSpace(m[1])
	}

	return filepath.Base(filepath.Dir(s.path))
}

// Locate the package version without reformatting XML or editing comments
// and nested version elements. Parse the rest too, including the closing tag.
func rosVersionSpan(data []byte) (int, int, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	depth, start, end := 0, -1, -1
	seenRoot := false
	for {
		offset := int(dec.InputOffset())
		token, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, 0, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			if depth == 0 {
				if seenRoot || t.Name.Local != "package" {
					return 0, 0, fmt.Errorf("expected a single package root")
				}
				seenRoot = true
			}
			depth++
			if depth == 2 && t.Name.Local == "version" {
				if start >= 0 {
					return 0, 0, fmt.Errorf("multiple package versions")
				}
				start = int(dec.InputOffset())
			}
		case xml.EndElement:
			if depth == 2 && t.Name.Local == "version" {
				end = offset
			}
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(t)) != 0 {
				return 0, 0, fmt.Errorf("text outside package root")
			}
		}
	}
	if start < 0 || end <= start {
		return 0, 0, fmt.Errorf("missing package version")
	}
	return start, end, nil
}

func (s rosStore) Read() (semver.Version, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return semver.Version{}, err
	}
	start, end, err := rosVersionSpan(data)
	if err != nil {
		return semver.Version{}, err
	}
	return parseStrict(strings.TrimSpace(string(data[start:end])))
}

func (s rosStore) Write(v semver.Version) error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		return err
	}
	start, end, err := rosVersionSpan(data)
	if err != nil {
		return err
	}
	updated := append(data[:start:start], Bare(v).String()...)
	return os.WriteFile(s.path, append(updated, data[end:]...), 0644)
}

func (s rosStore) Reference() string { return "ros::" + s.Name() }

func fileLines(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	return strings.Split(string(data), "\n")
}

func readFile(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	return data
}

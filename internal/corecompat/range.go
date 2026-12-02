// Package corecompat interprets the core API range declared by package authors.
package corecompat

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/semver"
)

const DevelopmentVersion = "v0.7.0"
const ModulePath = "github.com/gorazana/core"

func EffectiveVersion(version string, local bool) string {
	if local && version == "v0.0.0" {
		return DevelopmentVersion
	}
	return version
}

func AppVersion(root string) (string, error) {
	path := filepath.Join(root, "go.mod")
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	f, err := modfile.Parse(path, raw, nil)
	if err != nil {
		return "", err
	}
	for _, r := range f.Require {
		if r.Mod.Path != ModulePath {
			continue
		}
		var replacement *modfile.Replace
		for _, rep := range f.Replace {
			if rep.Old.Path != ModulePath {
				continue
			}
			if rep.Old.Version == r.Mod.Version {
				replacement = rep
				break
			}
			if rep.Old.Version == "" {
				replacement = rep
			}
		}
		if replacement != nil {
			if replacement.New.Version != "" {
				return replacement.New.Version, nil
			}
			// A local replacement supplies the code regardless of the nominal
			// require version, which MVS can raise when another package is added.
			// The installer records the version of the actual published source.
			if data, err := os.ReadFile(filepath.Join(root, "modules.lock.json")); err == nil {
				var lock struct {
					Publication struct {
						Version string `json:"version"`
					} `json:"publication"`
				}
				if err := json.Unmarshal(data, &lock); err != nil {
					return "", fmt.Errorf("read core publication identity: %w", err)
				}
				if semver.IsValid(lock.Publication.Version) {
					return lock.Publication.Version, nil
				}
			} else if !os.IsNotExist(err) {
				return "", err
			}
			return EffectiveVersion(r.Mod.Version, true), nil
		}
		return r.Mod.Version, nil
	}
	return "", fmt.Errorf("%s does not require %s", path, ModulePath)
}

func GeneratedRange(version string) string {
	return "^" + strings.TrimPrefix(semver.Canonical(version), "v")
}

type comparator struct{ op, version string }

func parse(expr string) ([][]comparator, error) {
	var result [][]comparator
	for _, alternative := range strings.Split(expr, "||") {
		var group []comparator
		for _, term := range strings.Fields(alternative) {
			op := "="
			for _, prefix := range []string{">=", "<=", ">", "<", "^", "~", "="} {
				if strings.HasPrefix(term, prefix) {
					op = prefix
					term = strings.TrimPrefix(term, prefix)
					break
				}
			}
			v := "v" + strings.TrimPrefix(term, "v")
			if !semver.IsValid(v) {
				return nil, fmt.Errorf("invalid core range %q", expr)
			}
			group = append(group, comparator{op, semver.Canonical(v)})
		}
		if len(group) == 0 {
			return nil, fmt.Errorf("invalid empty alternative in core range %q", expr)
		}
		result = append(result, group)
	}
	return result, nil
}

func Validate(expr string) error {
	if expr == "" {
		return nil
	}
	_, err := parse(expr)
	return err
}

func base(v string) string { return strings.TrimSuffix(semver.Canonical(v), semver.Prerelease(v)) }

func (c comparator) matches(v string) bool {
	cmp := semver.Compare(v, c.version)
	switch c.op {
	case ">=":
		return cmp >= 0
	case "<=":
		return cmp <= 0
	case ">":
		return cmp > 0
	case "<":
		return cmp < 0
	case "~":
		return cmp >= 0 && semver.MajorMinor(v) == semver.MajorMinor(c.version)
	case "^":
		if cmp < 0 {
			return false
		}
		if semver.Major(c.version) != "v0" {
			return semver.Major(v) == semver.Major(c.version)
		}
		if semver.MajorMinor(c.version) != "v0.0" {
			return semver.MajorMinor(v) == semver.MajorMinor(c.version)
		}
		return base(v) == base(c.version)
	default:
		return cmp == 0
	}
}

// Check accepts prereleases only in alternatives explicitly mentioning the same
// major.minor.patch prerelease tuple. Legacy manifests omit the constraint.
func Check(key, expr, version string) error {
	if expr == "" {
		return nil
	}
	groups, err := parse(expr)
	if err != nil {
		return err
	}
	v := "v" + strings.TrimPrefix(version, "v")
	if semver.IsValid(v) {
		for _, g := range groups {
			ok, pre := true, semver.Prerelease(v) == ""
			for _, c := range g {
				ok = ok && c.matches(v)
				pre = pre || (semver.Prerelease(c.version) != "" && base(c.version) == base(v))
			}
			if ok && pre {
				return nil
			}
		}
	}
	return fmt.Errorf("package %s requires core %q, app uses %s; update %s to support %s or install a compatible release of %s", key, expr, version, key, version, key)
}

package packagemanager

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/mod/semver"
	"gopkg.in/yaml.v3"
)

// LockedInertiaCore returns the exact @inertiajs/core version selected for the
// app's direct @inertiajs/react dependency. It does not resolve or modify any
// dependencies; callers can use the selection before a normal manager install.
func LockedInertiaCore(root, manager string) (string, error) {
	lockName := "package-lock.json"
	if manager == "pnpm" {
		lockName = "pnpm-lock.yaml"
	} else if manager != "npm" {
		return "", fmt.Errorf("unsupported package manager %q; use npm or pnpm", manager)
	}
	lockPath := filepath.Join(root, lockName)
	info, err := os.Lstat(lockPath)
	if err != nil {
		return "", fmt.Errorf("read the locked @inertiajs/core selection: %w; restore %s or declare @inertiajs/core explicitly", err, lockName)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s must be a regular file to read the locked @inertiajs/core selection", lockName)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		return "", err
	}
	var version string
	if manager == "npm" {
		var packages jsonField
		packages, err = requiredJSONField(raw, "packages")
		if err == nil {
			version, err = lockedNPMInertiaCore(packages.value)
		}
	} else {
		version, err = lockedPNPMInertiaCore(raw)
	}
	if err != nil {
		return "", fmt.Errorf("cannot read the locked @inertiajs/core selection from %s: %w; restore the app lockfile or declare @inertiajs/core explicitly", lockName, err)
	}
	return version, nil
}

func lockedNPMInertiaCore(packages []byte) (string, error) {
	resolvedReact, err := requiredJSONField(packages, "node_modules/@inertiajs/react")
	if err != nil {
		return "", err
	}
	var selection struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(resolvedReact.value, &selection); err != nil {
		return "", err
	}
	// Node resolves a package-local installation before the root installation.
	resolvedCore, err := requiredJSONField(packages, "node_modules/@inertiajs/react/node_modules/@inertiajs/core")
	if err != nil {
		resolvedCore, err = requiredJSONField(packages, "node_modules/@inertiajs/core")
	}
	if err != nil {
		return "", err
	}
	var selected struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(resolvedCore.value, &selected); err != nil {
		return "", err
	}
	if !exactDependencyVersion(selected.Version) || selection.Dependencies["@inertiajs/core"] != selected.Version {
		return "", fmt.Errorf("the locked @inertiajs/react dependency does not identify one exact @inertiajs/core version")
	}
	return selected.Version, nil
}

func lockedPNPMInertiaCore(raw []byte) (string, error) {
	var lock struct {
		LockfileVersion string `yaml:"lockfileVersion"`
		Importers       map[string]struct {
			Dependencies map[string]struct {
				Version string `yaml:"version"`
			} `yaml:"dependencies"`
		} `yaml:"importers"`
		Packages  map[string]yaml.Node `yaml:"packages"`
		Snapshots map[string]struct {
			Dependencies map[string]string `yaml:"dependencies"`
		} `yaml:"snapshots"`
	}
	if err := yaml.Unmarshal(raw, &lock); err != nil {
		return "", err
	}
	if lock.LockfileVersion != "9.0" {
		return "", fmt.Errorf("unsupported pnpm lockfile version %q; expected 9.0", lock.LockfileVersion)
	}
	react := lock.Importers["."].Dependencies["@inertiajs/react"].Version
	reactVersion, _, _ := strings.Cut(react, "(")
	if !exactDependencyVersion(reactVersion) {
		return "", fmt.Errorf("the root importer has no exact @inertiajs/react selection")
	}
	selection := lock.Snapshots["@inertiajs/react@"+react].Dependencies["@inertiajs/core"]
	version, _, _ := strings.Cut(selection, "(")
	if !exactDependencyVersion(version) {
		return "", fmt.Errorf("the selected @inertiajs/react snapshot has no exact @inertiajs/core dependency")
	}
	if _, exists := lock.Packages["@inertiajs/core@"+version]; !exists {
		return "", fmt.Errorf("the selected @inertiajs/core package is missing")
	}
	return version, nil
}

func exactDependencyVersion(version string) bool {
	base, _, _ := strings.Cut(version, "-")
	base, _, _ = strings.Cut(base, "+")
	return semver.IsValid("v"+version) && strings.Count(base, ".") == 2
}

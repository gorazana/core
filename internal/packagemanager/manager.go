// Package packagemanager resolves the app's frontend package manager.
package packagemanager

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"golang.org/x/mod/semver"
)

// Name defaults legacy applications without a declaration to npm.
func Name(root string) (string, error) {
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if os.IsNotExist(err) {
		return "npm", nil
	}
	if err != nil {
		return "", err
	}
	fields, err := objectFields(raw)
	if err != nil {
		return "", fmt.Errorf("read package.json: %w", err)
	}
	for _, field := range fields {
		if field.name != "packageManager" {
			continue
		}
		var declaration string
		if err := json.Unmarshal(field.value, &declaration); err != nil {
			return "", fmt.Errorf("packageManager must declare npm or pnpm at an exact version: %w", err)
		}
		return declarationName(declaration)
	}
	return "npm", nil
}

// ValidateDeclaration accepts npm or pnpm pinned to a complete semantic version.
// Call it before creating an application or starting package-manager setup.
func ValidateDeclaration(declaration string) error {
	_, err := declarationName(declaration)
	return err
}

func declarationName(declaration string) (string, error) {
	name, version, ok := strings.Cut(declaration, "@")
	base, _, _ := strings.Cut(version, "-")
	base, _, _ = strings.Cut(base, "+")
	if !ok || (name != "npm" && name != "pnpm") || strings.Count(base, ".") != 2 || !semver.IsValid("v"+version) {
		return "", fmt.Errorf("invalid package manager declaration %q; use npm@<exact-version> or pnpm@<exact-version>", declaration)
	}
	return name, nil
}

// Argv maps fixed CLI-owned arguments to Windows command shims. Arguments must
// be literal CLI tokens, never shell commands or untrusted values. AutoRun and
// delayed expansion are disabled when invoking the Windows batch shims.
func Argv(manager string, args ...string) []string {
	if runtime.GOOS == "windows" {
		return append([]string{"cmd.exe", "/d", "/v:off", "/c", manager}, args...)
	}
	return append([]string{manager}, args...)
}

func InstallArgs(manager string) []string {
	if manager == "pnpm" {
		return []string{"install", "--frozen-lockfile"}
	}
	return []string{"ci", "--no-audit", "--no-fund"}
}

// MinimumNPM is the oldest npm that reads the lockfileVersion 3 files npm
// writes for generated applications. Node.js 22 bundles npm 10.
const MinimumNPM = "10.0.0"

// Compatible reports whether the manager version on PATH can operate an
// application whose package.json records declaration. The record stays
// exact for Corepack and CI; a developer's tool only has to keep the lockfile
// valid: npm 10 or newer for npm, and the recorded major for pnpm, whose
// lockfile format follows its major release.
func Compatible(declaration, manager, actual string) error {
	name, recorded, _ := strings.Cut(declaration, "@")
	if name != manager {
		return fmt.Errorf("package.json records %s but the operation selected %s; use %s for this application", declaration, manager, name)
	}
	actual = strings.TrimSpace(actual)
	if !semver.IsValid("v"+actual) || !semver.IsValid("v"+recorded) {
		return fmt.Errorf("cannot compare %s %q with the recorded %s", manager, actual, declaration)
	}
	switch manager {
	case "npm":
		if semver.Compare("v"+actual, "v"+MinimumNPM) >= 0 {
			return nil
		}
		return fmt.Errorf("package.json records %s and PATH provides npm@%s, but npm %s or newer is required to read its lockfile; run npm install -g npm@%s (or corepack enable), then retry", declaration, actual, MinimumNPM, recorded)
	default:
		if semver.Major("v"+actual) == semver.Major("v"+recorded) {
			return nil
		}
		return fmt.Errorf("package.json records %s and PATH provides pnpm@%s; pnpm must be the recorded major (%s) to keep pnpm-lock.yaml valid; run corepack enable && corepack prepare %s --activate (or npm install -g %s), then retry", declaration, actual, strings.TrimPrefix(semver.Major("v"+recorded), "v"), declaration, declaration)
	}
}

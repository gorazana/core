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

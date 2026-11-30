// Package packagemanager resolves the app's frontend package manager.
package packagemanager

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	var manifest struct{ PackageManager string }
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	name, _, _ := strings.Cut(manifest.PackageManager, "@")
	if name == "" {
		name = "npm"
	}
	if name != "npm" && name != "pnpm" {
		return "", fmt.Errorf("unsupported package manager %q; choose npm or pnpm", name)
	}
	return name, nil
}

// Record preserves the existing template formatting and records the exact
// manager version. Nested template scripts follow the selected manager.
func Record(root, declaration string) error {
	name, version, ok := strings.Cut(declaration, "@")
	if !ok || version == "" || (name != "npm" && name != "pnpm") {
		return fmt.Errorf("invalid package manager declaration %q", declaration)
	}
	path := filepath.Join(root, "package.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var manifest map[string]json.RawMessage
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if manifest == nil {
		return fmt.Errorf("package.json must be an object")
	}
	if _, exists := manifest["packageManager"]; exists {
		return fmt.Errorf("package.json already declares a package manager")
	}
	value, _ := json.Marshal(declaration)
	text := strings.TrimSpace(string(raw))
	separator := ","
	if len(manifest) == 0 {
		separator = ""
	}
	text = "{\n  \"packageManager\": " + string(value) + separator + text[1:]
	if name == "pnpm" {
		// These literal commands are from the newly installed core template.
		text = strings.ReplaceAll(text, "npm run ", "pnpm run ")
	}
	if !json.Valid([]byte(text)) {
		return fmt.Errorf("could not record packageManager")
	}
	return os.WriteFile(path, []byte(text+"\n"), 0644)
}

// Argv maps fixed CLI-owned arguments to Windows command shims.
func Argv(manager string, args ...string) []string {
	if runtime.GOOS == "windows" {
		return append([]string{"cmd.exe", "/d", "/c", manager}, args...)
	}
	return append([]string{manager}, args...)
}

func InstallArgs(manager string) []string {
	if manager == "pnpm" {
		return []string{"install", "--frozen-lockfile"}
	}
	return []string{"ci", "--no-audit", "--no-fund"}
}

package apppackages

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (m *manager) goModPath() string {
	if m.moduleFile != "" {
		return filepath.Join(m.root, m.moduleFile)
	}
	return filepath.Join(m.root, "go.mod")
}

// Resolve the complete Go selection, including any transitive upgrades, against
// temporary mod/sum files. Keep the real module root and relative replacements.
// Commit the verified selection under the manager's existing source transaction.
func (m *manager) stageSelection(w *workspace, core goModule, specs []packageSpec) (map[string]Package, error) {
	dir, err := os.MkdirTemp(m.root, ".gorazana-selection-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	stage := *m
	stage.moduleFile = filepath.Join(filepath.Base(dir), "go.mod")
	stage.goFlags = strings.TrimSpace(stage.goFlags + " -modfile=" + filepath.ToSlash(stage.moduleFile))
	copyFile := func(from, to, name string) error {
		raw, err := os.ReadFile(filepath.Join(from, name))
		if name == "go.sum" && os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, name), raw, 0644)
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if err := copyFile(m.root, dir, name); err != nil {
			return nil, err
		}
	}
	if err := stage.acquire(specs); err != nil {
		return nil, err
	}
	packages, err := stage.resolveSelection(w, specs)
	if err != nil {
		return nil, err
	}
	if err := preflightPackages(m.root, core, packages); err != nil {
		return nil, err
	}
	if err := stage.verifyCore(core); err != nil {
		return nil, err
	}
	if err := stage.verifyPins(); err != nil {
		return nil, err
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if err := copyFile(dir, m.root, name); err != nil {
			return nil, fmt.Errorf("commit package selection %s: %w", name, err)
		}
	}
	return packages, nil
}

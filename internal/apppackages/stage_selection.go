package apppackages

import (
	"fmt"
	"maps"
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
func (m *manager) stageSelection(w *workspace, core goModule, specs []packageSpec, group string) (map[string]Package, error) {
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
	if _, conflict := packages[group]; group != "" && conflict {
		return nil, fmt.Errorf("group %s conflicts with a selected module key", group)
	}
	for _, entry := range w.lock.Modules {
		if _, conflict := packages[entry.Group]; entry.Group != "" && conflict {
			return nil, fmt.Errorf("module key %s is already an installed group", entry.Group)
		}
	}
	if err := preflightPackages(m.root, core, packages, m.output); err != nil {
		return nil, err
	}
	if err := stage.verifyCore(core); err != nil {
		return nil, err
	}
	if err := stage.verifyPins(); err != nil {
		return nil, err
	}
	// The staged resolver can select a transitive upgrade. Capture any missing
	// history while the original go.mod and publications still select the old app.
	var missing []string
	for _, key := range sortedPackageKeys(w.packages) {
		entry, locked := w.lock.Modules[key]
		if !locked || entry.Observed != nil {
			continue
		}
		next, old := packages[key], w.state.Packages[key]
		if next.Version == old.Version {
			files, err := selectedSourceFiles(next.Dir)
			if err != nil {
				return nil, err
			}
			if maps.Equal(files, old.SourceFiles) {
				continue
			}
		}
		missing = append(missing, key)
	}
	if err := m.captureMissing(w, missing); err != nil {
		return nil, err
	}
	m.sourceMutationStarted = true
	for _, name := range []string{"go.mod", "go.sum"} {
		if err := copyFile(dir, m.root, name); err != nil {
			return nil, fmt.Errorf("commit package selection %s: %w", name, err)
		}
	}
	return packages, nil
}

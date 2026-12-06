package modulelayout

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// ExamplesGroup is the group directory under modules/ that holds examples.
// Examples are not application modules, so Directories leaves them out.
const ExamplesGroup = "examples"

// Directories maps every module key to its directory, filepath.Join(root,
// "modules", …). A module is a directory holding module.go, either directly
// under modules/ (modules/<key>) or one level inside a group directory
// (modules/<group>/<key>); the directory's base name is the key, never the
// group. modules/examples/** is excluded. It refuses duplicate keys, a key
// equal to a group directory name and reserved names.
func Directories(root string) (map[string]string, error) {
	return directories(root, false)
}

// DirectoriesWithExamples is Directories plus the examples under
// modules/examples/<key>, for checks that also cover examples.
func DirectoriesWithExamples(root string) (map[string]string, error) {
	return directories(root, true)
}

func directories(root string, examples bool) (map[string]string, error) {
	base := filepath.Join(root, "modules")
	entries, err := os.ReadDir(base)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	dirs := map[string]string{}
	groups := map[string]bool{}
	add := func(key, dir string) error {
		if err := manifest.CheckKey(key); err != nil {
			return fmt.Errorf("%w (%s)", err, dir)
		}
		if previous, duplicate := dirs[key]; duplicate {
			return fmt.Errorf("module key %q is held by %s and %s", key, previous, dir)
		}
		dirs[key] = dir
		return nil
	}
	for _, entry := range entries {
		name := entry.Name()
		if skipDirectory(name) {
			continue
		}
		dir := filepath.Join(base, name)
		if entry.Type()&os.ModeSymlink != 0 {
			info, err := os.Stat(dir)
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, err
			}
			if info.IsDir() && isModule(dir) {
				if err := add(name, dir); err != nil {
					return nil, err
				}
			}
			// A link is eligible as a flat package leaf, never as a group.
			continue
		}
		if !entry.IsDir() {
			continue
		}
		if isModule(dir) {
			if err := add(name, dir); err != nil {
				return nil, err
			}
			continue
		}
		if name == ExamplesGroup && !examples {
			continue
		}
		children, err := os.ReadDir(dir)
		if err != nil {
			return nil, err
		}
		for _, child := range children {
			if skipDirectory(child.Name()) {
				continue
			}
			moduleDir := filepath.Join(dir, child.Name())
			directory := child.IsDir()
			// Testbench packages occupy a single leaf beneath a real group.
			// Follow that leaf only; never traverse a linked group.
			if child.Type()&os.ModeSymlink != 0 {
				info, err := os.Stat(moduleDir)
				// A checkout can move. Ignore its old, missing target so add
				// can repair that link; report all other filesystem errors.
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				if err != nil {
					return nil, err
				}
				directory = info.IsDir()
			}
			if directory && isModule(moduleDir) {
				if name != ExamplesGroup {
					if err := manifest.CheckGroup(name); err != nil {
						return nil, fmt.Errorf("%w (%s)", err, dir)
					}
				}
				groups[name] = true
				if err := add(child.Name(), moduleDir); err != nil {
					return nil, err
				}
			}
		}
	}
	names := make([]string, 0, len(groups))
	for group := range groups {
		names = append(names, group)
	}
	sort.Strings(names)
	for _, group := range names {
		if dir, clash := dirs[group]; clash {
			return nil, fmt.Errorf("module key %q (%s) equals a group directory name", group, dir)
		}
	}
	return dirs, nil
}

func skipDirectory(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

func isModule(dir string) bool {
	info, err := os.Stat(filepath.Join(dir, "module.go"))
	return err == nil && !info.IsDir()
}

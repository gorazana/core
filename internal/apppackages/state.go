package apppackages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/internal/packageownership"
	"golang.org/x/mod/modfile"
)

type workspace struct {
	root        string
	state       packageownership.State
	lock        catalogue.Lock
	packages    map[string]Package
	composition []byte
}

func publication(group, key string) string {
	return filepath.ToSlash(filepath.Join("modules", group, key))
}

func loadWorkspace(root string) (*workspace, error) {
	state, err := packageownership.Read(root)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		return nil, fmt.Errorf("read installed core lock (run gorazana install first): %w", err)
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	raw, err = os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return nil, err
	}
	goFile, err := modfile.Parse("go.mod", raw, nil)
	if err != nil {
		return nil, err
	}
	if goFile.Module == nil || goFile.Module.Mod.Path != lock.ModulePath {
		return nil, fmt.Errorf("go.mod and modules.lock.json disagree on the app module path")
	}
	composition, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if err != nil {
		return nil, err
	}
	activations, err := ReadComposition(composition)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	packages := map[string]Package{}
	for _, key := range slices.Sorted(maps.Keys(state.Packages)) {
		record := state.Packages[key]
		if err := checkTargetFiles(root, record.TargetFiles); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
		dir := filepath.Join(root, filepath.FromSlash(publication(record.Group, key)))
		hashes, err := hashTree(dir)
		if err != nil {
			return nil, fmt.Errorf("%s ownership check: %w", key, err)
		}
		if !maps.Equal(hashes, record.Files) {
			return nil, fmt.Errorf("%s has local edits in %s; preserve or restore those files before add/remove", key, publication(record.Group, key))
		}
		pkg, err := readPackage(goModule{Path: record.ModulePath, Version: record.Version, Dir: dir})
		if err != nil {
			return nil, err
		}
		if pkg.Manifest.Key != key || pkg.Name != record.Name {
			return nil, fmt.Errorf("%s ownership metadata does not match its publication", key)
		}
		locked, exists := lock.Modules[key]
		if !exists || locked.Group != record.Group {
			return nil, fmt.Errorf("%s ownership metadata does not match modules.lock.json", key)
		}
		packages[key] = pkg
		known[record.ModulePath] = true
	}
	for key := range lock.Modules {
		if _, owned := state.Packages[key]; !owned {
			return nil, fmt.Errorf("module %s has no gorazana add ownership record; manage this existing installation manually", key)
		}
	}
	for _, entry := range activations {
		if !known[entry.ImportPath] {
			return nil, fmt.Errorf("registered package %s has no gorazana add ownership record; its custom activation is preserved", entry.ImportPath)
		}
		delete(known, entry.ImportPath)
	}
	if len(known) != 0 {
		return nil, fmt.Errorf("%s lists a package missing from bootstrap/modules.go", packageownership.Path)
	}
	directories, err := modulelayout.Directories(root)
	if err != nil {
		return nil, err
	}
	for key, dir := range directories {
		record, owned := state.Packages[key]
		if !owned || filepath.Clean(dir) != filepath.Join(root, filepath.FromSlash(publication(record.Group, key))) {
			return nil, fmt.Errorf("module directory %s is not managed by gorazana add; its source is preserved", dir)
		}
	}
	expected, err := RenderRetired(lock)
	if err != nil {
		return nil, err
	}
	if current, err := os.ReadFile(filepath.Join(root, "bootstrap/retired.go")); err == nil {
		if !bytes.Equal(current, expected) {
			return nil, fmt.Errorf("bootstrap/retired.go contains custom source; reconcile it with modules.lock.json before add/remove")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	return &workspace{root: root, state: state, lock: lock, packages: packages, composition: composition}, nil
}

func sourceHashes(files map[string]string) map[string]string {
	out := map[string]string{}
	for name, hash := range files {
		if strings.HasSuffix(name, ".generated.ts") || filepath.Base(name) == "generated.ts" {
			continue
		}
		out[name] = hash
	}
	return out
}
func writeJSON(root, relative string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	return writeSource(root, relative, append(raw, '\n'))
}
func writeSource(root, relative string, raw []byte) error {
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0644)
}

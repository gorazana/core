package apppackages

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/token"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
	"golang.org/x/mod/modfile"
	gomodule "golang.org/x/mod/module"
)

const statePath = ".gorazana/packages.json"

type packageRecord struct {
	ModulePath  string            `json:"modulePath"`
	Version     string            `json:"version"`
	Name        string            `json:"name"`
	Group       string            `json:"group"`
	Files       map[string]string `json:"files"`
	SourceFiles map[string]string `json:"sourceFiles"`
	TargetFiles map[string]string `json:"targetFiles,omitempty"`
}
type installationState struct {
	Schema   int                      `json:"schema"`
	Packages map[string]packageRecord `json:"packages"`
}
type workspace struct {
	root        string
	state       installationState
	lock        catalogue.Lock
	packages    map[string]Package
	composition []byte
}

var ownershipHash = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

func readState(root string) (installationState, error) {
	raw, err := os.ReadFile(filepath.Join(root, statePath))
	if os.IsNotExist(err) {
		return installationState{Schema: 1, Packages: map[string]packageRecord{}}, nil
	}
	if err != nil {
		return installationState{}, err
	}
	var state installationState
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&state); err != nil {
		return state, fmt.Errorf("read %s: %w", statePath, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return state, fmt.Errorf("%s must contain one JSON document", statePath)
	}
	if state.Schema != 1 || state.Packages == nil {
		return state, fmt.Errorf("%s has an unsupported schema", statePath)
	}
	paths := map[string]bool{}
	targetOwners := map[string]string{}
	for key, record := range state.Packages {
		if err := module.ValidateKey(key); err != nil {
			return state, err
		}
		if err := module.ValidateGroup(record.Group); err != nil {
			return state, err
		}
		if record.Group == key {
			return state, fmt.Errorf("%s group equals its key", key)
		}
		if err := gomodule.CheckPath(record.ModulePath); err != nil {
			return state, err
		}
		if paths[record.ModulePath] {
			return state, fmt.Errorf("%s repeats module path %s", statePath, record.ModulePath)
		}
		paths[record.ModulePath] = true
		if !token.IsIdentifier(record.Name) || record.Name == "main" || record.Name == "_" || record.Version == "" || record.Files == nil || record.SourceFiles == nil {
			return state, fmt.Errorf("%s has invalid ownership metadata for %s", statePath, key)
		}
		for _, files := range []map[string]string{record.Files, record.SourceFiles} {
			for path, hash := range files {
				if path == "" || filepath.IsAbs(path) || filepath.ToSlash(filepath.Clean(path)) != path || path == ".." || strings.HasPrefix(path, "../") || strings.Contains(path, "\\") || !ownershipHash.MatchString(hash) {
					return state, fmt.Errorf("%s has invalid owned file %q for %s", statePath, path, key)
				}
			}
		}
		for name, hash := range record.TargetFiles {
			if err := catalogue.ValidateTargetDestination(name); err != nil {
				return state, err
			}
			if !ownershipHash.MatchString(hash) {
				return state, fmt.Errorf("%s has invalid target hash for %s", statePath, name)
			}
			for previous, owner := range targetOwners {
				if targetPathsOverlap(name, previous) {
					return state, fmt.Errorf("%s has overlapping target ownership for %s and %s", statePath, key, owner)
				}
			}
			targetOwners[name] = key
		}
	}
	return state, nil
}
func publication(group, key string) string {
	return filepath.ToSlash(filepath.Join("modules", group, key))
}

func loadWorkspace(root string) (*workspace, error) {
	state, err := readState(root)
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
		return nil, fmt.Errorf("%s lists a package missing from bootstrap/modules.go", statePath)
	}
	directories, err := module.Directories(root)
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

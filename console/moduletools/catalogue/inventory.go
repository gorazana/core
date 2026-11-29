package catalogue

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/modfile"
	"github.com/gorazana/core/module"
)

// Diagnostic describes a problem without exposing deployment values or source
// file contents. Path is relative to the inspected repository.
type Diagnostic struct {
	Code    string `json:"code"`
	Module  string `json:"module,omitempty"`
	Path    string `json:"path,omitempty"`
	Message string `json:"message"`
}

// InventoryEntry is one discovered directory, even when its manifest is bad.
// Baseline means hashes were recorded; it is not an assertion that code is clean.
// ChangedFiles and MissingFiles are relative to this module's directory.
type InventoryEntry struct {
	Key          string    `json:"key"`
	Group        string    `json:"group"`
	Path         string    `json:"path"`
	Manifest     *Manifest `json:"manifest"`
	Baseline     bool      `json:"baseline"`
	ChangedFiles []string  `json:"changedFiles"`
	MissingFiles []string  `json:"missingFiles"`
}

// Activation records one explicit constructor call in composition order.
type Activation struct {
	Key   string `json:"key"`
	Path  string `json:"path"`
	Alias string `json:"alias"`
}

// Inventory is filesystem evidence, not an application or an activation source.
type Inventory struct {
	Root        string           `json:"-"`
	ModulePath  string           `json:"modulePath"`
	Lock        *Lock            `json:"lock"`
	Installed   []InventoryEntry `json:"installed"`
	Available   []InventoryEntry `json:"available"`
	Activation  []Activation     `json:"activation"`
	Diagnostics []Diagnostic     `json:"diagnostics"`
}

// ReadInventory reads metadata and explicit activation without compiling,
// importing or executing module code. Only an unusable root returns an error;
// individual metadata failures remain diagnostics alongside other results.
func ReadInventory(root string) (Inventory, error) {
	absolute, err := inventoryRoot(root)
	if err != nil {
		return Inventory{}, err
	}
	if _, err := os.ReadDir(absolute); err != nil {
		return Inventory{}, fmt.Errorf("read inventory root: %w", err)
	}
	inventory := Inventory{
		Root: absolute, Installed: []InventoryEntry{}, Available: []InventoryEntry{},
		Activation: []Activation{}, Diagnostics: []Diagnostic{},
	}
	if raw, err := readInventoryFile(absolute, "go.mod"); err != nil {
		inventory.ioDiagnostic("inventory.go_mod", "", "go.mod", err)
	} else if parsed, err := modfile.ParseLax("go.mod", raw, nil); err != nil {
		inventory.add("inventory.go_mod", "", "go.mod", err.Error())
	} else if parsed.Module == nil || parsed.Module.Mod.Path == "" {
		inventory.add("inventory.go_mod", "", "go.mod", "go.mod has no module directive")
	} else {
		inventory.ModulePath = parsed.Module.Mod.Path
	}
	if raw, err := readInventoryFile(absolute, "modules.lock.json"); err != nil {
		inventory.ioDiagnostic("inventory.lock", "", "modules.lock.json", err)
	} else if lock, err := DecodeLock(bytes.NewReader(raw)); err != nil {
		inventory.add("inventory.lock", "", "modules.lock.json", err.Error())
	} else {
		inventory.Lock = &lock
	}
	inventory.Installed = inventory.discover("modules", true)
	inventory.Available = inventory.discover("catalogue", false)
	active, diagnostics, complete := readInventoryActivation(absolute, inventory.ModulePath)
	inventory.Activation = active
	inventory.Diagnostics = append(inventory.Diagnostics, diagnostics...)
	inventory.compareInstalled(complete)
	slices.SortFunc(inventory.Diagnostics, compareInventoryDiagnostics)
	inventory.Diagnostics = slices.Compact(inventory.Diagnostics)
	return inventory, nil
}

func (inventory *Inventory) add(code, key, relative, message string) {
	inventory.Diagnostics = append(inventory.Diagnostics, Diagnostic{Code: code, Module: key, Path: relative, Message: message})
}

func (inventory *Inventory) ioDiagnostic(code, key, relative string, err error) {
	inventory.Diagnostics = append(inventory.Diagnostics, inventoryIODiagnostic(inventory.Root, code, key, relative, err))
}

func inventoryIODiagnostic(root, code, key, relative string, err error) Diagnostic {
	var link *inventorySymlinkError
	if errors.As(err, &link) {
		code, relative = "inventory.symlink", link.relative
	}
	message := strings.ReplaceAll(err.Error(), root+string(filepath.Separator), "")
	return Diagnostic{Code: code, Module: key, Path: relative, Message: message}
}

func compareInventoryDiagnostics(a, b Diagnostic) int {
	for _, pair := range [][2]string{{a.Module, b.Module}, {a.Path, b.Path}, {a.Code, b.Code}, {a.Message, b.Message}} {
		if order := cmp.Compare(pair[0], pair[1]); order != 0 {
			return order
		}
	}
	return 0
}

func (inventory *Inventory) discover(base string, flat bool) []InventoryEntry {
	found := []InventoryEntry{}
	entries, err := readInventoryDirectory(inventory.Root, base)
	if errors.Is(err, fs.ErrNotExist) {
		return found
	}
	if err != nil {
		inventory.ioDiagnostic("inventory.io", "", base, err)
		return found
	}
	for _, entry := range entries {
		name := entry.Name()
		if inventoryIgnoredDirectory(name) {
			continue
		}
		directory := path.Join(base, name)
		if entry.Type()&os.ModeSymlink != 0 {
			inventory.ioDiagnostic("inventory.io", "", directory, &inventorySymlinkError{directory})
			continue
		}
		if !entry.IsDir() {
			continue
		}
		if flat && inventory.moduleMarker(directory, name) {
			found = append(found, inventory.inspectEntry(directory, name, ""))
			continue
		}
		// Match module.Directories: only installed example children are opt-in.
		// A flat module named examples still violates the reserved-key rule.
		if base == "modules" && name == module.ExamplesGroup {
			continue
		}
		children, err := readInventoryDirectory(inventory.Root, directory)
		if err != nil {
			inventory.ioDiagnostic("inventory.io", "", directory, err)
			continue
		}
		for _, child := range children {
			if inventoryIgnoredDirectory(child.Name()) {
				continue
			}
			childPath := path.Join(directory, child.Name())
			if child.Type()&os.ModeSymlink != 0 {
				inventory.ioDiagnostic("inventory.io", child.Name(), childPath, &inventorySymlinkError{childPath})
				continue
			}
			if child.IsDir() && inventory.moduleMarker(childPath, child.Name()) {
				found = append(found, inventory.inspectEntry(childPath, child.Name(), name))
			}
		}
	}
	slices.SortFunc(found, func(a, b InventoryEntry) int {
		if order := cmp.Compare(a.Key, b.Key); order != 0 {
			return order
		}
		return cmp.Compare(a.Path, b.Path)
	})
	keys, groups := map[string][]string{}, map[string]bool{}
	for _, entry := range found {
		keys[entry.Key] = append(keys[entry.Key], entry.Path)
		if entry.Group != "" {
			groups[entry.Group] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		paths := keys[key]
		if len(paths) > 1 {
			inventory.add("inventory.duplicate", key, paths[0], fmt.Sprintf("module key %q appears at %s", key, strings.Join(paths, ", ")))
		}
		if groups[key] {
			inventory.add("inventory.name", key, paths[0], fmt.Sprintf("module key %q is also a group directory", key))
		}
	}
	return found
}

func inventoryIgnoredDirectory(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

// A marker is never parsed. An unsafe existing marker remains diagnosable as a
// candidate directory instead of disappearing from the inventory silently.
func (inventory *Inventory) moduleMarker(directory, key string) bool {
	marker := path.Join(directory, "module.go")
	info, err := inventoryPathInfo(inventory.Root, marker)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		inventory.ioDiagnostic("inventory.io", key, marker, err)
		return true
	}
	if !info.Mode().IsRegular() {
		inventory.add("inventory.io", key, marker, "module.go must be a regular file")
	}
	return true
}

func (inventory *Inventory) inspectEntry(directory, key, group string) InventoryEntry {
	entry := InventoryEntry{Key: key, Group: group, Path: directory, ChangedFiles: []string{}, MissingFiles: []string{}}
	if err := module.ValidateKey(key); err != nil {
		inventory.add("inventory.name", key, directory, err.Error())
	}
	if group != "" {
		if err := module.ValidateGroup(group); err != nil {
			inventory.add("inventory.name", key, directory, err.Error())
		}
	}
	filename := path.Join(directory, "module.json")
	raw, err := readInventoryFile(inventory.Root, filename)
	if err != nil {
		inventory.ioDiagnostic("inventory.manifest", key, filename, err)
		return entry
	}
	manifest, err := DecodeManifest(bytes.NewReader(raw))
	if err != nil {
		inventory.add("inventory.manifest", key, filename, err.Error())
		return entry
	}
	entry.Manifest = &manifest
	if manifest.Key != key {
		inventory.add("inventory.manifest", key, filename, fmt.Sprintf("manifest key %q differs from directory key %q", manifest.Key, key))
	}
	return entry
}

func (inventory *Inventory) compareInstalled(activationComplete bool) {
	byKey := map[string][]int{}
	for i, entry := range inventory.Installed {
		byKey[entry.Key] = append(byKey[entry.Key], i)
	}
	if inventory.Lock != nil {
		if inventory.ModulePath != "" && inventory.Lock.ModulePath != inventory.ModulePath {
			inventory.add("inventory.lock.modulePath", "", "modules.lock.json", fmt.Sprintf("lock modulePath %q differs from go.mod %q", inventory.Lock.ModulePath, inventory.ModulePath))
		}
		for _, key := range slices.Sorted(maps.Keys(byKey)) {
			indexes := byKey[key]
			locked, exists := inventory.Lock.Modules[key]
			if !exists {
				inventory.add("inventory.lock.missing", key, "modules.lock.json", "discovered module has no lock entry")
				continue
			}
			if len(indexes) != 1 {
				continue // A duplicate directory cannot acquire a unique baseline.
			}
			entry := &inventory.Installed[indexes[0]]
			if locked.Group != entry.Group {
				inventory.add("inventory.lock.group", key, "modules.lock.json", fmt.Sprintf("lock group %q differs from installed group %q", locked.Group, entry.Group))
			}
			if entry.Manifest != nil && locked.Version != "" && locked.Version != entry.Manifest.Version {
				inventory.add("inventory.lock.version", key, "modules.lock.json", fmt.Sprintf("lock version %q differs from manifest version %q", locked.Version, entry.Manifest.Version))
			}
			entry.Baseline = locked.Files != nil
			for _, filename := range slices.Sorted(maps.Keys(locked.Files)) {
				relative := path.Join(entry.Path, filename)
				content, err := readInventoryFile(inventory.Root, relative)
				if errors.Is(err, fs.ErrNotExist) {
					entry.MissingFiles = append(entry.MissingFiles, filename)
					continue
				}
				if err != nil {
					inventory.ioDiagnostic("inventory.io", key, relative, err)
					continue
				}
				if fmt.Sprintf("sha256:%x", sha256.Sum256(content)) != locked.Files[filename] {
					entry.ChangedFiles = append(entry.ChangedFiles, filename)
				}
			}
		}
		// A purged table that an installed module declares makes the
		// application refuse to boot (core/module validation). Report it
		// here, where no application code runs.
		purged := map[string]string{}
		for _, key := range slices.Sorted(maps.Keys(inventory.Lock.Purged)) {
			for _, table := range inventory.Lock.Purged[key].Tables {
				purged[table] = key
			}
		}
		for _, entry := range inventory.Installed {
			if entry.Manifest == nil {
				continue
			}
			for _, table := range slices.Concat(entry.Manifest.Tables.Tenant, entry.Manifest.Tables.Landlord) {
				if owner, recorded := purged[table]; recorded {
					inventory.add("inventory.lock.purged", entry.Key, "modules.lock.json", fmt.Sprintf("table %q is recorded as purged for %s, but this module declares it: the application will not boot. Remove the purged entry and regenerate bootstrap/retired.go", table, owner))
				}
			}
		}
		for _, key := range slices.Sorted(maps.Keys(inventory.Lock.Modules)) {
			if len(byKey[key]) == 0 {
				inventory.add("inventory.lock.orphan", key, "modules.lock.json", "locked module has no discovered directory")
			}
		}
	}
	if !activationComplete {
		return
	}
	active := map[string]bool{}
	for _, activation := range inventory.Activation {
		active[activation.Key] = true
		indexes := byKey[activation.Key]
		if len(indexes) == 0 {
			inventory.add("inventory.activation.orphan", activation.Key, "bootstrap/modules.go", fmt.Sprintf("activated path %q has no discovered module", activation.Path))
			continue
		}
		matches := false
		for _, index := range indexes {
			matches = matches || inventory.Installed[index].Path == activation.Path
		}
		if !matches {
			inventory.add("inventory.activation.path", activation.Key, "bootstrap/modules.go", fmt.Sprintf("activation path %q differs from its discovered directory", activation.Path))
		}
	}
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		if !active[key] {
			inventory.add("inventory.activation.missing", key, "bootstrap/modules.go", "discovered module is not explicitly activated")
		}
	}
}

type inventorySymlinkError struct{ relative string }

func (err *inventorySymlinkError) Error() string {
	return fmt.Sprintf("refusing symlink at %s", err.relative)
}

func inventoryRoot(root string) (string, error) {
	if root == "" {
		return "", fmt.Errorf("inventory root is empty")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	if err := plainDirectories(absolute); err != nil {
		return "", err
	}
	return absolute, nil
}

// inventoryPathInfo checks each component before any read follows it. root has
// already been checked by inventoryRoot; relative paths use portable slash form.
func inventoryPathInfo(root, relative string) (fs.FileInfo, error) {
	if !portableRelativePath(relative) {
		return nil, fmt.Errorf("inventory path %q must be relative to the root", relative)
	}
	parts := strings.Split(relative, "/")
	var info fs.FileInfo
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		var err error
		info, err = os.Lstat(filepath.Join(root, filepath.FromSlash(prefix)))
		if err != nil {
			return nil, fmt.Errorf("inspect %s: %w", prefix, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, &inventorySymlinkError{prefix}
		}
		if i < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("inventory parent %s is not a directory", prefix)
		}
	}
	return info, nil
}

// readInventoryFile is shared by filesystem-only catalogue checks. Its errors
// contain paths and reasons, never file contents or environment values.
func readInventoryFile(root, relative string) ([]byte, error) {
	absolute, err := inventoryRoot(root)
	if err != nil {
		return nil, err
	}
	info, err := inventoryPathInfo(absolute, relative)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("inventory file %s is not a regular file", relative)
	}
	directory, err := os.OpenRoot(absolute)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	return directory.ReadFile(filepath.FromSlash(relative))
}

func readInventoryDirectory(root, relative string) ([]fs.DirEntry, error) {
	info, err := inventoryPathInfo(root, relative)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("inventory directory %s is not a directory", relative)
	}
	directory, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	file, err := directory.Open(filepath.FromSlash(relative))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	entries, err := file.ReadDir(-1)
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return cmp.Compare(a.Name(), b.Name()) })
	return entries, err
}

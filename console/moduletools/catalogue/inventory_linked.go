package catalogue

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
)

// linkedEntry grants source inspection only. A symlink in an arbitrary
// directory, or an ownership record without its exact link, grants nothing.
func (inventory *Inventory) linkedEntry(leaf, key, group string) (InventoryEntry, error) {
	if inventory.Lock == nil || inventory.ModulePath == "" || inventory.Lock.ModulePath != inventory.ModulePath {
		return InventoryEntry{}, &inventorySymlinkError{leaf}
	}
	record := inventory.Lock.Modules[key]
	if record.Origin != "linked" || record.Group != group || ModulePath(key, record) != leaf {
		return InventoryEntry{}, &inventorySymlinkError{leaf}
	}
	checkout := filepath.FromSlash(record.From)
	if !filepath.IsAbs(checkout) {
		checkout = filepath.Join(inventory.Root, checkout)
	}
	link := filepath.Join(inventory.Root, filepath.FromSlash(leaf))
	if err := plainDirectories(filepath.Dir(link)); err != nil {
		return InventoryEntry{}, err
	}
	target, err := os.Readlink(link)
	if err != nil {
		return InventoryEntry{}, fmt.Errorf("linked ownership requires a symbolic link at %s", leaf)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(link), target)
	}
	// Check the target and the recorded checkout independently: a second
	// symlink claiming the same ultimate directory is not a package leaf.
	if err := plainDirectories(target); err != nil {
		return InventoryEntry{}, err
	}
	if err := plainDirectories(checkout); err != nil {
		return InventoryEntry{}, err
	}
	actual, err := os.Stat(target)
	if err != nil {
		return InventoryEntry{}, err
	}
	expected, err := os.Stat(checkout)
	if err != nil {
		return InventoryEntry{}, err
	}
	if !os.SameFile(actual, expected) || withinDirectory(inventory.Root, checkout) || withinDirectory(checkout, inventory.Root) {
		return InventoryEntry{}, fmt.Errorf("linked publication must select its recorded external checkout")
	}
	// Query the effective Go setting, including go env -w and the GOPATH
	// default. Directory names alone cannot distinguish a writable checkout.
	cmd := exec.Command("go", "env", "GOMODCACHE")
	cmd.Dir = inventory.Root
	cmd.Env = append(os.Environ(), "GOWORK=off", catalogueToolchain(context.Background(), inventory.Root), "GOFLAGS=")
	rawCache, err := cmd.Output()
	if err != nil || !filepath.IsAbs(strings.TrimSpace(string(rawCache))) {
		return InventoryEntry{}, fmt.Errorf("cannot determine the Go module cache for linked publication")
	}
	cache := strings.TrimSpace(string(rawCache))
	if real, err := filepath.EvalSymlinks(cache); err == nil {
		cache = real
	}
	if withinDirectory(cache, checkout) {
		return InventoryEntry{}, fmt.Errorf("linked publication cannot select the Go module cache")
	}

	entry := InventoryEntry{Key: key, Group: group, Path: leaf, ChangedFiles: []string{}, MissingFiles: []string{}, linkedRoot: checkout}
	marker, err := inventoryPathInfo(checkout, "module.go")
	if err != nil {
		return InventoryEntry{}, entry.fileError(err)
	}
	if !marker.Mode().IsRegular() {
		return InventoryEntry{}, fmt.Errorf("linked checkout needs a regular module.go")
	}
	raw, err := entry.readFile(inventory.Root, "module.json")
	if err != nil {
		return InventoryEntry{}, err
	}
	m, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		return InventoryEntry{}, err
	}
	if m.Key != key {
		return InventoryEntry{}, fmt.Errorf("linked descriptor key %q differs from publication key %q", m.Key, key)
	}
	raw, err = entry.readFile(inventory.Root, "go.mod")
	if err != nil {
		return InventoryEntry{}, err
	}
	source, err := modfile.Parse("go.mod", raw, nil)
	if err != nil || source.Module == nil || source.Module.Mod.Path != m.Package {
		return InventoryEntry{}, fmt.Errorf("linked source go.mod differs from descriptor package %q", m.Package)
	}
	entry.Manifest = &m
	return entry, nil
}

// Windows short names and expanded names may designate the same ancestor.
func withinDirectory(root, name string) bool {
	if rootInfo, err := os.Stat(root); err == nil {
		for dir := name; ; dir = filepath.Dir(dir) {
			if info, err := os.Stat(dir); err == nil && os.SameFile(rootInfo, info) {
				return true
			}
			if filepath.Dir(dir) == dir {
				break
			}
		}
	}
	rel, err := filepath.Rel(root, name)
	return err == nil && filepath.IsLocal(rel)
}

// Source checks may receive an older inventory. Revalidate its linked entries
// once at the boundary and keep diagnostics relative to the publication.
func currentSourceEntries(root string, entries []InventoryEntry) ([]InventoryEntry, []Diagnostic) {
	if !slices.ContainsFunc(entries, func(e InventoryEntry) bool { return e.linkedRoot != "" }) {
		return entries, nil
	}
	current, err := ReadInventory(root)
	var selected []InventoryEntry
	var diagnostics []Diagnostic
	for _, e := range entries {
		if e.linkedRoot == "" {
			selected = append(selected, e)
			continue
		}
		index := slices.IndexFunc(current.Installed, func(other InventoryEntry) bool {
			return e.Key == other.Key && e.Path == other.Path && e.linkedRoot == other.linkedRoot
		})
		if err != nil || index < 0 {
			diagnostics = append(diagnostics, Diagnostic{Code: "inventory.symlink", Module: e.Key, Path: e.Path, Message: "linked publication no longer matches its recorded checkout"})
			continue
		}
		selected = append(selected, current.Installed[index])
	}
	return selected, diagnostics
}

// readFile and sourceDirectory accept only owner-relative names. Every read
// retains the ordinary reader's nested symlink and directory-boundary checks.
func (e InventoryEntry) readFile(root, name string) ([]byte, error) {
	if !portableRelativePath(name) {
		return nil, fmt.Errorf("source path %q must be relative to its publication", name)
	}
	if e.linkedRoot == "" {
		return readInventoryFile(root, path.Join(e.Path, name))
	}
	raw, err := readInventoryFile(e.linkedRoot, name)
	return raw, e.fileError(err)
}

func (e InventoryEntry) fileError(err error) error {
	var link *inventorySymlinkError
	if errors.As(err, &link) {
		err = &inventorySymlinkError{path.Join(e.Path, link.relative)}
	}
	return err
}

func (e InventoryEntry) sourceDirectory(root string) string {
	if e.linkedRoot != "" {
		return e.linkedRoot
	}
	return filepath.Join(root, filepath.FromSlash(e.Path))
}

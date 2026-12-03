package testbench

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	metadata "github.com/gorazana/core/console/moduletools/catalogue"
)

// The installer owns root provenance. Linking requires its existing strict
// lock; it never invents a starter revision for an uninitialized bench.
type benchLinkedLock struct {
	filename string
	mode     os.FileMode
	lock     metadata.Lock
	changed  bool
}

func readBenchLinkedLock(app, appModule string) (*benchLinkedLock, error) {
	filename := filepath.Join(app, "modules.lock.json")
	info, err := os.Lstat(filename)
	if err != nil {
		return nil, fmt.Errorf("modules.lock.json ownership is required; initialize the testbench or install core before linking packages: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("modules.lock.json ownership must be a regular file without a symbolic link")
	}
	raw, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}
	lock, err := metadata.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("modules.lock.json ownership is invalid: %w", err)
	}
	if lock.ModulePath != appModule {
		return nil, fmt.Errorf("modules.lock.json ownership disagrees with the application go.mod")
	}
	return &benchLinkedLock{filename: filename, mode: info.Mode().Perm(), lock: lock}, nil
}

func (l *benchLinkedLock) check(app string, packages []localPackage) error {
	root, err := filepath.EvalSymlinks(app)
	if err != nil {
		return err
	}
	for _, p := range packages {
		relative, err := filepath.Rel(root, p.dir)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative) {
			return fmt.Errorf("linked package %s checkout must be outside the application", p.Key)
		}
		if err != nil && (filepath.VolumeName(root) == filepath.VolumeName(p.dir) || !filepath.IsAbs(p.dir)) {
			return fmt.Errorf("linked package %s checkout: %w", p.Key, err)
		}
		if previous, exists := l.lock.Modules[p.Key]; exists && (previous.Origin != "linked" || previous.Group != p.localGroup) {
			return fmt.Errorf("modules.lock.json already records %s with different ownership or placement", p.Key)
		}
	}
	return nil
}

func (l *benchLinkedLock) record(app string, p localPackage) error {
	leaf := filepath.Join(app, "modules", p.localGroup, p.Key)
	info, err := os.Lstat(leaf)
	if err != nil {
		return err
	}
	previous, exists := l.lock.Modules[p.Key]
	if info.Mode()&os.ModeSymlink == 0 {
		// Go 1.26 reports a Windows junction as an irregular reparse point.
		// Keep that fallback source-only; it is not symbolic-link ownership.
		if exists {
			delete(l.lock.Modules, p.Key)
			l.changed = true
		}
		fmt.Printf("Package %s is read-only: its checkout needs a symbolic link and a matching modules.lock.json linked record for generated output\n", p.Key)
		return nil
	}
	resolved, err := filepath.EvalSymlinks(leaf)
	if err != nil || !sameDirectory(resolved, p.dir) {
		return fmt.Errorf("linked package %s no longer resolves to its selected checkout", p.Key)
	}
	next := metadata.LockedModule{Origin: "linked", Group: p.localGroup, From: p.dir}
	if exists {
		from := previous.From
		if !filepath.IsAbs(from) {
			from = filepath.Join(app, from)
		}
		if sameDirectory(from, p.dir) {
			next = previous
		}
	}
	if !exists || !reflect.DeepEqual(previous, next) {
		l.lock.Modules[p.Key] = next
		l.changed = true
	}
	return nil
}

func (l *benchLinkedLock) write() error {
	if !l.changed {
		return nil
	}
	if err := l.lock.Validate(); err != nil {
		return fmt.Errorf("modules.lock.json linked ownership: %w", err)
	}
	raw, err := json.MarshalIndent(l.lock, "", "  ")
	if err != nil {
		return err
	}
	info, err := os.Lstat(l.filename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("modules.lock.json ownership must remain a regular file without a symbolic link")
	}
	return writeAtomic(l.filename, append(raw, '\n'), l.mode)
}

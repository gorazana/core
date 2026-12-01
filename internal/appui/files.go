package appui

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/internal/corepublication"
)

func validPath(name string) bool {
	return fs.ValidPath(name) && filepath.IsLocal(name) && !strings.ContainsAny(name, "\\:")
}

// Check every existing component before accessing installer-owned source.
func checkedPath(root, name string) (string, fs.FileInfo, error) {
	if !validPath(name) {
		return "", nil, fmt.Errorf("invalid UI publication path %q", name)
	}
	current := root
	for _, part := range strings.Split(name, "/") {
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return filepath.Join(root, filepath.FromSlash(name)), nil, nil
		}
		if err != nil {
			return "", nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", nil, fmt.Errorf("refusing UI publication through symlink %s", current)
		}
		if current != filepath.Join(root, filepath.FromSlash(name)) && !info.IsDir() {
			return "", nil, fmt.Errorf("UI path component is not a directory: %s", current)
		}
	}
	info, err := os.Lstat(current)
	return current, info, err
}

func readSource(root, name string) ([]byte, fs.FileMode, error) {
	path, info, err := checkedPath(root, name)
	if err != nil || info == nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, fmt.Errorf("UI source %s must be a regular file", name)
	}
	if info.Size() > 64<<20 {
		return nil, 0, fmt.Errorf("UI source %s exceeds the 64 MiB file limit", name)
	}
	data, err := os.ReadFile(path)
	return data, info.Mode().Perm(), err
}

func skippedSource(name string, entry fs.DirEntry) bool {
	if entry.Name() == ".git" || entry.Name() == "node_modules" || entry.Name() == ".testbench" || entry.Name() == ".gorazana-backup" {
		return true
	}
	return name == "storage" || strings.HasPrefix(name, "storage/") || name == "dist" || strings.HasPrefix(name, "dist/") || name == "public/build" || strings.HasPrefix(name, "public/build/") || name == ".gorazana-packages.lock"
}

func sourceTree(root string, visit func(string, []byte, fs.FileMode) error) (map[string]string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if name == "." {
			return nil
		}
		if skippedSource(name, entry) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("UI staging refuses a symlink or nonregular source at %s; use an installed application with regular managed source files", name)
		}
		data, mode, err := readSource(root, name)
		if err != nil {
			return err
		}
		hashes[name] = corepublication.Digest(data)
		if visit != nil {
			return visit(name, data, mode)
		}
		return nil
	})
	return hashes, err
}

func stageApplication(root, stage string) (map[string]string, error) {
	return sourceTree(root, func(name string, data []byte, mode fs.FileMode) error { return writeSource(stage, name, data, mode) })
}

func writeSource(root, name string, data []byte, mode fs.FileMode) error {
	path, _, err := checkedPath(root, name)
	if err != nil {
		return err
	}
	if data == nil {
		err = os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".gorazana-ui-file-")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if mode == 0 {
		mode = 0644
	}
	if err = tmp.Chmod(mode); err == nil {
		_, err = tmp.Write(data)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

// publish checks the complete source snapshot before touching the app. It moves
// the verified dependency/build trees themselves, so the installed client bytes
// are the exact prepared bytes that passed validation in the staging tree.
func publish(root, stage string, before map[string]string, files, dirs []string) (result error) {
	return publishWithOperations(root, stage, before, files, dirs, publicationOperations{rename: os.Rename, link: createPublicationLink, write: writeSource})
}

func publishWithOperations(root, stage string, before map[string]string, files, dirs []string, operations publicationOperations) (result error) {
	current, err := sourceTree(root, nil)
	if err != nil {
		return err
	}
	if !maps.Equal(before, current) {
		return fmt.Errorf("application source changed during UI preparation; no staged changes were published, retry after completing the other edit")
	}
	rootInfo, err := os.Stat(root)
	if err != nil {
		return err
	}
	type change struct {
		name              string
		old, next         []byte
		oldMode, nextMode fs.FileMode
	}
	changes := []change{}
	publishedSources := maps.Clone(before)
	for _, name := range slices.Sorted(slices.Values(files)) {
		old, oldMode, err := readSource(root, name)
		if err != nil {
			return err
		}
		next, nextMode, err := readSource(stage, name)
		if err != nil {
			return err
		}
		if next == nil {
			delete(publishedSources, name)
		} else {
			publishedSources[name] = corepublication.Digest(next)
		}
		if corepublication.Digest(old) == corepublication.Digest(next) && (old == nil) == (next == nil) {
			continue
		}
		changes = append(changes, change{name, old, next, oldMode, nextMode})
	}
	for _, name := range dirs {
		_, target, err := checkedPath(root, name)
		if err != nil {
			return err
		}
		if target != nil && !target.IsDir() {
			return fmt.Errorf("UI artifact destination %s must be a directory", name)
		}
		_, source, err := checkedPath(stage, name)
		if err != nil {
			return err
		}
		if source == nil || !source.IsDir() {
			return fmt.Errorf("prepared UI artifact directory %s is missing", name)
		}
	}
	links, err := planPublicationLinks(root, stage, dirs, publishedSources)
	if err != nil {
		return err
	}
	if err := links.planPnpmFiles(stage, dirs); err != nil {
		return err
	}
	backup, err := os.MkdirTemp(filepath.Dir(root), ".gorazana-ui-recovery-")
	if err != nil {
		return err
	}
	keepBackup := false
	defer func() {
		if !keepBackup {
			_ = os.RemoveAll(backup)
		}
	}()
	for _, c := range changes {
		if c.old != nil {
			if err := writeSource(backup, c.name, c.old, c.oldMode); err != nil {
				return err
			}
		}
	}
	if err := links.prepare(backup, operations); err != nil {
		return err
	}
	type movedDir struct {
		name    string
		existed bool
	}
	moved := []movedDir{}
	done := []change{}
	undo := func() error {
		var failures []error
		for _, c := range slices.Backward(done) {
			now, _, err := readSource(root, c.name)
			if err == nil && corepublication.Digest(now) != corepublication.Digest(c.next) {
				err = fmt.Errorf("%s changed after UI publication; recovery preserved at %s", c.name, backup)
			}
			if err == nil {
				err = operations.write(root, c.name, c.old, c.oldMode)
			}
			if err != nil {
				failures = append(failures, err)
			}
		}
		if err := links.restore(operations.rename); err != nil {
			failures = append(failures, err)
		}
		for _, d := range slices.Backward(moved) {
			target := filepath.Join(root, filepath.FromSlash(d.name))
			if err := operations.rename(target, filepath.Join(stage, filepath.FromSlash(d.name))); err != nil {
				failures = append(failures, err)
				continue
			}
			if d.existed {
				if err := operations.rename(filepath.Join(backup, filepath.FromSlash(d.name)), target); err != nil {
					failures = append(failures, err)
				}
			}
		}
		return errors.Join(failures...)
	}
	defer func() {
		if result != nil {
			if err := undo(); err != nil {
				keepBackup = true
				result = errors.Join(result, fmt.Errorf("UI source recovery is incomplete; retained %s: %w", backup, err))
			}
		}
	}()
	for _, name := range dirs {
		target := filepath.Join(root, filepath.FromSlash(name))
		old := filepath.Join(backup, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		existed := false
		if _, err := os.Lstat(target); err == nil {
			if err = os.MkdirAll(filepath.Dir(old), 0700); err != nil {
				return err
			}
			if err = operations.rename(target, old); err != nil {
				return err
			}
			existed = true
		} else if !os.IsNotExist(err) {
			return err
		}
		if err = operations.rename(filepath.Join(stage, filepath.FromSlash(name)), target); err != nil {
			if existed {
				if restore := operations.rename(old, target); restore != nil {
					keepBackup = true
					return errors.Join(err, fmt.Errorf("restore %s from %s: %w", name, backup, restore))
				}
			}
			return err
		}
		moved = append(moved, movedDir{name, existed})
	}
	if err := links.apply(operations.rename); err != nil {
		return err
	}
	for _, c := range changes {
		info, err := os.Stat(root)
		if err != nil || !os.SameFile(rootInfo, info) {
			return fmt.Errorf("application root changed during UI publication")
		}
		now, _, err := readSource(root, c.name)
		if err != nil {
			return err
		}
		if corepublication.Digest(now) != corepublication.Digest(c.old) || (now == nil) != (c.old == nil) {
			return fmt.Errorf("%s changed during UI publication", c.name)
		}
		if err = operations.write(root, c.name, c.next, c.nextMode); err != nil {
			return err
		}
		done = append(done, c)
	}
	return nil
}

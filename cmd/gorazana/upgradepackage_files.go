package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A nil before means creation. Each existing file is moved aside before an
// atomic replacement, so hard links keep their contents and rollback restores
// the original file, mode and identity. A new file is linked without clobbering
// a path that appeared since planning.
func writePackageEdits(edits []packageEdit) error {
	var applied []*packageFileEdit
	var directories []string
	seen := map[string]bool{}
	for _, edit := range edits {
		if edit.before != nil && bytes.Equal(edit.before, edit.after) {
			continue
		}
		state := &packageFileEdit{edit: edit}
		applied = append(applied, state)
		name, err := filepath.Abs(edit.path)
		if err == nil && seen[name] {
			err = fmt.Errorf("upgrade plan repeats path %s", edit.path)
		}
		seen[name] = true
		if err == nil {
			err = state.apply(&directories)
		}
		if err != nil {
			failures := []error{err}
			for i := len(applied) - 1; i >= 0; i-- {
				failures = append(failures, applied[i].rollback())
				applied[i].cleanup()
			}
			for i := len(directories) - 1; i >= 0; i-- {
				if err := os.Remove(directories[i]); err != nil && !errors.Is(err, fs.ErrNotExist) {
					failures = append(failures, err)
				}
			}
			return errors.Join(failures...)
		}
	}
	for _, state := range applied {
		state.saved = false
		state.cleanup()
	}
	return nil
}

type packageFileEdit struct {
	edit              packageEdit
	temporary, backup string
	installed         fs.FileInfo
	saved             bool
}

func (state *packageFileEdit) apply(directories *[]string) error {
	edit := state.edit
	before, info, err := readPackageEditFile(edit.path)
	if err != nil {
		return err
	}
	if (before == nil) != (edit.before == nil) || !bytes.Equal(before, edit.before) {
		return fmt.Errorf("%s changed since upgrade planning", edit.path)
	}
	mode := fs.FileMode(0644)
	if info == nil {
		if err := makePackageEditParents(filepath.Dir(edit.path), directories); err != nil {
			return err
		}
	} else {
		mode = info.Mode().Perm()
	}
	file, err := os.CreateTemp(filepath.Dir(edit.path), ".gorazana-upgrade-*")
	if err != nil {
		return err
	}
	state.temporary = file.Name()
	_, writeErr := file.Write(edit.after)
	modeErr := file.Chmod(mode)
	staged, statErr := file.Stat()
	if err := errors.Join(writeErr, modeErr, statErr, file.Close()); err != nil {
		return err
	}
	if info != nil {
		backup, err := os.CreateTemp(filepath.Dir(edit.path), ".gorazana-upgrade-before-*")
		if err != nil {
			return err
		}
		state.backup = backup.Name()
		if err := backup.Close(); err != nil {
			return err
		}
		if err := os.Rename(edit.path, state.backup); err != nil {
			return err
		}
		state.saved = true
		original, moved, err := readPackageEditFile(state.backup)
		if err != nil || moved == nil || !os.SameFile(info, moved) || !bytes.Equal(original, before) {
			return errors.Join(fmt.Errorf("%s changed while preparing replacement", edit.path), err)
		}
	}
	if err := os.Link(state.temporary, edit.path); err != nil {
		return err
	}
	state.installed = staged
	return nil
}

func (state *packageFileEdit) rollback() error {
	if state.installed != nil {
		raw, info, err := readPackageEditFile(state.edit.path)
		if err != nil || info == nil || !os.SameFile(info, state.installed) || !bytes.Equal(raw, state.edit.after) {
			return errors.Join(fmt.Errorf("cannot roll back changed upgrade output %s; original saved at %s", state.edit.path, state.backup), err)
		}
		if !state.saved {
			return os.Remove(state.edit.path)
		}
	} else if state.saved {
		if _, err := os.Lstat(state.edit.path); !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("cannot restore %s over a changed path; original saved at %s", state.edit.path, state.backup)
		}
	}
	if state.saved {
		if err := os.Rename(state.backup, state.edit.path); err != nil {
			return fmt.Errorf("restore %s from %s: %w", state.edit.path, state.backup, err)
		}
		state.saved = false
	}
	return nil
}

func (state *packageFileEdit) cleanup() {
	if state.temporary != "" {
		_ = os.Remove(state.temporary)
	}
	if state.backup != "" && !state.saved {
		_ = os.Remove(state.backup)
	}
}

// Nil data and info mean an absent path. Reject links at every existing path
// component, including for a baseline that will be created below that path.
func readPackageEditFile(name string) ([]byte, fs.FileInfo, error) {
	info, err := packageEditPathInfo(name)
	if err != nil || info == nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s must be a regular upgrade file", name)
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, nil, errors.Join(fmt.Errorf("%s changed while reading upgrade input", name), err)
	}
	raw, err := io.ReadAll(file)
	return raw, info, err
}

func packageEditPathInfo(name string) (fs.FileInfo, error) {
	full, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	current := filepath.VolumeName(full) + string(filepath.Separator)
	parts := strings.Split(strings.TrimPrefix(full, current), string(filepath.Separator))
	var info fs.FileInfo
	for i, part := range parts {
		current = filepath.Join(current, part)
		info, err = os.Lstat(current)
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 || i < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("%s must be an upgrade path without symlinks or non-directory parents", current)
		}
	}
	return info, nil
}

func makePackageEditParents(dir string, created *[]string) error {
	var missing []string
	for at := dir; ; at = filepath.Dir(at) {
		info, err := packageEditPathInfo(at)
		if err != nil {
			return err
		}
		if info != nil {
			if !info.IsDir() {
				return fmt.Errorf("%s must be an upgrade directory", at)
			}
			break
		}
		missing = append(missing, at)
	}
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0755); err != nil {
			return err
		}
		*created = append(*created, missing[i])
	}
	return nil
}

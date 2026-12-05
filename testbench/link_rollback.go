package testbench

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Links point outside the bench intentionally. Restore the directory entry,
// never its target or the contents of the linked checkout.
type benchLinks struct {
	changed []struct {
		path, previous string
		installed      fs.FileInfo
	}
	createdDirs []string
}

func (j *benchLinks) install(app string, p localPackage) error {
	modules := filepath.Join(app, "modules")
	group := filepath.Join(modules, p.localGroup)
	for _, dir := range []string{modules, group} {
		info, err := os.Lstat(dir)
		if os.IsNotExist(err) {
			if !slices.Contains(j.createdDirs, dir) {
				j.createdDirs = append(j.createdDirs, dir)
			}
			continue
		}
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("%s must be a plain directory", dir)
		}
	}
	dest := filepath.Join(group, p.Key)
	old, err := os.Readlink(dest)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("existing module path %s must be a directory link: %w", dest, err)
	}
	oldInfo, _ := os.Lstat(dest)
	if err := linkPackage(app, p); err != nil {
		return err
	}
	now, err := os.Lstat(dest)
	if err != nil {
		return err
	}
	if oldInfo != nil && os.SameFile(oldInfo, now) {
		return nil
	}
	j.changed = append(j.changed, struct {
		path, previous string
		installed      fs.FileInfo
	}{dest, old, now})
	return nil
}
func (j *benchLinks) restore() error {
	var errs []error
	for _, l := range slices.Backward(j.changed) {
		info, err := os.Lstat(l.path)
		if err == nil && !os.SameFile(l.installed, info) {
			err = fmt.Errorf("bench link changed independently: %s", l.path)
		}
		if err == nil {
			err = os.Remove(l.path)
		}
		if err == nil && l.previous != "" {
			err = linkDirectory(l.previous, l.path)
		}
		errs = append(errs, err)
	}
	for _, dir := range slices.Backward(j.createdDirs) {
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err == nil && len(entries) == 0 {
			err = os.Remove(dir)
		}
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

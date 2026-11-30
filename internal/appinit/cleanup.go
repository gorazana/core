package appinit

import (
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Keeping the lock next to the bench allows removal and recovery while an
// OS-held lock is active. A terminated process releases the lock automatically.
func lockBench(app string) (func() error, error) {
	lock := flock.New(filepath.Join(filepath.Dir(app), "."+filepath.Base(app)+".gorazana.lock"))
	ok, err := lock.TryLock()
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("test bench %s is in use by another init or reset", app)
	}
	return lock.Unlock, nil
}

func verifyBench(app string) error {
	dir, err := os.Lstat(app)
	if err != nil {
		return err
	}
	if !dir.IsDir() {
		return fmt.Errorf("refusing to reset %s: expected a testbench directory", app)
	}
	marker := filepath.Join(app, TestbenchMarker)
	info, err := os.Lstat(marker)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("refusing to reset %s: missing testbench ownership marker", app)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		return err
	}
	if string(data) != TestbenchMarkerValue {
		return fmt.Errorf("unrecognized testbench marker in %s", app)
	}
	return nil
}

func outsideBench(app string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	physical, err := filepath.EvalSymlinks(app)
	if err != nil {
		return err
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	if !strings.EqualFold(filepath.VolumeName(physical), filepath.VolumeName(cwd)) {
		return nil
	}
	rel, err := filepath.Rel(physical, cwd)
	if err != nil {
		return err
	}
	if rel == "." || filepath.IsLocal(rel) {
		return fmt.Errorf("run reset from outside %s", app)
	}
	return nil
}

// ResetTestbench removes only a marked, real directory outside the caller's cwd.
func ResetTestbench(app string) error {
	abs, err := filepath.Abs(app)
	if err != nil {
		return err
	}
	if err := verifyBench(abs); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	unlock, err := lockBench(abs)
	if err != nil {
		return err
	}
	defer unlock()
	return resetBench(abs)
}
func resetBench(app string) error {
	if err := verifyBench(app); err != nil {
		return err
	}
	if err := outsideBench(app); err != nil {
		return err
	}
	identity, err := os.Lstat(app)
	if err != nil {
		return err
	}
	if err := removeOwned(app); err != nil {
		// RemoveAll may have cleared the marker before finding a locked file.
		// Restore recoverability only for the same verified directory.
		current, statErr := os.Lstat(app)
		if statErr == nil && os.SameFile(identity, current) {
			file, markerErr := os.OpenFile(filepath.Join(app, TestbenchMarker), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
			if markerErr == nil {
				_, writeErr := file.WriteString(TestbenchMarkerValue)
				return errors.Join(err, writeErr, file.Close())
			}
			if !os.IsExist(markerErr) {
				return errors.Join(err, markerErr)
			}
		}
		return err
	}
	return nil
}

func removeOwned(path string) error {
	return removeWithRetry(path, os.RemoveAll, makeWritable, time.Sleep)
}
func removeWithRetry(path string, remove, repair func(string) error, sleep func(time.Duration)) error {
	var failure error
	for i := 0; i < 5; i++ {
		if i > 0 {
			sleep((25 * time.Millisecond) << (i - 1))
		}
		if failure = remove(path); failure == nil {
			return nil
		}
		if err := repair(path); err != nil && !os.IsNotExist(err) {
			failure = errors.Join(failure, err)
		}
	}
	return fmt.Errorf("remove owned directory %s: %w", path, failure)
}

// WalkDir skips links (including Windows junctions). Root also confines
// chmod if a concurrently replaced path component points outside the tree.
func makeWritable(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return nil
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil
		}
		need := fs.FileMode(0200)
		if info.IsDir() {
			need = 0700
		}
		if info.Mode().Perm()&need == need {
			return nil
		}
		return root.Chmod(filepath.FromSlash(name), info.Mode().Perm()|need)
	})
}

const benchReady = ".gorazana-testbench-ready"

func readyBench(root string) bool {
	ready := filepath.Join(root, benchReady)
	if info, err := os.Lstat(ready); err == nil && info.Mode().IsRegular() {
		data, err := os.ReadFile(ready)
		return err == nil && string(data) == TestbenchMarkerValue
	}
	// Completed benches from versions without a completion marker have both
	// the composition and the compiled Vite manifest from their last init.
	for _, name := range []string{"go.mod", ".env", "bootstrap/modules.go", "public/build/.vite/manifest.json"} {
		if info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name))); err != nil || !info.Mode().IsRegular() {
			return false
		}
	}
	return true
}

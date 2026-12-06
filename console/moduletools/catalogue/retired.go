package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// CheckRetiredSource compares bootstrap/retired.go with the lock without
// executing it. A missing file is a problem only when the lock retains data:
// a product created before the registry existed has nothing to register.
func CheckRetiredSource(root string, lock Lock) error {
	want, err := RenderRetired(lock)
	if err != nil {
		return err
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(RetiredSourcePath)))
	if errors.Is(err, os.ErrNotExist) {
		if len(lock.Retired)+len(lock.Purged) == 0 {
			return nil
		}
		return fmt.Errorf("%s is missing although modules.lock.json records %d retained or purged module(s)", RetiredSourcePath, len(lock.Retired)+len(lock.Purged))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", RetiredSourcePath, err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s differs from the retired and purged entries of modules.lock.json; regenerate it", RetiredSourcePath)
	}
	return nil
}

// RemoveRetired deletes one retired record from modules.lock.json, records
// its tenant tables under "purged" (purgedAt is the YYYY-MM-DD date) and
// regenerates bootstrap/retired.go, after module:purge removed the data the
// record described. It takes the generator lock, refuses symlinks, writes
// each file through a rename and restores the lock file if the registry file
// cannot be written. changed is false when the record was already gone.
func RemoveRetired(root, key, purgedAt string) (changed bool, err error) {
	lockFile := filepath.Join(root, "modules.lock.json")
	registryFile := filepath.Join(root, filepath.FromSlash(RetiredSourcePath))
	for _, name := range []string{"modules", "bootstrap", "modules.lock.json"} {
		info, err := os.Lstat(filepath.Join(root, name))
		if err != nil {
			return false, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("refusing symlink at %s", name)
		}
	}
	if info, err := os.Lstat(registryFile); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return false, fmt.Errorf("refusing symlink at %s", RetiredSourcePath)
	}
	if err := pendingJournalError(root); err != nil {
		return false, err
	}
	guard := filepath.Join(root, "modules", ".starter-generator.lock")
	held, err := os.OpenFile(guard, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false, LockUnavailable(err)
	}
	_ = held.Close()
	defer os.Remove(guard)

	previous, err := os.ReadFile(lockFile)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(lockFile)
	if err != nil {
		return false, err
	}
	lock, err := DecodeLock(bytes.NewReader(previous))
	if err != nil {
		return false, fmt.Errorf("modules.lock.json: %w", err)
	}
	if _, recorded := lock.Retired[key]; !recorded {
		// The record may already be gone while the registry file is stale.
		source, err := RenderRetired(lock)
		if err != nil {
			return false, err
		}
		return false, writeFileAtomic(registryFile, source, 0o644)
	}
	if tables := lock.Retired[key].Tables.Tenant; len(tables) > 0 {
		if lock.Purged == nil {
			lock.Purged = map[string]PurgedModule{}
		}
		// A key purged before keeps its earlier tables: backups of that
		// generation list them too.
		merged := slices.Clone(lock.Purged[key].Tables)
		for _, table := range tables {
			if !slices.Contains(merged, table) {
				merged = append(merged, table)
			}
		}
		lock.Purged[key] = PurgedModule{PurgedAt: purgedAt, Tables: merged}
	}
	delete(lock.Retired, key)
	source, err := RenderRetired(lock)
	if err != nil {
		return false, err
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		return false, err
	}
	if err := writeFileAtomic(lockFile, append(encoded, '\n'), info.Mode().Perm()); err != nil {
		return false, err
	}
	if err := writeFileAtomic(registryFile, source, 0o644); err != nil {
		return false, errors.Join(err, writeFileAtomic(lockFile, previous, info.Mode().Perm()))
	}
	if err := RefreshModulesDoc(root); err != nil {
		return true, fmt.Errorf("modules.lock.json and %s were updated, but %s was not (run module:docs --apply): %w", RetiredSourcePath, ModulesDocPath, err)
	}
	return true, nil
}

func writeFileAtomic(filename string, data []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(filepath.Dir(filename), ".module-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(mode); err != nil {
		return errors.Join(err, file.Close())
	}
	if _, err := file.Write(data); err != nil {
		return errors.Join(err, file.Close())
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filename)
}

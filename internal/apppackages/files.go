package apppackages

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type filesEntry struct {
	name string
	mode fs.FileMode
}

// filesPathInfo rejects links in every existing component, including the leaf.
// A missing component means the complete path is absent.
func filesPathInfo(name string) (fs.FileInfo, error) {
	full, err := filepath.Abs(name)
	if err != nil {
		return nil, err
	}
	current := filepath.VolumeName(full) + string(filepath.Separator)
	parts := strings.Split(strings.TrimPrefix(full, current), string(filepath.Separator))
	info, err := os.Lstat(current)
	if err != nil {
		return nil, err
	}
	for i, part := range parts {
		if part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, err = os.Lstat(current)
		if os.IsNotExist(err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink: %s", current)
		}
		if i < len(parts)-1 && !info.IsDir() {
			return nil, fmt.Errorf("path component is not a directory: %s", current)
		}
	}
	return info, nil
}

func filesInside(parent, child string) bool {
	relative, err := filepath.Rel(parent, child)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func filesEntries(root string, skipJunk bool) ([]filesEntry, error) {
	info, err := filesPathInfo(root)
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, fmt.Errorf("source does not exist: %s", root)
	}
	var entries []filesEntry
	err = filepath.WalkDir(root, func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.IsDir() && !info.Mode().IsRegular() {
			return fmt.Errorf("refusing symlink or nonregular file: %s", name)
		}
		relative, err := filepath.Rel(root, name)
		if err != nil {
			return err
		}
		if relative != "." && skipJunk {
			switch entry.Name() {
			case ".git", "node_modules", ".testbench", ".gorazana", "vendor":
				if entry.IsDir() {
					return filepath.SkipDir
				}
				if entry.Name() == ".git" {
					return nil
				}
			}
		}
		entries = append(entries, filesEntry{name: relative, mode: info.Mode()})
		return nil
	})
	return entries, err
}

func filesOpenRegular(name string) (*os.File, error) {
	before, err := filesPathInfo(name)
	if err != nil {
		return nil, err
	}
	if before == nil || !before.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular file: %s", name)
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	after, err := file.Stat()
	if err != nil || !after.Mode().IsRegular() || !os.SameFile(before, after) {
		_ = file.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("source changed while reading: %s", name)
	}
	return file, nil
}

// hashTree includes every regular file, including generated and hidden files.
// Paths in the returned ownership map always use forward slashes.
func hashTree(root string) (map[string]string, error) {
	entries, err := filesEntries(root, false)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 || !entries[0].mode.IsDir() {
		return nil, fmt.Errorf("expected a directory: %s", root)
	}
	hashes := map[string]string{}
	for _, entry := range entries {
		if entry.mode.IsDir() {
			continue
		}
		file, err := filesOpenRegular(filepath.Join(root, entry.name))
		if err != nil {
			return nil, err
		}
		sum := sha256.New()
		_, readErr := io.Copy(sum, file)
		closeErr := file.Close()
		if err := errors.Join(readErr, closeErr); err != nil {
			return nil, err
		}
		hashes[filepath.ToSlash(entry.name)] = fmt.Sprintf("sha256:%x", sum.Sum(nil))
	}
	return hashes, nil
}

// filesMakeParents creates only missing directories and reports which it made.
func filesMakeParents(directory string) ([]string, error) {
	var missing []string
	for at := directory; ; at = filepath.Dir(at) {
		info, err := filesPathInfo(at)
		if err != nil {
			return nil, err
		}
		if info != nil {
			if !info.IsDir() {
				return nil, fmt.Errorf("expected a directory: %s", at)
			}
			break
		}
		missing = append(missing, at)
	}
	var created []string
	for i := len(missing) - 1; i >= 0; i-- {
		if err := os.Mkdir(missing[i], 0o755); err != nil {
			return created, err
		}
		created = append(created, missing[i])
		if err := os.Chmod(missing[i], 0o755); err != nil {
			return created, err
		}
	}
	return created, nil
}

func filesCopyRegular(source, dest string, mode fs.FileMode) error {
	input, err := filesOpenRegular(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode.Perm()|0o600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	closeErr := output.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return err
	}
	return os.Chmod(dest, mode.Perm()|0o600)
}

// Copies are writable while they are assembled; original modes are kept in
// snapshot metadata and reapplied only after an entire rollback copy succeeds.
func filesCopyEntries(source, dest string, entries []filesEntry) error {
	for _, entry := range entries {
		target := filepath.Join(dest, entry.name)
		info, err := filesPathInfo(filepath.Dir(target))
		if err != nil {
			return err
		}
		if info == nil || !info.IsDir() {
			return fmt.Errorf("copy parent does not exist: %s", filepath.Dir(target))
		}
		if entry.mode.IsDir() {
			if err := os.Mkdir(target, entry.mode.Perm()|0o700); err != nil {
				return err
			}
			if err := os.Chmod(target, entry.mode.Perm()|0o700); err != nil {
				return err
			}
		} else if err := filesCopyRegular(filepath.Join(source, entry.name), target, entry.mode); err != nil {
			return err
		}
	}
	return nil
}

// copyTree publishes a writable snapshot into an absent destination. Repository
// metadata, dependency caches and local testbench state are not published.
// Callers watch the destination before copying so an I/O failure can roll back
// a partial copy and any newly created parent directories.
func copyTree(source, dest string) error {
	source, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	dest, err = filepath.Abs(dest)
	if err != nil {
		return err
	}
	if filesInside(source, dest) || filesInside(dest, source) {
		return fmt.Errorf("source and publication paths overlap")
	}
	entries, err := filesEntries(source, true)
	if err != nil {
		return err
	}
	if len(entries) == 0 || !entries[0].mode.IsDir() {
		return fmt.Errorf("expected a source directory: %s", source)
	}
	info, err := filesPathInfo(dest)
	if err != nil {
		return err
	}
	if info != nil {
		return fmt.Errorf("publication destination already exists: %s", dest)
	}
	if _, err := filesMakeParents(filepath.Dir(dest)); err != nil {
		return err
	}
	return filesCopyEntries(source, dest, entries)
}

type filesSnapshot struct {
	relative      string
	backup        string
	existed       bool
	entries       []filesEntry
	absentParents []string
}

// transaction snapshots explicitly watched source paths. It deliberately has
// no database rollback: callers finish source verification before migrations.
type transaction struct {
	root, backup                       string
	rootInfo                           fs.FileInfo
	snapshots                          []filesSnapshot
	closed, rolledBack, rollbackFailed bool
}

func newTransaction(root string) (*transaction, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	info, err := filesPathInfo(root)
	if err != nil {
		return nil, err
	}
	if info == nil || !info.IsDir() {
		return nil, fmt.Errorf("expected an application directory: %s", root)
	}
	candidates := []string{os.TempDir(), filepath.Dir(root)}
	if cache, err := os.UserCacheDir(); err == nil {
		candidates = append(candidates, cache)
	}
	var failures []error
	for _, candidate := range candidates {
		base, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		base, err = filepath.Abs(base)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if filesInside(root, base) {
			continue
		}
		backup, err := os.MkdirTemp(base, "gorazana-app-transaction-")
		if err != nil {
			failures = append(failures, err)
			continue
		}
		return &transaction{root: root, backup: backup, rootInfo: info}, nil
	}
	return nil, fmt.Errorf("create private backup outside application: %w", errors.Join(append(failures, errors.New("no usable temporary directory"))...))
}

func (tx *transaction) checkRoot() error {
	info, err := filesPathInfo(tx.root)
	if err != nil {
		return err
	}
	if info == nil || !info.IsDir() || !os.SameFile(info, tx.rootInfo) {
		return fmt.Errorf("application directory changed during transaction: %s", tx.root)
	}
	return nil
}

// Watch is read-only in the application. Exact repeats are no-ops; parent/child
// overlaps are refused so every rollback boundary has one clear owner.
func (tx *transaction) Watch(relative string) error {
	if tx.closed || tx.rolledBack {
		return fmt.Errorf("transaction is no longer open")
	}
	if !filepath.IsLocal(relative) {
		return fmt.Errorf("watch path must stay inside the application: %q", relative)
	}
	relative = filepath.Clean(relative)
	if relative == "." {
		return fmt.Errorf("watch individual application paths, not the application root")
	}
	if err := tx.checkRoot(); err != nil {
		return err
	}
	for _, previous := range tx.snapshots {
		if relative == previous.relative {
			return nil
		}
		if filesInside(relative, previous.relative) || filesInside(previous.relative, relative) {
			return fmt.Errorf("overlapping watched paths: %s and %s", previous.relative, relative)
		}
	}
	full := filepath.Join(tx.root, relative)
	info, err := filesPathInfo(full)
	if err != nil {
		return err
	}
	snapshot := filesSnapshot{relative: relative, backup: filepath.Join(tx.backup, fmt.Sprint(len(tx.snapshots))), existed: info != nil}
	for parent := filepath.Dir(relative); parent != "."; parent = filepath.Dir(parent) {
		info, err := filesPathInfo(filepath.Join(tx.root, parent))
		if err != nil {
			return err
		}
		if info != nil {
			break
		}
		snapshot.absentParents = append(snapshot.absentParents, parent)
	}
	if snapshot.existed {
		snapshot.entries, err = filesEntries(full, false)
		if err != nil {
			return err
		}
		if err := filesCopyEntries(full, snapshot.backup, snapshot.entries); err != nil {
			_ = filesRemoveTree(snapshot.backup)
			return err
		}
	}
	if err := tx.persistRecovery(snapshot); err != nil {
		_ = filesRemoveTree(snapshot.backup)
		return fmt.Errorf("persist recovery metadata for %s: %w", relative, err)
	}
	tx.snapshots = append(tx.snapshots, snapshot)
	return nil
}

// The process can exit after a failed rollback. Keep the original paths and
// modes beside the numbered backups so recovery does not depend on Go memory.
// A snapshot is recorded before Watch returns and the caller can mutate it.
func (tx *transaction) persistRecovery(next filesSnapshot) error {
	type entry struct {
		Name string `json:"name"`
		Mode uint32 `json:"mode"`
	}
	type snapshot struct {
		Relative      string   `json:"relative"`
		Backup        string   `json:"backup"`
		Existed       bool     `json:"existed"`
		Entries       []entry  `json:"entries"`
		AbsentParents []string `json:"absentParents"`
	}
	manifest := struct {
		Schema    int        `json:"schema"`
		Root      string     `json:"root"`
		Snapshots []snapshot `json:"snapshots"`
	}{Schema: 1, Root: tx.root, Snapshots: []snapshot{}}
	for _, original := range append(append([]filesSnapshot{}, tx.snapshots...), next) {
		item := snapshot{Relative: filepath.ToSlash(original.relative), Backup: filepath.Base(original.backup),
			Existed: original.existed, Entries: []entry{}, AbsentParents: []string{}}
		for _, originalEntry := range original.entries {
			item.Entries = append(item.Entries, entry{Name: filepath.ToSlash(originalEntry.name), Mode: uint32(originalEntry.mode)})
		}
		for _, parent := range original.absentParents {
			item.AbsentParents = append(item.AbsentParents, filepath.ToSlash(parent))
		}
		manifest.Snapshots = append(manifest.Snapshots, item)
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(tx.backup, "manifest-*.json")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	_, writeErr := file.Write(append(raw, '\n'))
	closeErr := file.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	return os.Rename(temporary, filepath.Join(tx.backup, "manifest.json"))
}

// filesRemoveTree never traverses symlinks. Making owned directories writable
// also permits rollback of a partially replaced read-only tree.
func filesRemoveTree(name string) error {
	info, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.IsDir() {
		if err := filepath.WalkDir(name, func(path string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if !entry.IsDir() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			return os.Chmod(path, info.Mode().Perm()|0o700)
		}); err != nil {
			return err
		}
	}
	return os.RemoveAll(name)
}

func (tx *transaction) Rollback() error {
	if tx.closed {
		return fmt.Errorf("transaction is closed")
	}
	if tx.rolledBack {
		return nil
	}
	if err := tx.checkRoot(); err != nil {
		tx.rollbackFailed = true
		return err
	}
	var failures []error
	for i := len(tx.snapshots) - 1; i >= 0; i-- {
		snapshot := tx.snapshots[i]
		target := filepath.Join(tx.root, snapshot.relative)
		err := func() error {
			// A newly created leaf link can be safely unlinked, but never
			// follow a redirected ancestor while restoring or removing data.
			if _, err := filesPathInfo(filepath.Dir(target)); err != nil {
				return err
			}
			if err := filesRemoveTree(target); err != nil {
				return err
			}
			if !snapshot.existed {
				return nil
			}
			if _, err := filesMakeParents(filepath.Dir(target)); err != nil {
				return err
			}
			if err := filesCopyEntries(snapshot.backup, target, snapshot.entries); err != nil {
				return err
			}
			for j := len(snapshot.entries) - 1; j >= 0; j-- {
				entry := snapshot.entries[j]
				mode := entry.mode & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky)
				if err := os.Chmod(filepath.Join(target, entry.name), mode); err != nil {
					return err
				}
			}
			return nil
		}()
		if err != nil {
			failures = append(failures, fmt.Errorf("restore %s: %w", snapshot.relative, err))
		}
	}
	if len(failures) == 0 {
		parents := map[string]bool{}
		for _, snapshot := range tx.snapshots {
			for _, parent := range snapshot.absentParents {
				parents[parent] = true
			}
		}
		var ordered []string
		for parent := range parents {
			ordered = append(ordered, parent)
		}
		sort.Slice(ordered, func(i, j int) bool { return len(ordered[i]) > len(ordered[j]) })
		for _, parent := range ordered {
			full := filepath.Join(tx.root, parent)
			info, err := filesPathInfo(full)
			if err == nil && info != nil {
				if !info.IsDir() {
					err = fmt.Errorf("created parent is no longer a directory: %s", parent)
				} else {
					err = os.Remove(full)
				}
			}
			if err != nil && !os.IsNotExist(err) && !filesDirectoryNotEmpty(err) {
				failures = append(failures, err)
			}
		}
	}
	err := errors.Join(failures...)
	tx.rollbackFailed = err != nil
	tx.rolledBack = err == nil
	return err
}

// Close discards a completed source snapshot. A failed rollback retains its
// backup for recovery and returns its location instead of silently deleting it.
func (tx *transaction) Close() error {
	if tx.closed {
		return nil
	}
	if tx.rollbackFailed {
		return fmt.Errorf("rollback incomplete; source backup retained at %s", tx.backup)
	}
	if err := filesRemoveTree(tx.backup); err != nil {
		return err
	}
	tx.closed = true
	return nil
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

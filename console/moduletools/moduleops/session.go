// Package moduleops implements the catalogue commands that change a product's
// source: module:add, module:remove and module:move (catalogue plan section 5).
// Each prints a plan and changes nothing unless Apply is set. Applying takes
// the generator lock, refuses symlinks, stages module folders under
// modules/.module-stage-* and moves them with one rename, and rolls back every
// file and folder it touched when a later step or the verification fails.
// Database changes are delegated: module:purge deletes data, tenant:migrate
// creates tables. The Artisan commands in core/console supply the ports.
package moduleops

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/console/moduletools/catalogue"
)

// ownedFiles are the product files the commands may rewrite. All of them are
// restored together on failure.
var ownedFiles = []string{
	"bootstrap/modules.go", "bootstrap/retired.go", "bootstrap/package_paths.generated.go", "tsconfig.json", "tygo.yaml",
	".env.example", "modules.lock.json", loadtestImports, glyphStyles, coreRoutes, catalogue.ModulesDocPath,
	catalogue.ProductLabelsPath,
}

// coreRoutes is written by npm run routes: core's own named routes depend on
// the installed modules (core serves /search only without the Search module).
const coreRoutes = "core/resources/js/routes.generated.ts"

// loadtestImports is written by modules:sync (scripts/module-discovery.mjs)
// while the starter's load-test tool is present; a product created by
// starter:init has no such file.
var loadtestImports = path.Join("tools", "loadtest", "catalogue", "modules.generated.go")

// glyphStyles is written by npm run glyphs from the core and module artwork.
const glyphStyles = "core/resources/styles/glyphs.generated.css"

// optionalFile reports owned files a product may lack.
func optionalFile(name string) bool {
	return name == ".env.example" || name == "bootstrap/retired.go" || name == "bootstrap/package_paths.generated.go" || name == loadtestImports || name == glyphStyles || name == coreRoutes ||
		name == catalogue.ModulesDocPath || name == catalogue.ProductLabelsPath
}

// dropProductLabels removes from the product label file the words of the
// removed modules that are still the profile's (the developer's own words
// are kept), and reports the keys removed.
func (s *session) dropProductLabels(profile catalogue.LockProfile, removed map[string]bool) ([]string, error) {
	if s.backups[catalogue.ProductLabelsPath].absent {
		return nil, nil
	}
	product, err := labels.DecodeProduct(s.read(catalogue.ProductLabelsPath))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", catalogue.ProductLabelsPath, err)
	}
	recorded := profile.Words(removed)
	dropped := []string{}
	for _, key := range slices.Sorted(maps.Keys(product.Labels)) {
		module, _, _ := labels.ParseKey(key)
		if removed[module] && maps.Equal(product.Labels[key], recorded[key]) {
			delete(product.Labels, key)
			dropped = append(dropped, key)
		}
	}
	if len(dropped) == 0 {
		return dropped, nil
	}
	encoded, err := product.Encode()
	if err != nil {
		return nil, err
	}
	return dropped, s.write(catalogue.ProductLabelsPath, encoded)
}

// writeProductLabels adds words to the product label file
// (config/labels.json): keys it does not name yet, never replacing the
// developer's own words. The profile and variant are recorded when the
// file names none. It reports the keys added.
func (s *session) writeProductLabels(profile catalogue.LockProfile, words map[string]map[string]string) ([]string, error) {
	product, err := labels.DecodeProduct(s.read(catalogue.ProductLabelsPath))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", catalogue.ProductLabelsPath, err)
	}
	added := product.Merge(words)
	if product.Profile == "" && len(added) > 0 {
		product.Profile, product.Variant = profile.Key, profile.Variant
	}
	if len(added) == 0 && !s.backups[catalogue.ProductLabelsPath].absent {
		return added, nil
	}
	encoded, err := product.Encode()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", catalogue.ProductLabelsPath, err)
	}
	if err := s.mkdir(filepath.Join(s.root, "config")); err != nil {
		return nil, err
	}
	return added, s.write(catalogue.ProductLabelsPath, encoded)
}

// writeDocs rebuilds docs/modules.md from the lock and manifests now on
// disk; call it after the lock and the module folders are in place.
func (s *session) writeDocs() error {
	doc, err := catalogue.ModulesDoc(s.root)
	if err != nil {
		return fmt.Errorf("%s: %w", catalogue.ModulesDocPath, err)
	}
	if bytes.Equal(doc, s.backups[catalogue.ModulesDocPath].data) && !s.backups[catalogue.ModulesDocPath].absent {
		return nil
	}
	if err := s.mkdir(filepath.Join(s.root, filepath.Dir(filepath.FromSlash(catalogue.ModulesDocPath)))); err != nil {
		return err
	}
	return s.write(catalogue.ModulesDocPath, doc)
}

type fileBackup struct {
	data   []byte
	mode   fs.FileMode
	absent bool
}

type rename struct{ from, to string }

// session holds the generator lock and everything needed to undo the change.
type session struct {
	root    string
	stage   string
	backups map[string]fileBackup
	renames []rename
	created []string // directories this session created, in order
	removed []string // empty directories this session removed, in order
	purged  []string // modules whose data module:purge deleted in this run
	purging string   // the module whose module:purge child is running
	// written lists the hashes of every content this run wrote (or was about
	// to write) to each owned file, so a recovery can tell its own writes
	// from someone else's later edits.
	written map[string][]string
	// recovered says what an earlier interrupted command left and begin undid.
	recovered []string
	// watched holds the file hashes of module folders a command placed and
	// then verified (folder -> file -> hash): an edit saved there in the
	// meantime is kept aside before a rollback swaps the folder out.
	watched map[string]map[string]string
	// kept says where such edits were kept.
	kept []string
	// keepStage protects the original folders and journal after a failed undo.
	keepStage bool
}

// begin refuses symlinks on the paths the commands change, takes the
// generator lock shared with make:module and module:purge, and records every
// owned file so it can be restored.
func begin(root string) (*session, error) {
	for _, name := range append([]string{"modules", "bootstrap"}, ownedFiles...) {
		info, err := os.Lstat(filepath.Join(root, filepath.FromSlash(name)))
		if errors.Is(err, os.ErrNotExist) && optionalFile(name) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink at %s", name)
		}
		if name != "modules" && name != "bootstrap" && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("refusing non-regular file at %s", name)
		}
	}
	// The lock comes first; then an earlier command that was interrupted is
	// rolled back under it.
	guard := filepath.Join(root, "modules", generatorLock)
	if err := acquire(root, false); err != nil {
		return nil, err
	}
	recovered, err := recoverHeld(root, false)
	if err != nil {
		return nil, errors.Join(err, os.Remove(guard))
	}
	s := &session{root: root, backups: map[string]fileBackup{}, recovered: recovered, written: map[string][]string{}}
	for _, name := range ownedFiles {
		backup, err := readBackup(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			_ = os.Remove(guard)
			return nil, err
		}
		s.backups[name] = backup
	}
	stage, err := os.MkdirTemp(filepath.Join(root, "modules"), ".module-stage-")
	if err != nil {
		_ = os.Remove(guard)
		return nil, err
	}
	s.stage = stage
	if err := s.save(); err != nil {
		return nil, s.rollback(err)
	}
	return s, nil
}

func readBackup(filename string) (fileBackup, error) {
	info, err := os.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) {
		return fileBackup{absent: true}, nil
	}
	if err != nil {
		return fileBackup{}, err
	}
	data, err := os.ReadFile(filename)
	return fileBackup{data: data, mode: info.Mode().Perm()}, err
}

// read returns an owned file's content at the start of the session.
func (s *session) read(name string) []byte {
	return slices.Clone(s.backups[name].data)
}

// write replaces an owned file through a rename, keeping its permissions.
func (s *session) write(name string, data []byte) error {
	backup, owned := s.backups[name]
	if !owned {
		return fmt.Errorf("%s is not a file the module commands own", name)
	}
	mode := backup.mode
	if backup.absent {
		mode = 0o644
	}
	// Journal the content first: a crash between the two leaves either the
	// old or the new content, and the journal accepts both.
	s.written[name] = append(s.written[name], contentHash(data))
	if err := s.save(); err != nil {
		return err
	}
	return writeAtomic(filepath.Join(s.root, filepath.FromSlash(name)), data, mode)
}

// move renames a path and remembers it for rollback.
func (s *session) move(from, to string) error {
	// Journal first: a crash right after the rename can then still undo it.
	s.renames = append(s.renames, rename{from, to})
	if err := s.save(); err != nil {
		s.renames = s.renames[:len(s.renames)-1]
		return err
	}
	if err := os.Rename(from, to); err != nil {
		s.renames = s.renames[:len(s.renames)-1]
		return errors.Join(err, s.save())
	}
	return nil
}

// mkdir creates a directory (not its parents) and remembers it.
func (s *session) mkdir(dir string) error {
	if info, err := os.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("refusing %s: not a plain directory", dir)
		}
		return nil
	}
	s.created = append(s.created, dir)
	if err := s.save(); err != nil {
		s.created = s.created[:len(s.created)-1]
		return err
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		s.created = s.created[:len(s.created)-1]
		return errors.Join(err, s.save())
	}
	return nil
}

// removeIfEmpty removes a directory that holds nothing and remembers it.
func (s *session) removeIfEmpty(dir string) (bool, error) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		return false, err
	}
	s.removed = append(s.removed, dir)
	if err := s.save(); err != nil {
		s.removed = s.removed[:len(s.removed)-1]
		return false, err
	}
	if err := os.Remove(dir); err != nil {
		s.removed = s.removed[:len(s.removed)-1]
		return false, errors.Join(err, s.save())
	}
	return true, nil
}

// rollback undoes the session in reverse: folders, then files.
func (s *session) rollback(cause error) error {
	cause = s.undo(cause)
	for _, note := range s.kept {
		cause = errors.Join(cause, errors.New(note))
	}
	return errors.Join(cause, s.close())
}

// track makes another file (outside ownedFiles) part of the session: it is
// written with write and restored on rollback and recovery.
func (s *session) track(name string) error {
	if _, owned := s.backups[name]; owned {
		return nil
	}
	filename := filepath.Join(s.root, filepath.FromSlash(name))
	if info, err := os.Lstat(filename); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("refusing %s: not a regular file", name)
	}
	backup, err := readBackup(filename)
	if err != nil {
		return err
	}
	s.backups[name] = backup
	return s.save()
}

// watch records the current files of a module folder the session placed.
func (s *session) watch(dir string) error {
	hashes, err := folderHashes(dir)
	if err != nil {
		return err
	}
	if s.watched == nil {
		s.watched = map[string]map[string]string{}
	}
	s.watched[dir] = hashes
	return s.save()
}

// folderHashes hashes every regular file below dir (node_modules aside).
func folderHashes(dir string) (map[string]string, error) {
	hashes := map[string]string{}
	err := filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		hashes[relSlash(dir, file)] = contentHash(data)
		return nil
	})
	return hashes, err
}

// keepEdits copies each watched folder that changed since it was watched
// to storage/framework/module-rollback/ before the rollback replaces it.
func (s *session) keepEdits() error {
	for _, dir := range slices.Sorted(maps.Keys(s.watched)) {
		if _, err := os.Lstat(dir); err != nil {
			continue
		}
		now, err := folderHashes(dir)
		if err != nil {
			return err
		}
		if maps.Equal(now, s.watched[dir]) {
			continue
		}
		aside, err := os.MkdirTemp(ensureDir(filepath.Join(s.root, "storage", "framework", "module-rollback")), filepath.Base(dir)+"-")
		if err != nil {
			return err
		}
		if _, err := copyTree(dir, aside, nil); err != nil {
			return err
		}
		s.kept = append(s.kept, fmt.Sprintf("%s changed while the command ran; that copy was kept in %s before the rollback (merge what you need back by hand)",
			relSlash(s.root, dir), relSlash(s.root, aside)))
	}
	return nil
}

func ensureDir(dir string) string {
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

// undo restores folders and owned files without releasing the lock.
func (s *session) undo(original error) (cause error) {
	defer func() {
		// The operation's original failure does not make its rollback
		// incomplete. Keep recovery state only if restoration itself fails.
		s.keepStage = cause != nil
		cause = errors.Join(original, cause)
	}()
	if err := s.keepEdits(); err != nil {
		// Never swap a folder out when its edits cannot be kept.
		return errors.Join(cause, fmt.Errorf("rollback stopped: could not keep the edits made to a module folder during the command: %w", err))
	}
	for i := len(s.removed) - 1; i >= 0; i-- {
		if err := os.Mkdir(s.removed[i], 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			cause = errors.Join(cause, err)
		}
	}
	for i := len(s.renames) - 1; i >= 0; i-- {
		item := s.renames[i]
		if _, err := os.Lstat(item.to); errors.Is(err, os.ErrNotExist) {
			continue // journaled, but the process stopped before renaming
		}
		if _, err := os.Lstat(item.from); err == nil {
			// Something took the original place: keep it and report.
			cause = errors.Join(cause, fmt.Errorf("rollback: %s exists again; the moved folder stays at %s", item.from, item.to))
			continue
		}
		if err := os.Rename(item.to, item.from); err != nil {
			cause = errors.Join(cause, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(s.backups)) {
		backup := s.backups[name]
		filename := filepath.Join(s.root, filepath.FromSlash(name))
		if backup.absent {
			if err := os.Remove(filename); err != nil && !errors.Is(err, os.ErrNotExist) {
				cause = errors.Join(cause, err)
			}
			continue
		}
		current, err := os.ReadFile(filename)
		if err == nil && bytes.Equal(current, backup.data) {
			continue
		}
		if err := writeAtomic(filename, backup.data, backup.mode); err != nil {
			cause = errors.Join(cause, err)
		}
	}
	// Created folders go last: an owned file (docs/modules.md) may have been
	// written into one.
	for i := len(s.created) - 1; i >= 0; i-- {
		if err := os.Remove(s.created[i]); err != nil && !errors.Is(err, os.ErrNotExist) {
			cause = errors.Join(cause, fmt.Errorf("rollback: %s was not removed: %w", s.created[i], err))
		}
	}
	return cause
}

// close releases the lock, removing the stage only when its contents are no
// longer needed to finish an incomplete rollback.
func (s *session) close() error {
	var err error
	if !s.keepStage {
		err = os.RemoveAll(s.stage)
	}
	return errors.Join(err, os.Remove(filepath.Join(s.root, "modules", generatorLock)))
}

func writeAtomic(filename string, data []byte, mode fs.FileMode) error {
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

// beforeLock runs between planning and taking the generator lock; tests
// use it to change the product in that window.
var beforeLock = func() {}

// unchanged refuses when modules.lock.json, read under the generator lock,
// differs from the lock the plan was made from.
func (s *session) unchanged(planned catalogue.Lock) error {
	current, err := catalogue.DecodeLock(bytes.NewReader(s.read("modules.lock.json")))
	if err != nil {
		return fmt.Errorf("modules.lock.json: %w", err)
	}
	if !reflect.DeepEqual(current, planned) {
		return errors.New("modules.lock.json changed while this command was planning (another module command ran); nothing was changed: run it again")
	}
	return nil
}

// ErrInterrupted reports a command stopped by its context (Ctrl-C or
// SIGTERM): what it changed was rolled back.
var ErrInterrupted = errors.New("interrupted")

// guarded runs a slow step, refusing to start or to report success once the
// context is cancelled, so the caller rolls back instead of continuing.
func guarded(ctx context.Context, step func() error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w before the next step: %w", ErrInterrupted, err)
	}
	err := step()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return errors.Join(fmt.Errorf("%w: %w", ErrInterrupted, ctxErr), err)
	}
	return err
}

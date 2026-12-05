// Package scaffold implements the application's controlled module generator.
package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module/manifest"
	"golang.org/x/mod/modfile"
	gomodule "golang.org/x/mod/module"
)

// composition adds the generated descriptor at the end of the explicit list.
// The registry validates its declared capability requirements.
func composition(source []byte, importPath, name string) ([]byte, error) {
	return AddComposition(source, importPath, name)
}

// Sync runs only the repository's approved configuration generation command.
func Sync(ctx context.Context, root string) error {
	cmd := exec.CommandContext(ctx, "npm", "run", "modules:sync")
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("modules:sync: %w: %s", err, out)
	}
	return nil
}

// Generate never overwrites a module. It writes modules/<name>, or
// modules/<group>/<name> when group is set, including its declared manifest,
// then verifies its live descriptor and records local provenance. Failure rolls
// back the files it owns, including a group directory it created. The caller
// supplies bootstrap.PublicationDirectories() as the existing module inventory.
func Generate(ctx context.Context, root string, publicationDirectories map[string]string, name, group string, sync func(context.Context, string) error) error {
	return generate(ctx, root, publicationDirectories, name, group, sync, describeModule)
}

func generate(ctx context.Context, root string, publicationDirectories map[string]string, name, group string, sync func(context.Context, string) error, describe func(context.Context, string, string) ([]byte, error)) error {
	if err := validate(name); err != nil {
		return err
	}
	if err := validateGroup(group); err != nil {
		return err
	}
	if sync == nil {
		return errors.New("configuration sync is required")
	}
	if describe == nil {
		return errors.New("live module description is required")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	groupDir := ""
	destination := filepath.Join(root, "modules", name)
	if group != "" {
		groupDir = filepath.Join(root, "modules", group)
		destination = filepath.Join(groupDir, name)
	}
	if _, err := os.Lstat(destination); err == nil {
		return errors.New("module already exists")
	} else if !os.IsNotExist(err) {
		return err
	}
	for _, p := range []string{"modules", "bootstrap", "bootstrap/modules.go", "tsconfig.json", "tygo.yaml", "modules.lock.json"} {
		info, err := os.Lstat(filepath.Join(root, p))
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink at %s", p)
		}
	}
	if journals, _ := catalogue.PendingJournals(root); len(journals) > 0 {
		return errors.New("an interrupted module command is not rolled back yet: run go run ./tools/modules module:recover first")
	}
	lockPath := filepath.Join(root, "modules", ".starter-generator.lock")
	lock, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return catalogue.LockUnavailable(err)
	}
	if err := lock.Close(); err != nil {
		_ = os.Remove(lockPath)
		return err
	}
	defer os.Remove(lockPath)
	if _, err := os.Lstat(destination); err == nil {
		return errors.New("module appeared during generation")
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := placement(root, publicationDirectories, name, group); err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(root, "modules", name)); err == nil {
		return fmt.Errorf("modules/%s already exists", name)
	} else if !os.IsNotExist(err) {
		return err
	}
	createdGroup := false
	if groupDir != "" {
		info, err := os.Lstat(groupDir)
		switch {
		case err == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()):
			return fmt.Errorf("refusing group path modules/%s: not a plain directory", group)
		case err == nil:
		case os.IsNotExist(err):
			createdGroup = true
		default:
			return err
		}
	}
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	parsed, err := modfile.Parse("go.mod", mod, nil)
	if err != nil {
		return fmt.Errorf("read application go.mod: %w", err)
	}
	if parsed.Module == nil {
		return errors.New("application go.mod has no module declaration")
	}
	modulePath := parsed.Module.Mod.Path
	if err := gomodule.CheckPath(modulePath); err != nil {
		return fmt.Errorf("application module path: %w", err)
	}
	files, err := Render(name, group, modulePath)
	if err != nil {
		return err
	}
	backups := map[string]fileSnapshot{}
	for _, path := range []string{"bootstrap/modules.go", "tsconfig.json", "tygo.yaml", "modules.lock.json"} {
		backup, err := snapshotFile(filepath.Join(root, path))
		if err != nil {
			return err
		}
		backups[path] = backup
	}
	const packagePaths = "bootstrap/package_paths.generated.go"
	backup, err := snapshotOptionalFile(filepath.Join(root, packagePaths))
	if err != nil {
		return err
	}
	backups[packagePaths] = backup
	declaredBytes := files["module.json"]
	declared, err := manifest.Decode(bytes.NewReader(declaredBytes))
	if err != nil {
		return fmt.Errorf("generated manifest: %w", err)
	}
	expectedPackage := packagePath(modulePath, group, name)
	if declared.Key != name || declared.Package != expectedPackage {
		return fmt.Errorf("generated manifest identity differs from its application destination")
	}
	provenance, err := catalogue.DecodeLock(bytes.NewReader(backups["modules.lock.json"].data))
	if err != nil {
		return fmt.Errorf("modules.lock.json: %w", err)
	}
	if provenance.ModulePath != modulePath {
		return fmt.Errorf("modules.lock.json modulePath %q differs from go.mod module %q", provenance.ModulePath, modulePath)
	}
	if _, exists := provenance.Modules[name]; exists {
		return fmt.Errorf("module %q is already installed in modules.lock.json", name)
	}
	if _, retired := provenance.Retired[name]; retired {
		return fmt.Errorf("module %q is retired in modules.lock.json", name)
	}
	// A purged key's tables are remembered so old backups stay restorable;
	// the application refuses to boot while a module registers one of them.
	if _, purged := provenance.Purged[name]; purged {
		return fmt.Errorf("module %q was purged: modules.lock.json still records its tables under \"purged\". Choose another key, or remove that entry and regenerate bootstrap/retired.go first (backups taken before the purge that list those tables are then refused by restore)", name)
	}
	for _, key := range slices.Sorted(maps.Keys(provenance.Purged)) {
		if slices.Contains(provenance.Purged[key].Tables, name+"_items") {
			return fmt.Errorf("table %q is recorded as purged for module %q in modules.lock.json: choose another key, or remove that entry and regenerate bootstrap/retired.go first", name+"_items", key)
		}
	}
	provenance.Modules[name] = catalogue.LockedModule{Origin: "local", Group: group}
	if err := provenance.Validate(); err != nil {
		return fmt.Errorf("new module conflicts with modules.lock.json: %w", err)
	}
	registered, err := composition(backups["bootstrap/modules.go"].data, packagePath(modulePath, group, name), name)
	if err != nil {
		return err
	}
	staging, err := os.MkdirTemp(filepath.Join(root, "modules"), ".module-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	names := make([]string, 0, len(files))
	for path := range files {
		names = append(names, path)
	}
	sort.Strings(names)
	for _, path := range names {
		target := filepath.Join(staging, path)
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}
		if err := os.WriteFile(target, files[path], 0644); err != nil {
			return err
		}
	}
	removeGroup := func() error {
		if createdGroup {
			return os.Remove(groupDir)
		}
		return nil
	}
	if createdGroup {
		if err := os.Mkdir(groupDir, 0755); err != nil {
			return err
		}
	}
	if err := os.Rename(staging, destination); err != nil {
		return errors.Join(err, removeGroup())
	}
	rollback := func(cause error) error {
		if err := os.RemoveAll(destination); err != nil {
			cause = errors.Join(cause, err)
		}
		if err := removeGroup(); err != nil {
			cause = errors.Join(cause, err)
		}
		for path, backup := range backups {
			var err error
			if backup.exists {
				err = replaceFile(filepath.Join(root, path), backup.data, backup.mode)
			} else {
				err = os.Remove(filepath.Join(root, path))
				if errors.Is(err, os.ErrNotExist) {
					err = nil
				}
			}
			if err != nil {
				cause = errors.Join(cause, err)
			}
		}
		return cause
	}
	if err := replaceFile(filepath.Join(root, "bootstrap/modules.go"), registered, backups["bootstrap/modules.go"].mode); err != nil {
		return rollback(err)
	}
	if err := sync(ctx, root); err != nil {
		return rollback(err)
	}
	manifestPath := filepath.Join(destination, "module.json")
	unchangedManifest := func() error {
		snapshot, err := snapshotFile(manifestPath)
		if err != nil {
			return err
		}
		if !bytes.Equal(snapshot.data, declaredBytes) {
			return errors.New("generated manifest changed after rendering")
		}
		return nil
	}
	if err := unchangedManifest(); err != nil {
		return rollback(err)
	}
	// Sync output is compiled by the child. Reject a substituted owned path
	// before starting that process, and check again after it returns.
	checkOwnedFiles := func() error {
		for path, backup := range backups {
			_, err := snapshotFile(filepath.Join(root, path))
			if !backup.exists && errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := checkOwnedFiles(); err != nil {
		return rollback(err)
	}
	output, err := describe(ctx, root, name)
	if err != nil {
		return rollback(fmt.Errorf("describe generated module: %w", err))
	}
	described, err := decodeDescription(output, name, expectedPackage)
	if err != nil {
		return rollback(err)
	}
	if !reflect.DeepEqual(described, declared) {
		return rollback(errors.New("live descriptor differs from its declared manifest"))
	}
	if err := unchangedManifest(); err != nil {
		return rollback(err)
	}
	if err := checkOwnedFiles(); err != nil {
		return rollback(err)
	}
	local := provenance.Modules[name]
	local.Version = described.Version
	provenance.Modules[name] = local
	if err := provenance.Validate(); err != nil {
		return rollback(fmt.Errorf("generated module provenance: %w", err))
	}
	lockJSON, err := json.MarshalIndent(provenance, "", "  ")
	if err != nil {
		return rollback(fmt.Errorf("encode generated module provenance: %w", err))
	}
	if err := replaceFile(filepath.Join(root, "modules.lock.json"), append(lockJSON, '\n'), backups["modules.lock.json"].mode); err != nil {
		return rollback(err)
	}
	// docs/modules.md lists the lock's modules; keep it current when the
	// product has it.
	if err := catalogue.RefreshModulesDoc(root); err != nil {
		return rollback(err)
	}
	return nil
}

// A fresh child compiles the descriptor just added to composition. The current
// process still holds the registrations from before generation.
func describeModule(ctx context.Context, root, name string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", "run", ".", "artisan", "module:describe", name, "--json")
	cmd.Dir = root
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("module:describe %s: %w\n%s", name, err, stderr.String())
	}
	return output, nil
}

func decodeDescription(output []byte, name, packagePath string) (manifest.Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(output))
	var entries []json.RawMessage
	if err := decoder.Decode(&entries); err != nil {
		return manifest.Manifest{}, fmt.Errorf("decode module:describe output: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return manifest.Manifest{}, fmt.Errorf("after module:describe output: %w", err)
		}
		return manifest.Manifest{}, errors.New("module:describe must return one JSON document")
	}
	if len(entries) != 1 {
		return manifest.Manifest{}, fmt.Errorf("module:describe returned %d manifests, expected one for %q", len(entries), name)
	}
	described, err := manifest.Decode(bytes.NewReader(entries[0]))
	if err != nil {
		return manifest.Manifest{}, fmt.Errorf("module:describe manifest: %w", err)
	}
	if described.Key != name || described.Package != packagePath {
		return manifest.Manifest{}, fmt.Errorf("module:describe returned identity %q at %q, expected %q at %q", described.Key, described.Package, name, packagePath)
	}
	return described, nil
}

type fileSnapshot struct {
	data   []byte
	mode   fs.FileMode
	exists bool
}

func snapshotFile(filename string) (fileSnapshot, error) {
	info, err := os.Lstat(filename)
	if err != nil {
		return fileSnapshot{}, err
	}
	if !info.Mode().IsRegular() {
		return fileSnapshot{}, fmt.Errorf("refusing non-regular file at %s", filename)
	}
	data, err := os.ReadFile(filename)
	return fileSnapshot{data: data, mode: info.Mode().Perm(), exists: true}, err
}

func snapshotOptionalFile(filename string) (fileSnapshot, error) {
	value, err := snapshotFile(filename)
	if errors.Is(err, os.ErrNotExist) {
		return fileSnapshot{}, nil
	}
	return value, err
}

// replaceFile commits a complete file with its recorded permissions. Rename
// replaces the path itself, so rollback never follows a substituted symlink.
func replaceFile(filename string, data []byte, mode fs.FileMode) error {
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

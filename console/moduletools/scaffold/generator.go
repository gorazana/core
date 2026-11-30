// Package scaffold implements the application's controlled module generator.
package scaffold

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/template"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/module"
)

//go:embed templates plain standalone
var templates embed.FS

// Data is the template input. Package is the generated module's Go import
// path: ModulePath/modules/<Name>, or ModulePath/modules/<Group>/<Name> when
// Group is set. DefaultGroup is catalogue metadata and does not move flat
// modules into a directory.
type Data struct {
	Name, Title, ModulePath, CorePath, Group, Package, DefaultGroup string
	Plain                                                           bool
}

// CorePath is the import path of the Gorazana core every module builds on.
const CorePath = "github.com/gorazana/core"

func validate(name string) error {
	return module.ValidateKey(name)
}

// validateGroup checks a group directory name. An empty group means a flat
// module (modules/<name>). The examples group is reserved for examples.
func validateGroup(group string) error {
	if group == "" {
		return nil
	}
	return module.ValidateGroup(group)
}

// packagePath is the Go import path of a module in an optional group.
func packagePath(modulePath, group, name string) string {
	if group == "" {
		return modulePath + "/modules/" + name
	}
	return modulePath + "/modules/" + group + "/" + name
}

// placement checks name and group against the modules that already exist
// under root. A name may not repeat any module key or name a group directory;
// a group may not be a module key. Once any module lives in a group, every new
// module needs a group.
func placement(root, name, group string) error {
	dirs, err := module.Directories(root)
	if err != nil {
		return err
	}
	base := filepath.Join(root, "modules")
	groups := map[string]bool{}
	for _, dir := range dirs {
		if parent := filepath.Dir(dir); parent != base {
			groups[filepath.Base(parent)] = true
		}
	}
	if _, exists := dirs[name]; exists {
		return fmt.Errorf("module %q already exists at %s", name, dirs[name])
	}
	if groups[name] {
		return fmt.Errorf("module name %q is already a group directory", name)
	}
	if group == "" {
		if len(groups) > 0 {
			return errors.New("--group is required: modules are organised in group directories")
		}
		return nil
	}
	if _, exists := dirs[group]; exists {
		return fmt.Errorf("group %q is already a module key", group)
	}
	if group == name {
		return errors.New("group and module name must differ")
	}
	return nil
}

func Render(name, group, modulePath string) (map[string][]byte, error) {
	return render(name, group, modulePath, packagePath(modulePath, group, name), false, false)
}

// RenderPackage renders a module as a standalone package whose own import
// path is importPath (for example github.com/gorazana/defender): the
// package repository root is the module root.
func RenderPackage(name, group, importPath string) (map[string][]byte, error) {
	return RenderPackageStorage(name, group, importPath, "tenant")
}

// RenderPackageStorage selects the standalone package storage contract.
func RenderPackageStorage(name, group, importPath, storage string) (map[string][]byte, error) {
	if storage != "plain" && storage != "tenant" {
		return nil, fmt.Errorf("unknown storage mode %q: use plain or tenant", storage)
	}
	return render(name, group, importPath, importPath, storage == "plain", true)
}

func render(name, group, modulePath, pkg string, plain, standalone bool) (map[string][]byte, error) {
	if err := validate(name); err != nil {
		return nil, err
	}
	if err := validateGroup(group); err != nil {
		return nil, err
	}
	if group == name {
		return nil, errors.New("group and module name must differ")
	}
	if modulePath == "" {
		return nil, errors.New("missing Go module path")
	}
	title := ""
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			title += strings.ToUpper(part[:1]) + part[1:]
		}
	}
	defaultGroup := group
	if defaultGroup == "" {
		defaultGroup = "custom"
		if name == defaultGroup {
			defaultGroup = "extensions"
		}
	}
	data := Data{Name: name, Title: title, ModulePath: modulePath, CorePath: CorePath, Group: group, Package: pkg, DefaultGroup: defaultGroup, Plain: plain}
	out := map[string][]byte{}
	// Render shared/tenant templates first, then replace only the plain variants.
	renderDir := func(root string) error {
		return fs.WalkDir(templates, root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				return nil
			}
			if plain && (strings.HasPrefix(path, "templates/database/migrations/tenant/") || path == "templates/console/permissions.go.tmpl") {
				return nil
			}
			if !plain && (path == "templates/database/migrations/items.go.tmpl" || path == "templates/database/seeders/permissions.go.tmpl") {
				return nil
			}
			if plain && root == "templates" {
				if _, err := templates.ReadFile("plain/" + strings.TrimPrefix(path, "templates/")); err == nil {
					return nil
				}
			}
			source, err := templates.ReadFile(path)
			if err != nil {
				return err
			}
			parsed, err := template.New(path).Option("missingkey=error").Parse(string(source))
			if err != nil {
				return err
			}
			var b bytes.Buffer
			if err = parsed.Execute(&b, data); err != nil {
				return err
			}
			name := strings.TrimSuffix(strings.TrimPrefix(path, root+"/"), ".tmpl")
			name = strings.ReplaceAll(name, "modulename_", data.Name+"_")
			content := b.Bytes()
			if strings.HasSuffix(name, ".go") {
				content, err = format.Source(content)
				if err != nil {
					return fmt.Errorf("format %s: %w", name, err)
				}
			}
			out[name] = content
			return nil
		})
	}
	err := renderDir("templates")
	if err == nil && plain {
		err = renderDir("plain")
	}
	if err == nil && standalone {
		err = renderDir("standalone")
	}
	if err == nil && standalone {
		provider := "providers/" + name + "_provider.go"
		out[provider] = bytes.ReplaceAll(out[provider], []byte("corecontracts.WorkspaceRegistryBinding}"), []byte("corecontracts.WorkspaceRegistryBinding, corecontracts.WorkspaceActorsBinding}"))
		out[provider], err = format.Source(out[provider])
	}
	return out, err
}

// composition adds a generated module, which requires nothing, at the end.
func composition(source []byte, importPath, name string) ([]byte, error) {
	return AddComposition(source, importPath, name, nil)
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
// modules/<group>/<name> when group is set, then exports its live manifest and
// records local provenance. Failure rolls back the files it owns, including a
// group directory it created.
func Generate(ctx context.Context, root, name, group string, sync func(context.Context, string) error) error {
	return generate(ctx, root, name, group, sync, describeModule)
}

func generate(ctx context.Context, root, name, group string, sync func(context.Context, string) error, describe func(context.Context, string, string) ([]byte, error)) error {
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
	if err := placement(root, name, group); err != nil {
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
	modulePath := ""
	for _, line := range strings.Split(string(mod), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "module" {
			modulePath = strings.Trim(fields[1], "\"")
			break
		}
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
			if err := replaceFile(filepath.Join(root, path), backup.data, backup.mode); err != nil {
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
	output, err := describe(ctx, root, name)
	if err != nil {
		return rollback(fmt.Errorf("describe generated module: %w", err))
	}
	manifest, err := decodeDescription(output, name)
	if err != nil {
		return rollback(err)
	}
	manifestPath := filepath.Join(destination, "module.json")
	if _, err := os.Lstat(manifestPath); err == nil {
		return rollback(fmt.Errorf("refusing existing generated manifest at %s", manifestPath))
	} else if !os.IsNotExist(err) {
		return rollback(err)
	}
	// A sync or child process must not substitute a symlink for an owned file.
	for path := range backups {
		if _, err := snapshotFile(filepath.Join(root, path)); err != nil {
			return rollback(err)
		}
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return rollback(fmt.Errorf("encode generated manifest: %w", err))
	}
	local := provenance.Modules[name]
	local.Version = manifest.Version
	provenance.Modules[name] = local
	if err := provenance.Validate(); err != nil {
		return rollback(fmt.Errorf("generated module provenance: %w", err))
	}
	lockJSON, err := json.MarshalIndent(provenance, "", "  ")
	if err != nil {
		return rollback(fmt.Errorf("encode generated module provenance: %w", err))
	}
	if err := replaceFile(manifestPath, append(manifestJSON, '\n'), 0644); err != nil {
		return rollback(err)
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

func decodeDescription(output []byte, name string) (catalogue.Manifest, error) {
	decoder := json.NewDecoder(bytes.NewReader(output))
	var entries []json.RawMessage
	if err := decoder.Decode(&entries); err != nil {
		return catalogue.Manifest{}, fmt.Errorf("decode module:describe output: %w", err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err != nil {
			return catalogue.Manifest{}, fmt.Errorf("after module:describe output: %w", err)
		}
		return catalogue.Manifest{}, errors.New("module:describe must return one JSON document")
	}
	if len(entries) != 1 {
		return catalogue.Manifest{}, fmt.Errorf("module:describe returned %d manifests, expected one for %q", len(entries), name)
	}
	manifest, err := catalogue.DecodeManifest(bytes.NewReader(entries[0]))
	if err != nil {
		return catalogue.Manifest{}, fmt.Errorf("module:describe manifest: %w", err)
	}
	if manifest.Key != name {
		return catalogue.Manifest{}, fmt.Errorf("module:describe returned key %q, expected %q", manifest.Key, name)
	}
	return manifest, nil
}

type fileSnapshot struct {
	data []byte
	mode fs.FileMode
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
	return fileSnapshot{data: data, mode: info.Mode().Perm()}, err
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

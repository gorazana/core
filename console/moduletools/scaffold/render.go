package scaffold

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"text/template"

	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	gomodule "golang.org/x/mod/module"
)

//go:embed templates plain standalone
var templates embed.FS

// Data is the template input. Package is the generated module's Go import
// path: ModulePath/modules/<Name>, or ModulePath/modules/<Group>/<Name> when
// Group is set. Standalone packages have no installation placement.
type Data struct {
	Name, Title, ModulePath, CorePath, Group, Package string
	Plain                                             bool
}

func validate(name string) error {
	return manifest.CheckKey(name)
}

// validateGroup checks a group directory name. An empty group means a flat
// module (modules/<name>). The examples group is reserved for examples.
func validateGroup(group string) error {
	if group == "" {
		return nil
	}
	return manifest.CheckGroup(group)
}

// packagePath is the Go import path of a module in an optional group.
func packagePath(modulePath, group, name string) string {
	if group == "" {
		return modulePath + "/modules/" + name
	}
	return modulePath + "/modules/" + group + "/" + name
}

// placement checks name and group against the explicit publication inventory.
// A name may not repeat any module key or name a group directory;
// a group may not be a module key. Once any module lives in a group, every new
// module needs a group.
func placement(root string, dirs map[string]string, name, group string) error {
	if dirs == nil {
		return errors.New("module publication inventory is required")
	}
	base := filepath.Join(root, "modules")
	groups := map[string]bool{}
	for _, key := range slices.Sorted(maps.Keys(dirs)) {
		if key == "core" {
			continue
		}
		dir := dirs[key]
		if err := manifest.CheckKey(key); err != nil {
			return err
		}
		if dir == "" || filepath.Clean(dir) != dir {
			return fmt.Errorf("module %q publication directory must be a clean path", key)
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		relative, err := filepath.Rel(base, dir)
		if err != nil || !filepath.IsLocal(relative) {
			return fmt.Errorf("module %q publication must be inside modules", key)
		}
		parts := strings.Split(relative, string(filepath.Separator))
		if len(parts) < 1 || len(parts) > 2 || parts[len(parts)-1] != key {
			return fmt.Errorf("module %q publication must be modules/<key> or modules/<group>/<key>", key)
		}
		if len(parts) == 2 {
			if err := manifest.CheckGroup(parts[0]); err != nil {
				return err
			}
			groups[parts[0]] = true
		}
	}
	for _, installedGroup := range slices.Sorted(maps.Keys(groups)) {
		if _, exists := dirs[installedGroup]; exists {
			return fmt.Errorf("module key %q is also a group directory", installedGroup)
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
func RenderPackage(name, importPath string) (map[string][]byte, error) {
	return RenderPackageStorage(name, importPath, "tenant")
}

// RenderPackageStorage selects the standalone package storage contract.
func RenderPackageStorage(name, importPath, storage string) (map[string][]byte, error) {
	if storage != "plain" && storage != "tenant" {
		return nil, errs.New(errs.Invalid, "core.module.scaffold_invalid", fmt.Sprintf("unknown storage mode %q: use plain or tenant", storage))
	}
	files, err := render(name, "", importPath, importPath, storage == "plain", true)
	if err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Internal, "core.module.scaffold_failed"), "render standalone package")
	}
	return files, nil
}

func render(name, group, modulePath, pkg string, plain, standalone bool) (map[string][]byte, error) {
	if err := validate(name); err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.scaffold_invalid"), "invalid module key")
	}
	if err := validateGroup(group); err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.scaffold_invalid"), "invalid module group")
	}
	if group == name {
		return nil, errs.New(errs.Invalid, "core.module.scaffold_invalid", "group and module name must differ")
	}
	if modulePath == "" {
		return nil, errs.New(errs.Invalid, "core.module.scaffold_invalid", "missing Go module path")
	}
	if err := gomodule.CheckPath(modulePath); err != nil {
		return nil, scaffoldFailure(errs.Wrap(err, errs.Invalid, "core.module.scaffold_invalid"), "invalid Go module path")
	}
	title := ""
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			title += strings.ToUpper(part[:1]) + part[1:]
		}
	}
	data := Data{Name: name, Title: title, ModulePath: modulePath, CorePath: manifest.CorePackage, Group: group, Package: pkg, Plain: plain}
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
	if err == nil {
		out["module.json"], err = renderManifest(data, out, standalone)
	}
	return out, err
}

// The descriptor embeds declarations that are known from this fixed scaffold.
// Runtime observations and deployment/provider selection never become fields
// in this manifest. Standalone CLI generation later pins the exact published
// core version and verifies the independently generated go.mod identity.
func renderManifest(data Data, files map[string][]byte, standalone bool) ([]byte, error) {
	var messages map[string]string
	if err := json.Unmarshal(files["resources/lang/en.json"], &messages); err != nil {
		return nil, fmt.Errorf("read generated catalogue: %w", err)
	}
	capabilities := []string{corecontracts.CurrentIdentityBinding, corecontracts.PermissionCheckerBinding, corecontracts.WorkspaceRegistryBinding}
	if standalone {
		capabilities = append(capabilities, corecontracts.WorkspaceActorsBinding)
	}
	summary := "Application-owned items."
	if !data.Plain {
		summary = "Tenant-owned items."
		capabilities = append(capabilities, corecontracts.TenantDatabaseProviderBinding, corecontracts.TenantOperationsBinding, corecontracts.TenantPermissionsBinding)
	}
	slices.Sort(capabilities)
	m := manifest.Manifest{
		Schema: 2, Key: data.Name, Package: data.Package, Version: "0.1.0", Core: "^" + module.CoreVersion,
		Title: messages["app_name"], Summary: summary,
		Provides: []manifest.Capability{{Capability: data.Name + ".controller", Version: manifest.APIVersion{Major: 1}}},
	}
	for _, capability := range capabilities {
		m.Requires = append(m.Requires, manifest.Requirement{Capability: capability, Range: "^1"})
	}
	if data.Plain {
		m.Storage.Installation = []string{data.Name + "_items"}
	} else {
		m.Storage.Scoped = []string{data.Name + "_items"}
	}
	m.UI.Pages = true
	if err := manifest.Validate(m); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

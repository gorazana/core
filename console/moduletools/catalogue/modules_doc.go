package catalogue

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gorazana/core/module/manifest"
)

// ModulesDocPath is the generated page that lists a product's installed
// modules, where their code came from and the third-party data they carry.
// module:add, module:remove, module:move, module:update, module:purge and
// starter:init's module step rebuild it; module:docs rebuilds it on demand.
const ModulesDocPath = "docs/modules.md"

// ModulePath is where a locked module lives: modules/<group>/<key>, or
// modules/<key> without a group.
func ModulePath(key string, item LockedModule) string {
	if item.Group == "" {
		return "modules/" + key
	}
	return "modules/" + item.Group + "/" + key
}

// ModulesDoc renders ModulesDocPath from root's modules.lock.json and the
// module.json of each locked module. A module whose manifest cannot be read
// is still listed, without its title and licences.
func ModulesDoc(root string) ([]byte, error) {
	raw, err := readInventoryFile(root, "modules.lock.json")
	if err != nil {
		return nil, err
	}
	lock, err := DecodeLock(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("modules.lock.json: %w", err)
	}
	manifests := map[string]manifest.Manifest{}
	present := map[string]bool{}
	for key, item := range lock.Modules {
		folder := ModulePath(key, item)
		if data, err := readInventoryFile(root, path.Join(folder, "module.json")); err == nil {
			if manifest, err := manifest.Decode(bytes.NewReader(data)); err == nil {
				manifests[key] = manifest
				for _, licence := range manifest.Licences {
					info, err := inventoryPathInfo(root, path.Join(folder, licence))
					present[folder+"/"+licence] = err == nil && info.Mode().IsRegular()
				}
			}
		}
	}
	return RenderModulesDoc(lock, manifests, present), nil
}

// RenderModulesDoc is ModulesDoc without the filesystem: present says which
// licence files exist (module folder + "/" + licence path). The output
// depends only on its inputs, in sorted order, so it can be compared byte for
// byte. It leaves out what starter:init rewrites (the module path, file
// hashes and the product's own source record), so creating a product does
// not make it stale.
func RenderModulesDoc(lock Lock, manifests map[string]manifest.Manifest, present map[string]bool) []byte {
	var b strings.Builder
	b.WriteString("# Installed modules\n\n")
	b.WriteString("<!-- Generated from modules.lock.json and each module's module.json. Do not edit:\n")
	b.WriteString("     module:add, module:remove, module:move, module:update and module:purge rebuild it,\n")
	b.WriteString("     and `go run . artisan module:docs --apply` rebuilds it on demand. -->\n\n")
	b.WriteString("The modules this product installs, where their code came from and the\n")
	b.WriteString("third-party data they carry. `modules.lock.json` is the record; this page\n")
	b.WriteString("is generated from it. `module:status` shows which files were changed\n")
	b.WriteString("locally since a module was installed or updated.\n\n")

	b.WriteString("## Modules\n\n")
	keys := slices.Sorted(maps.Keys(lock.Modules))
	if len(keys) == 0 {
		b.WriteString("None.\n\n")
	} else {
		b.WriteString("| Module | Title | Version | Origin | Folder | Source | Installed |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, key := range keys {
			item := lock.Modules[key]
			title := "–"
			if manifest, ok := manifests[key]; ok && manifest.Title != "" {
				title = cell(manifest.Title)
				if strings.Contains(title, "{") {
					// A label placeholder the product fills in.
					title = "`" + title + "`"
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | `%s` | %s | %s |\n", cell(key), title, orDash(item.Version), cell(item.Origin),
				ModulePath(key, item), sourceCell(item), orDash(item.InstalledAt))
		}
		b.WriteString("\n")
		b.WriteString("Origins: `base` modules come with the starter and are updated with it;\n")
		b.WriteString("`catalogue` modules were added with `module:add` and are updated with\n")
		b.WriteString("`module:update`; `local` modules are this product's own.\n\n")
	}

	b.WriteString("## Retained data of removed modules\n\n")
	retired := slices.Sorted(maps.Keys(lock.Retired))
	if len(retired) == 0 {
		b.WriteString("None.\n\n")
	} else {
		b.WriteString("| Module | Since | Landlord tables | Tenant tables | Note |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, key := range retired {
			item := lock.Retired[key]
			note := "removed; `module:purge " + key + "` deletes the data, `module:add " + key + "` adopts it"
			if item.Leftover {
				note = "left behind by an earlier version of the installed module; `module:purge " + key + "` deletes it"
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", cell(key), orDash(item.RemovedAt), names(item.Tables.Installation), names(item.Tables.Tenant), note)
		}
		b.WriteString("\n")
	}

	b.WriteString("## Purged modules\n\n")
	purged := slices.Sorted(maps.Keys(lock.Purged))
	if len(purged) == 0 {
		b.WriteString("None.\n\n")
	} else {
		b.WriteString("Backups taken before a purge stay restorable; restore skips these tables.\n\n")
		b.WriteString("| Module | Purged | Tenant tables |\n")
		b.WriteString("| --- | --- | --- |\n")
		for _, key := range purged {
			item := lock.Purged[key]
			fmt.Fprintf(&b, "| %s | %s | %s |\n", cell(key), orDash(item.PurgedAt), names(item.Tables))
		}
		b.WriteString("\n")
	}

	b.WriteString("## Third-party data and licences\n\n")
	listed := false
	for _, key := range keys {
		manifest, ok := manifests[key]
		if !ok || len(manifest.Licences) == 0 {
			continue
		}
		listed = true
		folder := ModulePath(key, lock.Modules[key])
		title := manifest.Title
		if title == "" {
			title = key
		}
		fmt.Fprintf(&b, "### %s (`%s`)\n\n", strings.TrimSpace(title), key)
		b.WriteString("Keep these files with the module wherever it is shipped.\n\n")
		for _, licence := range slices.Sorted(slices.Values(manifest.Licences)) {
			file := folder + "/" + licence
			suffix := ""
			if !present[file] {
				suffix = " (missing: restore it from the module's source)"
			}
			fmt.Fprintf(&b, "- [`%s`](%s)%s\n", licence, path.Join("..", file), suffix)
		}
		b.WriteString("\n")
	}
	if !listed {
		b.WriteString("No installed module declares third-party data or licence files.\n\n")
	}
	return []byte(strings.TrimRight(b.String(), "\n") + "\n")
}

func sourceCell(item LockedModule) string {
	switch {
	case item.Source != (LockSource{}):
		text := "`" + cell(item.Source.URL) + "` at `" + cell(item.Source.Ref) + "`"
		if len(item.Source.Commit) >= 12 && item.Source.Commit != item.Source.Ref {
			text += " (`" + item.Source.Commit[:12] + "`)"
		}
		return text
	case item.Origin == "base":
		return "the starter"
	case item.From != "":
		return "`" + cell(item.From) + "` of the starter"
	default:
		return "this product"
	}
}

func names(list []string) string {
	if len(list) == 0 {
		return "–"
	}
	quoted := make([]string, len(list))
	for i, name := range list {
		quoted[i] = "`" + cell(name) + "`"
	}
	return strings.Join(quoted, ", ")
}

func orDash(value string) string {
	if value == "" {
		return "–"
	}
	return cell(value)
}

// cell keeps a value on one table row.
func cell(value string) string {
	value = strings.ReplaceAll(value, "|", `\|`)
	return strings.Join(strings.Fields(value), " ")
}

// ModulesDocCurrent reports whether root's ModulesDocPath matches what
// ModulesDoc renders now.
func ModulesDocCurrent(root string) (bool, error) {
	want, err := ModulesDoc(root)
	if err != nil {
		return false, err
	}
	got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(ModulesDocPath)))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return bytes.Equal(got, want), nil
}

// RefreshModulesDoc rewrites ModulesDocPath when it exists and is stale. It
// is for commands outside the module command sessions (make:module,
// module:purge) that change the lock; a product without the page is left
// alone (module:docs --apply creates it).
func RefreshModulesDoc(root string) error {
	filename := filepath.Join(root, filepath.FromSlash(ModulesDocPath))
	info, err := os.Lstat(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("refusing %s: not a regular file", ModulesDocPath)
	}
	want, err := ModulesDoc(root)
	if err != nil {
		return err
	}
	if current, err := os.ReadFile(filename); err == nil && bytes.Equal(current, want) {
		return nil
	}
	return writeFileAtomic(filename, want, info.Mode().Perm())
}

package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/format"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/gorazana/core/module"
)

// RetiredSourcePath is the generated composition file that registers the
// lock's retired entries with core/module at boot.
const RetiredSourcePath = "bootstrap/retired.go"

// RetiredModules converts the lock's retired entries to registry records in
// key order. The lock stays the reviewed record; the registry is its
// compiled copy, so a built binary needs no source tree.
func RetiredModules(lock Lock) []module.RetiredModule {
	// An empty list is nil, as the rendered source writes it and as the
	// registry returns it: the three must compare equal.
	names := func(in []string) []string {
		if len(in) == 0 {
			return nil
		}
		return slices.Clone(in)
	}
	out := make([]module.RetiredModule, 0, len(lock.Retired))
	for _, key := range slices.Sorted(maps.Keys(lock.Retired)) {
		item := lock.Retired[key]
		out = append(out, module.RetiredModule{
			Key:        key,
			Tables:     module.RetiredNames{Landlord: names(item.Tables.Landlord), Tenant: names(item.Tables.Tenant)},
			Migrations: module.RetiredNames{Landlord: names(item.Migrations.Landlord), Tenant: names(item.Migrations.Tenant)},
			Names:      names(item.Names),
			Leftover:   item.Leftover,
		})
	}
	return out
}

// PurgedTables lists the lock's purged tenant tables in key order.
func PurgedTables(lock Lock) []string {
	var out []string
	for _, key := range slices.Sorted(maps.Keys(lock.Purged)) {
		out = append(out, lock.Purged[key].Tables...)
	}
	return out
}

// RenderRetired returns the exact gofmt-formatted bootstrap/retired.go for a
// lock. The file is deterministic, so tooling and tests compare bytes. It can
// also be written by hand: it holds nothing the lock does not record.
func RenderRetired(lock Lock) ([]byte, error) {
	if err := lock.Validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("// Code generated from the \"retired\" entry of modules.lock.json. DO NOT EDIT.\n")
	b.WriteString("// Regenerate it whenever that entry changes (module:remove and module:purge do).\n\n")
	b.WriteString("package bootstrap\n\n")
	fmt.Fprintf(&b, "import %s\n\n", strconv.Quote(lock.ModulePath+"/core/module"))
	b.WriteString("// RetiredModules lists removed modules whose tables are still retained. The\n")
	b.WriteString("// tenant store accepts and carries those tables until module:purge drops\n")
	b.WriteString("// them; nothing here creates or migrates a table.\n")
	b.WriteString("func RetiredModules() []module.RetiredModule {\n")
	retired := RetiredModules(lock)
	list := func(names []string) string {
		if len(names) == 0 {
			return "nil"
		}
		var out bytes.Buffer
		out.WriteString("[]string{")
		for i, name := range names {
			if i > 0 {
				out.WriteString(", ")
			}
			out.WriteString(strconv.Quote(name))
		}
		out.WriteString("}")
		return out.String()
	}
	if len(retired) == 0 {
		b.WriteString("return nil\n}\n")
	} else {
		b.WriteString("return []module.RetiredModule{\n")
		for _, item := range retired {
			fmt.Fprintf(&b, "{\nKey: %s,\n", strconv.Quote(item.Key))
			fmt.Fprintf(&b, "Tables: module.RetiredNames{Landlord: %s, Tenant: %s},\n", list(item.Tables.Landlord), list(item.Tables.Tenant))
			fmt.Fprintf(&b, "Migrations: module.RetiredNames{Landlord: %s, Tenant: %s},\n", list(item.Migrations.Landlord), list(item.Migrations.Tenant))
			if len(item.Names) > 0 {
				fmt.Fprintf(&b, "Names: %s,\n", list(item.Names))
			}
			if item.Leftover {
				b.WriteString("Leftover: true,\n")
			}
			b.WriteString("},\n")
		}
		b.WriteString("}\n}\n")
	}
	b.WriteString("\n// PurgedTables lists tenant tables module:purge removed. A backup taken\n")
	b.WriteString("// before the purge still lists them; restore accepts it and skips them.\n")
	b.WriteString("func PurgedTables() []string {\n")
	fmt.Fprintf(&b, "return %s\n}\n", list(PurgedTables(lock)))
	return format.Source(b.Bytes())
}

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
		if len(lock.Retired) == 0 {
			return nil
		}
		return fmt.Errorf("%s is missing although modules.lock.json retains %d retired module(s)", RetiredSourcePath, len(lock.Retired))
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", RetiredSourcePath, err)
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("%s differs from the retired entry of modules.lock.json; regenerate it", RetiredSourcePath)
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

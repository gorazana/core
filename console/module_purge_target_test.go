package console

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/foundation"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestReadPurgeInputsRejectsMissingApplication(t *testing.T) {
	previous := foundation.App
	foundation.App = nil
	t.Cleanup(func() { foundation.App = previous })
	registry, _, selection, err := readPurgeInputs(t.TempDir())
	if registry != nil || selection != nil || !errs.Is(err, "core.modules.unavailable") || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("purge without an application = %v, %v, %v", registry, selection, err)
	}
}

func purgeManifest(key string) manifest.Manifest {
	m := manifest.Manifest{Schema: 2, Key: key, Package: "example.test/" + key, Title: key, Summary: "Purge fixture", Version: "0.8.0", Core: "^0.8"}
	if key == "core" {
		m.Package = manifest.CorePackage
	}
	return m
}

func purgeModule(t *testing.T, m manifest.Manifest) module.Module {
	t.Helper()
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return module.New(data)
}

func purgeRegistry(t *testing.T, lock catalogue.Lock, declarations ...manifest.Manifest) *module.Registry {
	t.Helper()
	modules := []module.Module{purgeModule(t, purgeManifest("core"))}
	for _, m := range declarations {
		modules = append(modules, purgeModule(t, m))
	}
	r := module.NewRegistry(modules...)
	database.RetainedData.Add(r.Registrar("core"), catalogue.Retained(lock)...)
	return r
}

func TestPurgeTargetUsesLiveObservationsAndDeclaredStorage(t *testing.T) {
	m := purgeManifest("notes")
	m.Storage.Installation, m.Storage.Scoped = []string{"notes_parent", "notes_child"}, []string{"notes_rows"}
	lock := catalogue.Lock{Modules: map[string]catalogue.LockedModule{"notes": {Observed: &catalogue.ObservedModule{Names: []string{"stale.name"}}}}}
	r := purgeRegistry(t, lock, m)
	names := extension.Define("core.purge_fixture", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	names.Add(r.Registrar("notes"), "shared.outside", "notes.current")
	installation := extension.Define("core.migrations", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	installation.Add(r.Registrar("notes"), "create_parent", "create_child")
	scoped := extension.Define("core.migrations.scoped", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	scoped.Add(r.Registrar("notes"), "create_rows")
	if _, _, err := purgeTarget(r, lock, nil, "notes", false); !errs.Is(err, "core.modules.not_finalized") {
		t.Fatalf("unfinalized observation: %v", err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	target, found, err := purgeTarget(r, lock, nil, "notes", false)
	if err != nil || !found || !target.Installed {
		t.Fatalf("target: %+v, %v, %v", target, found, err)
	}
	if !slices.Equal(target.Names, []string{"notes.current", "shared.outside"}) ||
		!slices.Equal(target.InstallationTables, m.Storage.Installation) || !slices.Equal(target.TenantTables, m.Storage.Scoped) ||
		!slices.Equal(target.InstallationMigrations, []string{"create_parent", "create_child"}) || !slices.Equal(target.TenantMigrations, []string{"create_rows"}) {
		t.Fatalf("declarations and observations were confused: %+v", target)
	}
}

func TestPurgeTargetUsesRetiredNamesAndPreservesLeftoverAuthority(t *testing.T) {
	retired := catalogue.RetiredModule{Tables: catalogue.ScopedNames{Installation: []string{"old_parent", "old_child"}, Tenant: []string{"old_rows"}},
		Migrations: catalogue.ScopedNames{Installation: []string{"old_install"}, Tenant: []string{"old_scoped"}}, Names: []string{"outside.old"}}
	lock := catalogue.Lock{Retired: map[string]catalogue.RetiredModule{"notes": retired}}
	r := purgeRegistry(t, lock)
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	target, found, err := purgeTarget(r, lock, nil, "notes", false)
	if err != nil || !found || target.Installed || target.Leftover || !slices.Equal(target.Names, retired.Names) {
		t.Fatalf("retired: %+v, %v", target, err)
	}
	target.Names[0], target.TenantTables[0] = "changed", "changed"
	if lock.Retired["notes"].Names[0] != "outside.old" || lock.Retired["notes"].Tables.Tenant[0] != "old_rows" {
		t.Fatal("target aliases lock authority")
	}

	retired.Leftover = true
	lock.Retired["notes"] = retired
	m := purgeManifest("notes")
	m.Protected = true
	m.Storage.Installation = []string{"notes_live"}
	r = purgeRegistry(t, lock, m)
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	left, found, err := purgeTarget(r, lock, nil, "notes", true)
	if err != nil || !found || !left.Leftover || !left.Protected || left.Installed || !slices.Equal(left.InstallationTables, retired.Tables.Installation) {
		t.Fatalf("leftover: %+v, %v", left, err)
	}
	all, found, err := purgeTarget(r, lock, nil, "notes", false)
	if err != nil || !found || !slices.Equal(all.InstallationTables, []string{"notes_live", "old_parent", "old_child"}) || !slices.Equal(all.Names, []string{"outside.old"}) {
		t.Fatalf("full installed purge: %+v, %v", all, err)
	}
}

func TestPurgeTargetRefusesStaleRetainedStorage(t *testing.T) {
	lock := catalogue.Lock{Retired: map[string]catalogue.RetiredModule{"notes": {Tables: catalogue.ScopedNames{Tenant: []string{"notes_old"}}, Names: []string{"notes.old"}}}}
	r := purgeRegistry(t, lock)
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	lock.Retired["notes"] = catalogue.RetiredModule{Tables: catalogue.ScopedNames{Tenant: []string{"different_table"}}}
	if _, _, err := purgeTarget(r, lock, nil, "notes", false); err == nil || !strings.Contains(err.Error(), "retained storage differs") {
		t.Fatalf("changed lock: %v", err)
	}
	if _, _, err := purgeTarget(r, catalogue.Lock{}, nil, "notes", false); err == nil || !strings.Contains(err.Error(), "retained storage differs") {
		t.Fatalf("missing lock: %v", err)
	}
}

func TestPurgeDependentsUsesSharedValidatorAndRuntimeSelection(t *testing.T) {
	core, alpha, beta, consumer := purgeManifest("core"), purgeManifest("alpha"), purgeManifest("beta"), purgeManifest("consumer")
	alpha.Provides = []manifest.Capability{{Capability: "shared.reader", Version: manifest.APIVersion{Major: 1}}}
	beta.Provides = slices.Clone(alpha.Provides)
	consumer.Requires = []manifest.Requirement{{Capability: "shared.reader", Range: "^1"}}
	modules := func(ms ...manifest.Manifest) []module.Module {
		var result []module.Module
		for _, m := range ms {
			result = append(result, purgeModule(t, m))
		}
		return result
	}
	got, err := purgeDependents(modules(core, alpha, consumer), nil, "alpha")
	if err != nil || !slices.Equal(got, []string{"consumer"}) {
		t.Fatalf("required provider: %v, %v", got, err)
	}
	selected := map[string]string{"shared.reader": "alpha"}
	if _, err := purgeDependents(modules(core, alpha, beta, consumer), selected, "alpha"); !errs.Is(err, "core.capability.selection") {
		t.Fatalf("selected owner was silently replaced: %v", err)
	}
	if got, err := purgeDependents(modules(core, alpha, beta, consumer), selected, "beta"); err != nil || len(got) != 0 {
		t.Fatalf("selected-away provider: %v, %v", got, err)
	}
	if _, err := purgeDependents(modules(core, alpha, beta, consumer), nil, "beta"); !errs.Is(err, "core.capability.ambiguous") {
		t.Fatalf("ambiguous current selection was guessed: %v", err)
	}
}

func TestReadPurgeLockIsStrictAndReadOnly(t *testing.T) {
	root := t.TempDir()
	if _, err := readPurgeLock(root); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(root); len(files) != 0 {
		t.Fatal("missing lock was created")
	}
	name := filepath.Join(root, "modules.lock.json")
	for _, contents := range []string{`{"schema":1,"schema":1}`, `{"schema":1,"unknown":true}`, `null`} {
		if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := readPurgeLock(root); err == nil {
			t.Fatalf("accepted invalid lock: %s", contents)
		}
		if after, _ := os.ReadFile(name); string(after) != contents {
			t.Fatal("failed read wrote the lock")
		}
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "elsewhere"), name); err != nil {
		t.Fatal(err)
	}
	if _, err := readPurgeLock(root); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("linked lock: %v", err)
	}
}

func TestPurgeSelectionDoesNotCoerceConfiguration(t *testing.T) {
	for _, input := range []any{map[string]string{"shared.reader": "alpha"}, map[string]any{"shared.reader": "alpha"}} {
		if got, err := purgeSelection(input); err != nil || !reflect.DeepEqual(got, map[string]string{"shared.reader": "alpha"}) {
			t.Fatalf("selection: %v, %v", got, err)
		}
	}
	for _, input := range []any{nil, "alpha", map[string]any{"shared.reader": 1}} {
		if _, err := purgeSelection(input); err == nil {
			t.Fatalf("coerced %T: %v", input, input)
		}
	}
}

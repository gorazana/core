package console

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/console/moduletools/purge"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestReadPurgeInputsRejectsMissingApplication(t *testing.T) {
	registry, _, err := readPurgeInputs(nil, t.TempDir())
	if registry != nil || !errs.Is(err, "core.modules.unavailable") || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("purge without an application = %v, %v", registry, err)
	}
}

func purgeManifest(key string) manifest.Manifest {
	m := manifest.Manifest{Schema: 2, Key: key, Package: "example.test/" + key, Title: key, Summary: "Purge fixture", Version: "0.9.0", Core: "^0.9.0"}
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
	database.RetainedData.Add(r.Registrar("core"), retainedFromLock(lock)...)
	return r
}

// ADR-23 R61.7.2: an installed module without --leftover is described only
// by Key, Installed and Protected; its tables and migrations are not observed.
func TestPurgeTargetDescribesAnInstalledModuleOnlyByItsState(t *testing.T) {
	m := purgeManifest("notes")
	m.Protected = true
	m.Storage.Installation, m.Storage.Scoped = []string{"notes_parent", "notes_child"}, []string{"notes_rows"}
	r := purgeRegistry(t, catalogue.Lock{}, m)
	scoped := extension.Define("core.migrations.scoped", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	scoped.Add(r.Registrar("notes"), "create_rows")
	if _, _, err := purgeTarget(r, catalogue.Lock{}, "notes", false); !errs.Is(err, "core.modules.not_finalized") {
		t.Fatalf("unfinalized observation: %v", err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	target, found, err := purgeTarget(r, catalogue.Lock{}, "notes", false)
	if err != nil || !found || !reflect.DeepEqual(target, purge.Target{Key: "notes", Installed: true, Protected: true}) {
		t.Fatalf("installed target: %+v, %v, %v", target, found, err)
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
	target, found, err := purgeTarget(r, lock, "notes", false)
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
	left, found, err := purgeTarget(r, lock, "notes", true)
	if err != nil || !found || !left.Leftover || !left.Protected || left.Installed || !slices.Equal(left.InstallationTables, retired.Tables.Installation) {
		t.Fatalf("leftover: %+v, %v", left, err)
	}
	installed, found, err := purgeTarget(r, lock, "notes", false)
	if err != nil || !found || !reflect.DeepEqual(installed, purge.Target{Key: "notes", Installed: true, Protected: true}) {
		t.Fatalf("installed with a leftover record: %+v, %v", installed, err)
	}
}

func TestPurgeTargetRefusesStaleRetainedStorage(t *testing.T) {
	lock := catalogue.Lock{Retired: map[string]catalogue.RetiredModule{"notes": {Tables: catalogue.ScopedNames{Tenant: []string{"notes_old"}}, Names: []string{"notes.old"}}}}
	r := purgeRegistry(t, lock)
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	lock.Retired["notes"] = catalogue.RetiredModule{Tables: catalogue.ScopedNames{Tenant: []string{"different_table"}}}
	if _, _, err := purgeTarget(r, lock, "notes", false); err == nil || !strings.Contains(err.Error(), "retained storage differs") {
		t.Fatalf("changed lock: %v", err)
	}
	if _, _, err := purgeTarget(r, catalogue.Lock{}, "notes", false); err == nil || !strings.Contains(err.Error(), "retained storage differs") {
		t.Fatalf("missing lock: %v", err)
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

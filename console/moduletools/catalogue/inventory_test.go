package catalogue

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	modulemanifest "github.com/gorazana/core/module/manifest"
)

const inventoryModulePath = "example.test/product"
const inventoryABCHash = "sha256:ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

func TestReadInventoryReadsBrokenModuleBodiesAndCatalogueWithoutWrites(t *testing.T) {
	root, _ := inventoryFixture(t)
	writeInventoryModule(t, root, "catalogue/content/alpha", "alpha", "1.2.0")
	writeInventoryModule(t, root, "catalogue/records/gamma", "gamma", "1.0.0")
	for _, ignored := range []string{"modules/examples/demo", "modules/.module-stage-temp", "modules/node_modules/ignored", "modules/records/.hidden", "catalogue/.cache/ignored"} {
		writeInventoryFile(t, root, ignored+"/module.go", "not Go")
		writeInventoryFile(t, root, ignored+"/module.json", "not JSON")
	}
	writeInventoryFile(t, root, "catalogue/profiles/education.json", "not a module")
	before := inventoryTree(t, root)
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Diagnostics) != 0 {
		t.Fatalf("valid filesystem inventory has diagnostics: %#v", got.Diagnostics)
	}
	if got.Root != root || got.ModulePath != inventoryModulePath || got.Lock == nil {
		t.Fatalf("inventory identity = %#v", got)
	}
	if len(got.Installed) != 1 || got.Installed[0].Key != "alpha" || got.Installed[0].Path != "modules/records/alpha" || got.Installed[0].Group != "records" {
		t.Fatalf("installed = %#v", got.Installed)
	}
	entry := got.Installed[0]
	if entry.Manifest == nil || entry.Manifest.Version != "1.0.0" || !entry.Baseline || len(entry.ChangedFiles) != 0 || len(entry.MissingFiles) != 0 {
		t.Fatalf("installed manifest/baseline = %#v", entry)
	}
	if len(got.Available) != 2 || got.Available[0].Key != "alpha" || got.Available[0].Manifest.Version != "1.2.0" || got.Available[1].Key != "gamma" {
		t.Fatalf("available = %#v", got.Available)
	}
	for _, available := range got.Available {
		if available.Baseline {
			t.Fatal("installed lock baseline was attributed to a catalogue copy")
		}
	}
	wantActivation := []Activation{{Key: "alpha", Path: "modules/records/alpha", Alias: "alphamodule"}}
	if !reflect.DeepEqual(got.Activation, wantActivation) {
		t.Fatalf("activation = %#v, want %#v", got.Activation, wantActivation)
	}
	if after := inventoryTree(t, root); !reflect.DeepEqual(before, after) {
		t.Fatal("ReadInventory changed the filesystem")
	}
	assertInventoryArrays(t, got)
}

func TestReadInventoryComparesOnlyRecordedFileBaselines(t *testing.T) {
	root, lock := inventoryFixture(t)
	alpha := lock.Modules["alpha"]
	alpha.Files["README.md"] = "sha256:e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	lock.Modules["alpha"] = alpha
	writeInventoryFile(t, root, "modules/records/alpha/module.go", "local changes")
	writeInventoryFile(t, root, "modules/records/alpha/unrecorded.go", "new local file")
	writeInventoryFile(t, root, "modules/records/alpha/resources/js/routes.generated.ts", "generated output")
	for _, key := range []string{"beta", "gamma"} {
		writeInventoryModule(t, root, "modules/records/"+key, key, "1.0.0")
		lock.Modules[key] = LockedModule{Origin: "local", Group: "records"}
	}
	gamma := lock.Modules["gamma"]
	gamma.Files = map[string]string{}
	lock.Modules["gamma"] = gamma
	writeInventoryLock(t, root, lock)
	writeInventoryComposition(t, root, []Activation{
		{Key: "alpha", Path: "modules/records/alpha", Alias: "alphamodule"},
		{Key: "beta", Path: "modules/records/beta", Alias: "betamodule"},
		{Key: "gamma", Path: "modules/records/gamma", Alias: "gammamodule"},
	})
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Diagnostics) != 0 {
		t.Fatalf("permitted local modifications became errors: %#v", got.Diagnostics)
	}
	alphaEntry := inventoryEntry(t, got.Installed, "alpha")
	if !alphaEntry.Baseline || !slices.Equal(alphaEntry.ChangedFiles, []string{"module.go"}) || !slices.Equal(alphaEntry.MissingFiles, []string{"README.md"}) {
		t.Fatalf("recorded changes = %#v", alphaEntry)
	}
	if inventoryEntry(t, got.Installed, "beta").Baseline {
		t.Fatal("an absent baseline was reported as verified")
	}
	if !inventoryEntry(t, got.Installed, "gamma").Baseline {
		t.Fatal("a known empty baseline became absent")
	}
	assertInventoryArrays(t, got)
}

func TestReadInventoryRetainsOtherEntriesWhenMetadataIsBroken(t *testing.T) {
	root, _ := inventoryFixture(t)
	writeInventoryModule(t, root, "catalogue/records/gamma", "gamma", "1.0.0")
	writeInventoryFile(t, root, "modules/records/alpha/module.json", `{"schema":1,"schema":1}`)
	writeInventoryFile(t, root, "modules.lock.json", `{"schema":`)
	writeInventoryFile(t, root, "bootstrap/modules.go", "package bootstrap\nfunc Modules( { broken")
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatalf("local metadata failure discarded the inventory: %v", err)
	}
	if got.Lock != nil || len(got.Installed) != 1 || got.Installed[0].Manifest != nil || len(got.Available) != 1 || got.Available[0].Manifest == nil {
		t.Fatalf("partial inventory = %#v", got)
	}
	assertInventoryDiagnostic(t, got, "inventory.manifest", "alpha", "modules/records/alpha/module.json")
	assertInventoryDiagnostic(t, got, "inventory.lock", "", "modules.lock.json")
	assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
	assertInventoryArrays(t, got)
}

func TestReadInventoryReportsIndependentSetPlacementAndVersionDrift(t *testing.T) {
	root, lock := inventoryFixture(t)
	writeInventoryModule(t, root, "modules/records/beta", "beta", "1.0.0")
	alpha := lock.Modules["alpha"]
	alpha.Group, alpha.Version, alpha.From = "archive", "2.0.0", "catalogue/source/alpha"
	lock.Modules["alpha"] = alpha
	lock.Modules["ghost"] = LockedModule{Origin: "local", Group: "records"}
	lock.ModulePath = "example.test/old_product"
	writeInventoryLock(t, root, lock)
	writeInventoryComposition(t, root, []Activation{
		{Key: "alpha", Path: "modules/other/alpha", Alias: "alphamodule"},
		{Key: "orphan", Path: "modules/records/orphan", Alias: "orphanmodule"},
	})
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []struct{ code, key string }{
		{"inventory.lock.modulePath", ""},
		{"inventory.lock.group", "alpha"},
		{"inventory.lock.version", "alpha"},
		{"inventory.lock.missing", "beta"},
		{"inventory.lock.orphan", "ghost"},
		{"inventory.activation.path", "alpha"},
		{"inventory.activation.missing", "beta"},
		{"inventory.activation.orphan", "orphan"},
	} {
		assertInventoryDiagnostic(t, got, want.code, want.key, "")
	}
	if got.Lock == nil || got.Lock.Modules["alpha"].From != "catalogue/source/alpha" {
		t.Fatal("source provenance was rewritten to installed placement")
	}
	for _, diagnostic := range got.Diagnostics {
		if strings.Contains(diagnostic.Code, "from") {
			t.Fatalf("source group was treated as installed placement: %#v", diagnostic)
		}
	}
	for i := 0; i < 5; i++ {
		again, err := ReadInventory(root)
		if err != nil || !reflect.DeepEqual(got.Diagnostics, again.Diagnostics) {
			t.Fatalf("diagnostics are not deterministic: %#v / %#v, %v", got.Diagnostics, again.Diagnostics, err)
		}
	}
}

func TestReadInventoryKeepsDuplicateEntriesAndRejectsNameClashes(t *testing.T) {
	root, _ := inventoryFixture(t)
	writeInventoryModule(t, root, "modules/archive/alpha", "alpha", "1.0.0")
	writeInventoryModule(t, root, "modules/records/records", "records", "1.0.0")
	writeInventoryModule(t, root, "modules/Bad", "gamma", "1.0.0")
	writeInventoryModule(t, root, "catalogue/records/alpha", "alpha", "1.0.0")
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range got.Installed {
		if entry.Key == "alpha" {
			count++
		}
	}
	if count != 2 {
		t.Fatalf("duplicate directory evidence was discarded: %#v", got.Installed)
	}
	assertInventoryDiagnostic(t, got, "inventory.duplicate", "alpha", "")
	assertInventoryDiagnostic(t, got, "inventory.name", "records", "")
	assertInventoryDiagnostic(t, got, "inventory.name", "Bad", "")
	if len(got.Available) != 1 || got.Available[0].Key != "alpha" {
		t.Fatal("installed/catalogue copies of the same key were collapsed")
	}
}

func TestReadInventoryRequiresDirectoryAndManifestKeysToAgree(t *testing.T) {
	root, _ := inventoryFixture(t)
	writeInventoryModule(t, root, "modules/records/alpha", "beta", "1.0.0")
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	assertInventoryDiagnostic(t, got, "inventory.manifest", "alpha", "modules/records/alpha/module.json")
	if len(got.Installed) != 1 || got.Installed[0].Key != "alpha" {
		t.Fatal("manifest key silently reassigned the directory")
	}
}

func TestReadInventoryExcludesOnlyInstalledExampleChildren(t *testing.T) {
	t.Run("installed examples stay excluded", func(t *testing.T) {
		root, _ := inventoryFixture(t)
		writeInventoryFile(t, root, "modules/examples/demo/module.go", "not Go")
		writeInventoryFile(t, root, "modules/examples/demo/module.json", "not JSON")
		got, err := ReadInventory(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Installed) != 1 || got.Installed[0].Key != "alpha" || len(got.Diagnostics) != 0 {
			t.Fatalf("installed examples entered application inventory: %#v", got)
		}
	})
	t.Run("flat reserved key remains diagnosable", func(t *testing.T) {
		root, _ := inventoryFixture(t)
		writeInventoryFile(t, root, "modules/examples/module.go", "not Go")
		got, err := ReadInventory(root)
		if err != nil {
			t.Fatal(err)
		}
		entry := inventoryEntry(t, got.Installed, "examples")
		if entry.Group != "" || entry.Path != "modules/examples" {
			t.Fatalf("reserved flat directory lost its placement: %#v", entry)
		}
		assertInventoryDiagnostic(t, got, "inventory.name", "examples", "modules/examples")
	})
	t.Run("catalogue has no examples exclusion", func(t *testing.T) {
		root, _ := inventoryFixture(t)
		writeInventoryModule(t, root, "catalogue/examples/gamma", "gamma", "1.0.0")
		writeInventoryFile(t, root, "catalogue/records/examples/module.go", "not Go")
		got, err := ReadInventory(root)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Available) != 2 {
			t.Fatalf("reserved catalogue paths disappeared: %#v", got.Available)
		}
		assertInventoryDiagnostic(t, got, "inventory.name", "gamma", "catalogue/examples/gamma")
		assertInventoryDiagnostic(t, got, "inventory.name", "examples", "catalogue/records/examples")
	})
}

func TestReadInventoryRefusesSymlinkMetadataAndRecordedFiles(t *testing.T) {
	for _, relative := range []string{
		"go.mod", "modules.lock.json", "bootstrap", "modules", "modules/records",
		"modules/records/alpha/module.go", "modules/records/alpha/module.json",
		"modules/records/alpha/README.md", "catalogue",
	} {
		t.Run(relative, func(t *testing.T) {
			root, lock := inventoryFixture(t)
			alpha := lock.Modules["alpha"]
			alpha.Files["README.md"] = inventoryABCHash
			lock.Modules["alpha"] = alpha
			writeInventoryLock(t, root, lock)
			outside := t.TempDir()
			target := filepath.Join(outside, "target")
			if relative == "bootstrap" || relative == "modules" || relative == "modules/records" || relative == "catalogue" {
				if err := os.Mkdir(target, 0o755); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(target, []byte("outside fixture"), 0o644); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(root, filepath.FromSlash(relative))
			if err := os.RemoveAll(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatalf("metadata symlink became a root failure: %v", err)
			}
			assertInventoryDiagnostic(t, got, "inventory.symlink", "", relative)
		})
	}
}

func TestReadInventoryOnlyReturnsErrorsForUnusableRoots(t *testing.T) {
	parent := t.TempDir()
	file := filepath.Join(parent, "file")
	if err := os.WriteFile(file, []byte("file"), 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(parent, alias); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{"", filepath.Join(parent, "missing"), file, alias} {
		t.Run(root, func(t *testing.T) {
			if _, err := ReadInventory(root); err == nil {
				t.Fatal("unusable root accepted")
			}
		})
	}
	got, err := ReadInventory(t.TempDir())
	if err != nil {
		t.Fatalf("missing project metadata discarded the usable root: %v", err)
	}
	assertInventoryDiagnostic(t, got, "inventory.go_mod", "", "go.mod")
	assertInventoryDiagnostic(t, got, "inventory.lock", "", "modules.lock.json")
	assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
	assertInventoryArrays(t, got)
}

func inventoryFixture(t *testing.T) (string, Lock) {
	t.Helper()
	root := t.TempDir()
	writeInventoryFile(t, root, "go.mod", "module "+inventoryModulePath+"\n\ngo 1.26.11\n")
	writeInventoryModule(t, root, "modules/records/alpha", "alpha", "1.0.0")
	writeInventoryComposition(t, root, []Activation{{Key: "alpha", Path: "modules/records/alpha", Alias: "alphamodule"}})
	lock := Lock{
		Schema: 1, Source: LockSource{URL: "https://example.test/starter.git", Ref: "v1.0.0"}, ModulePath: inventoryModulePath,
		Modules: map[string]LockedModule{"alpha": {Origin: "catalogue", Version: "1.0.0", Group: "records", From: "catalogue/records/alpha", Files: map[string]string{"module.go": inventoryABCHash}}},
		Retired: map[string]RetiredModule{},
	}
	writeInventoryLock(t, root, lock)
	return root, lock
}

func writeInventoryFile(t *testing.T, root, relative, contents string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeInventoryModule(t *testing.T, root, directory, key, version string) {
	t.Helper()
	manifest, err := modulemanifest.Decode(strings.NewReader(strings.ReplaceAll(payrollManifest, "payroll", key)))
	if err != nil {
		t.Fatal(err)
	}
	manifest.Version = version
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	writeInventoryFile(t, root, directory+"/module.go", "abc") // Deliberately invalid Go: never compiled or parsed.
	writeInventoryFile(t, root, directory+"/module.json", string(encoded))
}

func writeInventoryLock(t *testing.T, root string, lock Lock) {
	t.Helper()
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	writeInventoryFile(t, root, "modules.lock.json", string(encoded))
}

func writeInventoryComposition(t *testing.T, root string, active []Activation) {
	t.Helper()
	var source strings.Builder
	source.WriteString("package bootstrap\nimport (\n\t\"github.com/gorazana/core/module\"\n")
	for _, entry := range active {
		source.WriteString("\t" + entry.Alias + " \"" + inventoryModulePath + "/" + entry.Path + "\"\n")
	}
	source.WriteString(")\nfunc Modules() []module.Module { return []module.Module{\n")
	for _, entry := range active {
		source.WriteString(entry.Alias + ".Module(),\n")
	}
	source.WriteString("} }\n")
	writeInventoryFile(t, root, "bootstrap/modules.go", source.String())
}

func inventoryEntry(t *testing.T, entries []InventoryEntry, key string) InventoryEntry {
	t.Helper()
	for _, entry := range entries {
		if entry.Key == key {
			return entry
		}
	}
	t.Fatalf("missing inventory entry %q", key)
	return InventoryEntry{}
}

func assertInventoryDiagnostic(t *testing.T, inventory Inventory, code, module, path string) {
	t.Helper()
	for _, diagnostic := range inventory.Diagnostics {
		if diagnostic.Code == code && (module == "" || diagnostic.Module == module) && (path == "" || diagnostic.Path == path) {
			if diagnostic.Message == "" {
				t.Fatal("diagnostic has no explanation")
			}
			return
		}
	}
	t.Fatalf("missing diagnostic %s/%s/%s: %#v", code, module, path, inventory.Diagnostics)
}

func assertInventoryArrays(t *testing.T, inventory Inventory) {
	t.Helper()
	if inventory.Installed == nil || inventory.Available == nil || inventory.Activation == nil || inventory.Diagnostics == nil {
		t.Fatal("inventory arrays must be nonnil")
	}
	for _, entries := range [][]InventoryEntry{inventory.Installed, inventory.Available} {
		for _, entry := range entries {
			if entry.ChangedFiles == nil || entry.MissingFiles == nil {
				t.Fatalf("file state arrays must be nonnil: %#v", entry)
			}
		}
	}
	encoded, err := json.Marshal(inventory)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"root"`) || strings.Contains(string(encoded), `"Root"`) || strings.Contains(string(encoded), `"ModulePath"`) || !strings.Contains(string(encoded), `"modulePath"`) {
		t.Fatalf("unexpected inventory JSON names or exposed root: %s", encoded)
	}
}

func inventoryTree(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	if err := filepath.WalkDir(root, func(filename string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			files[relative] = "directory"
			return nil
		}
		content, err := os.ReadFile(filename)
		if err != nil {
			return err
		}
		files[relative] = "file:" + string(content)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return files
}

// Recheck 7: a purged table that an installed module declares would stop the
// application booting. The file-based inventory reports it first.
func TestReadInventoryReportsAPurgedTableDeclaredByAnInstalledModule(t *testing.T) {
	root, lock := inventoryFixture(t)
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	var table string
	for _, entry := range got.Installed {
		if entry.Manifest != nil && len(entry.Manifest.Storage.Scoped) > 0 {
			table = entry.Manifest.Storage.Scoped[0]
		}
	}
	if table == "" {
		t.Fatal("the fixture must declare a scoped table to exercise retained storage")
	}
	for _, diagnostic := range got.Diagnostics {
		if diagnostic.Code == "inventory.lock.purged" {
			t.Fatalf("reported without a purged record: %#v", diagnostic)
		}
	}
	lock.Purged = map[string]PurgedModule{"elder": {PurgedAt: "2027-03-01", Tables: []string{table}}}
	writeInventoryLock(t, root, lock)
	if got, err = ReadInventory(root); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, diagnostic := range got.Diagnostics {
		found = found || diagnostic.Code == "inventory.lock.purged" && strings.Contains(diagnostic.Message, table) && strings.Contains(diagnostic.Message, "will not boot")
	}
	if !found {
		t.Fatalf("a purged table declared by an installed module was not reported: %#v", got.Diagnostics)
	}
}

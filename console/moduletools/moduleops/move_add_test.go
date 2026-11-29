package moduleops

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func TestMoveRewritesTheModuleAndKeepsItsPlace(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	// A recorded baseline: one file unchanged, one locally edited.
	lock := readLock(t, root)
	ledger := lock.Modules["ledger"]
	folder := filepath.Join(root, "modules/records/ledger")
	hashes, err := catalogue.HashFiles(folder, []string{"module.go", "README.md"})
	if err != nil {
		t.Fatal(err)
	}
	hashes["README.md"] = "sha256:" + strings.Repeat("0", 64) // edited since install
	ledger.Files = hashes
	lock.Modules["ledger"] = ledger
	writeLock(t, root, lock)
	before := snapshotTree(t, root)

	tools := &fakeTools{}
	if _, err := Move(context.Background(), MoveDeps{Root: root, Tools: tools}, MoveOptions{Key: "ledger", Group: "finance"}); err != nil {
		t.Fatal(err)
	}
	sameTree(t, before, snapshotTree(t, root))

	report, err := Move(context.Background(), MoveDeps{Root: root, Tools: tools}, MoveOptions{Key: "ledger", Group: "finance", Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Applied || !slices.Equal(tools.calls, []string{"types", "verify ./modules/finance/ledger/..."}) {
		t.Fatalf("report %+v, calls %v", report, tools.calls)
	}
	source, err := os.ReadFile(filepath.Join(root, "modules/finance/ledger/module.go"))
	if err != nil || !strings.Contains(string(source), `"example.test/product/modules/finance/ledger/contracts"`) || strings.Contains(string(source), "records/ledger") {
		t.Fatalf("self import not rewritten: %v\n%s", err, source)
	}
	readme, _ := os.ReadFile(filepath.Join(root, "modules/finance/ledger/README.md"))
	if string(readme) != "Run go test ./modules/finance/ledger/... for this module.\n" {
		t.Fatalf("README = %q", readme)
	}
	composition, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	text := string(composition)
	if !strings.Contains(text, `ledgermodule "example.test/product/modules/finance/ledger"`) || !strings.Contains(text, "accessmodule.Module(),\n\t\tledgermodule.Module(),\n\t\tjournalmodule.Module(),") {
		t.Fatalf("composition:\n%s", composition)
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/ledger")); !os.IsNotExist(err) {
		t.Fatal("old folder left")
	}
	moved := readLock(t, root).Modules["ledger"]
	after, _ := catalogue.HashFiles(filepath.Join(root, "modules/finance/ledger"), []string{"module.go"})
	if moved.Group != "finance" || moved.From != "modules/records/ledger" || moved.Files["module.go"] != after["module.go"] || moved.Files["README.md"] != hashes["README.md"] {
		t.Fatalf("lock entry = %+v", moved)
	}

	// The emptied group goes with the last module.
	if _, err := Move(context.Background(), MoveDeps{Root: root, Tools: &fakeTools{}}, MoveOptions{Key: "journal", Group: "finance", Apply: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records")); !os.IsNotExist(err) {
		t.Fatal("empty group folder left")
	}
}

func TestMoveRollsBackAndRefuses(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	if _, err := Move(context.Background(), MoveDeps{Root: root, Tools: &fakeTools{failVerify: true}}, MoveOptions{Key: "ledger", Group: "finance", Apply: true}); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("failure not reported: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
	for _, options := range []MoveOptions{{Key: "ledger", Group: "records"}, {Key: "ledger", Group: "journal"}, {Key: "ledger", Group: "ledger"}, {Key: "payroll", Group: "finance"}} {
		if _, err := Move(context.Background(), MoveDeps{Root: root, Tools: &fakeTools{}}, options); err == nil {
			t.Fatalf("accepted %+v", options)
		}
	}
}

// The source is another checkout under another Go module path: module:add
// copies the module and what it requires, rewrites imports and paths, drops
// the key's retired and purged records and records local provenance.
func TestAddFromAnotherCheckout(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	root := newProduct(t, productPath, fixtureModules[0], fixtureModules[3])
	lock := readLock(t, root)
	lock.Retired["journal"] = catalogue.RetiredModule{RemovedAt: "2027-01-01",
		Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"journal_pages"}},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"20270102000000_create_journal_pages"}}, Names: []string{"journal.pages.view"}}
	lock.Purged = map[string]catalogue.PurgedModule{"ledger": {PurgedAt: "2027-01-15", Tables: []string{"ledger_accounts"}}}
	writeLock(t, root, lock)
	writeFile(t, root, ".env.example", []byte("APP_NAME=Product\n"))
	before := snapshotTree(t, root)

	from := filepath.Join(source, "modules/records/journal")
	tools := &fakeTools{}
	report, err := Add(context.Background(), AddDeps{Root: root, Tools: tools}, AddOptions{From: from, Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Modules, []string{"ledger", "journal"}) || len(tools.calls) != 0 {
		t.Fatalf("plan = %+v, calls %v", report, tools.calls)
	}
	sameTree(t, before, snapshotTree(t, root))

	report, err = Add(context.Background(), AddDeps{Root: root, Tools: tools}, AddOptions{From: from, Group: "books", Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	report.Applied = false
	report, err = Add(context.Background(), AddDeps{Root: root, Tools: tools}, AddOptions{From: from, Group: "books", Apply: true, Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tools.calls, []string{"types", "verify ./modules/records/ledger/... ./modules/books/journal/..."}) {
		t.Fatalf("calls = %v", tools.calls)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "not its default group records") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	journal, err := os.ReadFile(filepath.Join(root, "modules/books/journal/module.go"))
	if err != nil || !strings.Contains(string(journal), `"example.test/product/core/module"`) || !strings.Contains(string(journal), `"example.test/product/modules/books/journal/contracts"`) || strings.Contains(string(journal), "example.test/source") {
		t.Fatalf("imports not rewritten: %v\n%s", err, journal)
	}
	readme, _ := os.ReadFile(filepath.Join(root, "modules/books/journal/README.md"))
	if string(readme) != "Run go test ./modules/books/journal/... for this module.\n" {
		t.Fatalf("README = %q", readme)
	}
	composition, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	// After every installed module (notes included), requirements first.
	if !strings.Contains(string(composition), "accessmodule.Module(),\n\t\tnotesmodule.Module(),\n\t\tledgermodule.Module(),\n\t\tjournalmodule.Module(),\n\t}") {
		t.Fatalf("composition not appended in dependency order:\n%s", composition)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env.example"))
	if string(env) != "APP_NAME=Product\n\n# Ledger (module ledger).\n# LEDGER_CURRENCY=EUR\n" {
		t.Fatalf(".env.example = %q", env)
	}
	after := readLock(t, root)
	if len(after.Retired) != 0 || len(after.Purged) != 0 {
		t.Fatalf("retired/purged records kept: %+v %+v", after.Retired, after.Purged)
	}
	entry := after.Modules["journal"]
	if entry.Origin != "local" || entry.Group != "books" || entry.Version != "1.0.0" || entry.InstalledAt != "2027-02-01" || entry.From != "" || entry.Files["module.go"] == "" {
		t.Fatalf("journal provenance = %+v", entry)
	}
	registry, _ := os.ReadFile(filepath.Join(root, "bootstrap/retired.go"))
	if strings.Contains(string(registry), "journal") || strings.Contains(string(registry), "ledger") {
		t.Fatalf("retired registry not regenerated:\n%s", registry)
	}
}

func TestAddRefusesAndRollsBack(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	root := newProduct(t, productPath, fixtureModules[0], fixtureModules[3])
	before := snapshotTree(t, root)
	from := filepath.Join(source, "modules/records/journal")
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{failVerify: true}}, AddOptions{From: from, Apply: true, Today: "2027-02-01"}); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("failure not reported: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
	// A requirement the source does not offer.
	if err := os.RemoveAll(filepath.Join(source, "modules/records/ledger")); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{From: from, Apply: true}); err == nil || !strings.Contains(err.Error(), "ledger, which journal requires it") {
		t.Fatalf("missing requirement accepted: %v", err)
	}
	// Already installed.
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{From: filepath.Join(source, "modules/content/notes")}); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("installed module accepted: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

// A module that imports another module is refused after copying, before
// anything is installed.
func TestAddRefusesCrossModuleImports(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	writeFile(t, source, "modules/content/notes/bad.go", []byte("package notes\n\nimport _ \"example.test/source/modules/records/ledger/contracts\"\n"))
	root := newProduct(t, productPath, fixtureModules[0], fixtureModules[1])
	before := snapshotTree(t, root)
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{From: filepath.Join(source, "modules/content/notes"), Apply: true}); err == nil || !strings.Contains(err.Error(), "may import only core and itself") {
		t.Fatalf("cross-module import accepted: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

// Review finding 6: a lock changed by another command between planning and
// taking the generator lock is never written over.
func TestCommandsRefuseALockChangedWhilePlanning(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	root := newProduct(t, productPath, fixtureModules[0], fixtureModules[3])
	t.Cleanup(func() { beforeLock = func() {} })
	beforeLock = func() {
		lock := readLock(t, root)
		lock.Modules["other"] = catalogue.LockedModule{Origin: "local", Group: "content"}
		writeLock(t, root, lock)
	}
	_, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{From: filepath.Join(source, "modules/records/ledger"), Apply: true, Today: "2027-02-01"})
	if err == nil || !strings.Contains(err.Error(), "changed while this command was planning") {
		t.Fatalf("stale lock accepted: %v", err)
	}
	if _, ok := readLock(t, root).Modules["other"]; !ok {
		t.Fatal("the other command's lock entry was written over")
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/ledger")); !os.IsNotExist(err) {
		t.Fatal("the refused addition left its folder")
	}
}

// Review finding 2: the re-added version no longer registers a table and a
// grandfathered name. They stay in a leftover retired record (declared in
// bootstrap/retired.go), so stores holding them stay valid and purgeable.
func TestAddKeepsWhatTheNewVersionNoLongerRegisters(t *testing.T) {
	source := newProduct(t, "example.test/source", fixtureModules...)
	root := newProduct(t, productPath, fixtureModules[0], fixtureModules[1], fixtureModules[3])
	lock := readLock(t, root)
	lock.Retired["journal"] = catalogue.RetiredModule{RemovedAt: "2027-01-01",
		Tables:     catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"journal_pages", "journal_drafts"}},
		Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"20270102000000_create_journal_pages", "20270103000000_create_journal_drafts"}},
		Names:      []string{"journal.pages.view", "notify.journal_digest"}}
	lock.Purged = map[string]catalogue.PurgedModule{"journal": {PurgedAt: "2027-01-02", Tables: []string{"journal_archive"}}}
	writeLock(t, root, lock)
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{From: filepath.Join(source, "modules/records/journal"), Apply: true, Today: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	after := readLock(t, root)
	left := after.Retired["journal"]
	if !left.Leftover || !slices.Equal(left.Tables.Tenant, []string{"journal_drafts"}) || !slices.Equal(left.Migrations.Tenant, []string{"20270103000000_create_journal_drafts"}) ||
		!slices.Equal(left.Names, []string{"notify.journal_digest"}) {
		t.Fatalf("leftover record = %+v", left)
	}
	if _, installed := after.Modules["journal"]; !installed || !slices.Equal(after.Purged["journal"].Tables, []string{"journal_archive"}) {
		t.Fatalf("lock = %+v %+v", after.Modules["journal"], after.Purged)
	}
	registry, _ := os.ReadFile(filepath.Join(root, "bootstrap/retired.go"))
	if !strings.Contains(string(registry), `"journal_drafts"`) || !strings.Contains(string(registry), "Leftover:   true") || strings.Contains(string(registry), `"journal_pages"`) {
		t.Fatalf("retired registry:\n%s", registry)
	}

	// Removed again: the leftover joins the new retired record.
	live := func() (map[string]LiveModule, error) {
		all, _ := liveFixture()
		return all, nil
	}
	if _, err := Remove(context.Background(), RemoveDeps{Root: root, Live: live, Tools: &fakeTools{}}, RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-03-01"}); err != nil {
		t.Fatal(err)
	}
	merged := readLock(t, root).Retired["journal"]
	if merged.Leftover || !slices.Equal(merged.Tables.Tenant, []string{"journal_pages", "journal_drafts"}) || !slices.Contains(merged.Names, "notify.journal_digest") {
		t.Fatalf("merged record = %+v", merged)
	}
}

// Review recheck: module:remove and module:move re-read the lock too.
func TestRemoveAndMoveRefuseALockChangedWhilePlanning(t *testing.T) {
	t.Cleanup(func() { beforeLock = func() {} })
	for name, run := range map[string]func(root string) error{
		"remove": func(root string) error {
			_, err := Remove(context.Background(), removeDeps(root, &fakeTools{}), RemoveOptions{Key: "notes", Data: KeepData, Apply: true, Today: "2027-02-01"})
			return err
		},
		"move": func(root string) error {
			_, err := Move(context.Background(), MoveDeps{Root: root, Tools: &fakeTools{}}, MoveOptions{Key: "notes", Group: "extras", Apply: true})
			return err
		},
		"prune": func(root string) error {
			var calls []string
			_, err := Prune(context.Background(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"notes"}, Apply: true})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := newProduct(t, productPath, fixtureModules...)
			beforeLock = func() {
				lock := readLock(t, root)
				lock.Modules["other"] = catalogue.LockedModule{Origin: "local", Group: "content"}
				writeLock(t, root, lock)
			}
			if err := run(root); err == nil || !strings.Contains(err.Error(), "changed while this command was planning") {
				t.Fatalf("stale lock accepted: %v", err)
			}
			if _, ok := readLock(t, root).Modules["other"]; !ok {
				t.Fatal("the other command's lock entry was written over")
			}
		})
	}
}

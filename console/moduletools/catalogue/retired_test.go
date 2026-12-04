package catalogue

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func retiredLock() Lock {
	lock := Lock{Schema: LockSchemaVersion, Source: LockSource{URL: "https://example.test/starter.git", Ref: "v1.0.0"}, ModulePath: "product",
		Modules: map[string]LockedModule{}, Retired: map[string]RetiredModule{}}
	lock.Retired["zeta"] = RetiredModule{RemovedAt: "2027-02-01",
		Tables:     ScopedNames{Installation: []string{}, Tenant: []string{"zeta_parents", "zeta_children"}},
		Migrations: ScopedNames{Installation: []string{}, Tenant: []string{"20270101000000_create_zeta_tables"}}}
	lock.Retired["alpha"] = RetiredModule{RemovedAt: "2027-01-01",
		Tables:     ScopedNames{Installation: []string{"alpha_runs"}, Tenant: []string{}},
		Migrations: ScopedNames{Installation: []string{"20270101000000_create_alpha_runs"}, Tenant: []string{}}}
	return lock
}

func TestRenderRetiredIsDeterministicAndKeepsTableOrder(t *testing.T) {
	first, err := RenderRetired(retiredLock())
	if err != nil {
		t.Fatal(err)
	}
	second, err := RenderRetired(retiredLock())
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("rendering the same lock twice gave different sources")
	}
	source := string(first)
	for _, want := range []string{
		`import "github.com/gorazana/core/database"`,
		`Module:           "alpha"`,
		`Installation:     []string{"alpha_runs"}`,
		// Parents stay before children: purge drops in reverse.
		`Scoped:           []string{"zeta_parents", "zeta_children"}`,
		`ScopedMigrations: []string{"20270101000000_create_zeta_tables"}`,
	} {
		if !strings.Contains(source, want) {
			t.Errorf("rendered source lacks %q:\n%s", want, source)
		}
	}
	if strings.Index(source, `"alpha"`) > strings.Index(source, `"zeta"`) {
		t.Error("retired modules are not rendered in key order")
	}
	retired := Retained(retiredLock())
	if len(retired) != 2 || retired[0].Module != "alpha" || retired[1].Scoped[1] != "zeta_children" {
		t.Fatalf("retired modules = %+v", retired)
	}
}

func TestRenderRetiredForAnEmptyLockReturnsNil(t *testing.T) {
	lock := retiredLock()
	lock.Retired = map[string]RetiredModule{}
	source, err := RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "return nil") || strings.Contains(string(source), "[]database.Retained{") {
		t.Fatalf("empty lock rendered:\n%s", source)
	}
}

func TestRenderRetiredRefusesAnInvalidLock(t *testing.T) {
	lock := retiredLock()
	lock.Retired["alpha"] = RetiredModule{RemovedAt: "2027-01-01", Tables: ScopedNames{Installation: []string{"zeta_parents"}, Tenant: []string{}}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}}
	if _, err := RenderRetired(lock); err == nil {
		t.Fatal("a table retained by two modules was rendered")
	}
}

func TestCheckRetiredSource(t *testing.T) {
	root := t.TempDir()
	lock := retiredLock()
	empty := retiredLock()
	empty.Retired = map[string]RetiredModule{}
	if err := CheckRetiredSource(root, empty); err != nil {
		t.Fatalf("a product without retired data needs no file: %v", err)
	}
	if err := CheckRetiredSource(root, lock); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("missing file error = %v", err)
	}
	purgedOnly := empty
	purgedOnly.Purged = map[string]PurgedModule{"old_notes": {PurgedAt: "2026-12-03", Tables: []string{"old_notes_rows"}}}
	if err := CheckRetiredSource(root, purgedOnly); err == nil || !strings.Contains(err.Error(), "is missing") {
		t.Fatalf("purged backup exclusions lost their required runtime input: %v", err)
	}
	if err := os.Mkdir(filepath.Join(root, "bootstrap"), 0o755); err != nil {
		t.Fatal(err)
	}
	stale, _ := RenderRetired(empty)
	file := filepath.Join(root, "bootstrap", "retired.go")
	if err := os.WriteFile(file, stale, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckRetiredSource(root, lock); err == nil || !strings.Contains(err.Error(), "differs from the retired and purged entries") {
		t.Fatalf("stale file error = %v", err)
	}
	current, _ := RenderRetired(lock)
	if err := os.WriteFile(file, current, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckRetiredSource(root, lock); err != nil {
		t.Fatal(err)
	}
}

func retiredProduct(t *testing.T, lock Lock, registry bool) string {
	t.Helper()
	root := t.TempDir()
	for _, directory := range []string{"modules", "bootstrap"} {
		if err := os.Mkdir(filepath.Join(root, directory), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	encoded, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "modules.lock.json"), append(encoded, '\n'), 0o640); err != nil {
		t.Fatal(err)
	}
	if registry {
		source, err := RenderRetired(lock)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "bootstrap", "retired.go"), source, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func readLock(t *testing.T, root string) Lock {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := DecodeLock(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return lock
}

func TestRemoveRetiredUpdatesTheLockAndTheRegistryTogether(t *testing.T) {
	root := retiredProduct(t, retiredLock(), true)
	original, err := os.Stat(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	changed, err := RemoveRetired(root, "zeta", "2027-03-01")
	if err != nil || !changed {
		t.Fatalf("remove = %v, %v", changed, err)
	}
	lock := readLock(t, root)
	if _, kept := lock.Retired["zeta"]; kept || len(lock.Retired) != 1 {
		t.Fatalf("retired after removal = %v", lock.Retired)
	}
	// Its tenant tables are remembered as purged, so a backup taken before
	// the purge stays restorable; the registry file carries them too.
	if purged := lock.Purged["zeta"]; purged.PurgedAt != "2027-03-01" || !slices.Equal(purged.Tables, []string{"zeta_parents", "zeta_children"}) {
		t.Fatalf("purged record = %+v", lock.Purged)
	}
	source, err := os.ReadFile(filepath.Join(root, "bootstrap", "retired.go"))
	if err != nil || !strings.Contains(string(source), `Scoped:           []string{"zeta_parents", "zeta_children"}`) {
		t.Fatalf("the registry file does not list the purged tables: %v\n%s", err, source)
	}
	// The other record and the registry file follow the lock exactly.
	if err := CheckRetiredSource(root, lock); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "modules.lock.json")); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != original.Mode().Perm() {
		t.Fatalf("lock file mode changed from %v to %v", original.Mode().Perm(), info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(root, "modules", ".starter-generator.lock")); !os.IsNotExist(err) {
		t.Fatal("the generator lock was left behind")
	}
	// Removing it again changes nothing and still leaves a consistent tree.
	changed, err = RemoveRetired(root, "zeta", "2027-03-01")
	if err != nil || changed {
		t.Fatalf("second remove = %v, %v", changed, err)
	}
	if err := CheckRetiredSource(root, readLock(t, root)); err != nil {
		t.Fatal(err)
	}
}

func TestRemoveRetiredRefusesAConcurrentGeneratorAndSymlinks(t *testing.T) {
	root := retiredProduct(t, retiredLock(), true)
	guard := filepath.Join(root, "modules", ".starter-generator.lock")
	if err := os.WriteFile(guard, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRetired(root, "zeta", "2027-03-01"); err == nil || !strings.Contains(err.Error(), "generator lock unavailable") {
		t.Fatalf("a running generator was ignored: %v", err)
	}
	if _, kept := readLock(t, root).Retired["zeta"]; !kept {
		t.Fatal("a refused removal changed the lock")
	}
	// Another generator's lock is never removed.
	if _, err := os.Stat(guard); err != nil {
		t.Fatal("another generator's lock was removed")
	}
	if err := os.Remove(guard); err != nil {
		t.Fatal(err)
	}
	registry := filepath.Join(root, "bootstrap", "retired.go")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere.go")
	if err := os.Rename(registry, elsewhere); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, registry); err != nil {
		t.Skip("symlinks are unavailable")
	}
	if _, err := RemoveRetired(root, "zeta", "2027-03-01"); err == nil || !strings.Contains(err.Error(), "refusing symlink") {
		t.Fatalf("a symlinked registry file was written: %v", err)
	}
	if _, kept := readLock(t, root).Retired["zeta"]; !kept {
		t.Fatal("a refused removal changed the lock")
	}
}

// If the registry file cannot be written, the lock keeps the record: the two
// must never disagree after a failure.
func TestRemoveRetiredRestoresTheLockWhenTheRegistryCannotBeWritten(t *testing.T) {
	root := retiredProduct(t, retiredLock(), false)
	if err := os.Remove(filepath.Join(root, "bootstrap")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bootstrap"), []byte("not a directory"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRetired(root, "zeta", "2027-03-01"); err == nil {
		t.Fatal("removal succeeded without a registry file")
	}
	if _, kept := readLock(t, root).Retired["zeta"]; !kept {
		t.Fatal("the lock lost the record although the registry was not updated")
	}
}

// Empty runtime slices are nil, as generated source expresses them. Lock
// lists remain explicit arrays so absent capture is never inferred from them.
func TestRetainedNormalisesEmptyListsAndOwnsItsSlices(t *testing.T) {
	lock := retiredLock()
	retained := Retained(lock)
	if retained[0].Module != "alpha" || retained[0].Scoped != nil || retained[0].ScopedMigrations != nil || retained[1].Installation != nil {
		t.Fatalf("empty lists were not normalised to nil: %+v", retained)
	}
	retained[0].Installation[0] = "mutated"
	retained[1].Scoped[0] = "mutated"
	retained[1].ScopedMigrations[0] = "mutated"
	if lock.Retired["alpha"].Tables.Installation[0] != "alpha_runs" || lock.Retired["zeta"].Tables.Tenant[0] != "zeta_parents" || lock.Retired["zeta"].Migrations.Tenant[0] != "20270101000000_create_zeta_tables" {
		t.Fatal("runtime inputs alias the persisted lock")
	}
}

func TestLockPurgedRecordIsValidated(t *testing.T) {
	lock := retiredLock()
	lock.Purged = map[string]PurgedModule{"ledger": {PurgedAt: "2027-03-01", Tables: []string{"ledger_accounts"}}}
	if err := lock.Validate(); err != nil {
		t.Fatal(err)
	}
	if got := Retained(lock); got[1].Module != "ledger" || !got[1].Purged || !slices.Equal(got[1].Scoped, []string{"ledger_accounts"}) {
		t.Fatalf("purged tables = %v", got)
	}
	for name, change := range map[string]func(*Lock){
		"no date": func(l *Lock) { l.Purged["ledger"] = PurgedModule{Tables: []string{"ledger_accounts"}} },
		"invalid table": func(l *Lock) {
			l.Purged["ledger"] = PurgedModule{PurgedAt: "2027-03-01", Tables: []string{"Ledger Accounts"}}
		},
		"still retired too": func(l *Lock) {
			l.Purged["ledger"] = PurgedModule{PurgedAt: "2027-03-01", Tables: []string{"zeta_parents"}}
		},
		"reserved key": func(l *Lock) { l.Purged["core"] = l.Purged["ledger"] },
	} {
		broken := retiredLock()
		broken.Purged = map[string]PurgedModule{"ledger": lock.Purged["ledger"]}
		change(&broken)
		if err := broken.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// ADR-21 removed the old mandatory-base set. Ordinary provider modules
	// can retain data after removal; reserved Core identity still fails above.
	for _, key := range []string{"access", "tenancy", "localisation", "settings", "jobs", "notifications", "files", "audit"} {
		broken := retiredLock()
		broken.Purged = map[string]PurgedModule{key: {PurgedAt: "2027-03-01", Tables: []string{key + "_rows"}}}
		if err := broken.Validate(); err != nil {
			t.Errorf("purged provider module %s: %v", key, err)
		}
		broken = retiredLock()
		broken.Retired[key] = RetiredModule{RemovedAt: "2027-01-31", Tables: ScopedNames{Installation: []string{}, Tenant: []string{key + "_rows"}}, Migrations: ScopedNames{Installation: []string{}, Tenant: []string{}}}
		if err := broken.Validate(); err != nil {
			t.Errorf("retired provider module %s: %v", key, err)
		}
	}
	// A lock written before the record existed has no "purged" member.
	encoded, err := json.Marshal(retiredLock())
	if err != nil || bytes.Contains(encoded, []byte("purged")) {
		t.Fatalf("an empty purged record was written: %s %v", encoded, err)
	}
	if _, err := DecodeLock(bytes.NewReader(encoded)); err != nil {
		t.Fatal(err)
	}
}

// Recheck 7: purging a key a second time keeps the first generation's tables.
func TestRemoveRetiredMergesAnEarlierPurgedRecord(t *testing.T) {
	lock := retiredLock()
	lock.Purged = map[string]PurgedModule{"zeta": {PurgedAt: "2026-01-01", Tables: []string{"zeta_legacy", "zeta_parents_old"}}}
	root := retiredProduct(t, lock, true)
	if _, err := RemoveRetired(root, "zeta", "2027-03-01"); err != nil {
		t.Fatal(err)
	}
	if got := readLock(t, root).Purged["zeta"]; got.PurgedAt != "2027-03-01" || !slices.Equal(got.Tables, []string{"zeta_legacy", "zeta_parents_old", "zeta_parents", "zeta_children"}) {
		t.Fatalf("purged record = %+v", got)
	}
}

// ADR-22 R18 keeps observed names in the lock for purge. Runtime retained
// data carries only the storage facts owned by database.Retained.
func TestRetiredNamesRemainInTheLock(t *testing.T) {
	lock := retiredLock()
	zeta := lock.Retired["zeta"]
	zeta.Names = []string{"notify.zeta_digest", "zeta.items.view", "zeta.settings.mode"}
	lock.Retired["zeta"] = zeta
	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := DecodeLock(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(decoded.Retired["zeta"].Names, zeta.Names) || decoded.Retired["alpha"].Names != nil {
		t.Fatalf("names did not survive the lock: %+v", decoded.Retired)
	}
	if strings.Contains(string(encoded), `"alpha":{"removedAt":"2027-01-01","tables":{"landlord":["alpha_runs"],"tenant":[]},"migrations":{"landlord":["20270101000000_create_alpha_runs"],"tenant":[]},"names"`) {
		t.Fatal("an empty names list must be omitted")
	}
	source, err := RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range zeta.Names {
		if strings.Contains(string(source), name) {
			t.Fatalf("purge names were copied into runtime retained storage:\n%s", source)
		}
	}
	for _, bad := range [][]string{{"x", "x"}, {""}, {" padded"}} {
		zeta.Names = bad
		lock.Retired["zeta"] = zeta
		if err := lock.Validate(); err == nil {
			t.Fatalf("accepted names %q", bad)
		}
	}
}

// A leftover record is the only retired record allowed beside an installed key.
func TestLeftoverRecordsNeedTheirInstalledModule(t *testing.T) {
	lock := retiredLock()
	zeta := lock.Retired["zeta"]
	zeta.Leftover = true
	lock.Retired["zeta"] = zeta
	if err := lock.Validate(); err == nil {
		t.Fatal("a leftover record without its installed module was accepted")
	}
	lock.Modules["zeta"] = LockedModule{Origin: "local"}
	if err := lock.Validate(); err != nil {
		t.Fatal(err)
	}
	zeta.Leftover = false
	lock.Retired["zeta"] = zeta
	if err := lock.Validate(); err == nil {
		t.Fatal("an ordinary retired record beside its installed module was accepted")
	}
}

// Review recheck: a generator refuses while an interrupted module command
// is not rolled back; that rollback would undo its work.
func TestRemoveRetiredRefusesWhileAModuleCommandIsInterrupted(t *testing.T) {
	root := retiredProduct(t, retiredLock(), true)
	stage := filepath.Join(root, "modules", ".module-stage-1")
	if err := os.MkdirAll(stage, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, InterruptedJournal), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := RemoveRetired(root, "zeta", "2027-03-01"); err == nil || !strings.Contains(err.Error(), "module:recover") {
		t.Fatalf("a pending journal was ignored: %v", err)
	}
}

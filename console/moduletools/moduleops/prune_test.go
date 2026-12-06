package moduleops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/blocks/labels"
	"github.com/gorazana/core/console/moduletools/catalogue"
)

func readProductLabels(t *testing.T, root string) labels.Product {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, catalogue.ProductLabelsPath))
	if err != nil {
		t.Fatal(err)
	}
	product, err := labels.DecodeProduct(raw)
	if err != nil {
		t.Fatal(err)
	}
	return product
}

func pruneDeps(root string, calls *[]string, verifyErr error) PruneDeps {
	return PruneDeps{Root: root,
		Regenerate: func(context.Context, string) error { *calls = append(*calls, "regenerate"); return nil },
		Verify:     func(context.Context, string) error { *calls = append(*calls, "verify"); return verifyErr }}
}

func TestPruneRemovesCodeOnlyAndMovesInOneSession(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	var calls []string
	profile := catalogue.LockProfile{Key: "sample", Variant: "small", Labels: map[string]catalogue.LabelValue{"notes.labels.note": {En: "Memo"}, "ledger.labels.entry": {En: "Line | Lines"}}, Packs: []string{"sample.codes"}}
	before := snapshotTree(t, root)
	plan, err := Prune(context.Background(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"ledger", "journal"}, Moves: map[string]string{"notes": "work"}, Profile: profile})
	if err != nil {
		t.Fatal(err)
	}
	sameTree(t, before, snapshotTree(t, root))
	text := strings.Join(plan.Steps, "\n")
	for _, want := range []string{"remove journal", "remove ledger", "nothing is retained or purged", "LEDGER_CURRENCY", "move notes: modules/content/notes to modules/work/notes", "record profile sample (small)"} {
		if !strings.Contains(text, want) {
			t.Errorf("plan lacks %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "remove journal") > strings.Index(text, "remove ledger") {
		t.Errorf("dependents must go first:\n%s", text)
	}

	report, err := Prune(context.Background(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"ledger", "journal"}, Moves: map[string]string{"notes": "work"}, Profile: profile, Apply: true})
	if err != nil || !report.Applied {
		t.Fatal(err)
	}
	if strings.Join(calls, ",") != "regenerate,verify" {
		t.Fatalf("calls = %v", calls)
	}
	for _, gone := range []string{"modules/records", "modules/content", "modules/.starter-generator.lock"} {
		if _, err := os.Stat(filepath.Join(root, gone)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s still exists", gone)
		}
	}
	moved, err := os.ReadFile(filepath.Join(root, "modules/work/notes/module.go"))
	if err != nil || !strings.Contains(string(moved), productPath+"/modules/work/notes/contracts") {
		t.Fatalf("moved module imports: %s %v", moved, err)
	}
	lock := readLock(t, root)
	if _, ok := lock.Modules["ledger"]; ok || len(lock.Retired) != 0 || lock.Modules["notes"].Group != "work" {
		t.Fatalf("lock = %+v", lock)
	}
	if lock.Profile.Key != "sample" || lock.Profile.Labels["notes.labels.note"].En != "Memo" {
		t.Fatalf("profile = %+v", lock.Profile)
	}
	// LBL: the profile's words become the product's (config/labels.json).
	product := readProductLabels(t, root)
	if product.Profile != "sample" || product.Variant != "small" || product.Labels["notes.labels.note"]["en"] != "Memo" {
		t.Fatalf("product labels = %+v", product)
	}
	// P3: only the kept modules' words; the lock keeps the whole profile.
	if _, ok := product.Labels["ledger.labels.entry"]; ok || lock.Profile.Labels["ledger.labels.entry"].En == "" {
		t.Fatalf("a removed module's words were written: %+v (lock %+v)", product.Labels, lock.Profile.Labels)
	}
	composition, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if strings.Contains(string(composition), "ledger") || !strings.Contains(string(composition), "modules/work/notes") {
		t.Fatalf("composition:\n%s", composition)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env.example"))
	if strings.Contains(string(env), "LEDGER") {
		t.Fatalf(".env.example keeps the removed key:\n%s", env)
	}
}

func TestPruneRefusesUnsafeSelections(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	var calls []string
	for name, c := range map[string]struct {
		options PruneOptions
		want    string
	}{
		"base":       {PruneOptions{Remove: []string{"access"}}, "protected module"},
		"dependent":  {PruneOptions{Remove: []string{"ledger"}}, "ledger.service"},
		"unknown":    {PruneOptions{Remove: []string{"payroll"}}, "not installed"},
		"move gone":  {PruneOptions{Remove: []string{"notes"}, Moves: map[string]string{"notes": "work"}}, "not kept"},
		"move base":  {PruneOptions{Moves: map[string]string{"access": "work"}}, "keep their group"},
		"group key":  {PruneOptions{Moves: map[string]string{"notes": "ledger"}}, "is a module key"},
		"same group": {PruneOptions{Moves: map[string]string{"notes": "content"}}, "already in group"},
		"bad group":  {PruneOptions{Moves: map[string]string{"notes": "Work"}}, "invalid"},
	} {
		c.options.Apply = true
		if _, err := Prune(context.Background(), pruneDeps(root, &calls, nil), c.options); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
	if len(calls) != 0 {
		t.Fatalf("a refused selection ran %v", calls)
	}

	// A product that has removed modules before has data history: refused.
	lock := readLock(t, root)
	lock.Retired = map[string]catalogue.RetiredModule{"old": {RemovedAt: "2026-11-01", Tables: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"old_rows"}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}}
	writeLock(t, root, lock)
	if _, err := Prune(context.Background(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"notes"}}); err == nil || !strings.Contains(err.Error(), "use module:remove") {
		t.Fatalf("history accepted: %v", err)
	}
}

func TestPruneRollsBackWhenVerificationFails(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	var calls []string
	_, err := Prune(context.Background(), pruneDeps(root, &calls, errors.New("go build failed")), PruneOptions{Remove: []string{"journal"}, Moves: map[string]string{"notes": "work"}, Apply: true})
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

func TestPruneRollsBackWhenInterrupted(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	deps := PruneDeps{Root: root, Regenerate: func(context.Context, string) error { cancel(); return nil }}
	_, err := Prune(ctx, deps, PruneOptions{Remove: []string{"journal"}, Apply: true})
	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("err = %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

// Prune follows the shared session: an interrupted module command is rolled
// back under the generator lock before the module step does its own work.
func TestPruneRecoversAnInterruptedCommandFirst(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	deps := removeDeps(root, nil)
	deps.Tools = &crashTools{}
	func() {
		defer func() { _ = recover() }()
		_, _ = Remove(context.Background(), deps, RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	}()
	crashed(t, root)
	var calls []string
	report, err := Prune(context.Background(), pruneDeps(root, &calls, nil), PruneOptions{Remove: []string{"notes"}, Apply: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "interrupted module command was rolled back") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/journal/module.go")); err != nil {
		t.Fatal("the interrupted removal was not rolled back")
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/content/notes")); !os.IsNotExist(err) {
		t.Fatal("notes was not removed")
	}
}

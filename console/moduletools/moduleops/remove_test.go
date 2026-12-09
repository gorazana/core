package moduleops

import (
	"bytes"
	"encoding/json"
	"github.com/gorazana/core/console/moduletools/catalogue"
	"os/exec"

	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func removeDeps(root string, tools *fakeTools) RemoveDeps {
	return RemoveDeps{Root: root, Tools: tools, ForgetApplied: func(context.Context, []string) error { return nil }}
}

func TestRemovePlanChangesNothing(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	tools := &fakeTools{}
	report, err := Remove(context.Background(), removeDeps(root, tools), RemoveOptions{Key: "journal", Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if report.Applied || len(tools.calls) != 0 {
		t.Fatalf("a plan acted: %+v %v", report, tools.calls)
	}
	if !strings.Contains(strings.Join(report.Steps, "\n"), "needs a choice") {
		t.Fatalf("the plan does not ask for the data choice: %v", report.Steps)
	}
	sameTree(t, before, snapshotTree(t, root))
}

func TestRemoveRefusals(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	for name, test := range map[string]struct {
		options RemoveOptions
		want    string
	}{
		"base module":         {RemoveOptions{Key: "access", Apply: true, Data: KeepData}, "protected"},
		"dependents":          {RemoveOptions{Key: "ledger", Apply: true, Data: KeepData}, "journal"},
		"no data choice":      {RemoveOptions{Key: "journal", Apply: true}, "--keep-data"},
		"not installed":       {RemoveOptions{Key: "payroll", Apply: true, Data: KeepData}, "not installed"},
		"unknown data choice": {RemoveOptions{Key: "journal", Apply: true, Data: "maybe"}, "unknown data choice"},
	} {
		t.Run(name, func(t *testing.T) {
			tools := &fakeTools{}
			if _, err := Remove(context.Background(), removeDeps(root, tools), test.options); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want %q", err, test.want)
			}
			if len(tools.calls) != 0 {
				t.Fatalf("refused removal acted: %v", tools.calls)
			}
		})
	}
	sameTree(t, before, snapshotTree(t, root))
}

func TestRemoveKeepsDataAndRecordsEveryName(t *testing.T) {
	modules := slices.Clone(fixtureModules)
	modules[1].installation = []string{"platform_ledger_rates"}
	root := newProduct(t, productPath, modules...)
	writeFile(t, root, ".env", []byte("LEDGER_CURRENCY=GBP\n"))
	tools := &fakeTools{}
	report, err := Remove(context.Background(), removeDeps(root, tools), RemoveOptions{Key: "ledger", Cascade: true, Data: KeepData, Apply: true, Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(report.Modules, []string{"journal", "ledger"}) {
		t.Fatalf("removal order = %v (dependents first)", report.Modules)
	}
	warnings := strings.Join(report.Warnings, "\n")
	if !strings.Contains(warnings, "notes: removed module ledger provides its optional capability") || !strings.Contains(warnings, ".env still sets LEDGER_CURRENCY") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	if !slices.Equal(tools.calls, []string{"types", "verify "}) {
		t.Fatalf("toolchain calls = %v", tools.calls)
	}
	for _, gone := range []string{"modules/records/ledger", "modules/records/journal", "modules/records"} {
		if _, err := os.Lstat(filepath.Join(root, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists", gone)
		}
	}
	composition, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if strings.Contains(string(composition), "ledger") || strings.Contains(string(composition), "journal") || !strings.Contains(string(composition), "notesmodule.Module(),") {
		t.Fatalf("composition:\n%s", composition)
	}
	env, _ := os.ReadFile(filepath.Join(root, ".env.example"))
	if string(env) != "APP_NAME=Product\n\nAPP_DEBUG=false\n" {
		t.Fatalf(".env.example = %q", env)
	}
	lock := readLock(t, root)
	if _, ok := lock.Modules["ledger"]; ok {
		t.Fatal("ledger still installed in the lock")
	}
	ledger := lock.Retired["ledger"]
	if ledger.RemovedAt != "2027-02-01" || !slices.Equal(ledger.Tables.Tenant, []string{"ledger_accounts", "ledger_entries"}) ||
		!slices.Equal(ledger.Tables.Installation, []string{"platform_ledger_rates"}) || !slices.Equal(ledger.Migrations.Tenant, []string{"20270101000000_create_ledger_tables"}) ||
		!slices.Equal(ledger.Names, []string{"ledger", "ledger.entries.view", "notify.ledger_closed"}) {
		t.Fatalf("ledger retired record = %+v", ledger)
	}
	if !slices.Equal(lock.Retired["journal"].Names, []string{"journal.pages.view"}) {
		t.Fatalf("journal retired record = %+v", lock.Retired["journal"])
	}
	registry, _ := os.ReadFile(filepath.Join(root, "bootstrap/retired.go"))
	if strings.Contains(string(registry), `"notify.ledger_closed"`) || !strings.Contains(string(registry), `"journal_pages"`) {
		t.Fatalf("retired registry:\n%s", registry)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "modules"))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Fatalf("left %s behind", entry.Name())
		}
	}
}

func TestRemoveAsksOnATerminal(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	answers := []string{"perhaps", "keep"}
	var questions []string
	deps := removeDeps(root, &fakeTools{})
	deps.Ask = func(question string) (string, error) {
		questions = append(questions, question)
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}
	if _, err := Remove(context.Background(), deps, RemoveOptions{Key: "journal", Apply: true, Today: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	if len(questions) != 2 || !strings.Contains(questions[0], "Keep or delete the data of journal") {
		t.Fatalf("questions = %v", questions)
	}
	if _, ok := readLock(t, root).Retired["journal"]; !ok {
		t.Fatal("keep was not recorded")
	}
}

func TestRemoveRollsBackWhenVerificationFails(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	tools := &fakeTools{failVerify: true}
	_, err := Remove(context.Background(), removeDeps(root, tools), RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("verification failure not reported: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

// purgeChild stands in for the module:purge child: like the real command on
// a removed module, it finds the module's retired record (it is no longer
// installed, ADR-23 R61.7.2), deletes the data and moves the record to
// "purged".
func purgeChild(t *testing.T, root string) func([]string) error {
	return func(args []string) error {
		key := args[1]
		lock := readLock(t, root)
		if _, installed := lock.Modules[key]; installed {
			return errors.New(key + " is installed: remove it first")
		}
		if _, retired := lock.Retired[key]; !retired {
			return errors.New(key + " has no retired record")
		}
		if _, err := os.Lstat(filepath.Join(root, "modules/records", key)); !os.IsNotExist(err) {
			return errors.New(key + " code is still in the tree")
		}
		_, err := catalogue.RemoveRetired(root, key, "2027-02-01")
		return err
	}
}

// --purge-data on an installed module: the removal completes first, then
// module:purge purges the now-retired record, in one command, leaving the
// tables recorded as purged and no retired record.
func TestRemovePurgeDataRemovesThenPurges(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	tools := &fakeTools{}
	tools.artisan = purgeChild(t, root)
	report, err := Remove(context.Background(), removeDeps(root, tools), RemoveOptions{Key: "journal", Data: DeleteData, Apply: true, Today: "2027-02-01", PurgeArgs: []string{"--no-snapshot"}, Confirm: "purge journal"})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tools.calls, []string{"types", "verify ", "artisan module:purge journal --apply --purge-files --no-snapshot --no-interaction --confirm=purge journal"}) {
		t.Fatalf("calls = %v; want the purge after the removal", tools.calls)
	}
	lock := readLock(t, root)
	if _, installed := lock.Modules["journal"]; installed {
		t.Fatal("journal is still installed")
	}
	if _, retired := lock.Retired["journal"]; retired || !slices.Equal(lock.Purged["journal"].Tables, []string{"journal_pages"}) {
		t.Fatalf("lock after purge-data = %+v %+v", lock.Retired, lock.Purged)
	}
	if !report.Applied || !strings.Contains(strings.Join(report.Steps, "\n"), "deleted its retained data") {
		t.Fatalf("report = %+v", report)
	}
}

// A purge that does not complete leaves the removal done and names the
// exact command that finishes it.
func TestRemovePurgeDataFailureKeepsTheRemovalAndNamesTheRetry(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	tools := &fakeTools{artisan: func([]string) error { return errors.New("exit status 1") }}
	report, err := Remove(context.Background(), removeDeps(root, tools), RemoveOptions{Key: "journal", Data: DeleteData, Apply: true, Today: "2027-02-01", PurgeArgs: []string{"--no-snapshot", "--no-interaction"}, Confirm: "purge journal"})
	if err == nil || !strings.Contains(err.Error(), "journal removed and its data kept as a retired record, but module:purge journal did not complete: exit status 1") ||
		!strings.Contains(err.Error(), "run module:purge journal --apply --purge-files --no-snapshot to finish the purge") {
		t.Fatalf("failed purge not reported with its retry: %v", err)
	}
	if !report.Applied {
		t.Fatal("the removal was not reported as done")
	}
	lock := readLock(t, root)
	if _, installed := lock.Modules["journal"]; installed {
		t.Fatal("the removal was rolled back")
	}
	if _, retired := lock.Retired["journal"]; !retired {
		t.Fatal("the retired record the retry purges is missing")
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/journal")); !os.IsNotExist(err) {
		t.Fatal("the module code came back")
	}
}

func TestRemoveRefusesWhileOtherFilesNameTheModule(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	writeFile(t, root, "scripts/check.sh", []byte("#!/bin/sh\ngo test ./modules/records/journal/...\n"))
	writeFile(t, root, "core/resources/js/app.ts", []byte("import x from '@journal/pages'\n"))
	writeFile(t, root, "docs/journal.md", []byte("See modules/records/journal.\n"))
	_, err := Remove(context.Background(), removeDeps(root, &fakeTools{}), RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	if err == nil || !strings.Contains(err.Error(), "scripts/check.sh:2") || !strings.Contains(err.Error(), "core/resources/js/app.ts:1") || strings.Contains(err.Error(), "docs/") {
		t.Fatalf("references not refused precisely: %v", err)
	}
}

// Review finding 5: a scripted cascade with --purge-data confirms once and
// gives each module's purge its own confirmation.
func TestRemoveCascadePurgeConfirmsEveryModule(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	options := RemoveOptions{Key: "ledger", Cascade: true, Data: DeleteData, Apply: true, Today: "2027-02-01", PurgeArgs: []string{"--no-snapshot", "--no-interaction"}}
	tools := &fakeTools{}
	if _, err := Remove(context.Background(), removeDeps(root, tools), options); err == nil || !strings.Contains(err.Error(), `--confirm "purge ledger"`) || len(tools.calls) != 0 {
		t.Fatalf("an unconfirmed cascade purge was accepted: %v %v", err, tools.calls)
	}
	options.Confirm = "purge journal"
	if _, err := Remove(context.Background(), removeDeps(root, tools), options); err == nil || len(tools.calls) != 0 {
		t.Fatalf("a wrong confirmation was accepted: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
	options.Confirm = "purge ledger"
	tools.artisan = purgeChild(t, root)
	if _, err := Remove(context.Background(), removeDeps(root, tools), options); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tools.calls[2:], []string{
		"artisan module:purge journal --apply --purge-files --no-snapshot --no-interaction --confirm=purge journal",
		"artisan module:purge ledger --apply --purge-files --no-snapshot --no-interaction --confirm=purge ledger",
	}) {
		t.Fatalf("calls = %v", tools.calls)
	}
}

// cancelTools cancels the command's context during the verification, as a
// Ctrl-C does, and returns what the cancelled tool returns.
type cancelTools struct {
	fakeTools
	cancel context.CancelFunc
}

func (c *cancelTools) Verify(ctx context.Context, root string, packages []string) error {
	c.cancel()
	<-ctx.Done()
	return ctx.Err()
}

// Review finding 1: an interrupt during the verification rolls back.
func TestRemoveInterruptedDuringVerifyRollsBack(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	ctx, cancel := context.WithCancel(context.Background())
	tools := &cancelTools{cancel: cancel}
	deps := removeDeps(root, nil)
	deps.Tools = tools
	_, err := Remove(ctx, deps, RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("not reported as interrupted: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
}

// crashTools stops the command in the middle of its verification as a
// killed process would: no deferred rollback runs.
type crashTools struct{ fakeTools }

func (crashTools) Verify(context.Context, string, []string) error { panic("synthetic crash") }

// Review finding 1: a crash leaves a journal; module:doctor sees it, and the
// next module command (or module:recover) rolls the tree back first.
func TestInterruptedRemovalIsRecoveredFromItsJournal(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	deps := removeDeps(root, nil)
	deps.Tools = &crashTools{}
	func() {
		defer func() { _ = recover() }()
		_, _ = Remove(context.Background(), deps, RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	}()
	journals, _ := catalogue.PendingJournals(root)
	if len(journals) != 1 {
		t.Fatal("no journal was left by the crash")
	}
	// While its holder may still be running, nothing touches it.
	if _, err := Remove(context.Background(), removeDeps(root, &fakeTools{}), RemoveOptions{Key: "notes", Data: KeepData, Apply: true, Today: "2027-02-01"}); err == nil || !strings.Contains(err.Error(), "generator lock is held") {
		t.Fatalf("a live holder's journal was recovered: %v", err)
	}
	crashed(t, root)
	if _, err := os.Lstat(filepath.Join(root, "modules/records/journal")); !os.IsNotExist(err) {
		t.Fatal("the crash did not happen mid-removal")
	}
	// The next command rolls it back first, then does its own work.
	report, err := Remove(context.Background(), removeDeps(root, &fakeTools{}), RemoveOptions{Key: "notes", Data: KeepData, Apply: true, Today: "2027-02-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Warnings, "\n"), "interrupted module command was rolled back") {
		t.Fatalf("warnings = %v", report.Warnings)
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/journal/module.go")); err != nil {
		t.Fatal("journal was not restored")
	}
	if _, retired := readLock(t, root).Retired["journal"]; retired {
		t.Fatal("the interrupted removal's lock change survived")
	}
	_ = before
}

func TestRecoverRestoresTheTreeExactly(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	before := snapshotTree(t, root)
	deps := removeDeps(root, nil)
	deps.Tools = &crashTools{}
	func() {
		defer func() { _ = recover() }()
		_, _ = Remove(context.Background(), deps, RemoveOptions{Key: "ledger", Cascade: true, Data: KeepData, Apply: true, Today: "2027-02-01"})
	}()
	crashed(t, root)
	notes, err := Recover(root, false)
	if err != nil || len(notes) != 1 {
		t.Fatalf("recover: %v %v", notes, err)
	}
	sameTree(t, before, snapshotTree(t, root))
	if notes, err := Recover(root, false); err != nil || len(notes) != 0 {
		t.Fatalf("second recover: %v %v", notes, err)
	}
}

// Review finding (b): on a terminal the confirmation is asked by module:remove
// itself; the purge child never reads the terminal.
func TestRemovePurgeDataAsksInTheParent(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	tools := &fakeTools{}
	deps := removeDeps(root, tools)
	var asked []string
	deps.Ask = func(question string) (string, error) { asked = append(asked, question); return "purge journal", nil }
	if _, err := Remove(context.Background(), deps, RemoveOptions{Key: "journal", Data: DeleteData, Apply: true, Today: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || tools.calls[len(tools.calls)-1] != "artisan module:purge journal --apply --purge-files --no-interaction --confirm=purge journal" {
		t.Fatalf("asked %v, calls %v", asked, tools.calls)
	}
}

func TestJournalHolderChild(t *testing.T) {
	if os.Getenv("GORAZANA_TEST_JOURNAL_CHILD") == "1" {
		if err := json.NewEncoder(os.Stdout).Encode(self()); err != nil {
			t.Fatal(err)
		}
	}
}

// crashed makes the generator lock look like the crashed process's: same
// host and boot, a PID that has exited.
func crashed(t *testing.T, root string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestJournalHolderChild$")
	cmd.Env = append(os.Environ(), "GORAZANA_TEST_JOURNAL_CHILD=1")
	output, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var dead holder
	if err := json.NewDecoder(bytes.NewReader(output)).Decode(&dead); err != nil {
		t.Fatal(err)
	}
	encoded, _ := json.Marshal(dead)
	writeFile(t, root, "modules/"+generatorLock, encoded)
}

// Review recheck (d): a holder on another host or container is never
// rolled back; an owned file changed since the crash is never overwritten.
func TestRecoverRefusesAnotherHostAndLaterEdits(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	deps := removeDeps(root, nil)
	deps.Tools = &crashTools{}
	func() {
		defer func() { _ = recover() }()
		_, _ = Remove(context.Background(), deps, RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"})
	}()
	elsewhere := holder{Host: "another-container", Boot: "x", PID: 1}
	encoded, _ := json.Marshal(elsewhere)
	writeFile(t, root, "modules/"+generatorLock, encoded)
	if _, err := Recover(root, false); err == nil || !strings.Contains(err.Error(), "process 1 on another-container") {
		t.Fatalf("a command on another host was rolled back: %v", err)
	}
	crashed(t, root)
	writeFile(t, root, "tygo.yaml", []byte("packages: [edited later]\n"))
	if _, err := Recover(root, false); err == nil || !strings.Contains(err.Error(), "tygo.yaml changed since") {
		t.Fatalf("a later edit would be overwritten: %v", err)
	}
	if journals, _ := catalogue.PendingJournals(root); len(journals) != 1 {
		t.Fatal("the refused recovery dropped the journal")
	}
	if notes, err := Recover(root, true); err != nil || len(notes) != 1 {
		t.Fatalf("forced recovery: %v %v", notes, err)
	}
	if _, err := os.Lstat(filepath.Join(root, "modules/records/journal/module.go")); err != nil {
		t.Fatal("forced recovery did not restore the module")
	}
}

// P3: module:remove drops the removed module's words from config/labels.json
// when they are still the recorded profile's; words the developer changed
// and other modules' words stay.
func TestRemoveDropsTheRemovedModulesProfileWords(t *testing.T) {
	root := newProduct(t, productPath, fixtureModules...)
	lock := readLock(t, root)
	lock.Profile = catalogue.LockProfile{Key: "sample", Variant: "small", Packs: []string{}, Labels: map[string]catalogue.LabelValue{
		"journal.labels.page": {En: "Leaf | Leaves", Fr: "Feuille | Feuilles"},
		"journal.labels.note": {En: "Memo | Memos"},
		"ledger.labels.entry": {En: "Line | Lines"},
	}}
	writeLock(t, root, lock)
	writeFile(t, root, catalogue.ProductLabelsPath, []byte(`{"schema":1,"profile":"sample","variant":"small","labels":{
		"journal.labels.page":{"en":"Leaf | Leaves","fr":"Feuille | Feuilles"},
		"journal.labels.note":{"en":"My memo | My memos"},
		"ledger.labels.entry":{"en":"Line | Lines"}}}`))
	if _, err := Remove(context.Background(), removeDeps(root, &fakeTools{}), RemoveOptions{Key: "journal", Data: KeepData, Apply: true, Today: "2027-02-01"}); err != nil {
		t.Fatal(err)
	}
	words := readProductLabels(t, root).Labels
	if _, ok := words["journal.labels.page"]; ok {
		t.Fatal("the removed module's profile word stayed")
	}
	if words["journal.labels.note"]["en"] != "My memo | My memos" || words["ledger.labels.entry"]["en"] != "Line | Lines" {
		t.Fatalf("the developer's word or another module's word was dropped: %+v", words)
	}
}

func TestRemoveForgetsAppliedVersionsOnlyAfterVerification(t *testing.T) {
	for _, fail := range []bool{false, true} {
		root := newProduct(t, productPath, fixtureModules...)
		tools := &fakeTools{failVerify: fail}
		deps := removeDeps(root, tools)
		var forgotten []string
		deps.ForgetApplied = func(_ context.Context, keys []string) error {
			if len(tools.calls) == 0 || tools.calls[len(tools.calls)-1] != "verify " {
				t.Fatalf("forgot before verification: %v", tools.calls)
			}
			forgotten = slices.Clone(keys)
			return nil
		}
		report, err := Remove(context.Background(), deps, RemoveOptions{Key: "journal", Apply: true, Data: KeepData, Today: "2027-03-01"})
		if fail {
			if err == nil || len(forgotten) != 0 {
				t.Fatalf("failed verification forgot rows: %v %v", err, forgotten)
			}
		} else if err != nil || !report.Applied || !slices.Equal(forgotten, []string{"journal"}) {
			t.Fatalf("remove did not forget exact keys: %v %v", err, forgotten)
		}
	}
}

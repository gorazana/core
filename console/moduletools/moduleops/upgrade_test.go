package moduleops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

func file(data string) treeFile { return treeFile{data: []byte(data), mode: 0o644} }

// The merge decides each file from the three trees; local edits are never
// replaced, and a file both sides changed in the same lines is a conflict.
func TestMergeTreesKeepsLocalEditsAndFindsConflicts(t *testing.T) {
	needGit(t)
	base := map[string]treeFile{
		"same.go": file("a\n"), "local.go": file("a\n"), "upstream.go": file("a\n"), "both.md": file("one\ntwo\nthree\nfour\nfive\n"),
		"clash.md": file("one\n"), "gone.go": file("a\n"), "gone-edited.go": file("a\n"), "deleted-here.go": file("a\n"),
		"equal.go": file("a\n"), "image.png": file("\x00a"),
	}
	local := map[string]treeFile{
		"same.go": file("a\n"), "local.go": file("a\nlocal\n"), "upstream.go": file("a\n"), "both.md": file("ONE\ntwo\nthree\nfour\nfive\n"),
		"clash.md": file("mine\n"), "gone.go": file("a\n"), "gone-edited.go": file("edited\n"), "equal.go": file("b\n"),
		"image.png": file("\x00b"), "mine.go": file("new\n"),
	}
	upstream := map[string]treeFile{
		"same.go": file("a\n"), "local.go": file("a\n"), "upstream.go": file("a\nupstream\n"), "both.md": file("one\ntwo\nthree\nfour\nFIVE\n"),
		"clash.md": file("theirs\n"), "deleted-here.go": file("changed\n"), "equal.go": file("b\n"), "image.png": file("\x00c"),
		"new.go": file("new\n"),
	}
	merges, err := mergeTrees(context.Background(), base, local, upstream, gitMerge, [3]string{"local", "baseline 1.0.0", "upstream 1.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]fileMerge{}
	for _, item := range merges {
		got[item.Path] = item
	}
	want := map[string]string{
		"local.go": mergeKeep, "upstream.go": mergeUpdate, "both.md": mergeMerged, "clash.md": mergeConflict, "gone.go": mergeDelete,
		"gone-edited.go": mergeConflict, "deleted-here.go": mergeConflict, "equal.go": mergeSame, "image.png": mergeConflict, "new.go": mergeAdd, "mine.go": mergeKeep,
	}
	if len(got) != len(want) {
		t.Errorf("merges = %+v", merges)
	}
	for name, action := range want {
		if got[name].Action != action {
			t.Errorf("%s: %s, want %s (%s)", name, got[name].Action, action, got[name].Reason)
		}
	}
	for _, untouched := range []string{"same.go"} {
		if _, listed := got[untouched]; listed {
			t.Errorf("%s needs no change but is listed", untouched)
		}
	}
	if string(got["both.md"].data) != "ONE\ntwo\nthree\nfour\nFIVE\n" {
		t.Errorf("merged = %q", got["both.md"].data)
	}
	clash := string(got["clash.md"].data)
	if !strings.Contains(clash, markerLocal+"\nmine\n") || !strings.Contains(clash, "||||||| baseline 1.0.0\none\n") || !strings.Contains(clash, "theirs\n"+markerUpstream) {
		t.Errorf("markers = %q", clash)
	}
	if got["gone-edited.go"].write || got["deleted-here.go"].write || string(got["deleted-here.go"].sidecar) != "changed\n" || string(got["image.png"].sidecar) != "\x00c" {
		t.Errorf("non-text conflicts must leave the local file and keep the upstream one aside: %+v", got)
	}
	if got := conflicts(merges); strings.Join(got, ",") != "clash.md,deleted-here.go,gone-edited.go,image.png" {
		t.Errorf("conflicts = %v", got)
	}
}

func reindex(t *testing.T, root string) {
	t.Helper()
	index, err := catalogue.BuildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := catalogue.EncodeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, catalogue.IndexFile, encoded)
}

// release commits the starter checkout and tags it, then pushes the tag to
// the bare release repository.
func release(t *testing.T, source, bare, tag string) {
	t.Helper()
	reindex(t, source)
	git(t, source, "add", "-A")
	git(t, source, "commit", "--quiet", "--allow-empty", "-m", tag)
	git(t, source, "tag", tag)
	git(t, source, "push", "--quiet", bare, tag)
}

// upgradeFixture is a starter release v1.0.0 and a product that added ledger
// from it.
func upgradeFixture(t *testing.T) (source, bare, product string) {
	t.Helper()
	needGit(t)
	source = newStarter(t, "example.test/starter")
	writeFile(t, source, "catalogue/records/ledger/README.md", []byte("# Ledger\n\nIntro.\n\nRun go test ./catalogue/records/ledger/... for this module.\n\nEnd.\n"))
	git(t, source, "init", "--quiet")
	bare = filepath.Join(t.TempDir(), "starter.git")
	git(t, source, "init", "--quiet", "--bare", bare)
	git(t, bare, "config", "uploadpack.allowFilter", "true")
	git(t, bare, "config", "uploadpack.allowAnySHA1InWant", "true")
	release(t, source, bare, "v1.0.0")
	product = newProduct(t, productPath, fixtureModules[0])
	lock := readLock(t, product)
	lock.Source = catalogue.LockSource{URL: bare, Ref: "v1.0.0"}
	writeLock(t, product, lock)
	if _, err := Add(context.Background(), AddDeps{Root: product, Tools: &fakeTools{}}, AddOptions{Key: "ledger", Group: "records", Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	return source, bare, product
}

func setVersion(t *testing.T, root, folder, version string) {
	t.Helper()
	name := folder + "/module.json"
	var manifest map[string]any
	if err := json.Unmarshal([]byte(readText(t, root, name)), &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["version"] = version
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, name, append(encoded, '\n'))
}

func TestUpdateMergesANewReleaseAndKeepsLocalEdits(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ctx := context.Background()
	// v1.1.0 changes the README's last paragraph, adds a file and an input.
	ledger := "catalogue/records/ledger"
	writeFile(t, source, ledger+"/README.md", []byte(strings.Replace(readText(t, source, ledger+"/README.md"), "End.", "End, revised upstream.", 1)))
	writeFile(t, source, ledger+"/contracts/extra.go", []byte("package contracts\n\n// Extra arrives in 1.1.0.\ntype Extra interface{}\n"))
	setVersion(t, source, ledger, "1.1.0")
	release(t, source, bare, "v1.1.0")

	// Local edits: the README's intro and contracts.go.
	installed := "modules/records/ledger"
	writeFile(t, product, installed+"/README.md", []byte(strings.Replace(readText(t, product, installed+"/README.md"), "Intro.", "Intro, edited here.", 1)))
	contracts := readText(t, product, installed+"/contracts/contracts.go") + "\n// Local addition.\n"
	writeFile(t, product, installed+"/contracts/contracts.go", []byte(contracts))

	status, err := Status(ctx, product, StatusOptions{To: "v1.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	ledgerStatus := status.Modules[1]
	if ledgerStatus.Key != "ledger" || ledgerStatus.Update != "available" || ledgerStatus.Available != "1.1.0" ||
		strings.Join(ledgerStatus.Modified, ",") != "README.md,contracts/contracts.go" || status.Modules[0].Update != "base" || status.Docs != "current" {
		t.Fatalf("status = %+v", status)
	}

	local, err := Diff(ctx, product, DiffOptions{Key: "ledger"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(local, "+Intro, edited here.") || !strings.Contains(local, "+// Local addition.") || strings.Contains(local, "revised upstream") {
		t.Fatalf("local diff:\n%s", local)
	}
	upstream, err := Diff(ctx, product, DiffOptions{Key: "ledger", Upstream: true, To: "v1.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(upstream, "+End, revised upstream.") || !strings.Contains(upstream, "b/contracts/extra.go") || strings.Contains(upstream, "edited here") {
		t.Fatalf("upstream diff:\n%s", upstream)
	}

	tools := &fakeTools{}
	before := snapshotTree(t, product)
	plan, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Today: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	sameWithoutCache(t, before, snapshotTree(t, product))
	steps := strings.Join(plan.Steps, "\n")
	for _, want := range []string{"ledger: 1.0.0 -> 1.1.0", "merge modules/records/ledger/README.md", "keep modules/records/ledger/contracts/contracts.go (local edit kept)", "add modules/records/ledger/contracts/extra.go"} {
		if !strings.Contains(steps, want) {
			t.Errorf("plan lacks %q:\n%s", want, steps)
		}
	}

	report, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Applied || strings.Join(tools.calls, ";") != "types;verify ./modules/records/ledger/..." {
		t.Fatalf("report = %+v, calls %v", report, tools.calls)
	}
	readme := readText(t, product, installed+"/README.md")
	if !strings.Contains(readme, "Intro, edited here.") || !strings.Contains(readme, "End, revised upstream.") {
		t.Fatalf("README not merged:\n%s", readme)
	}
	if readText(t, product, installed+"/contracts/contracts.go") != contracts {
		t.Fatal("the local edit of contracts.go was not kept")
	}
	if !strings.Contains(readText(t, product, installed+"/contracts/extra.go"), "type Extra") {
		t.Fatal("the new upstream file was not added")
	}
	lock := readLock(t, product)
	got := lock.Modules["ledger"]
	if got.Version != "1.1.0" || got.Source.Ref != "v1.1.0" || got.InstalledAt != "2026-12-01" || got.Origin != "catalogue" || got.From != ledger {
		t.Fatalf("lock = %+v", got)
	}
	// The new baseline is the upstream version: local edits stay "modified".
	after, err := Status(ctx, product, StatusOptions{To: "v1.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	if s := after.Modules[1]; s.Update != "current" || strings.Join(s.Modified, ",") != "README.md,contracts/contracts.go" || len(s.Added) != 0 || after.Docs != "current" {
		t.Fatalf("status after = %+v", after.Modules[1])
	}
	if doc := readText(t, product, catalogue.ModulesDocPath); !strings.Contains(doc, "| ledger | Ledger | 1.1.0 | catalogue |") {
		t.Fatalf("docs:\n%s", doc)
	}
	// Up to date: nothing to do.
	again, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
	if err != nil || again.Applied || !strings.Contains(strings.Join(again.Steps, "\n"), "already at 1.1.0") {
		t.Fatalf("second update = %+v, %v", again, err)
	}
}

// sameWithoutCache compares trees, leaving out the catalogue cache a plan
// may fill.
func sameWithoutCache(t *testing.T, before, after map[string]string) {
	t.Helper()
	strip := func(tree map[string]string) map[string]string {
		out := map[string]string{}
		for name, data := range tree {
			if !strings.HasPrefix(name, CatalogueCache+"/") {
				out[name] = data
			}
		}
		return out
	}
	sameTree(t, strip(before), strip(after))
}

func TestUpdateRefusesConflictsUnlessMarkersAreAskedFor(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ctx := context.Background()
	ledger, installed := "catalogue/records/ledger", "modules/records/ledger"
	writeFile(t, source, ledger+"/README.md", []byte(strings.Replace(readText(t, source, ledger+"/README.md"), "Intro.", "Intro from upstream.", 1)))
	setVersion(t, source, ledger, "1.2.0")
	release(t, source, bare, "v1.2.0")
	writeFile(t, product, installed+"/README.md", []byte(strings.Replace(readText(t, product, installed+"/README.md"), "Intro.", "Intro, edited here.", 1)))

	tools := &fakeTools{}
	before := snapshotTree(t, product)
	plan, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.2.0"})
	if err != nil || !strings.Contains(strings.Join(plan.Warnings, "\n"), "modules/records/ledger/README.md") {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.2.0", Apply: true, Today: "2026-12-01"}); err == nil ||
		!strings.Contains(err.Error(), "Nothing was changed") || !strings.Contains(err.Error(), "--conflicts=markers") {
		t.Fatalf("conflict accepted: %v", err)
	}
	sameWithoutCache(t, before, snapshotTree(t, product))
	if len(tools.calls) != 0 {
		t.Fatalf("calls = %v", tools.calls)
	}

	// Markers: the update is written, verification waits for --continue.
	report, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.2.0", Conflicts: ConflictsMarkers, Apply: true, Today: "2026-12-01"})
	if err != nil {
		t.Fatal(err)
	}
	readme := readText(t, product, installed+"/README.md")
	if !report.Applied || len(tools.calls) != 0 || !strings.Contains(strings.ReplaceAll(readme, "\r\n", "\n"), markerLocal+"\n") || !strings.Contains(readme, "Intro from upstream.") {
		t.Fatalf("report = %+v, calls %v, README:\n%s", report, tools.calls, readme)
	}
	if readLock(t, product).Modules["ledger"].Version != "1.0.0" {
		t.Fatal("the lock changed version before a successful observation")
	}
	status, err := Status(ctx, product, StatusOptions{})
	if err != nil || strings.Join(status.Modules[1].Pending, ",") != "README.md" {
		t.Fatalf("status = %+v, %v", status, err)
	}
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.2.0", Apply: true}); err == nil || !strings.Contains(err.Error(), "--continue") {
		t.Fatalf("a second update while one is pending: %v", err)
	}
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, Continue: true, Apply: true}); err == nil || !strings.Contains(err.Error(), "conflict markers") {
		t.Fatalf("continue with markers: %v", err)
	}
	writeFile(t, product, installed+"/README.md", []byte(strings.Replace(readText(t, source, ledger+"/README.md"), "catalogue/records/ledger", installed, 1)))
	done, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, Continue: true, Apply: true})
	if err != nil || !done.Applied || strings.Join(tools.calls, ";") != "types;verify ./modules/records/ledger/..." {
		t.Fatalf("continue = %+v, %v (calls %v)", done, err, tools.calls)
	}
	if _, err := os.Stat(pendingFile(product, "ledger")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the pending record stays")
	}
	if s, _ := Status(ctx, product, StatusOptions{To: "v1.2.0"}); s.Modules[1].Update != "current" || len(s.Modules[1].Modified) != 0 {
		t.Fatalf("status after resolving = %+v", s.Modules[1])
	}
}

// A module updated to a later release must not be taken back by an update
// against an older one (such as the product's starter release, which
// module:status --fetch and a bare module:update use).
func TestUpdateRefusesADowngradeAndStatusReportsIt(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ctx := context.Background()
	ledger := "catalogue/records/ledger"
	writeFile(t, source, ledger+"/contracts/extra.go", []byte("package contracts\n\n// Extra arrives in 1.1.0.\ntype Extra interface{}\n"))
	setVersion(t, source, ledger, "1.1.0")
	release(t, source, bare, "v1.1.0")
	tools := &fakeTools{}
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	// The lock's starter release is still v1.0.0.
	for _, options := range []StatusOptions{{Fetch: true}, {To: "v1.0.0"}} {
		status, err := Status(ctx, product, options)
		if err != nil {
			t.Fatal(err)
		}
		if s := status.Modules[1]; s.Key != "ledger" || s.Update != "ahead" || s.Available != "1.0.0" || !strings.Contains(s.Reason, "does not downgrade") {
			t.Fatalf("status %+v = %+v", options, s)
		}
		var text strings.Builder
		if err := status.Write(&text, false); err != nil || !strings.Contains(text.String(), "ledger\t1.1.0\tcatalogue\tahead (1.0.0): the installed 1.1.0 is newer") {
			t.Fatalf("status text:\n%s", text.String())
		}
	}
	before := snapshotTree(t, product)
	calls := len(tools.calls)
	for _, options := range []UpdateOptions{{Keys: []string{"ledger"}}, {Keys: []string{"ledger"}, Apply: true}, {Keys: []string{"ledger"}, To: "v1.0.0", Apply: true}} {
		if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, options); err == nil ||
			!strings.Contains(err.Error(), "offers 1.0.0, older than the installed 1.1.0") || !strings.Contains(err.Error(), bare+"#v1.1.0") {
			t.Fatalf("update %+v: %v", options, err)
		}
	}
	sameWithoutCache(t, before, snapshotTree(t, product))
	if len(tools.calls) != calls || readLock(t, product).Modules["ledger"].Version != "1.1.0" {
		t.Fatalf("a refused downgrade acted: calls %v", tools.calls)
	}
	// The release it came from is current.
	if status, err := Status(ctx, product, StatusOptions{To: "v1.1.0"}); err != nil || status.Modules[1].Update != "current" {
		t.Fatalf("status v1.1.0 = %+v, %v", status, err)
	}
}

func TestUpdateRollsBackWhenVerificationFails(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ledger := "catalogue/records/ledger"
	writeFile(t, source, ledger+"/contracts/extra.go", []byte("package contracts\n"))
	setVersion(t, source, ledger, "1.1.0")
	release(t, source, bare, "v1.1.0")
	before := snapshotTree(t, product)
	_, err := Update(context.Background(), UpdateDeps{Root: product, Tools: &fakeTools{failVerify: true}}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err = %v", err)
	}
	sameWithoutCache(t, before, snapshotTree(t, product))
}

func TestUpdateRefusesBaseModulesAndAnUnknownBaseline(t *testing.T) {
	_, _, product := upgradeFixture(t)
	ctx := context.Background()
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"access"}}); err == nil || !strings.Contains(err.Error(), "updated with the starter") {
		t.Fatalf("base module: %v", err)
	}
	// The recorded sources no longer give the installed bytes.
	lock := readLock(t, product)
	ledger := lock.Modules["ledger"]
	ledger.Files["README.md"] = "sha256:" + strings.Repeat("0", 64)
	lock.Modules["ledger"] = ledger
	writeLock(t, product, lock)
	if _, err := Diff(ctx, product, DiffOptions{Key: "ledger"}); err == nil || !errors.Is(err, errNoBaseline) || !strings.Contains(err.Error(), "--base") {
		t.Fatalf("unknown baseline: %v", err)
	}
}

// docs/modules.md is the same bytes for the same lock and manifests,
// whatever the map order, and module:docs --check reports a stale page.
func TestModulesDocIsDeterministicAndCheckable(t *testing.T) {
	product := newProduct(t, productPath, fixtureModules...)
	manifest := manifestFor(t, fixtureModules[1])
	manifest.Licences = []string{"data/LICENSE", "data/NOTICE.md"}
	encoded, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, product, "modules/records/ledger/module.json", append(encoded, '\n'))
	writeFile(t, product, "modules/records/ledger/data/LICENSE", []byte("Licence.\n"))
	if _, err := Docs(product, DocsOptions{Check: true}); err == nil {
		t.Fatal("a missing page passed --check")
	}
	report, err := Docs(product, DocsOptions{Apply: true})
	if err != nil || !report.Applied {
		t.Fatalf("docs = %+v, %v", report, err)
	}
	first := readText(t, product, catalogue.ModulesDocPath)
	for range 5 {
		again, err := catalogue.ModulesDoc(product)
		if err != nil || !bytes.Equal(again, []byte(first)) {
			t.Fatalf("not deterministic: %v", err)
		}
	}
	for _, want := range []string{
		"| access | Access | 1.0.0 | base | `modules/identity/access` | the starter | – |",
		"| ledger | Ledger | 1.0.0 | catalogue | `modules/records/ledger` | `modules/records/ledger` of the starter | – |",
		"### Ledger (`ledger`)",
		"- [`data/LICENSE`](../modules/records/ledger/data/LICENSE)\n",
		"- [`data/NOTICE.md`](../modules/records/ledger/data/NOTICE.md) (missing: restore it from the module's source)\n",
	} {
		if !strings.Contains(first, want) {
			t.Errorf("docs lack %q:\n%s", want, first)
		}
	}
	if _, err := Docs(product, DocsOptions{Check: true}); err != nil {
		t.Fatal(err)
	}
	lock := readLock(t, product)
	lock.Retired = map[string]catalogue.RetiredModule{"journal_old": {RemovedAt: "2026-11-01", Tables: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{"journal_old_pages"}},
		Migrations: catalogue.ScopedNames{Installation: []string{}, Tenant: []string{}}}}
	writeLock(t, product, lock)
	if _, err := Docs(product, DocsOptions{Check: true}); err == nil {
		t.Fatal("a stale page passed --check")
	}
	if _, err := Docs(product, DocsOptions{Apply: true}); err != nil {
		t.Fatal(err)
	}
	if doc := readText(t, product, catalogue.ModulesDocPath); !strings.Contains(doc, "| journal_old | 2026-11-01 | – | `journal_old_pages` |") {
		t.Fatalf("retired not listed:\n%s", doc)
	}
}

// A table the new version no longer registers keeps its data: the update
// records it as a leftover retired entry (module:purge deletes it later).
func TestUpdateRecordsWhatTheNewVersionNoLongerRegisters(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ledger := "catalogue/records/ledger"
	var manifest map[string]any
	if err := json.Unmarshal([]byte(readText(t, source, ledger+"/module.json")), &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["version"] = "2.0.0"
	manifest["storage"] = map[string]any{"scoped": []string{"ledger_accounts"}}
	encoded, _ := json.MarshalIndent(manifest, "", "  ")
	writeFile(t, source, ledger+"/module.json", append(encoded, '\n'))
	release(t, source, bare, "v2.0.0")
	if _, err := Update(context.Background(), UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"ledger"}, To: "v2.0.0", Apply: true, Today: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	lock := readLock(t, product)
	left := lock.Retired["ledger"]
	if !left.Leftover || strings.Join(left.Tables.Tenant, ",") != "ledger_entries" || left.RemovedAt != "2026-12-01" {
		t.Fatalf("retired = %+v", left)
	}
	if !strings.Contains(readText(t, product, catalogue.RetiredSourcePath), "ledger_entries") {
		t.Fatal("bootstrap/retired.go does not register the leftover table")
	}
}

// module:add --from a clean local starter checkout records it at its commit,
// so a later module:update --from the same checkout (now at a newer commit)
// finds the installed baseline without --base.
func TestUpdateFromALocalCheckoutFindsItsBaseline(t *testing.T) {
	needGit(t)
	source := newStarter(t, "example.test/starter")
	git(t, source, "init", "--quiet")
	git(t, source, "add", "-A")
	git(t, source, "commit", "--quiet", "-m", "1.0.0")
	first := git(t, source, "rev-parse", "HEAD")
	product := newProduct(t, productPath, fixtureModules[0])
	ctx := context.Background()
	if _, err := Add(ctx, AddDeps{Root: product, Tools: &fakeTools{}}, AddOptions{Key: "notes", Group: "content", From: source, Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	if got := readLock(t, product).Modules["notes"].Source; got != (catalogue.LockSource{URL: source, Ref: first, Commit: first}) {
		t.Fatalf("source = %+v", got)
	}
	notes := "catalogue/content/notes"
	writeFile(t, source, notes+"/contracts/more.go", []byte("package contracts\n"))
	setVersion(t, source, notes, "1.0.1")
	reindex(t, source)
	git(t, source, "add", "-A")
	git(t, source, "commit", "--quiet", "-m", "1.0.1")
	second := git(t, source, "rev-parse", "HEAD")
	report, err := Update(ctx, UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"notes"}, From: source, Apply: true, Today: "2026-11-21"})
	if err != nil || !report.Applied || !strings.Contains(strings.Join(report.Steps, "\n"), "add modules/content/notes/contracts/more.go") {
		t.Fatalf("update = %+v, %v", report, err)
	}
	if got := readLock(t, product).Modules["notes"]; got.Version != "1.0.1" || got.Source != (catalogue.LockSource{URL: source, Ref: second, Commit: second}) {
		t.Fatalf("lock = %+v", got)
	}
	if text, err := Diff(ctx, product, DiffOptions{Key: "notes"}); err != nil || !strings.Contains(text, "No differences.") {
		t.Fatalf("diff = %q, %v", text, err)
	}
	// An uncommitted change in the source is not a recordable baseline.
	setVersion(t, source, notes, "1.0.2")
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"notes"}, From: source, Apply: true, Today: "2026-11-22"}); err != nil {
		t.Fatal(err)
	}
	if got := readLock(t, product).Modules["notes"]; got.Version != "1.0.2" || got.Source != (catalogue.LockSource{}) {
		t.Fatalf("lock = %+v", got)
	}
}

// starter:init's module rename rewrites import paths without re-sorting
// them; a module it added before the rename is recorded that way. Its
// baseline is still re-created, and status calls it current.
func TestBaselineAcceptsTheUnformattedRenameOfAModule(t *testing.T) {
	needGit(t)
	source := newStarter(t, "zz.test/starter")
	raw := "package contracts\n\nimport (\n\t\"fmt\"\n\t\"zz.test/starter/core/module\"\n)\n\nvar _ = fmt.Sprint\n\nvar _ module.Module\n"
	writeFile(t, source, "catalogue/records/ledger/contracts/raw.go", []byte(raw))
	git(t, source, "init", "--quiet")
	bare := filepath.Join(t.TempDir(), "starter.git")
	git(t, source, "init", "--quiet", "--bare", bare)
	git(t, bare, "config", "uploadpack.allowAnySHA1InWant", "true")
	release(t, source, bare, "v1.0.0")
	product := newProduct(t, productPath, fixtureModules[0])
	lock := readLock(t, product)
	lock.Source = catalogue.LockSource{URL: bare, Ref: "v1.0.0"}
	writeLock(t, product, lock)
	ctx := context.Background()
	if _, err := Add(ctx, AddDeps{Root: product, Tools: &fakeTools{}}, AddOptions{Key: "ledger", Group: "records", Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	renamed := strings.Replace(raw, "zz.test/starter", productPath, 1)
	installed := "modules/records/ledger/contracts/raw.go"
	if readText(t, product, installed) == renamed {
		t.Fatal("fixture: module:add should have re-sorted the imports")
	}
	writeFile(t, product, installed, []byte(renamed))
	lock = readLock(t, product)
	ledger := lock.Modules["ledger"]
	ledger.Files["contracts/raw.go"] = "sha256:" + contentHash([]byte(renamed))
	lock.Modules["ledger"] = ledger
	writeLock(t, product, lock)
	if text, err := Diff(ctx, product, DiffOptions{Key: "ledger"}); err != nil || !strings.Contains(text, "No differences.") {
		t.Fatalf("diff = %q, %v", text, err)
	}
	// Review finding 5: the upstream diff agrees with status.
	if text, err := Diff(ctx, product, DiffOptions{Key: "ledger", Upstream: true, To: "v1.0.0"}); err != nil || !strings.Contains(text, "No differences.") {
		t.Fatalf("upstream diff = %q, %v", text, err)
	}
	status, err := Status(ctx, product, StatusOptions{To: "v1.0.0"})
	if err != nil || status.Modules[1].Update != "current" || len(status.Modules[1].Modified) != 0 {
		t.Fatalf("status = %+v, %v", status.Modules, err)
	}
}

// Review finding 1: what the product added to module.json and keeps after
// the merge is never recorded as a leftover retired entry.
func TestUpdateKeepsLocallyDeclaredTablesOutOfTheLeftoverRecord(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ledger, installed := "catalogue/records/ledger", "modules/records/ledger"
	writeFile(t, source, ledger+"/README.md", []byte(readText(t, source, ledger+"/README.md")+"\nMore.\n"))
	release(t, source, bare, "v1.1.0")
	local := readText(t, product, installed+"/module.json")
	edited := strings.Replace(local, `"ledger_entries"`, `"ledger_entries",`+"\n      "+`"ledger_notes"`, 1)
	if edited == local {
		t.Fatal("fixture: no tenant table list")
	}
	writeFile(t, product, installed+"/module.json", []byte(edited))
	if _, err := Update(context.Background(), UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	lock := readLock(t, product)
	if record, ok := lock.Retired["ledger"]; ok {
		t.Fatalf("leftover = %+v", record)
	}
	if !strings.Contains(readText(t, product, installed+"/module.json"), "ledger_notes") || !strings.Contains(readText(t, product, installed+"/README.md"), "More.") {
		t.Fatal("the local module.json or the upstream change was not kept")
	}
}

// Review finding 2: an edit saved into the module folder while the update
// is verified survives the rollback, kept aside.
func TestUpdateRollbackKeepsEditsMadeDuringVerification(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ledger, installed := "catalogue/records/ledger", "modules/records/ledger"
	writeFile(t, source, ledger+"/contracts/extra.go", []byte("package contracts\n"))
	setVersion(t, source, ledger, "1.1.0")
	release(t, source, bare, "v1.1.0")
	tools := &fakeTools{failVerify: true, onVerify: func(root string) {
		writeFile(t, root, installed+"/NEW.md", []byte("saved during verification\n"))
	}}
	_, err := Update(context.Background(), UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
	if err == nil || !strings.Contains(err.Error(), "storage/framework/module-rollback/ledger-") {
		t.Fatalf("err = %v", err)
	}
	kept, _ := filepath.Glob(filepath.Join(product, "storage/framework/module-rollback/ledger-*/NEW.md"))
	if len(kept) != 1 {
		t.Fatalf("the edit was not kept: %v", kept)
	}
	if _, err := os.Stat(filepath.Join(product, installed, "contracts/extra.go")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("the update was not rolled back")
	}
}

// Review finding 3: the pending record belongs to the journal, and
// --continue refuses a record whose update the lock does not hold.
func TestPendingRecordIsJournaledAndCheckedAgainstTheLock(t *testing.T) {
	_, _, product := upgradeFixture(t)
	s, err := begin(product)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePending(s, pendingUpdate{Key: "ledger", From: "1.0.0", To: "1.1.0", Conflicts: []string{"README.md"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pendingFile(product, "ledger")); err != nil {
		t.Fatal(err)
	}
	if err := s.rollback(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(pendingFile(product, "ledger")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("a rollback left the pending record")
	}
	// A stale record (written by hand here) is refused by --continue.
	writeFile(t, product, pendingUpdates+"/ledger.json", []byte(`{"key": "ledger", "from": "1.0.0", "to": "1.1.0", "conflicts": [], "seeders": []}`))
	tools := &fakeTools{}
	if _, err := Update(context.Background(), UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, Continue: true, Apply: true}); err == nil || !strings.Contains(err.Error(), "lacks the installed version's observation history") {
		t.Fatalf("stale record: %v", err)
	}
	if len(tools.calls) != 0 {
		t.Fatalf("calls = %v", tools.calls)
	}
}

// Review finding 4: a release that turns a folder into a file applies; a
// local file left in that folder makes it a conflict.
func TestUpdateTurnsAFolderIntoAFile(t *testing.T) {
	for _, localFile := range []bool{false, true} {
		source, bare, product := upgradeFixture(t)
		ledger, installed := "catalogue/records/ledger", "modules/records/ledger"
		if err := os.RemoveAll(filepath.Join(source, ledger, "contracts")); err != nil {
			t.Fatal(err)
		}
		writeFile(t, source, ledger+"/contracts", []byte("now a file\n"))
		setVersion(t, source, ledger, "1.1.0")
		release(t, source, bare, "v1.1.0")
		if localFile {
			writeFile(t, product, installed+"/contracts/mine.txt", []byte("mine\n"))
		}
		report, err := Update(context.Background(), UpdateDeps{Root: product, Tools: &fakeTools{}}, UpdateOptions{Keys: []string{"ledger"}, To: "v1.1.0", Apply: true, Today: "2026-12-01"})
		if localFile {
			if err == nil || !strings.Contains(err.Error(), "modules/records/ledger/contracts") {
				t.Fatalf("clash not refused: %v", err)
			}
			continue
		}
		if err != nil || !report.Applied || readText(t, product, installed+"/contracts") != "now a file\n" {
			t.Fatalf("report = %+v, %v", report, err)
		}
	}
}

// Review findings 6 and 9: a product's own module (not in the release, no
// recorded hashes) does not stop the update check of the others, and is
// reported unknown rather than available.
func TestStatusChecksEachModuleOnItsOwn(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	setVersion(t, source, "catalogue/records/ledger", "1.1.0")
	release(t, source, bare, "v1.1.0")
	mine := fixtureModule{key: "mything", group: "content", requires: []string{"access"}}
	writeModule(t, product, productPath, mine)
	lock := readLock(t, product)
	lock.Modules["mything"] = catalogue.LockedModule{Origin: "local", Group: "content"}
	writeLock(t, product, lock)
	status, err := Status(context.Background(), product, StatusOptions{To: "v1.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]ModuleStatus{}
	for _, m := range status.Modules {
		got[m.Key] = m
	}
	if got["ledger"].Update != "available" || got["ledger"].Available != "1.1.0" || got["mything"].Update != "unknown" || !strings.Contains(got["mything"].Reason, "no file hashes") {
		t.Fatalf("status = %+v (warnings %v)", status.Modules, status.Warnings)
	}
}

// Review finding 7: a module folder copied from a checkout (not its
// catalogue) records no source it could never be found again by.
func TestAddFromAModuleFolderRecordsNoSource(t *testing.T) {
	needGit(t)
	other := newProduct(t, "example.test/other", fixtureModules[0], fixtureModules[3])
	git(t, other, "init", "--quiet")
	git(t, other, "add", "-A")
	git(t, other, "commit", "--quiet", "-m", "other")
	product := newProduct(t, productPath, fixtureModules[0])
	if _, err := Add(context.Background(), AddDeps{Root: product, Tools: &fakeTools{}}, AddOptions{From: filepath.Join(other, "modules/content/notes"), Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	if got := readLock(t, product).Modules["notes"]; got.Source != (catalogue.LockSource{}) || got.Origin != "local" {
		t.Fatalf("lock = %+v", got)
	}
}

// Review finding 8: with markers, a module merged cleanly in the same run
// is pending too, and --continue on the conflicting one verifies both.
func TestMarkersRunVerifiesCleanModulesOnContinue(t *testing.T) {
	source, bare, product := upgradeFixture(t)
	ctx := context.Background()
	if _, err := Add(ctx, AddDeps{Root: product, Tools: &fakeTools{}}, AddOptions{Key: "notes", Group: "content", Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	ledger, installed := "catalogue/records/ledger", "modules/records/ledger"
	writeFile(t, source, ledger+"/README.md", []byte(strings.Replace(readText(t, source, ledger+"/README.md"), "Intro.", "Intro from upstream.", 1)))
	setVersion(t, source, ledger, "1.1.0")
	writeFile(t, source, "catalogue/content/notes/contracts/more.go", []byte("package contracts\n"))
	setVersion(t, source, "catalogue/content/notes", "1.1.0")
	release(t, source, bare, "v1.1.0")
	writeFile(t, product, installed+"/README.md", []byte(strings.Replace(readText(t, product, installed+"/README.md"), "Intro.", "Intro, edited here.", 1)))
	tools := &fakeTools{}
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger", "notes"}, To: "v1.1.0", Conflicts: ConflictsMarkers, Apply: true, Today: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"ledger", "notes"} {
		if pending, err := readPending(product, key); err != nil || pending == nil {
			t.Fatalf("%s pending = %+v, %v", key, pending, err)
		}
	}
	writeFile(t, product, installed+"/README.md", []byte(strings.Replace(readText(t, source, ledger+"/README.md"), ledger, installed, 1)))
	if _, err := Update(ctx, UpdateDeps{Root: product, Tools: tools}, UpdateOptions{Keys: []string{"ledger"}, Continue: true, Apply: true}); err != nil {
		t.Fatal(err)
	}
	if want := "types;verify ./modules/records/ledger/... ./modules/content/notes/..."; strings.Join(tools.calls, ";") != want {
		t.Fatalf("calls = %v", tools.calls)
	}
	if pending, _ := readPending(product, "notes"); pending != nil {
		t.Fatal("notes is still pending")
	}
}

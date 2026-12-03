package moduleops

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
)

// writeCatalogueModule writes a fixture module as the catalogue holds it:
// catalogue/<group>/<key>, importing itself from there.
func writeCatalogueModule(t *testing.T, root, modulePath string, m fixtureModule) {
	t.Helper()
	folder := "catalogue/" + m.group + "/" + m.key
	source := "package " + m.key + "\n\nimport (\n\t\"" + modulePath + "/core/module\"\n\t\"" + modulePath + "/" + folder + "/contracts\"\n)\n\nvar _ contracts.Port\n\nfunc Module() module.Module { return nil }\n"
	writeFile(t, root, folder+"/module.go", []byte(source))
	writeFile(t, root, folder+"/contracts/contracts.go", []byte("package contracts\n\ntype Port interface{}\n"))
	writeFile(t, root, folder+"/README.md", []byte("Run go test ./"+folder+"/... for this module.\n"))
	for _, language := range []string{"en", "fr"} {
		writeFile(t, root, folder+"/resources/lang/"+language+".json", []byte("{\"app_name\": \""+m.key+"\"}\n"))
	}
	manifest, err := json.MarshalIndent(manifestFor(t, m), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, folder+"/module.json", append(manifest, '\n'))
}

// newStarter is a starter checkout: access installed, the other fixture
// modules in catalogue/ with their index, a nested catalogue go.mod and a
// profile.
func newStarter(t *testing.T, modulePath string) string {
	t.Helper()
	root := newProduct(t, modulePath, fixtureModules[0])
	for _, m := range fixtureModules[1:] {
		writeCatalogueModule(t, root, modulePath, m)
	}
	writeFile(t, root, "catalogue/go.mod", []byte("module "+modulePath+"/catalogue\n\ngo 1.26\n\nrequire "+modulePath+" v0.0.0\n\nreplace "+modulePath+" => ../\n"))
	writeFile(t, root, "catalogue/profiles/sample.json", []byte(fixtureProfile))
	index, err := catalogue.BuildIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := catalogue.EncodeIndex(index)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, root, catalogue.IndexFile, encoded)
	if err := catalogue.CheckIndex(root); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCatalogueIndexListsTheCatalogueModules(t *testing.T) {
	root := newStarter(t, productPath)
	index, err := catalogue.ReadIndex(root)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, entry := range index.Modules {
		keys = append(keys, entry.Key+"@"+entry.Path)
	}
	if strings.Join(keys, ",") != "journal@catalogue/records/journal,ledger@catalogue/records/ledger,notes@catalogue/content/notes" {
		t.Fatalf("index = %v", keys)
	}
	entry, exists := index.Entry("journal")
	if !exists || entry.Path != "catalogue/records/journal" {
		t.Fatalf("requested catalogue entry = %#v, %v", entry, exists)
	}
	if _, exists := index.Entry("payroll"); exists {
		t.Fatal("unknown catalogue key was invented")
	}

	// A manifest edit without regenerating the index is reported.
	writeFile(t, root, "catalogue/records/ledger/module.json", []byte(strings.Replace(readText(t, root, "catalogue/records/ledger/module.json"), `"1.0.0"`, `"1.1.0"`, 1)))
	if err := catalogue.CheckIndex(root); err == nil {
		t.Fatal("stale index accepted")
	}
}

func readText(t *testing.T, root, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestAddResolvesKeysFromTheRepositoryCatalogue(t *testing.T) {
	root := newStarter(t, productPath)
	tools := &fakeTools{}
	before := snapshotTree(t, root)
	if _, err := Add(t.Context(), AddDeps{Root: root, Tools: tools}, AddOptions{Key: "journal", Apply: true}); err == nil || !strings.Contains(err.Error(), "core.capability.missing") || !strings.Contains(err.Error(), "example.test/packages/ledger") {
		t.Fatalf("missing ledger must name the local provider without acquiring it: %v", err)
	}
	sameTree(t, before, snapshotTree(t, root))
	keys := []string{"ledger", "journal"}
	plan, err := Add(t.Context(), AddDeps{Root: root, Tools: tools}, AddOptions{Keys: keys, Today: "2026-11-20"})
	if err != nil {
		t.Fatal(err)
	}
	sameTree(t, before, snapshotTree(t, root))
	if strings.Join(plan.Modules, ",") != "ledger,journal" || !strings.Contains(strings.Join(plan.Steps, "\n"), "copy catalogue/records/journal to modules/journal") {
		t.Fatalf("plan = %+v", plan)
	}
	if _, err := Add(t.Context(), AddDeps{Root: root, Tools: tools}, AddOptions{Keys: keys, Group: "work", Apply: true, Today: "2026-11-20"}); err != nil {
		t.Fatal(err)
	}
	moduleGo := readText(t, root, "modules/work/journal/module.go")
	if !strings.Contains(moduleGo, `"`+productPath+`/modules/work/journal/contracts"`) || strings.Contains(moduleGo, "catalogue/") {
		t.Fatalf("imports not rewritten:\n%s", moduleGo)
	}
	if !strings.Contains(readText(t, root, "modules/work/journal/README.md"), "./modules/work/journal/...") {
		t.Fatal("folder path in prose not rewritten")
	}
	lock := readLock(t, root)
	for key, from := range map[string]string{"journal": "catalogue/records/journal", "ledger": "catalogue/records/ledger"} {
		if got := lock.Modules[key]; got.Origin != "catalogue" || got.From != from || len(got.Files) == 0 {
			t.Errorf("lock %s = %+v", key, got)
		}
	}
	if lock.Modules["journal"].Group != "work" || lock.Modules["ledger"].Group != "work" {
		t.Fatalf("groups = %+v", lock.Modules)
	}
	// The catalogue copy stays: it is the starter's source.
	if _, err := os.Stat(filepath.Join(root, "catalogue/records/journal/module.go")); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(context.Background(), AddDeps{Root: root, Tools: tools}, AddOptions{Key: "journal"}); err == nil || !strings.Contains(err.Error(), "already installed") {
		t.Fatalf("second add: %v", err)
	}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.test",
		"GIT_COMMITTER_NAME=Fixture", "GIT_COMMITTER_EMAIL=fixture@example.test", "GIT_CONFIG_NOSYSTEM=1", "HOME="+t.TempDir())
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, output)
	}
	return strings.TrimSpace(string(output))
}

// starterRelease publishes a starter checkout as a bare repository tagged
// v1.0.0 that serves partial fetches, as a release host does.
func starterRelease(t *testing.T) (bare, commit string) {
	t.Helper()
	source := newStarter(t, "example.test/starter")
	git(t, source, "init", "--quiet")
	git(t, source, "add", ".")
	git(t, source, "commit", "--quiet", "-m", "release")
	git(t, source, "tag", "v1.0.0")
	bare = filepath.Join(t.TempDir(), "starter.git")
	git(t, source, "clone", "--quiet", "--bare", source, bare)
	git(t, bare, "config", "uploadpack.allowFilter", "true")
	git(t, bare, "config", "uploadpack.allowAnySHA1InWant", "true")
	return bare, git(t, source, "rev-parse", "HEAD")
}

func TestAddFetchesOnlyTheChosenModulesFromATaggedRelease(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	bare, commit := starterRelease(t)
	product := newProduct(t, productPath, fixtureModules[0])
	lock := readLock(t, product)
	lock.Source = catalogue.LockSource{URL: bare, Ref: "v1.0.0"}
	writeLock(t, product, lock)
	tools := &fakeTools{}
	report, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Keys: []string{"ledger", "journal"}, Apply: true, Today: "2026-11-20"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(report.Modules, ",") != "ledger,journal" {
		t.Fatalf("modules = %v", report.Modules)
	}
	moduleGo := readText(t, product, "modules/journal/module.go")
	if !strings.Contains(moduleGo, `"`+productPath+`/modules/journal/contracts"`) || !strings.Contains(moduleGo, `"`+productPath+`/core/module"`) {
		t.Fatalf("imports not rewritten:\n%s", moduleGo)
	}
	// Provenance: the release, the ref asked for and the commit it named.
	if got := readLock(t, product).Modules["journal"]; got.Origin != "catalogue" || got.From != "catalogue/records/journal" ||
		got.Source != (catalogue.LockSource{URL: bare, Ref: "v1.0.0", Commit: commit}) {
		t.Fatalf("lock = %+v (source %+v)", got, got.Source)
	}
	// Sparse: the cache holds the index, the profiles and the two folders,
	// never notes; partial: Git did not download the other files.
	cache := filepath.Join(product, CatalogueCache, "v1.0.0")
	for name, want := range map[string]bool{
		"catalogue/catalogue.json": true, "catalogue/profiles/sample.json": true, "catalogue/records/journal/module.go": true,
		"catalogue/records/ledger/module.go": true, "catalogue/content/notes": false, "modules/identity/access": false,
	} {
		if _, err := os.Stat(filepath.Join(cache, filepath.FromSlash(name))); (err == nil) != want {
			t.Errorf("%s present = %v, want %v", name, err == nil, want)
		}
	}
	if missing := git(t, cache, "rev-list", "--objects", "--missing=print", "HEAD"); !strings.Contains(missing, "\n?") && !strings.HasPrefix(missing, "?") {
		t.Fatalf("every object was downloaded:\n%s", missing)
	}
	// The profile reads the fetched index: what the release offers.
	choice, err := ChooseProfile(context.Background(), product, "", "sample", "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(choice.Installed, ",") != "access,journal" && strings.Join(choice.Installed, ",") != "journal" || len(choice.Optional) != 1 || strings.Join(choice.Unavailable, ",") != "rosters" {
		t.Fatalf("choice = %+v", choice)
	}
}

func TestAddFetchesACommitNamedByFrom(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	bare, commit := starterRelease(t)
	product := newProduct(t, productPath, fixtureModules[0])
	tools := &fakeTools{}
	report, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Key: "notes", From: bare + "#" + commit, Apply: true, Today: "2026-11-20"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(report.Modules, ",") != "notes" {
		t.Fatalf("modules = %v", report.Modules)
	}
	if got := readLock(t, product).Modules["notes"].Source; got != (catalogue.LockSource{URL: bare, Ref: commit, Commit: commit}) {
		t.Fatalf("source = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(product, "modules/notes/module.go")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{bare + "#--upload-pack=x", "-x#v1", bare + "#a..b"} {
		if _, err := Add(context.Background(), AddDeps{Root: product, Tools: tools}, AddOptions{Key: "ledger", From: bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// module:add appends a module's inputs to .env.example; module:remove takes
// them out again and the file is byte for byte what it was.
func TestEnvExampleRoundTrip(t *testing.T) {
	manifest := manifestFor(t, fixtureModule{key: "ledger", group: "records", env: []string{"LEDGER_CURRENCY", "LEDGER_ROUNDING"}})
	for _, original := range []string{"APP_NAME=Product\nAPP_DEBUG=false\n", "APP_NAME=Product\n\n# Mail.\nMAIL_HOST=\n"} {
		added := appendEnv([]byte(original), manifest)
		if !strings.Contains(string(added), "# LEDGER_ROUNDING=EUR\n") {
			t.Fatalf("not added:\n%s", added)
		}
		removed, names := removeEnvKeys(added, envNames(manifest))
		if string(removed) != original || len(names) != 2 {
			t.Fatalf("round trip = %q (removed %v), want %q", removed, names, original)
		}
	}
}

// A module's load-test generator builds on the starter's tools/loadtest; a
// product made by starter:init has neither, so module:add leaves it out (and
// out of the lock). Where tools/loadtest exists it is copied.
func TestAddLeavesTheLoadtestGeneratorOutOfAProductWithoutTheTool(t *testing.T) {
	for _, withTool := range []bool{false, true} {
		root := newStarter(t, productPath)
		writeFile(t, root, "catalogue/records/ledger/tests/loadtest/ledger.go", []byte("package loadtest\n\nimport _ \""+productPath+"/tools/loadtest/gen\"\n"))
		if withTool {
			writeFile(t, root, "tools/loadtest/gen/gen.go", []byte("package gen\n"))
		}
		if _, err := Add(context.Background(), AddDeps{Root: root, Tools: &fakeTools{}}, AddOptions{Key: "ledger", Apply: true, Today: "2026-11-20"}); err != nil {
			t.Fatal(err)
		}
		_, err := os.Stat(filepath.Join(root, "modules/ledger/tests/loadtest/ledger.go"))
		_, locked := readLock(t, root).Modules["ledger"].Files["tests/loadtest/ledger.go"]
		if (err == nil) != withTool || locked != withTool {
			t.Fatalf("with tools/loadtest %v: copied %v, locked %v", withTool, err == nil, locked)
		}
	}
}

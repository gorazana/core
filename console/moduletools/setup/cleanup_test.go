package setup

import (
	"bytes"
	"context"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	modulecatalogue "github.com/gorazana/core/console/moduletools/catalogue"
	"golang.org/x/mod/modfile"
)

func TestStarterOnlyManifestIsValid(t *testing.T) {
	entries, err := StarterOnly()
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]bool{}
	for _, e := range entries {
		paths[e.Path] = true
		if strings.TrimSpace(e.Reason) == "" {
			t.Errorf("%s has no reason", e.Path)
		}
	}
	for _, want := range []string{"docs/starter/", "modules/examples/", "tools/loadtest/"} {
		if !paths[want] {
			t.Errorf("manifest misses %s", want)
		}
	}
}

func TestCleanupRemovesLoadGeneratorsFromDiscoveredOwners(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	for _, owner := range []string{"modules/alpha", "modules/records/beta"} {
		dir := filepath.Join(root, owner, "tests/loadtest")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, owner, "module.go"), []byte("package sample\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := Cleanup(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"modules/alpha/tests/loadtest/", "modules/records/beta/tests/loadtest/"}
	if !reflect.DeepEqual(result.Removed, want) {
		t.Fatalf("removed %v, want %v", result.Removed, want)
	}
}

// A module module:add copied while tools/loadtest was still there records
// its generator in the lock; the cleanup removes the generator and forgets
// it there too, so the product's baseline is what module:add renders now.
func TestCleanupForgetsRemovedGeneratorsInTheLock(t *testing.T) {
	root := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", root).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	hash := "sha256:" + strings.Repeat("a", 64)
	readme := "Intro.\n" + StarterOnlyBegin + "\nStarter only.\n" + StarterOnlyEnd + "\nEnd.\n"
	for name, data := range map[string]string{
		"modules/records/beta/module.go":              "package beta\n",
		"modules/records/beta/tests/loadtest/beta.go": "package loadtest\n",
		"modules/identity/alpha/module.go":            "package alpha\n",
		"modules/identity/alpha/README.md":            readme,
		"modules.lock.json": `{"schema": 1, "source": {"url": "https://example.test/starter.git", "ref": "v1.0.0"}, "modulePath": "example.test/p", "retired": {},
  "modules": {"beta": {"origin": "catalogue", "version": "1.0.0", "group": "records", "from": "catalogue/records/beta",
    "files": {"module.go": "` + hash + `", "tests/loadtest/beta.go": "` + hash + `"}},
  "alpha": {"origin": "base", "version": "1.0.0", "group": "identity", "from": "modules/identity/alpha",
    "files": {"module.go": "` + hash + `", "README.md": "` + initModuleFileHash([]byte(readme)) + `"}}}}`,
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("git", "-C", root, "add", "-A").CombinedOutput(); err != nil {
		t.Fatalf("git add: %v: %s", err, out)
	}
	if _, err := Cleanup(root); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "modules.lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	lock, err := modulecatalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if files := lock.Modules["beta"].Files; len(files) != 1 || files["module.go"] != hash {
		t.Fatalf("files = %v", files)
	}
	// A pristine base module README that lost its starter-only passage
	// advances to the stripped content.
	if got := lock.Modules["alpha"].Files["README.md"]; got != initModuleFileHash([]byte("Intro.\nEnd.\n")) {
		t.Fatalf("base README hash = %s", got)
	}
}

func TestManifestRejectsPathsOutsideTheRoot(t *testing.T) {
	for _, line := range []string{
		"../outside reason", "/etc reason", "docs/../../x reason", ". reason", "./docs reason",
		`docs\starter reason`, "docs//starter reason", "docs/starter",
	} {
		if _, err := parseManifest(line); err == nil {
			t.Errorf("accepted %q", line)
		}
	}
	got, err := parseManifest("# comment\n\n docs/starter/   Plan history.\nREADME.md  why\n")
	want := []StarterPath{{Path: "docs/starter/", Reason: "Plan history."}, {Path: "README.md", Reason: "why"}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parse = %v, %v", got, err)
	}
}

func TestStripStarterBlocks(t *testing.T) {
	b, e := StarterOnlyBegin, StarterOnlyEnd
	cases := map[string][2]string{
		"no markers":   {"a\nb\n", "a\nb\n"},
		"block":        {"a\n" + b + "\nx\ny\n" + e + "\nb\n", "a\nb\n"},
		"own section":  {"a\n\n" + b + "\nx\n" + e + "\n\nb\n", "a\n\nb\n"},
		"indented":     {"- a\n  " + b + "\n  x\n  " + e + "\n- b\n", "- a\n- b\n"},
		"two blocks":   {b + "\nx\n" + e + "\na\n" + b + "\ny\n" + e + "\n", "a\n"},
		"quoted":       {"Wrap prose in `" + b + "` lines.\n", "Wrap prose in `" + b + "` lines.\n"},
		"no last EOL":  {"a\n" + b + "\nx\n" + e, "a\n"},
		"blank before": {"a\n\n" + b + "\nx\n" + e + "\nb\n", "a\n\nb\n"},
	}
	for name, c := range cases {
		got, err := StripStarterBlocks(c[0])
		if err != nil || got != c[1] {
			t.Errorf("%s: got %q, %v; want %q", name, got, err, c[1])
		}
	}
	for name, in := range map[string]string{
		"unclosed": "a\n" + b + "\nx\n",
		"stray":    "a\n" + e + "\n",
		"nested":   b + "\n" + b + "\n" + e + "\n" + e + "\n",
	} {
		if got, err := StripStarterBlocks(in); err == nil || got != in {
			t.Errorf("%s: accepted (%q)", name, got)
		}
	}
}

func starterFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module starter\n\ngo 1.26.1\n")
	write("README.md", "# Product\n\nKeep this.\n\n"+StarterOnlyBegin+"\nSee docs/starter/RELEASE.md.\n"+StarterOnlyEnd+"\n\n## Next\n")
	write("docs/guide.md", "No starter passages.\n")
	write("docs/starter/RELEASE.md", "History.\n")
	write("docs/starter/lanes/land.sh", "#!/bin/sh\n")
	write("modules/examples/demo/module.go", "package demo\n")
	write("modules/records/notes/module.go", "package notes\n")
	write("tools/loadtest/main.go", "package main\n")
	git(t, root, "init", "-q")
	git(t, root, "add", "-A")
	git(t, root, "-c", "user.email=fixture@example.test", "-c", "user.name=Fixture", "commit", "-qm", "fixture")
	// Untracked leftovers of the starter's own runs.
	write("test-results/run.json", "{}\n")
	write("modules/fixtures/a06fixture/module.go", "package a06fixture\n")
	return root
}

// treeSnapshot hashes every file under root except .git.
func treeSnapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if info.IsDir() && rel == ".git" {
			return filepath.SkipDir
		}
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			files[filepath.ToSlash(rel)] = string(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func exists(root, rel string) bool {
	_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func TestCleanupListsRemovesAndIsIdempotent(t *testing.T) {
	root := starterFixture(t)
	before := treeSnapshot(t, root)
	plan, err := PlanCleanup(root)
	if err != nil {
		t.Fatal(err)
	}
	wantRemoved := []string{"docs/starter/", "modules/examples/", "tools/loadtest/", "modules/fixtures/a06fixture/", "test-results/"}
	if !reflect.DeepEqual(plan.Removed, wantRemoved) || !reflect.DeepEqual(plan.Edited, []string{"README.md"}) {
		t.Fatalf("plan = %+v", plan)
	}
	if !reflect.DeepEqual(treeSnapshot(t, root), before) {
		t.Fatal("PlanCleanup wrote files")
	}

	done, err := Cleanup(root)
	if err != nil || !reflect.DeepEqual(done, plan) {
		t.Fatalf("cleanup = %+v, %v; plan was %+v", done, err, plan)
	}
	for _, gone := range []string{"docs/starter", "modules/examples", "tools", "test-results", "modules/fixtures"} {
		if exists(root, gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	for _, kept := range []string{"docs/guide.md", "modules/records/notes/module.go", "go.mod"} {
		if !exists(root, kept) {
			t.Errorf("%s was removed", kept)
		}
	}
	if got := read(t, root, "README.md"); got != "# Product\n\nKeep this.\n\n## Next\n" {
		t.Errorf("README.md = %q", got)
	}

	again, err := Cleanup(root)
	if err != nil || !again.Empty() {
		t.Fatalf("second cleanup = %+v, %v", again, err)
	}
	if plan, err := PlanCleanup(root); err != nil || !plan.Empty() {
		t.Fatalf("plan after cleanup = %+v, %v", plan, err)
	}
}

func TestCleanupNeverFollowsALinkOutOfTheRoot(t *testing.T) {
	outside := t.TempDir()
	victim := filepath.Join(outside, "starter", "keep.md")
	if err := os.MkdirAll(filepath.Dir(victim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, []byte("outside\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A parent directory that is a link: docs -> outside, so docs/starter
	// would resolve outside the root. The cleanup refuses it.
	root := t.TempDir()
	git(t, root, "init", "-q")
	if err := os.Symlink(outside, filepath.Join(root, "docs")); err != nil {
		t.Fatal(err)
	}
	if _, err := Cleanup(root); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Fatalf("cleanup through a linked parent: %v", err)
	}
	if !exists(outside, OriginalModule+"/keep.md") {
		t.Fatal("a file outside the root was removed")
	}

	// The entry itself is a link: only the link goes.
	root = t.TempDir()
	git(t, root, "init", "-q")
	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, "starter"), filepath.Join(root, "tools", "loadtest")); err != nil {
		t.Fatal(err)
	}
	report, err := Cleanup(root)
	if err != nil || !reflect.DeepEqual(report.Removed, []string{"tools/loadtest/"}) {
		t.Fatalf("cleanup = %+v, %v", report, err)
	}
	if exists(root, "tools/loadtest") || !exists(outside, OriginalModule+"/keep.md") {
		t.Fatal("the link was followed")
	}
}

func TestLocateRefusesEscapes(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"../x", "/etc/passwd", "a/../../b", "", "."} {
		if _, err := locate(root, p); err == nil {
			t.Errorf("locate accepted %q", p)
		}
	}
}

// TestKeptFilesDoNotNeedStarterOnlyPaths checks this repository: once the
// cleanup has run, no kept file may still refer to a removed path. A
// reference belongs inside a starter-only block of a Markdown file, or is
// rewritten so that it does not need the path. The setup package itself
// names the paths it removes and is exempt.
func TestKeptFilesDoNotNeedStarterOnlyPaths(t *testing.T) {
	root, files := trackedCoreFiles(t)
	findings, err := keptStarterPathReferences(root, files)
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
}

func TestKeptFileGuardOnlyExemptsCleanupAndTestFixtures(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	for name, source := range map[string]string{
		"internal/apppackages/manager.go":           "package apppackages\nvar paths = []string{\"tools/loadtest/catalogue/modules.generated.go\", \"tools/loadtest/required.json\"}\n",
		"internal/apppackages/references.go":        "package apppackages\nvar generated = \"tools/loadtest/catalogue/modules.generated.go\"\n",
		"internal/apppackages/target_references.go": "package apppackages\nvar generated = \"tools/loadtest/catalogue/modules.generated.go\"\n",
		"internal/appui/install.go":                 "package appui\nvar generated = \"tools/loadtest/catalogue/modules.generated.go\"\n",
		"internal/apppackages/product.go":           "package apppackages\nvar required = \"tools/loadtest/catalogue/modules.generated.go\"\n",
		"internal/appui/product.go":                 "package appui\nvar required = \"tools/loadtest/catalogue/modules.generated.go\"\n",
		"stubs/scripts/product.mjs":                 "readFileSync('tools/loadtest/catalogue/modules.generated.go')\n",
		"stubs/scripts/product.test.mjs":            "writeFileSync('tools/loadtest/main.go', 'fixture')\n",
		"console/moduletools/setup-shadow/main.go":  "package shadow\nvar required = \"docs/starter/data.json\"\n",
		"docs/product.md":                           "Read docs/starter/guide.md.\n",
		"docs/marked.md":                            StarterOnlyBegin + "\nRead docs/starter/guide.md.\n" + StarterOnlyEnd + "\n",
	} {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "add", "-A")
	cmd := exec.Command("git", "ls-files", "-z")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	findings, err := keptStarterPathReferences(root, strings.Split(string(raw), "\x00"))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"console/moduletools/setup-shadow/main.go", "docs/product.md", "internal/apppackages/manager.go", "internal/apppackages/product.go", "internal/appui/product.go", "stubs/scripts/product.mjs"}
	got := []string{}
	for _, finding := range findings {
		file, _, _ := strings.Cut(finding, ":")
		got = append(got, file)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("kept-path findings = %v, want %v; details: %v", got, want, findings)
	}
}

func keptStarterPathReferences(root string, files []string) ([]string, error) {
	entries, err := starterPaths(root)
	if err != nil {
		return nil, err
	}
	findings := []string{}
	// Go and Node tests build synthetic temporary layouts and may name any
	// path. The setup package itself names the paths it removes.
	needles := []string{"docs/starter", "tools/loadtest", "modules/examples/demo"}
	for _, rel := range files {
		if rel == "" || underAny(rel, entries) || strings.HasPrefix(rel, "console/moduletools/setup/") || strings.HasPrefix(rel, "node_modules/") || strings.HasSuffix(rel, "_test.go") || strings.HasSuffix(rel, ".test.mjs") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || bytes.IndexByte(b, 0) >= 0 {
			continue // deleted in the working tree, or binary
		}
		s := string(b)
		if strings.HasSuffix(rel, ".md") {
			if s, err = StripStarterBlocks(s); err != nil {
				findings = append(findings, fmt.Sprintf("%s: %v", rel, err))
				continue
			}
		}
		for _, needle := range needles {
			for i, line := range strings.Split(s, "\n") {
				if strings.Contains(line, needle) && !optionalGeneratedLoadtestPath(rel, needle, line) {
					findings = append(findings, fmt.Sprintf("%s:%d mentions %s outside a starter-only block: %s", rel, i+1, needle, strings.TrimSpace(line)))
				}
			}
		}
	}
	return findings, nil
}

func optionalGeneratedLoadtestPath(file, needle, line string) bool {
	const generated = `"tools/loadtest/catalogue/modules.generated.go"`
	if needle != "tools/loadtest" || !strings.Contains(line, generated) {
		return false
	}
	// These exact handlers watch optional generated output for rollback, or
	// recognize its ownership during safe removal/publication. They do not
	// require the starter-only directory to exist. Other files and paths in
	// the same directories remain checked.
	switch file {
	case "internal/apppackages/manager.go", "internal/apppackages/references.go",
		"internal/apppackages/target_references.go", "internal/appui/install.go":
		// An approved occurrence must not hide a different path on the same line.
		return !strings.Contains(strings.ReplaceAll(line, generated, ""), needle)
	}
	return false
}

// TestNoGoIdentifierIsNamedLikeTheModule guards the rename: Init rewrites the
// module path where it prefixes a path (OriginalModule + "/…"), so a Go identifier
// spelled like the original module ("starter") used before a slash would
// become a module path and stop compiling.
func TestNoGoIdentifierIsNamedLikeTheModule(t *testing.T) {
	root, files := trackedCoreFiles(t, "*.go")
	fset := token.NewFileSet()
	for _, rel := range files {
		if rel == "" {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, parser.SkipObjectResolution)
		if err != nil {
			continue // deleted in the working tree, or not ours to parse
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && id.Name == OriginalModule {
				t.Errorf("%s: identifier %q would be renamed with the module; choose another name", fset.Position(id.Pos()), id.Name)
			}
			return true
		})
	}
}

// An extracted Core checkout is three parents above this package. Validate
// its module before any optional Git skip so a stale path cannot bypass a guard.
func trackedCoreFiles(t *testing.T, patterns ...string) (string, []string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil || modfile.ModulePath(raw) != "github.com/gorazana/core" {
		t.Fatalf("repository guard did not resolve the Core module: %s: %v", root, err)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("Git is unavailable: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); os.IsNotExist(err) {
		t.Skip("Core source archive has no Git checkout")
	} else if err != nil {
		t.Fatal(err)
	}
	args := append([]string{"ls-files", "-z", "--"}, patterns...)
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("repository guard could not list tracked Core files: %v", err)
	}
	files := strings.Split(string(out), "\x00")
	if !slices.Contains(files, "console/moduletools/setup/cleanup_test.go") {
		t.Fatal("repository guard did not find its own tracked Core source")
	}
	return root, files
}

// TestSystemCleanupResyncsModules: the wizard's cleanup runs after its
// rename (or with no rename at all), so it regenerates the frontend module
// configuration itself once it has removed something (LOAD-REVIEW).
func TestSystemCleanupResyncsModules(t *testing.T) {
	root := starterFixture(t)
	synced := 0
	s := System{Root: root, Sync: func(got string) error {
		if got != root {
			t.Errorf("synced %q", got)
		}
		synced++
		return nil
	}}
	report, err := s.Cleanup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Removed) == 0 || synced != 1 {
		t.Fatalf("removed %v, synced %d times", report.Removed, synced)
	}
	if _, err := os.Stat(filepath.Join(root, "modules", "fixtures", "a06fixture")); !os.IsNotExist(err) {
		t.Fatalf("fixture module kept: %v", err)
	}
	if _, err := s.Cleanup(context.Background()); err != nil || synced != 1 {
		t.Fatalf("a cleanup with nothing to remove synced again (%d): %v", synced, err)
	}
}

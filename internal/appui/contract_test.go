package appui

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestManagedUILockCannotDropOwnedFiles(t *testing.T) {
	root := installFixture(t, "npm")
	var calls []string
	options := Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}
	if _, err := Use(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	lock, err := readLock(root)
	if err != nil {
		t.Fatal(err)
	}
	delete(lock.ManagedFiles, "bootstrap/app.go")
	raw, _ := encodeJSON(lock)
	writeFixture(t, root, LockName, string(raw))
	if _, err := Use(context.Background(), options); err == nil {
		t.Fatal("incomplete ownership lock accepted as a verified no-op")
	}
}

func TestUsePreservesCompatibleCorePatch(t *testing.T) {
	root := installFixture(t, "npm")
	for _, name := range []string{"go.mod", "modules.lock.json"} {
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, name, strings.ReplaceAll(string(raw), "v0.6.0", "v0.6.1"))
	}
	var calls []string
	if _, err := Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	f, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := requiredVersion(f, "github.com/gorazana/core"); got != "v0.6.1" {
		t.Fatalf("changed compatible Core pin: %s", got)
	}
}

func TestUseNormalizesOnlyLocalCorePlaceholder(t *testing.T) {
	root := installFixture(t, "npm")
	file, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if err = file.AddRequire("github.com/gorazana/core", "v0.0.0"); err != nil {
		t.Fatal(err)
	}
	checkout := filepath.ToSlash(t.TempDir())
	if err = file.AddReplace("github.com/gorazana/core", "", checkout, ""); err != nil {
		t.Fatal(err)
	}
	raw, err := file.Format()
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "go.mod", string(raw))
	var calls []string
	if _, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	after, err := readModule(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := requiredVersion(after, "github.com/gorazana/core"); got != "v0.6.0" {
		t.Fatalf("local placeholder did not normalize to recorded Core publication: %s", got)
	}
	if replacementIdentity(after)["github.com/gorazana/core@"] != checkout+"@" {
		t.Fatal("changed selected local Core source")
	}
}

func TestUsePreservesCorepackManagerIntegrityDeclaration(t *testing.T) {
	root := installFixture(t, "pnpm")
	raw, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "package.json", strings.Replace(string(raw), "pnpm@10.0.0", "pnpm@10.0.0+sha512.abcdef", 1))
	var calls []string
	if _, err = Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "pnpm", &calls, ""), Output: io.Discard}); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "pnpm@10.0.0+sha512.abcdef") {
		t.Fatal("discarded recorded Corepack integrity metadata")
	}
}

func TestUsePreservesEvolvingModuleTypeScriptPaths(t *testing.T) {
	root := installFixture(t, "npm")
	var calls []string
	options := Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard}
	if _, err := Use(context.Background(), options); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(root, "tsconfig.json"))
	if err != nil {
		t.Fatal(err)
	}
	config, err := jsonObject(raw, "tsconfig.json")
	if err != nil {
		t.Fatal(err)
	}
	compiler, err := objectField(config, "compilerOptions")
	if err != nil {
		t.Fatal(err)
	}
	compiler["paths"] = map[string]any{"@inventory/*": []any{"modules/features/inventory/resources/js/*"}}
	raw, _ = encodeJSON(config)
	writeFixture(t, root, "tsconfig.json", string(raw))
	count := len(calls)
	result, err := Use(context.Background(), options)
	if err != nil || result.Changed || len(calls) != count {
		t.Fatalf("normal module paths invalidated UI selection: %+v %v", result, err)
	}
	compiler["types"] = []any{"node"}
	raw, _ = encodeJSON(config)
	writeFixture(t, root, "tsconfig.json", string(raw))
	if _, err = Use(context.Background(), options); err == nil || !strings.Contains(err.Error(), "missing React kit types") {
		t.Fatalf("missing UI wiring accepted: %v", err)
	}
}

func TestPinnedFrameworkCannotBeReplaced(t *testing.T) {
	for _, replacement := range []string{"github.com/goravel/framework => github.com/goravel/framework v1.18.1", "github.com/goravel/framework => ../framework", "github.com/wailsapp/wails/v3 => github.com/wailsapp/wails/v3 v3.0.1"} {
		root := installFixture(t, "npm")
		raw, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err != nil {
			t.Fatal(err)
		}
		writeFixture(t, root, "go.mod", string(raw)+"\nreplace "+replacement+"\n")
		f, err := readModule(root)
		if err != nil {
			t.Fatal(err)
		}
		if err = checkPins(f); err == nil {
			t.Fatalf("replacement bypassed required pins: %s", replacement)
		}
	}
}

func TestPublishedNodeValidationAndActiveModules(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node is unavailable")
	}
	version, err := exec.Command(node, "--version").Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasPrefix(string(version), "v18.") || strings.HasPrefix(string(version), "v20.") {
		t.Skip("A2 requires Node >=22.12")
	}
	root := t.TempDir()
	packageRoot := filepath.Join(root, "node_modules", "@gorazana", "ui-react")
	err = filepath.WalkDir("testdata/react", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		relative, _ := filepath.Rel("testdata/react", name)
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		writeFixture(t, packageRoot, filepath.ToSlash(relative), string(raw))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "scripts/gorazana-ui-modules.mjs", activeModulesScript)
	writeFixture(t, root, "scripts/gorazana-ui-contracts.mjs", contractScript)
	writeFixture(t, root, "modules.lock.json", `{"schema":1,"modules":{"described_fixture":{"group":"fixtures"},"legacy":{}}}`)
	writeFixture(t, root, "modules/fixtures/described_fixture/module.json", `{"key":"described_fixture","ui":{"react":[]}}`)
	writeFixture(t, root, "modules/legacy/module.json", `{"key":"legacy"}`)
	for _, name := range []string{"gorazana-ui-modules.mjs", "gorazana-ui-contracts.mjs"} {
		cmd := exec.Command(node, "--check", filepath.Join(root, "scripts", name))
		if raw, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("invalid generated JavaScript: %s: %v\n%s", name, err, raw)
		}
	}
	run := func() ([]byte, error) {
		cmd := exec.Command(node, "--input-type=module", "--eval", validateInstalledScript)
		cmd.Dir = root
		return cmd.CombinedOutput()
	}
	raw, err := run()
	if err != nil {
		t.Fatalf("published validator refused valid active modules: %v\n%s", err, raw)
	}
	var manifest Manifest
	if err = json.Unmarshal(raw, &manifest); err != nil || manifest.ClientContractDigest != ReactClientDigest {
		t.Fatalf("validator did not return pinned contract: %v\n%s", err, raw)
	}
	writeFixture(t, root, "modules/fixtures/described_fixture/ui/react/Surprise.tsx", "export default function Surprise() { return null }\n")
	raw, err = run()
	if err == nil || !strings.Contains(string(raw), "undeclared path") {
		t.Fatalf("A2 accepted arbitrary module UI code: %v\n%s", err, raw)
	}
}

func TestUsePreservesEditsAtSnapshotBoundary(t *testing.T) {
	root := installFixture(t, "npm")
	// Keep the initial snapshot busy long enough to deliver an editor's write
	// after the operation lock exists but before bootstrap is copied.
	writeFixture(t, root, "000-before-bootstrap", strings.Repeat("x", 32<<20))
	original, err := os.ReadFile(filepath.Join(root, "bootstrap/app.go"))
	if err != nil {
		t.Fatal(err)
	}
	const marker = "// concurrent application edit retained by the UI transform\n"
	edited := make(chan error, 1)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		ticker := time.NewTicker(100 * time.Microsecond)
		defer ticker.Stop()
		for {
			if _, err := os.Stat(filepath.Join(root, ".gorazana-packages.lock")); err == nil {
				edited <- os.WriteFile(filepath.Join(root, "bootstrap/app.go"), append(original, []byte(marker)...), 0644)
				return
			}
			select {
			case <-stop:
				return
			case <-timer.C:
				edited <- fmt.Errorf("operation lock was not observed")
				return
			case <-ticker.C:
			}
		}
	}()
	var calls []string
	_, installErr := Use(context.Background(), Options{Dir: root, Kit: "react", Run: fixtureRunner(t, "npm", &calls, ""), Output: io.Discard})
	if err := <-edited; err != nil {
		t.Fatal(err)
	}
	current, err := os.ReadFile(filepath.Join(root, "bootstrap/app.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(current), marker) {
		t.Fatalf("lost app edit; installation returned %v", installErr)
	}
}

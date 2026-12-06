package scaffold

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/modulelayout"
	"github.com/gorazana/core/module/manifest"
)

func fixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for name, content := range map[string]string{"go.mod": "module example.test/starter\n", "bootstrap/modules.go": "package bootstrap\nimport (\"example.test/starter/core/module\")\nfunc Modules() []module.Module {return []module.Module{}}\n", "tsconfig.json": "{\"compilerOptions\":{}}\n", "tygo.yaml": "packages: []\n", "modules.lock.json": scaffoldLockFixture} {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "modules"), 0755); err != nil {
		t.Fatal(err)
	}
	return root
}
func TestRejectNamesAndExistingModule(t *testing.T) {
	for _, name := range []string{"", "a", "../escape", "Core", "core", "bad-name", strings.Repeat("x", 33)} {
		if _, err := Render(name, "", "example.test/starter"); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	root := fixture(t)
	target := filepath.Join(root, "modules/inventory")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "keep"), []byte("keep"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := Generate(t.Context(), root, map[string]string{}, "inventory", "", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("overwrote existing module")
	}
	b, err := os.ReadFile(filepath.Join(target, "keep"))
	if err != nil || string(b) != "keep" {
		t.Fatal("existing content changed")
	}
}
func TestSyncFailureRollsBackOwnedWrites(t *testing.T) {
	root := fixture(t)
	before, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	err := Generate(t.Context(), root, map[string]string{}, "inventory", "", func(_ context.Context, r string) error {
		_ = os.WriteFile(filepath.Join(r, "tsconfig.json"), []byte("changed"), 0644)
		return errors.New("synthetic sync failure")
	})
	if err == nil {
		t.Fatal("failure swallowed")
	}
	if _, err := os.Stat(filepath.Join(root, "modules/inventory")); !os.IsNotExist(err) {
		t.Fatal("generated module left behind")
	}
	after, _ := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if string(before) != string(after) {
		t.Fatal("bootstrap not rolled back")
	}
	b, _ := os.ReadFile(filepath.Join(root, "tsconfig.json"))
	if string(b) != "{\"compilerOptions\":{}}\n" {
		t.Fatal("config not rolled back")
	}
}
func TestCompositionAddsOnlyDescriptorAndImport(t *testing.T) {
	source := []byte("package bootstrap\nimport (\"example.test/starter/core/module\")\nfunc Modules() []module.Module { return []module.Module{} }\n")
	out, err := composition(source, "example.test/starter/modules/inventory", "inventory")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "inventorymodule.Module()") || !strings.Contains(string(out), "example.test/starter/modules/inventory") {
		t.Fatal(string(out))
	}
	if _, err = composition(out, "example.test/starter/modules/inventory", "inventory"); err == nil {
		t.Fatal("duplicate composition accepted")
	}
}

func TestGeneratedModuleBuildsAndRunsTwoTenantFeature(t *testing.T) {
	// The extracted core has no bootable app of its own. Run this test on
	// a disposable copy of an installed app containing Defender and Tenancy.
	sourceApp := os.Getenv("GORAZANA_SCAFFOLD_TEST_APP")
	if sourceApp == "" {
		t.Skip("set GORAZANA_SCAFFOLD_TEST_APP to an app with Defender and Tenancy")
	}
	root, err := filepath.Abs(sourceApp)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "bootstrap/modules.go")); err != nil {
		t.Fatalf("expected an installed Gorazana app: %v", err)
	}
	moduleDirs, err := modulelayout.Directories(root)
	if err != nil {
		t.Fatal(err)
	}
	destination := t.TempDir()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		first := strings.Split(rel, string(filepath.Separator))[0]
		if first == "node_modules" || first == "storage" || first == ".git" || first == ".gorazana-backup" || first == ".testbench" || first == ".agents" || first == "docs" || first == "test-results" || first == "playwright-report" {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".env") && entry.Name() != ".env.example" {
			return nil
		}
		target := filepath.Join(destination, rel)
		if entry.Type()&os.ModeSymlink != 0 {
			if moduleDirs[entry.Name()] == path {
				checkout, err := filepath.EvalSymlinks(path)
				if err != nil {
					return err
				}
				return os.Symlink(checkout, target)
			}
			return nil
		}
		if entry.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	for step, args := range [][]string{{"run", ".", "artisan", "make:module", "demo", "--group", "samples"}, {"build", "./..."}, {"test", "./modules/samples/demo/...", "-count=1"}} {
		cmd := exec.CommandContext(t.Context(), "go", args...)
		cmd.Dir = destination
		cmd.Env = append(os.Environ(), "APP_ENV=testing", "APP_KEY=0123456789abcdef0123456789abcdef", "GOFLAGS="+strings.TrimSpace(os.Getenv("GOFLAGS")+" -buildvcs=false"), "DB_CONNECTION=sqlite", "DB_DATABASE="+filepath.Join(destination, "setup.sqlite"), "SESSION_DRIVER=file", "CACHE_STORE=memory", "TENANT_SHARED_CONNECTION=sqlite", "TENANT_DATABASE_SERVERS=", "TENANT_DATABASE_DIRECTORY="+filepath.Join(destination, "tenants"), "TENANT_LOCK_DIRECTORY="+filepath.Join(destination, "locks"), "STARTER_E2E_SERVER=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("generated %v: %v\n%s", args, err, out)
		}
		if step == 0 {
			raw, err := os.ReadFile(filepath.Join(destination, "modules/samples/demo/module.json"))
			if err != nil {
				t.Fatal(err)
			}
			declared, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil || declared.Key != "demo" || !declared.UI.Pages || !reflect.DeepEqual(declared.Storage.Scoped, []string{"demo_items"}) {
				t.Fatalf("generated declared manifest: %#v; %v", declared, err)
			}
			raw, err = os.ReadFile(filepath.Join(destination, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			local := lock.Modules["demo"]
			if local.Origin != "local" || local.Group != "samples" || local.Version != declared.Version {
				t.Fatalf("generated local provenance: %#v", local)
			}
		}
	}
}

func TestGeneratorLockAndSymlinkSafety(t *testing.T) {
	root := fixture(t)
	lock := filepath.Join(root, "modules/.starter-generator.lock")
	if err := os.WriteFile(lock, []byte("another generator"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Generate(t.Context(), root, map[string]string{}, "inventory", "", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("ignored generator lock")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.RemoveAll(filepath.Join(root, "modules")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "modules")); err != nil {
		t.Fatal(err)
	}
	if err := Generate(t.Context(), root, map[string]string{}, "inventory", "", func(context.Context, string) error { return nil }); err == nil {
		t.Fatal("followed symlink")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatal("outside directory modified")
	}
}

func TestCompositionRefusesOccupiedAliases(t *testing.T) {
	for name, occupied := range map[string]string{
		"explicit import": `import inventorymodule "example.test/existing"`,
		"implicit import": `import "example.test/inventorymodule"`,
		"variable":        `var inventorymodule = 1`,
		"constant":        `const inventorymodule = 1`,
		"type":            `type inventorymodule struct{}`,
		"function":        `func inventorymodule() {}`,
	} {
		t.Run(name, func(t *testing.T) {
			source := []byte("package bootstrap\nimport \"example.test/starter/core/module\"\n" + occupied + "\nfunc Modules() []module.Module { return []module.Module{} }\n")
			if _, err := composition(source, "example.test/starter/modules/stock/inventory", "inventory"); err == nil || !strings.Contains(err.Error(), "alias") {
				t.Fatalf("accepted occupied import alias (%s): %v", name, err)
			}
		})
	}
}

func writeModule(t *testing.T, root, rel string) {
	t.Helper()
	dir := filepath.Join(root, "modules", rel)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "module.go"), []byte("package x\n"), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateGroupedModule(t *testing.T) {
	root := fixture(t)
	noSync := func(context.Context, string) error { return nil }
	if err := generate(t.Context(), root, map[string]string{}, "inventory", "stock", noSync, describeFixture(t, "stock")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "modules/stock/inventory/module.go")); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
	if err != nil || !strings.Contains(string(b), `"example.test/starter/modules/stock/inventory"`) {
		t.Fatalf("composition import not grouped: %v\n%s", err, b)
	}
	entries, _ := os.ReadDir(filepath.Join(root, "modules"))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			t.Fatalf("left %s behind", entry.Name())
		}
	}
	// Grouped modules exist now, so a flat module is refused.
	directories := map[string]string{"inventory": filepath.Join(root, "modules", "stock", "inventory")}
	if err := Generate(t.Context(), root, directories, "orders", "", noSync); err == nil || !strings.Contains(err.Error(), "--group") {
		t.Fatalf("flat module accepted beside groups: %v", err)
	}
	// Existing keys are refused in any group; a name may not be a group; a group may not be a key.
	for _, c := range [][2]string{{"inventory", "other"}, {"stock", "other"}, {"orders", "inventory"}} {
		if err := Generate(t.Context(), root, directories, c[0], c[1], noSync); err == nil {
			t.Fatalf("accepted %s in group %s", c[0], c[1])
		}
	}
	if err := generate(t.Context(), root, directories, "orders", "stock", noSync, describeFixture(t, "stock")); err != nil {
		t.Fatal(err)
	}
}

func TestGenerateFlatWhileNoGroupsAndRefusesFlatKeyClash(t *testing.T) {
	root := fixture(t)
	writeModule(t, root, "existing")
	noSync := func(context.Context, string) error { return nil }
	directories := map[string]string{"existing": filepath.Join(root, "modules", "existing")}
	if err := Generate(t.Context(), root, directories, "existing", "stock", noSync); err == nil {
		t.Fatal("accepted a key held by a flat module")
	}
	if err := generate(t.Context(), root, directories, "inventory", "", noSync, describeFixture(t, "")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "modules/inventory/module.go")); err != nil {
		t.Fatal(err)
	}
}

func TestGroupedSyncFailureRemovesNewGroupOnly(t *testing.T) {
	root := fixture(t)
	fail := func(context.Context, string) error { return errors.New("synthetic sync failure") }
	if err := Generate(t.Context(), root, map[string]string{}, "inventory", "stock", fail); err == nil {
		t.Fatal("failure swallowed")
	}
	if _, err := os.Stat(filepath.Join(root, "modules/stock")); !os.IsNotExist(err) {
		t.Fatal("new group directory left behind")
	}
	writeModule(t, root, "stock/existing")
	if err := Generate(t.Context(), root, map[string]string{"existing": filepath.Join(root, "modules", "stock", "existing")}, "inventory", "stock", fail); err == nil {
		t.Fatal("failure swallowed")
	}
	if _, err := os.Stat(filepath.Join(root, "modules/stock/existing/module.go")); err != nil {
		t.Fatal("existing group content removed")
	}
	if _, err := os.Stat(filepath.Join(root, "modules/stock/inventory")); !os.IsNotExist(err) {
		t.Fatal("generated module left behind")
	}
}

package apppackages

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/internal/packageownership"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestPackageSpecifications(t *testing.T) {
	for input, want := range map[string]string{
		"native":                              "github.com/gorazana/native@latest",
		"access":                              "github.com/gorazana/defender@latest",
		"defender@v0.1.0":                     "github.com/gorazana/defender@v0.1.0",
		"gorazana/tenancy":                    "github.com/gorazana/tenancy@latest",
		"github.com/acme/inventory/v2@v2.3.4": "github.com/acme/inventory/v2@v2.3.4",
	} {
		got, err := parseSpec(input)
		if err != nil || got.String() != want {
			t.Errorf("%q = %v, %v; want %s", input, got, err, want)
		}
	}
	for _, input := range []string{"", "-bad", "../inventory", "tenancy@", "tenancy@none", "tenancy@v1@v2", "tenancy@main\nother", "unknown"} {
		if _, err := parseSpec(input); err == nil {
			t.Errorf("accepted invalid spec %q", input)
		}
	}
}

func TestAddDefenderDoesNotInstallTenancy(t *testing.T) {
	for _, input := range []string{"defender", "access"} {
		t.Run(input, func(t *testing.T) {
			f := newPackageFixture(t)
			access := f.source("github.com/gorazana/defender", "access", "identity")
			tenancy := f.source("github.com/gorazana/tenancy", "tenancy", "platform")
			if err := Add(f.options(), []string{input}); err != nil {
				t.Fatal(err)
			}
			state, err := packageownership.Read(f.app)
			if err != nil {
				t.Fatal(err)
			}
			if len(state.Packages) != 1 || state.Packages["access"].ModulePath != access {
				t.Fatalf("unexpected installed packages: %+v", state.Packages)
			}
			for _, call := range f.calls {
				if strings.Contains(call, tenancy) {
					t.Fatalf("Defender unexpectedly selected Tenancy: %s", call)
				}
			}
		})
	}
}

func TestAddPublishesOnlyExplicitPackagesAsWritableSources(t *testing.T) {
	f := newPackageFixture(t)
	access := f.source("github.com/gorazana/defender", "access", "identity")
	tenancy := f.source("github.com/gorazana/tenancy", "tenancy", "platform", "access")
	selected := f.available[tenancy]
	selected.Replace = &goModule{Path: tenancy, Dir: selected.Dir}
	selected.Dir = filepath.Join(t.TempDir(), "unused-cache-path")
	f.available[tenancy] = selected
	if err := Add(f.options(), []string{"gorazana/tenancy", "defender"}); err != nil {
		t.Fatal(err)
	}
	source, _ := os.ReadFile(filepath.Join(f.app, "bootstrap/modules.go"))
	activated, err := ReadComposition(source)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{}
	for _, entry := range activated {
		paths = append(paths, entry.ImportPath)
	}
	if !reflect.DeepEqual(paths, []string{access, tenancy}) {
		t.Fatalf("activation order %v", paths)
	}
	published := filepath.Join(f.app, "modules/tenancy")
	info, err := os.Stat(filepath.Join(published, "resources/js/page.tsx"))
	if err != nil || info.Mode().Perm()&0200 == 0 {
		t.Fatalf("published source is not writable: %v, %v", info, err)
	}
	raw, _ := os.ReadFile(filepath.Join(f.available[tenancy].Replace.Dir, "resources/js/page.tsx"))
	if string(raw) != "export default 'tenancy'\n" {
		t.Fatalf("cache source changed: %q", raw)
	}
	state, err := packageownership.Read(f.app)
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Packages) != 2 || state.Packages["tenancy"].Files["resources/js/types/generated.ts"] == "" {
		t.Fatalf("published and generated files were not recorded: %#v", state)
	}
	lock := f.lock()
	if lock.Modules["tenancy"].Group != "" || lock.Modules["access"].Origin != "local" {
		t.Fatalf("lock: %#v", lock)
	}
	for _, command := range []string{"npm run types", "npm run glyphs", "npm run build", "go build -o", "go run . artisan migrate"} {
		if indexCall(f.calls, command) < 0 {
			t.Errorf("missing %s in %v", command, f.calls)
		}
	}
	if indexCall(f.calls, "npm run build") > indexCall(f.calls, "go build -o") ||
		indexCall(f.calls, "go build -o") > indexCall(f.calls, "go run . artisan migrate") {
		t.Fatalf("verification did not precede migration: %v", f.calls)
	}
	if first := indexCall(f.calls, "go run . artisan modules:apply --installed="); first < 0 || first <= indexCall(f.calls, "go run . artisan migrate") {
		t.Fatalf("first install lifecycle missing or out of order: %v", f.calls)
	}
	firstApply := indexCall(f.calls, "go run . artisan modules:apply --installed=")
	firstSeed := indexCall(f.calls, "go run . artisan db:seed")
	if firstApply < 0 || firstSeed != firstApply+1 {
		t.Fatalf("fresh apply/seed order: %v", f.calls)
	}
	f.calls = nil
	if err := Add(f.options(), []string{"tenancy"}); err != nil {
		t.Fatalf("repeated add: %v", err)
	}
	if indexCall(f.calls, "go run . artisan db:seed") >= 0 {
		t.Fatalf("ordinary update reseeded roles: %v", f.calls)
	}

	source, _ = os.ReadFile(filepath.Join(f.app, "bootstrap/modules.go"))
	activated, _ = ReadComposition(source)
	if len(activated) != 2 {
		t.Fatalf("repeated add duplicated descriptors: %s", source)
	}
}

func TestAddRestoresSourceWhenVerificationFails(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	before, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	f.fail = "go build -o"
	if err := Add(f.options(), []string{"github.com/acme/inventory@v0.1.0"}); err == nil || !strings.Contains(err.Error(), "source changes restored") {
		t.Fatalf("expected actionable restored failure, got %v", err)
	}
	after, err := hashTree(f.app)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("failed add changed app files\nbefore %v\nafter %v", before, after)
	}
	if f.migrations != 0 {
		t.Fatal("migration ran before verification passed")
	}
}

func TestAddRefusesEditedPublicationBeforeRunningTools(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{"github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(f.app, "modules/inventory/resources/js/page.tsx")
	if err := os.WriteFile(file, []byte("host customization"), 0644); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	for _, action := range []func() error{
		func() error { return Add(f.options(), []string{"github.com/acme/inventory"}) },
		func() error { return Remove(f.options(), []string{"inventory"}) },
	} {
		err := action()
		if err == nil || !strings.Contains(err.Error(), "local edits") {
			t.Fatalf("expected ownership refusal, got %v", err)
		}
	}
	if len(f.calls) != 0 {
		t.Fatalf("tools ran before ownership check: %v", f.calls)
	}
	got, _ := os.ReadFile(file)
	if string(got) != "host customization" {
		t.Fatalf("local file overwritten: %q", got)
	}
}

func TestRemoveRefusesDependentsAndRetainsData(t *testing.T) {
	f := newPackageFixture(t)
	f.observed = func(catalogue.Lock) ([]module.Observation, error) {
		return []module.Observation{{Module: "inventory", Points: map[string][]string{}}, {Module: "orders", Points: map[string][]string{"core.migrations": {"orders_create_items"}}}}, nil
	}
	f.source("github.com/acme/inventory", "inventory", "features")
	f.source("github.com/acme/orders", "orders", "features", "inventory")
	if err := Add(f.options(), []string{"github.com/acme/orders", "github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	if err := Remove(f.options(), []string{"inventory"}); err == nil || !strings.Contains(err.Error(), "core.capability.missing") || !strings.Contains(err.Error(), "inventory.service") {
		t.Fatalf("expected hard dependent refusal, got %v", err)
	}
	for _, call := range f.calls {
		if !strings.HasPrefix(call, "go env") && !strings.HasPrefix(call, "go list") {
			t.Fatalf("dependent refusal ran a mutating command: %s", call)
		}
	}
	beforeDB, _ := os.ReadFile(filepath.Join(f.app, "database.sqlite"))
	migrations := f.migrations
	if err := Remove(f.options(), []string{"orders"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(f.app, "modules/orders")); !os.IsNotExist(err) {
		t.Fatalf("publication still present: %v", err)
	}
	lock := f.lock()
	if _, exists := lock.Modules["orders"]; exists {
		t.Fatal("removed module still installed in lock")
	}
	retired := lock.Retired["orders"]
	if !slices.Contains(retired.Tables.Installation, "orders_items") || !slices.Contains(retired.Migrations.Installation, "orders_create_items") {
		t.Fatalf("retained metadata lost: %#v", retired)
	}
	retiredSource, _ := os.ReadFile(filepath.Join(f.app, "bootstrap/retired.go"))
	if !bytes.Contains(retiredSource, []byte("orders_items")) || !bytes.Contains(retiredSource, []byte("github.com/gorazana/core/database")) {
		t.Fatalf("retired source was not external-core compatible: %s", retiredSource)
	}
	afterDB, _ := os.ReadFile(filepath.Join(f.app, "database.sqlite"))
	if !bytes.Equal(beforeDB, afterDB) || f.migrations != migrations {
		t.Fatal("removal touched operational data")
	}
}

func TestRemoveRestoresSourceOnBuildFailure(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{"github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	before, _ := hashTree(f.app)
	f.fail = "npm run build"
	if err := Remove(f.options(), []string{"inventory"}); err == nil {
		t.Fatal("expected build failure")
	}
	after, _ := hashTree(f.app)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("failed removal changed app files\nbefore %v\nafter %v", before, after)
	}
}

func TestAddRejectsFrameworkDriftAndMissingCapabilities(t *testing.T) {
	t.Run("framework", func(t *testing.T) {
		f := newPackageFixture(t)
		f.source("github.com/acme/inventory", "inventory", "features")
		before, _ := hashTree(f.app)
		f.drift = true
		err := Add(f.options(), []string{"github.com/acme/inventory"})
		if err == nil || !strings.Contains(err.Error(), "v1.18.0") {
			t.Fatalf("framework drift accepted: %v", err)
		}
		after, _ := hashTree(f.app)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("framework refusal did not restore source")
		}
	})
	t.Run("unknown dependency", func(t *testing.T) {
		f := newPackageFixture(t)
		f.source("github.com/acme/orders", "orders", "features", "inventory")
		before, _ := hashTree(f.app)
		err := Add(f.options(), []string{"github.com/acme/orders"})
		if err == nil || !strings.Contains(err.Error(), "core.capability.missing") || !strings.Contains(err.Error(), "inventory.service") {
			t.Fatalf("unknown dependency guessed: %v", err)
		}
		after, _ := hashTree(f.app)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("dependency refusal did not restore source")
		}
	})
	t.Run("cycle", func(t *testing.T) {
		f := newPackageFixture(t)
		f.source("github.com/acme/orders", "orders", "features", "inventory")
		f.source("github.com/acme/inventory", "inventory", "features", "orders")
		err := Add(f.options(), []string{"github.com/acme/orders", "github.com/acme/inventory"})
		if err == nil || !strings.Contains(err.Error(), "cycle") {
			t.Fatalf("dependency cycle accepted: %v", err)
		}
		if f.migrations != 0 {
			t.Fatal("cycle reached migrations")
		}
	})
}

func TestAddKeepsVerifiedSourceWhenMigrationFails(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	f.fail = "go run . artisan migrate"
	err := Add(f.options(), []string{"github.com/acme/inventory"})
	if err == nil || !strings.Contains(err.Error(), "installed; migration failed") {
		t.Fatalf("wrong migration failure semantics: %v", err)
	}
	state, err := packageownership.Read(f.app)
	if err != nil || len(state.Packages) != 1 {
		t.Fatalf("verified installation was rolled back: %#v, %v", state, err)
	}
	if f.migrations != 1 {
		t.Fatalf("migration calls %d", f.migrations)
	}
}

func TestRemoveRefusesProtectedModulesAndOutsideReferences(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/gorazana/defender", "access", "identity")
	f.source("github.com/gorazana/tenancy", "tenancy", "platform", "access")
	f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{"access", "github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	if err := Remove(f.options(), []string{"access"}); err == nil || !strings.Contains(err.Error(), "protected module") {
		t.Fatalf("base removal accepted: %v", err)
	}
	file := filepath.Join(f.app, "host.go")
	if err := os.WriteFile(file, []byte("package main\nimport _ \"github.com/acme/inventory/service\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	err := Remove(f.options(), []string{"inventory"})
	if err == nil || !strings.Contains(err.Error(), "host.go") {
		t.Fatalf("outside Go reference accepted: %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("outside-reference refusal ran tools: %v", f.calls)
	}
}

func TestRemoveChecksReplacementSourceAndGeneratedLoadtestReferences(t *testing.T) {
	t.Run("selected source changed", func(t *testing.T) {
		f := newPackageFixture(t)
		path := f.source("github.com/acme/inventory", "inventory", "features")
		if err := Add(f.options(), []string{path}); err != nil {
			t.Fatal(err)
		}
		before, _ := hashTree(f.app)
		source := filepath.Join(f.available[path].Dir, "module.go")
		if err := os.Chmod(source, 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(source, []byte("package inventorymodule\n// new backend source\n"), 0644); err != nil {
			t.Fatal(err)
		}
		err := Remove(f.options(), []string{"inventory"})
		if err == nil || !strings.Contains(err.Error(), "selected source changed") {
			t.Fatalf("unpublished replacement change accepted: %v", err)
		}
		after, _ := hashTree(f.app)
		if !reflect.DeepEqual(before, after) {
			t.Fatal("source-drift refusal changed app files")
		}
	})
	t.Run("generated loadtest imports", func(t *testing.T) {
		f := newPackageFixture(t)
		f.source("github.com/acme/inventory", "inventory", "features")
		if err := Add(f.options(), []string{"github.com/acme/inventory"}); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, f.app, "tools/loadtest/catalogue/modules.generated.go",
			"// Code generated by npm run modules:sync. DO NOT EDIT.\n\npackage catalogue\n\nimport _ \"github.com/acme/inventory/tests/loadtest\"\n")
		if err := Remove(f.options(), []string{"inventory"}); err != nil {
			t.Fatal(err)
		}
	})
}

type packageFixture struct {
	observed   func(catalogue.Lock) ([]module.Observation, error)
	t          *testing.T
	app        string
	available  map[string]goModule
	selected   map[string]goModule
	calls      []string
	fail       string
	drift      bool
	migrations int
}

func newPackageFixture(t *testing.T) *packageFixture {
	t.Helper()
	app, core := t.TempDir(), t.TempDir()
	f := &packageFixture{t: t, app: app, available: map[string]goModule{}, selected: map[string]goModule{
		corePath:      {Path: corePath, Version: "v0.1.0", Dir: core},
		frameworkPath: {Path: frameworkPath, Version: frameworkVersion},
	}}
	writeTestFile(t, core, "go.mod", "module github.com/gorazana/core\n\ngo 1.26.11\n")
	writeTestFile(t, core, "providers/module.json", `{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.8.0","core":"^0.8","title":"Core","summary":"Synthetic selected source","provides":[{"capability":"workspace.registry","version":"1.0"}]}`)

	lock := catalogue.Lock{Schema: 1, Source: catalogue.LockSource{URL: "https://github.com/gorazana/core", Ref: "v0.1.0"}, ModulePath: "myapp", Modules: map[string]catalogue.LockedModule{}, Retired: map[string]catalogue.RetiredModule{}}
	raw, _ := json.MarshalIndent(lock, "", "  ")
	retired, err := catalogue.RenderRetired(lock)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"go.mod":                               "module myapp\n\ngo 1.26.11\n\nrequire (\n github.com/gorazana/core v0.1.0\n github.com/goravel/framework v1.18.0\n)\n",
		"go.sum":                               "original sums\n",
		"bootstrap/modules.go":                 "package bootstrap\n\nimport \"github.com/gorazana/core/module\"\n\n// Keep this host comment.\nfunc Modules() []module.Module {\n return []module.Module{\n }\n}\n\nfunc hostHelper() string { return \"custom host code\" }\n",
		"bootstrap/retired.go":                 string(retired),
		"modules.lock.json":                    string(raw),
		"core/resources/js/types/generated.ts": "original core types\n",
		"tsconfig.json":                        "original tsconfig\n", "tygo.yaml": "original tygo\n",
		"package.json":    "{\"dependencies\":{},\"devDependencies\":{}}",
		"database.sqlite": "operational data; must survive\n",
	} {
		writeTestFile(t, app, name, data)
	}
	return f
}

func (f *packageFixture) source(path, key, group string, requires ...string) string {
	f.t.Helper()
	dir := f.t.TempDir()
	declaration := testPackageManifest(key, group, requires...)
	declaration.Package = path
	raw, err := json.MarshalIndent(declaration, "", "  ")
	if err != nil {
		f.t.Fatal(err)
	}
	for name, data := range map[string]string{
		"go.mod":                "module " + path + "\n\ngo 1.26.11\n",
		"module.go":             "package " + key + "module\n",
		"module.json":           string(raw),
		"resources/js/page.tsx": "export default '" + key + "'\n",
		"http/props/item.go":    "package props\ntype Item struct { ID uint }\n",
	} {
		writeTestFile(f.t, dir, name, data)
		if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(name)), 0444); err != nil {
			f.t.Fatal(err)
		}
	}
	f.available[path] = goModule{Path: path, Version: "v0.1.0", Dir: dir}
	return path
}

func (f *packageFixture) options() Options {
	return Options{Dir: f.app, Run: f.run, Output: &bytes.Buffer{}}
}
func (f *packageFixture) run(cmd *exec.Cmd) error {
	call := strings.Join(fixtureArgs(cmd.Args), " ")
	f.calls = append(f.calls, call)
	if len(cmd.Args) >= 5 && strings.Join(cmd.Args[1:4], " ") == "list -m -json" {
		value, ok := f.selected[cmd.Args[4]]
		if !ok {
			return fmt.Errorf("unknown module %s", cmd.Args[4])
		}
		return json.NewEncoder(cmd.Stdout).Encode(value)
	}
	if len(cmd.Args) >= 2 && cmd.Args[1] == "get" {
		for _, arg := range cmd.Args[2:] {
			path, _, ok := strings.Cut(arg, "@")
			if !ok {
				return fmt.Errorf("missing query %s", arg)
			}
			if path == frameworkPath {
				continue
			}
			value, ok := f.available[path]
			if !ok {
				return fmt.Errorf("missing fake source %s", path)
			}
			f.selected[path] = value
		}
		if f.drift {
			f.selected[frameworkPath] = goModule{Path: frameworkPath, Version: "v1.18.1"}
		}
		gomod, _ := os.OpenFile(fixtureModuleFile(cmd), os.O_APPEND|os.O_WRONLY, 0644)
		if gomod != nil {
			fmt.Fprintln(gomod, "// "+call)
			gomod.Close()
		}
	}
	if call == "go run . artisan module:describe --json --observed" && f.fail != call {
		if commandEnvValue(cmd, "STARTER_MODULE_METADATA_DIRECTORY") == "" || commandEnvValue(cmd, "GOWORK") != "off" {
			return errors.New("description child missing isolated environment")
		}
		lock := f.lock()
		var observations []module.Observation
		if f.observed != nil {
			var err error
			observations, err = f.observed(lock)
			if err != nil {
				return err
			}
		} else {
			for key := range lock.Modules {
				observations = append(observations, module.Observation{Module: key, Points: map[string][]string{}})
			}
		}
		return json.NewEncoder(cmd.Stdout).Encode(observations)
	}
	if call == "npm run types" {
		for name, data := range map[string]string{"tsconfig.json": "generated config", "tygo.yaml": "generated tygo", "core/resources/js/types/generated.ts": "generated core types", "core/resources/js/routes.generated.ts": "generated routes"} {
			writeTestFile(f.t, f.app, name, data)
		}
		_ = filepath.WalkDir(filepath.Join(f.app, "modules"), func(path string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && entry.Name() == "module.json" {
				writeTestFile(f.t, filepath.Dir(path), "resources/js/types/generated.ts", "generated module types")
			}
			return err
		})
	}
	if call == "npm run glyphs" {
		writeTestFile(f.t, f.app, "core/resources/styles/glyphs.generated.css", "generated glyphs")
	}
	if call == "npm run build" {
		writeTestFile(f.t, f.app, "public/build/manifest.json", "generated build")
	}
	if call == "go run . artisan migrate" {
		f.migrations++
	}
	if f.fail != "" && strings.HasPrefix(call, f.fail) {
		if cmd.Stderr != nil {
			fmt.Fprintln(cmd.Stderr, "fixture verification failed")
		}
		return errors.New("fixture command failure")
	}
	return nil
}
func (f *packageFixture) lock() catalogue.Lock {
	f.t.Helper()
	raw, err := os.ReadFile(filepath.Join(f.app, "modules.lock.json"))
	if err != nil {
		f.t.Fatal(err)
	}
	lock, err := catalogue.DecodeLock(bytes.NewReader(raw))
	if err != nil {
		f.t.Fatal(err)
	}
	return lock
}

func testPackageManifest(key, _ string, requires ...string) manifest.Manifest {
	declaration := manifest.Manifest{
		Schema: 2, Key: key, Package: "github.com/acme/" + key, Version: "0.1.0", Core: "^0.8",
		Title: key, Summary: key + " package", Protected: key == "access" || key == "tenancy",
		Provides: []manifest.Capability{{Capability: key + ".service", Version: manifest.APIVersion{Major: 1}}},
	}
	declaration.Storage.Installation = []string{key + "_items"}
	for _, dependency := range requires {
		declaration.Requires = append(declaration.Requires, manifest.Requirement{Capability: dependency + ".service", Range: "^1"})
	}
	return declaration
}

func writeTestFile(t *testing.T, root, name, data string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}
func indexCall(calls []string, prefix string) int {
	return slices.IndexFunc(calls, func(call string) bool { return strings.HasPrefix(call, prefix) })
}

func fixtureModuleFile(cmd *exec.Cmd) string {
	path := "go.mod"
	for _, flag := range strings.Fields(commandEnvValue(cmd, "GOFLAGS")) {
		if value, ok := strings.CutPrefix(flag, "-modfile="); ok {
			path = value
		}
	}
	return filepath.Join(cmd.Dir, path)
}
func commandEnvValue(cmd *exec.Cmd, key string) string {
	var value string
	for _, item := range cmd.Env {
		if v, ok := strings.CutPrefix(item, key+"="); ok {
			value = v
		}
	}
	return value
}

// Keep fake package effects independent of the platform's launcher. The
// package-manager execution tests exercise the actual Windows shim.
func fixtureArgs(args []string) []string {
	if len(args) >= 5 && strings.EqualFold(filepath.Base(args[0]), "cmd.exe") && args[1] == "/d" && args[2] == "/v:off" && args[3] == "/c" {
		return args[4:]
	}
	return args
}

func TestRemoveLifecycleFailureLeavesRetiredSourceAndReportsResume(t *testing.T) {
	f := newPackageFixture(t)
	f.source("github.com/acme/inventory", "inventory", "features")
	if err := Add(f.options(), []string{"github.com/acme/inventory"}); err != nil {
		t.Fatal(err)
	}
	f.calls = nil
	f.fail = "go run . artisan modules:apply"
	err := Remove(f.options(), []string{"inventory"})
	if err == nil || !strings.Contains(err.Error(), "packages removed; lifecycle failed") || !strings.Contains(err.Error(), "resume with go run . artisan modules:apply") {
		t.Fatalf("failure: %v", err)
	}
	if len(f.calls) == 0 || f.calls[len(f.calls)-1] != "go run . artisan modules:apply" {
		t.Fatalf("last command: %v", f.calls)
	}
	if _, exists := f.lock().Modules["inventory"]; exists {
		t.Fatal("verified source retirement was rolled back")
	}
	if _, err := os.Stat(filepath.Join(f.app, "modules/inventory")); !os.IsNotExist(err) {
		t.Fatalf("retired publication: %v", err)
	}
}

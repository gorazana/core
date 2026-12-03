package testbench

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/apppackages"
)

func dependencyFixture(t *testing.T, key, group string, dependencies ...string) string {
	t.Helper()
	dir := t.TempDir()
	manifest, err := json.Marshal(map[string]any{
		"key": key, "defaultGroup": group, "package": "example.com/" + key,
		"requires": map[string]any{"modules": dependencies},
	})
	if err != nil {
		t.Fatal(err)
	}
	put(t, dir, "module.json", string(manifest))
	put(t, dir, "module.go", "package "+key+"\n")
	put(t, dir, "go.mod", "module example.com/"+key+"\n")
	return dir
}

func TestBenchOrdersContractProviderWithoutNamedModuleDependency(t *testing.T) {
	app := t.TempDir()
	put(t, app, "go.mod", "module example.com/bench\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "bootstrap/modules.go", bare)
	provider := dependencyFixture(t, "zauth", "identity")
	consumer := dependencyFixture(t, "tenancy", "platform")
	put(t, provider, "module.json", `{"key":"zauth","defaultGroup":"identity","provides":{"bindings":["security.landlord_accounts"]}}`)
	put(t, consumer, "module.json", `{"key":"tenancy","defaultGroup":"platform","requires":{"modules":[],"bindings":["security.landlord_accounts"]}}`)
	if err := addPackages(app, []string{consumer, provider}, func(*exec.Cmd) error { return nil }); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil || len(activations) != 2 || activations[0].ImportPath != "example.com/zauth" || activations[1].ImportPath != "example.com/tenancy" {
		t.Fatalf("contract provider order=%+v, %v", activations, err)
	}
}

func TestAddPackagesOrdersCompactManifestDependencies(t *testing.T) {
	app := t.TempDir()
	put(t, app, "go.mod", "module example.com/bench\n")
	benchLinkedLockFixture(t, app)
	put(t, app, "bootstrap/modules.go", bare)
	access := dependencyFixture(t, "access", "identity")
	tenancy := dependencyFixture(t, "tenancy", "platform", "access")
	var edits []string
	if err := addPackages(app, []string{tenancy, access}, func(cmd *exec.Cmd) error {
		if effectiveEnv(cmd.Env, "GOWORK") != "off" {
			t.Fatalf("add inherited a workspace: %q", cmd.Args)
		}
		for _, arg := range cmd.Args {
			if strings.HasPrefix(arg, "-require=") {
				edits = append(edits, arg)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"-require=example.com/access@v0.0.0", "-require=example.com/tenancy@v0.0.0"}; !reflect.DeepEqual(edits, want) {
		t.Fatalf("package edit order = %q, want %q", edits, want)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil {
		t.Fatal(err)
	}
	var paths []string
	for _, activation := range activations {
		paths = append(paths, activation.ImportPath)
	}
	if !reflect.DeepEqual(paths, []string{"example.com/access", "example.com/tenancy"}) {
		t.Fatalf("descriptor dependency order = %q", paths)
	}
	for key, source := range map[string]string{"access": access, "tenancy": tenancy} {
		group := map[string]string{"access": "identity", "tenancy": "platform"}[key]
		if target, err := os.Readlink(filepath.Join(app, "modules", group, key)); err != nil || !sameDirectory(target, source) {
			t.Fatalf("%s no longer uses its live checkout: %q, %v", key, target, err)
		}
	}
}

func TestAddPackagesUsesInstalledDependenciesAndRepairsTheirOrder(t *testing.T) {
	app := t.TempDir()
	put(t, app, "go.mod", "module example.com/bench\n")
	benchLinkedLockFixture(t, app)
	access := dependencyFixture(t, "access", "identity")
	tenancy := dependencyFixture(t, "tenancy", "platform", "access")
	source := []byte(bare)
	for _, dir := range []string{tenancy, access} {
		p, err := readPackage(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := linkPackage(app, p); err != nil {
			t.Fatal(err)
		}
		source, err = register(source, p.mod, p.Key, p.name)
		if err != nil {
			t.Fatal(err)
		}
	}
	put(t, app, "bootstrap/modules.go", string(source))
	if err := addPackages(app, []string{tenancy}, func(*exec.Cmd) error { return nil }); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil || len(activations) != 2 || activations[0].ImportPath != "example.com/access" || activations[1].ImportPath != "example.com/tenancy" {
		t.Fatalf("installed dependency order = %#v, %v", activations, err)
	}
}

func TestAddPackagesRejectsDependencyErrorsBeforeChanges(t *testing.T) {
	for _, scenario := range []string{"missing", "cycle", "duplicate key", "group collision"} {
		t.Run(scenario, func(t *testing.T) {
			app := t.TempDir()
			put(t, app, "go.mod", "module example.com/bench\n")
			benchLinkedLockFixture(t, app)
			put(t, app, "bootstrap/modules.go", bare)
			var dirs []string
			switch scenario {
			case "missing":
				dirs = []string{dependencyFixture(t, "tenancy", "platform", "access")}
			case "cycle":
				dirs = []string{dependencyFixture(t, "access", "identity", "tenancy"), dependencyFixture(t, "tenancy", "platform", "access")}
			case "duplicate key":
				dirs = []string{dependencyFixture(t, "access", "identity"), dependencyFixture(t, "access", "identity")}
			case "group collision":
				dirs = []string{dependencyFixture(t, "access", "identity"), dependencyFixture(t, "identity", "platform")}
			}
			err := addPackages(app, dirs, func(cmd *exec.Cmd) error {
				t.Fatalf("invalid selection executed %q", cmd.Args)
				return nil
			})
			if err == nil {
				t.Fatal("accepted invalid package selection")
			}
			if get(t, app, "bootstrap/modules.go") != bare || get(t, app, "go.mod") != "module example.com/bench\n" {
				t.Fatal("invalid selection changed the application")
			}
			if _, err := os.Lstat(filepath.Join(app, "modules")); !os.IsNotExist(err) {
				t.Fatal("invalid selection linked packages")
			}
		})
	}
}

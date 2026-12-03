package testbench

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/module/manifest"
)

func TestBenchPreservesExplicitOrderWithCapabilityProvider(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	provider := benchSourceFixture(t, "zauth", []manifest.Capability{{Capability: "security.landlord_accounts", Version: manifest.APIVersion{Major: 1}}}, nil)
	consumer := benchSourceFixture(t, "tenancy", nil, []manifest.Requirement{{Capability: "security.landlord_accounts", Range: "^1.0"}})
	if err := addPackages(app, []string{consumer, provider}, benchExecutor(t, nil)); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil || len(activations) != 2 || activations[0].ImportPath != "example.com/tenancy" || activations[1].ImportPath != "example.com/zauth" {
		t.Fatalf("explicit descriptor order=%+v, %v", activations, err)
	}
}

func TestAddPackagesKeepsCommandOrderAndFlatPlacement(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	access := benchSourceFixture(t, "access", []manifest.Capability{{Capability: "access.fixture", Version: manifest.APIVersion{Major: 1}}}, nil)
	tenancy := benchSourceFixture(t, "tenancy", nil, []manifest.Requirement{{Capability: "access.fixture", Range: "^1.0"}})
	var edits []string
	if err := addPackages(app, []string{tenancy, access}, benchExecutor(t, func(cmd *exec.Cmd) error {
		for _, arg := range cmd.Args {
			if strings.HasPrefix(arg, "-require=") {
				edits = append(edits, arg)
			}
		}
		return nil
	})); err != nil {
		t.Fatal(err)
	}
	if want := []string{"-require=example.com/tenancy@v0.0.0", "-require=example.com/access@v0.0.0"}; !reflect.DeepEqual(edits, want) {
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
	if !reflect.DeepEqual(paths, []string{"example.com/tenancy", "example.com/access"}) {
		t.Fatalf("explicit descriptor order = %q", paths)
	}
	for key, source := range map[string]string{"access": access, "tenancy": tenancy} {
		if target, err := os.Readlink(filepath.Join(app, "modules", key)); err != nil || !sameDirectory(target, source) {
			t.Fatalf("%s no longer uses its live checkout at flat placement: %q, %v", key, target, err)
		}
	}
}

func TestAddPackagesRetainsActiveOrderWhenRelinkingConsumer(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	access := benchSourceFixture(t, "access", []manifest.Capability{{Capability: "access.fixture", Version: manifest.APIVersion{Major: 1}}}, nil)
	tenancy := benchSourceFixture(t, "tenancy", nil, []manifest.Requirement{{Capability: "access.fixture", Range: "^1.0"}})
	benchInstallFixture(t, app, tenancy, "platform")
	benchInstallFixture(t, app, access, "identity")
	if err := addPackages(app, []string{tenancy}, benchExecutor(t, nil)); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil || len(activations) != 2 || activations[0].ImportPath != "example.com/tenancy" || activations[1].ImportPath != "example.com/access" {
		t.Fatalf("active descriptor order = %#v, %v", activations, err)
	}
	for group, key := range map[string]string{"platform": "tenancy", "identity": "access"} {
		if _, err := os.Lstat(filepath.Join(app, "modules", group, key)); err != nil {
			t.Fatalf("active placement %s/%s was lost: %v", group, key, err)
		}
	}
}

func TestAddPackagesRejectsCapabilityAndIdentityErrorsBeforeChanges(t *testing.T) {
	for _, scenario := range []string{"missing", "cycle", "duplicate key", "group collision"} {
		t.Run(scenario, func(t *testing.T) {
			app := benchApplicationFixture(t, "example.com/bench")
			var dirs []string
			switch scenario {
			case "missing":
				dirs = []string{benchSourceFixture(t, "tenancy", nil, []manifest.Requirement{{Capability: "access.fixture", Range: "^1.0"}})}
			case "cycle":
				dirs = []string{
					benchSourceFixture(t, "access", []manifest.Capability{{Capability: "access.fixture", Version: manifest.APIVersion{Major: 1}}}, []manifest.Requirement{{Capability: "tenancy.fixture", Range: "^1.0"}}),
					benchSourceFixture(t, "tenancy", []manifest.Capability{{Capability: "tenancy.fixture", Version: manifest.APIVersion{Major: 1}}}, []manifest.Requirement{{Capability: "access.fixture", Range: "^1.0"}}),
				}
			case "duplicate key":
				dirs = []string{benchSourceFixture(t, "access", nil, nil), benchSourceFixture(t, "access", nil, nil)}
			case "group collision":
				installed := benchSourceFixture(t, "access", nil, nil)
				benchInstallFixture(t, app, installed, "identity")
				dirs = []string{benchSourceFixture(t, "identity", nil, nil)}
			}
			beforeModules, beforeMod, beforeLock := get(t, app, "bootstrap/modules.go"), get(t, app, "go.mod"), get(t, app, "modules.lock.json")
			err := addPackages(app, dirs, benchExecutor(t, func(cmd *exec.Cmd) error {
				t.Fatalf("invalid selection executed mutating command %q", cmd.Args)
				return nil
			}))
			if err == nil {
				t.Fatal("accepted invalid package selection")
			}
			if get(t, app, "bootstrap/modules.go") != beforeModules || get(t, app, "go.mod") != beforeMod || get(t, app, "modules.lock.json") != beforeLock {
				t.Fatal("invalid selection changed the application")
			}
			if scenario == "group collision" {
				if _, err := os.Lstat(filepath.Join(app, "modules/identity/access")); err != nil {
					t.Fatal("invalid selection damaged existing grouped checkout")
				}
			} else if _, err := os.Lstat(filepath.Join(app, "modules")); !os.IsNotExist(err) {
				t.Fatal("invalid selection linked packages")
			}
		})
	}
}

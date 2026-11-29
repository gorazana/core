package catalogue

import (
	"reflect"
	"testing"
)

func TestInventoryActivationResolvesImportAliasesAndKeepsSourceOrder(t *testing.T) {
	root, lock := inventoryFixture(t)
	writeInventoryModule(t, root, "modules/records/beta", "beta", "1.0.0")
	lock.Modules["beta"] = LockedModule{Origin: "local", Group: "records"}
	writeInventoryLock(t, root, lock)
	want := []Activation{
		{Key: "beta", Path: "modules/records/beta", Alias: "second"},
		{Key: "alpha", Path: "modules/records/alpha", Alias: "first"},
	}
	writeInventoryComposition(t, root, want)
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Activation, want) || len(got.Diagnostics) != 0 {
		t.Fatalf("activation order/aliases = %#v; diagnostics = %#v", got.Activation, got.Diagnostics)
	}
	if got.Installed[0].Key != "alpha" || got.Installed[1].Key != "beta" {
		t.Fatal("filesystem ordering was replaced with activation order")
	}
}

func TestInventoryActivationRejectsComputedOrUnresolvedComposition(t *testing.T) {
	for name, body := range map[string]string{
		"computed slice":        "return buildModules()",
		"conditional slice":     "if enabled { return []module.Module{alphamodule.Module()} }; return []module.Module{}",
		"constructor arguments": "return []module.Module{alphamodule.Module(1)}",
		"unknown alias":         "return []module.Module{unknown.Module()}",
		"wrong constructor":     "return []module.Module{alphamodule.New()}",
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { " + body + " }\n"
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
		})
	}
}

func TestInventoryActivationRequiresExplicitUnshadowedSignature(t *testing.T) {
	for name, declaration := range map[string]string{
		"parameter shadows constructor": "func Modules(alphamodule any) []module.Module",
		"unrelated parameter":           "func Modules(enabled bool) []module.Module",
		"generic shadows constructor":   "func Modules[alphamodule any]() []module.Module",
		"unrelated type parameter":      "func Modules[T any]() []module.Module",
		"missing result":                "func Modules()",
		"wrong result":                  "func Modules() any",
		"multiple results":              "func Modules() ([]module.Module, error)",
		"multiple named results":        "func Modules() (first, second []module.Module)",
		"named result shadows import":   "func Modules() (alphamodule []module.Module)",
		"named result shadows core":     "func Modules() (module []module.Module)",
		"method instead of function":    "func (receiver T) Modules() []module.Module",
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n" + declaration + " { return []module.Module{alphamodule.Module()} }\n"
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
			if len(got.Activation) != 0 {
				t.Fatalf("invalid signature supplied activation evidence: %#v", got.Activation)
			}
		})
	}
}

func TestInventoryActivationDoesNotResolveBlankOrDotImportConstructors(t *testing.T) {
	for _, fixture := range []struct{ alias, call string }{
		{alias: "_", call: "_.Module()"},
		{alias: ".", call: "Module()"},
	} {
		t.Run(fixture.alias, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; " + fixture.alias + " \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { return []module.Module{" + fixture.call + "} }\n"
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
			if len(got.Activation) != 0 {
				t.Fatalf("non-constructor import supplied activation evidence: %#v", got.Activation)
			}
		})
	}
}

func TestInventoryActivationRejectsDuplicateCallsAndAliasCollisions(t *testing.T) {
	t.Run("duplicate calls", func(t *testing.T) {
		root, _ := inventoryFixture(t)
		source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { return []module.Module{alphamodule.Module(), alphamodule.Module()} }\n"
		writeInventoryFile(t, root, "bootstrap/modules.go", source)
		got, err := ReadInventory(root)
		if err != nil {
			t.Fatal(err)
		}
		assertInventoryDiagnostic(t, got, "inventory.activation.duplicate", "alpha", "bootstrap/modules.go")
		if len(got.Activation) != 2 {
			t.Fatal("duplicate activation evidence was discarded")
		}
	})
	for name, extra := range map[string]string{
		"top-level variable": "var alphamodule = 1",
		"top-level constant": "const alphamodule = 1",
		"top-level type":     "type alphamodule struct{}",
		"top-level function": "func alphamodule() {}",
		"second import":      "import alphamodule \"strings\"",
	} {
		t.Run(name, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n" + extra + "\nfunc Modules() []module.Module { return []module.Module{alphamodule.Module()} }\n"
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			assertInventoryDiagnostic(t, got, "inventory.activation.alias", "", "bootstrap/modules.go")
			if len(got.Activation) != 0 {
				t.Fatalf("shadowed import supplied activation evidence: %#v", got.Activation)
			}
		})
	}
}

func TestInventoryActivationDoesNotGuessFromUncalledImportsOrComments(t *testing.T) {
	root, _ := inventoryFixture(t)
	source := "package bootstrap\nimport (\"" + inventoryModulePath + "/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n// alphamodule.Module() is not activated here.\nfunc other() { alphamodule.Module() }\nfunc Modules() []module.Module { return []module.Module{} }\n"
	writeInventoryFile(t, root, "bootstrap/modules.go", source)
	got, err := ReadInventory(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Activation) != 0 {
		t.Fatalf("guessed activation from other code: %#v", got.Activation)
	}
	assertInventoryDiagnostic(t, got, "inventory.activation.missing", "alpha", "")
}

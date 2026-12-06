package catalogue

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestInventoryActivationResolvesManagedPackageImportsByVerifiedSource(t *testing.T) {
	// All candidates are local fixtures. In particular, a missing replacement
	// must fail selection without consulting a proxy or a synthetic host.
	coreResolutionEnvironment(t)
	for _, failure := range []string{"", "wrong source module", "wrong replacement", "missing replacement", "subpackage import", "duplicate package"} {
		t.Run(failure, func(t *testing.T) {
			root, lock := inventoryFixture(t)
			const packagePath = "example.test/selected/alpha"
			declaration := declaredCheckFixture(t, "alpha", "")
			declaration.Package = packagePath
			raw, err := json.Marshal(declaration)
			if err != nil {
				t.Fatal(err)
			}
			writeInventoryFile(t, root, "modules/records/alpha/module.json", string(raw))
			writeInventoryFile(t, root, "modules/records/alpha/go.mod", "module "+packagePath+"\n\ngo 1.26.11\n")
			replacement := "replace " + packagePath + " => ./modules/records/alpha\n"
			importPath := packagePath
			switch failure {
			case "wrong source module":
				writeInventoryFile(t, root, "modules/records/alpha/go.mod", "module example.test/foreign\n\ngo 1.26.11\n")
			case "wrong replacement":
				replacement = "replace " + packagePath + " => ./unrelated\n"
			case "missing replacement":
				replacement = ""
			case "subpackage import":
				importPath += "/nested"
			case "duplicate package":
				declaration.Key = "beta"
				raw, err = json.Marshal(declaration)
				if err != nil {
					t.Fatal(err)
				}
				writeInventoryFile(t, root, "modules/records/beta/module.json", string(raw))
				writeInventoryFile(t, root, "modules/records/beta/module.go", "deliberately invalid Go")
				writeInventoryFile(t, root, "modules/records/beta/go.mod", "module "+packagePath+"\n\ngo 1.26.11\n")
				lock.Modules["beta"] = LockedModule{Origin: "local", Group: "records", Version: "1.0.0"}
				writeInventoryLock(t, root, lock)
			}
			writeInventoryFile(t, root, "go.mod", "module "+inventoryModulePath+"\n\ngo 1.26.11\n\nrequire "+packagePath+" v1.0.0\n"+replacement)
			writeInventoryFile(t, root, "bootstrap/modules.go", fmt.Sprintf("package bootstrap\nimport (\"github.com/gorazana/core/module\"; chosen %q)\nfunc Modules() []module.Module { return []module.Module{chosen.Module()} }\n", importPath))
			before := commandFiles(t, root)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			if failure == "" {
				want := []Activation{{Key: "alpha", Path: "modules/records/alpha", Alias: "chosen"}}
				if len(got.Diagnostics) != 0 || !reflect.DeepEqual(got.Activation, want) {
					t.Fatalf("managed import did not resolve its source: %#v; %v", got.Activation, got.Diagnostics)
				}
			} else {
				assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
				if len(got.Activation) != 0 {
					t.Fatalf("ambiguous or unselected source supplied activation: %#v", got.Activation)
				}
			}
			if !reflect.DeepEqual(before, commandFiles(t, root)) {
				t.Fatal("managed composition inspection changed source")
			}
		})
	}
}


func TestInventoryActivationResolvesExactPublishedPackageWithoutReplacement(t *testing.T) {
	coreResolutionEnvironment(t)
	const packagePath = "example.test/selected/alpha"
	const version = "v1.0.0"
	const leaf = "modules/records/alpha"
	proxy := t.TempDir()
	t.Setenv("GOPROXY", (&url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(proxy), "/")}).String())
	declaration := declaredCheckFixture(t, "alpha", "")
	declaration.Package = packagePath
	raw, err := json.Marshal(declaration)
	if err != nil {
		t.Fatal(err)
	}
	goMod := "module " + packagePath + "\n\ngo 1.26.11\n"
	coreResolutionProxyModule(t, proxy, packagePath, version, map[string][]byte{
		"go.mod": []byte(goMod), "module.json": raw, "module.go": []byte("package alpha\nfunc init(){panic(\"must not execute\")}\n"),
	})
	for _, failure := range []string{"", "missing provenance", "wrong version", "different manifest", "different go.mod"} {
		t.Run(failure, func(t *testing.T) {
			root, lock := inventoryFixture(t)
			writeInventoryFile(t, root, leaf+"/module.json", string(raw))
			writeInventoryFile(t, root, leaf+"/go.mod", goMod)
			writeInventoryFile(t, root, "go.mod", "module "+inventoryModulePath+"\n\ngo 1.26.11\n\nrequire "+packagePath+" "+version+"\n")
			writeInventoryFile(t, root, "bootstrap/modules.go", fmt.Sprintf("package bootstrap\nimport (\"github.com/gorazana/core/module\"; chosen %q)\nfunc Modules() []module.Module { return []module.Module{chosen.Module()} }\n", packagePath))
			record := LockedModule{Origin: "local", Group: "records", Version: declaration.Version, Source: LockSource{URL: "https://" + packagePath, Ref: version}}
			switch failure {
			case "missing provenance":
				record.Source = LockSource{}
			case "wrong version":
				record.Source.Ref = "v1.0.1"
			case "different manifest":
				writeInventoryFile(t, root, leaf+"/module.json", string(raw)+"\n")
			case "different go.mod":
				writeInventoryFile(t, root, leaf+"/go.mod", goMod+"\n")
			}
			lock.Modules["alpha"] = record
			writeInventoryLock(t, root, lock)
			// Prepare the exact dependency in an isolated Go cache, then run
			// inventory against the real Go selection with no replace directive.
			cmd := exec.Command("go", "mod", "download", packagePath)
			cmd.Dir = root
			cmd.Env = append(os.Environ(), "GOFLAGS=-modcacherw")
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("prepare published module: %v: %s", err, output)
			}
			before := coreResolutionSnapshot(t, root, proxy, os.Getenv("GOMODCACHE"))
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			if failure == "" {
				want := []Activation{{Key: "alpha", Path: leaf, Alias: "chosen"}}
				if len(got.Diagnostics) != 0 || !reflect.DeepEqual(got.Activation, want) {
					t.Fatalf("published selection did not resolve: %#v; %v", got.Activation, got.Diagnostics)
				}
			} else {
				assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
				if len(got.Activation) != 0 {
					t.Fatalf("unverified publication supplied activation: %#v", got.Activation)
				}
			}
			if after := coreResolutionSnapshot(t, root, proxy, os.Getenv("GOMODCACHE")); !reflect.DeepEqual(before, after) {
				t.Fatal("inventory changed app, proxy or module cache bytes")
			}
		})
	}
}

func TestInventoryActivationRequiresCanonicalCoreModuleType(t *testing.T) {
	for _, corePath := range []string{"github.com/gorazana/core/module", inventoryModulePath + "/core/module", "example.test/foreign/module"} {
		t.Run(corePath, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := fmt.Sprintf("package bootstrap\nimport (definition %q; alphamodule %q)\nfunc Modules() []definition.Module { return []definition.Module{alphamodule.Module()} }\n", corePath, inventoryModulePath+"/modules/records/alpha")
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			if corePath == "github.com/gorazana/core/module" {
				if len(got.Diagnostics) != 0 || len(got.Activation) != 1 || got.Activation[0].Key != "alpha" {
					t.Fatalf("canonical aliased type was not resolved: %#v, %v", got.Activation, got.Diagnostics)
				}
			} else {
				assertInventoryDiagnostic(t, got, "inventory.activation", "", "bootstrap/modules.go")
				if len(got.Activation) != 0 {
					t.Fatal("foreign or removed copied Core type supplied activation evidence")
				}
			}
		})
	}
}

func TestInventoryActivationReadsCoreInputsWithoutExecutingThem(t *testing.T) {
	for _, test := range []struct {
		name, expression string
		valid            bool
	}{
		{"published composition", "coreproviders.Module(coreproviders.Inputs{Sources: PackageSources(), Publications: PublicationDirectories(), Retained: Retained()})", true},
		{"empty inputs", "coreproviders.Module(coreproviders.Inputs{})", true},
		{"missing inputs", "coreproviders.Module()", false},
		{"extra input", "coreproviders.Module(coreproviders.Inputs{}, coreproviders.Inputs{})", false},
		{"computed input", "coreproviders.Module(makeInputs())", false},
		{"foreign input", "coreproviders.Module(alphamodule.Inputs{})", false},
		{"duplicate core", "coreproviders.Module(coreproviders.Inputs{}), coreproviders.Module(coreproviders.Inputs{})", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, _ := inventoryFixture(t)
			source := fmt.Sprintf("package bootstrap\nimport (\"github.com/gorazana/core/module\"; coreproviders \"github.com/gorazana/core/providers\"; alphamodule %q)\nfunc Modules() []module.Module { return []module.Module{%s, alphamodule.Module()} }\n", inventoryModulePath+"/modules/records/alpha", test.expression)
			writeInventoryFile(t, root, "bootstrap/modules.go", source)
			before := commandFiles(t, root)
			got, err := ReadInventory(root)
			if err != nil {
				t.Fatal(err)
			}
			if (len(got.Diagnostics) == 0) != test.valid {
				t.Fatalf("valid=%v, activation=%#v, diagnostics=%v", test.valid, got.Activation, got.Diagnostics)
			}
			if test.valid && (len(got.Activation) != 1 || got.Activation[0].Key != "alpha") {
				t.Fatalf("Core was reported as copied application source: %#v", got.Activation)
			}
			if !reflect.DeepEqual(before, commandFiles(t, root)) {
				t.Fatal("composition inspection changed source")
			}
		})
	}
}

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
			source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { " + body + " }\n"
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
			source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n" + declaration + " { return []module.Module{alphamodule.Module()} }\n"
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
			source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; " + fixture.alias + " \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { return []module.Module{" + fixture.call + "} }\n"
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
		source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\nfunc Modules() []module.Module { return []module.Module{alphamodule.Module(), alphamodule.Module()} }\n"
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
			source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n" + extra + "\nfunc Modules() []module.Module { return []module.Module{alphamodule.Module()} }\n"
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
	source := "package bootstrap\nimport (\"github.com/gorazana/core/module\"; alphamodule \"" + inventoryModulePath + "/modules/records/alpha\")\n// alphamodule.Module() is not activated here.\nfunc other() { alphamodule.Module() }\nfunc Modules() []module.Module { return []module.Module{} }\n"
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

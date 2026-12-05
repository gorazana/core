package testbench

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/apppackages"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testbench/standins"
)

func requiredCapabilities(names ...string) []manifest.Requirement {
	var requirements []manifest.Requirement
	for _, name := range names {
		requirements = append(requirements, manifest.Requirement{Capability: name, Range: "^1.0"})
	}
	return requirements
}

func providedCapabilities(names ...string) []manifest.Capability {
	var capabilities []manifest.Capability
	for _, name := range names {
		capabilities = append(capabilities, manifest.Capability{Capability: name, Version: manifest.APIVersion{Major: 1}})
	}
	return capabilities
}

func fixtureBench(t *testing.T) string {
	t.Helper()
	app := benchApplicationFixture(t, "example.com/bench")
	put(t, app, standins.MarkerName, standins.MarkerValue)
	return app
}

// Inspect the actual generated call, independently of the selection projection.
func generatedStandinConfig(t *testing.T, app string) standins.Config {
	t.Helper()
	raw := []byte(get(t, app, "bootstrap/modules.go"))
	activations, err := apppackages.ReadComposition(raw)
	if err != nil {
		t.Fatal(err)
	}
	alias := ""
	for _, activation := range activations {
		if activation.ImportPath == standins.ImportPath {
			alias = activation.Alias
		}
	}
	if alias == "" {
		t.Fatal("generated composition has no stand-in descriptor")
	}
	file, err := parser.ParseFile(token.NewFileSet(), "modules.go", raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	var result standins.Config
	found := false
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Module" {
			return true
		}
		qualifier, ok := selector.X.(*ast.Ident)
		if !ok || qualifier.Name != alias {
			return true
		}
		found = true
		for _, item := range call.Args[0].(*ast.CompositeLit).Elts {
			field := item.(*ast.KeyValueExpr)
			var values []string
			for _, item := range field.Value.(*ast.CompositeLit).Elts {
				value, err := strconv.Unquote(item.(*ast.BasicLit).Value)
				if err != nil {
					t.Fatal(err)
				}
				values = append(values, value)
			}
			switch field.Key.(*ast.Ident).Name {
			case "Capabilities":
				result.Capabilities = values
			case "Packages":
				result.Packages = values
			case "TenantPackages":
				result.TenantPackages = values
			}
		}
		return false
	})
	if !found {
		t.Fatal("generated descriptor call was not found")
	}
	if _, err := os.Lstat(filepath.Join(app, ".gorazana-testbench-standins.json")); !os.IsNotExist(err) {
		t.Fatalf("bench wrote the removed JSON configuration: %v", err)
	}
	return result
}

func TestAutomaticFixturesAreReplacedByRealProviders(t *testing.T) {
	app := fixtureBench(t)
	consumer := benchSourceFixture(t, "invoices", nil, requiredCapabilities("security.current_identity", "security.permission_checker", "tenancy.operations", "tenancy.database"))
	calls := []string{}
	run := benchExecutor(t, func(c *exec.Cmd) error { calls = append(calls, strings.Join(c.Args, " ")); return nil })
	if err := addPackages(app, []string{consumer}, run); err != nil {
		t.Fatal(err)
	}
	c := generatedStandinConfig(t, app)
	if len(c.Capabilities) != 4 || !slices.Equal(c.Packages, []string{"invoices"}) || !slices.Equal(c.TenantPackages, []string{"invoices"}) {
		t.Fatalf("fixtures %+v", c)
	}
	if !strings.Contains(strings.Join(calls, "\n"), "artisan testbench:migrate") {
		t.Fatal("fixed tenant migrations were not run")
	}
	real := benchSourceFixture(t, "zauth", providedCapabilities("security.current_identity", "security.permission_checker"), nil)
	if err := addPackages(app, []string{real}, run); err != nil {
		t.Fatal(err)
	}
	c = generatedStandinConfig(t, app)
	if !slices.Equal(c.Capabilities, []string{"tenancy.database", "tenancy.operations"}) || !slices.Equal(c.Packages, []string{"invoices", "zauth"}) {
		t.Fatalf("real identity did not replace stand-in: %+v", c)
	}
	tenant := benchSourceFixture(t, "organisations", providedCapabilities("tenancy.database", "tenancy.operations"), nil)
	if err := addPackages(app, []string{tenant}, run); err != nil {
		t.Fatal(err)
	}
	activations, err := apppackages.ReadComposition([]byte(get(t, app, "bootstrap/modules.go")))
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range activations {
		if a.ImportPath == standins.ImportPath {
			t.Fatal("unneeded stand-in was left registered")
		}
	}
	if len(activations) != 3 {
		t.Fatal(activations)
	}
}

func TestFixturesNeverAddedToAnUnmarkedApp(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	consumer := benchSourceFixture(t, "invoices", nil, requiredCapabilities("security.current_identity"))
	if err := addPackages(app, []string{consumer}, benchExecutor(t, func(*exec.Cmd) error { t.Fatal("unexpected mutation process"); return nil })); err == nil {
		t.Fatal("unmarked application got automatic identity")
	}
	if get(t, app, filepath.Join("bootstrap", "modules.go")) != bare {
		t.Fatal("unmarked application modified")
	}
}

func TestStandinProjectionWritesThreeSortedLiteralLists(t *testing.T) {
	app := fixtureBench(t)
	ordersRequires := append(requiredCapabilities("tenancy.operations", "tenancy.database", "security.current_identity"), manifest.Requirement{Capability: "workspace.actors", Range: "^1.0", Optional: true})
	orders := benchSourceFixture(t, "orders", nil, ordersRequires)
	invoices := benchSourceFixture(t, "invoices", providedCapabilities("security.current_identity"), requiredCapabilities("security.permission_checker", "tenancy.database"))
	if err := addPackages(app, []string{orders, invoices}, benchExecutor(t, nil)); err != nil {
		t.Fatal(err)
	}
	cfg := generatedStandinConfig(t, app)
	if !slices.Equal(cfg.Capabilities, []string{"security.permission_checker", "tenancy.database", "tenancy.operations"}) ||
		!slices.Equal(cfg.Packages, []string{"invoices", "orders"}) || !slices.Equal(cfg.TenantPackages, []string{"invoices", "orders"}) {
		t.Fatalf("schema-2 projection = %+v", cfg)
	}
}

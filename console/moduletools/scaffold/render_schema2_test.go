package scaffold

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestRenderStagesDeclaredSchema2ManifestWithItsDescriptor(t *testing.T) {
	for _, test := range []struct {
		name, group, root, wantPackage string
		installation, standalone        bool
	}{
		{"inventory", "stock", "example.test/app", "example.test/app/modules/stock/inventory", false, false},
		{"inventory", "", "example.test/app", "example.test/app/modules/inventory", false, false},
		{"inventory", "stock", "example.test/app/v3", "example.test/app/v3/modules/stock/inventory", false, false},
		{"inventory", "stock", "example.test/inventory", "example.test/inventory", true, true},
		{"inventory", "stock", "example.test/inventory", "example.test/inventory", false, true},
	} {
		t.Run(test.wantPackage+"/"+strconv.FormatBool(test.installation), func(t *testing.T) {
			render := func() (map[string][]byte, error) {
				if test.standalone {
					return RenderPackage(test.name, test.root, test.installation)
				}
				return Render(test.name, test.group, test.root)
			}
			files, err := render()
			if err != nil {
				t.Fatal(err)
			}
			baseline, exists := files["testing/archtest/baseline/P-3.json"]
			if test.standalone && (!exists || string(baseline) != "[]\n") {
				t.Fatalf("new package must start with an empty P-3 baseline: %q", baseline)
			}
			if !test.standalone && exists {
				t.Fatal("an application module received a package architecture baseline")
			}
			raw, exists := files["module.json"]
			if !exists {
				t.Fatal("rendered descriptor has no declared manifest available before compilation")
			}
			m, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("rendered manifest is not strict schema 2: %v", err)
			}
			if m.Package != test.wantPackage || m.Key != test.name || m.Schema != 2 || m.Version != "0.1.0" || m.Core != "^0.9.0" {
				t.Fatalf("declared source identity or version = %#v", m)
			}
			var catalogue map[string]string
			if err := json.Unmarshal(files["resources/lang/en.json"], &catalogue); err != nil {
				t.Fatal(err)
			}
			if m.Title != catalogue["app_name"] || !m.UI.Pages {
				t.Fatalf("declared title or standard pages disagree with rendered source: %#v", m)
			}
			if !reflect.DeepEqual(m.Provides, []manifest.Capability{{Capability: "inventory.controller", Version: manifest.APIVersion{Major: 1}}}) {
				t.Fatalf("owned controller capability = %#v", m.Provides)
			}
			wantRequirements := []string{"security.identity", "security.permissions", "workspace.registry"}
			if test.standalone {
				wantRequirements = append(wantRequirements, "workspace.actors")
			}
			if !test.installation {
				wantRequirements = append(wantRequirements, "tenancy.stores", "tenancy.tenants")
			}
			slices.Sort(wantRequirements)
			var gotRequirements []string
			for _, requirement := range m.Requires {
				gotRequirements = append(gotRequirements, requirement.Capability)
				if requirement.Range != "^1" || requirement.Optional {
					t.Fatalf("published required API differs: %#v", requirement)
				}
			}
			if !reflect.DeepEqual(gotRequirements, wantRequirements) {
				t.Fatalf("required capabilities = %v, want %v", gotRequirements, wantRequirements)
			}
			var wantInstallation, wantScoped []string
			wantScoped = []string{"inventory_items"}
			wantSummary := "Tenant-owned items."
			if test.installation {
				wantInstallation, wantScoped = []string{"inventory_items"}, nil
				wantSummary = "Installation-owned items."
			}
			if !reflect.DeepEqual(m.Storage.Installation, wantInstallation) || !reflect.DeepEqual(m.Storage.Scoped, wantScoped) || m.Summary != wantSummary {
				t.Fatalf("declared table ownership or summary = %#v %q", m.Storage, m.Summary)
			}
			// ADR-23 R64.1: the realm decides permissions, store and the
			// controller's realm test.
			permissions := string(files["permissions.go"])
			if test.installation {
				if strings.Count(permissions, "security.InstallationOnly") != 2 {
					t.Fatalf("installation permissions:\n%s", permissions)
				}
				for name, content := range files {
					if bytes.Contains(content, []byte("coredatabase.Scoped")) {
						t.Fatalf("%s of an installation package uses coredatabase.Scoped", name)
					}
				}
			} else {
				if strings.Count(permissions, "security.TenantOnly") != 2 {
					t.Fatalf("tenant permissions:\n%s", permissions)
				}
				for name, content := range files {
					if bytes.Contains(content, []byte("Tenant != 0")) || bytes.Contains(content, []byte("Tenant!=0")) {
						t.Fatalf("%s of a tenant package refuses tenants", name)
					}
				}
			}
			module := files["module.go"]
			for _, retired := range []string{"module.Definition", "CatalogueMetadata", "PackageManifest"} {
				if bytes.Contains(module, []byte(retired)) {
					t.Fatalf("rendered descriptor still depends on %s", retired)
				}
			}
			if !bytes.Contains(module, []byte("//go:embed module.json")) || !bytes.Contains(module, []byte("module.New(")) {
				t.Fatal("rendered descriptor does not embed its exact manifest through module.New")
			}
			again, err := render()
			if err != nil || !reflect.DeepEqual(files, again) {
				t.Fatalf("identical rendering changed source bytes: %v", err)
			}
		})
	}
}

func TestRenderGolden(t *testing.T) {
	files, err := Render("inventory", "stock", "example.test/starter")
	if err != nil {
		t.Fatal(err)
	}
	actual := map[string]string{}
	for name, content := range files {
		sum := sha256.Sum256(content)
		actual[name] = hex.EncodeToString(sum[:])
	}
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		encoded, err := json.MarshalIndent(actual, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(scaffoldCoreRoot(t), "console/moduletools/scaffold/testdata/inventory.golden.json"), append(encoded, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(filepath.Join(scaffoldCoreRoot(t), "console/moduletools/scaffold/testdata/inventory.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	expected := map[string]string{}
	if err := json.Unmarshal(raw, &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("rendered template golden mismatch: %#v", actual)
	}
}

func TestRenderedIndexRouteHasAnOwnedName(t *testing.T) {
	files, err := Render("inventory", "stock", "example.test/starter")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "routes/web.go", files["routes/web.go"], 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "Name" {
			return true
		}
		if len(call.Args) != 1 {
			t.Fatal("route name needs one argument")
		}
		name, ok := call.Args[0].(*ast.BasicLit)
		if !ok || name.Kind != token.STRING {
			t.Fatal("generated route name must be a string literal")
		}
		names = append(names, name.Value)
		return true
	})
	if !reflect.DeepEqual(names, []string{`"inventory.items.index"`}) {
		t.Fatalf("generated page route names = %v", names)
	}
}

func TestRenderGroupedChangesOnlyImportPath(t *testing.T) {
	flat, err := Render("inventory", "", "example.test/starter")
	if err != nil {
		t.Fatal(err)
	}
	grouped, err := Render("inventory", "stock", "example.test/starter")
	if err != nil {
		t.Fatal(err)
	}
	if len(flat) != len(grouped) {
		t.Fatalf("file sets differ: %d flat, %d grouped", len(flat), len(grouped))
	}
	for name, content := range grouped {
		restored := strings.ReplaceAll(string(content), "example.test/starter/modules/stock/inventory", "example.test/starter/modules/inventory")
		if restored != string(flat[name]) {
			t.Fatalf("%s differs beyond the module import path", name)
		}
	}
}

func TestRejectGroupNames(t *testing.T) {
	for _, group := range []string{"examples", "core", "modules", "Bad", "bad-group", "../x", "inventory"} {
		if _, err := Render("inventory", group, "example.test/starter"); err == nil {
			t.Fatalf("accepted group %q", group)
		}
	}
}

func TestRenderUsesCatalogueNameRules(t *testing.T) {
	for _, name := range []string{"telemetry", "app", "public", "types", "testing_library", "func", "return", "ui"} {
		t.Run(name, func(t *testing.T) {
			if _, err := Render(name, "records", "example.test/starter"); err == nil {
				t.Errorf("accepted reserved module key %q", name)
			}
			if _, err := Render("inventory", name, "example.test/starter"); err == nil {
				t.Errorf("accepted reserved group %q", name)
			}
		})
	}
	if _, err := Render("platform", "records", "example.test/starter"); err == nil {
		t.Error("accepted platform as a key")
	}
	if _, err := Render("api", "platform", "example.test/starter"); err != nil {
		t.Fatalf("rejected grandfathered api key / platform group: %v", err)
	}
}

func TestRenderedManifestAndLauncherShareTheirDeclaredIdentity(t *testing.T) {
	for _, test := range []struct{ name, group, title string }{
		{"inventory", "stock", "Inventory"}, {"inventory", "", "Inventory"}, {"custom", "", "Custom"},
	} {
		t.Run(test.name+"/"+test.group, func(t *testing.T) {
			files, err := Render(test.name, test.group, "example.test/starter")
			if err != nil {
				t.Fatal(err)
			}
			declared, err := manifest.Decode(bytes.NewReader(files["module.json"]))
			if err != nil {
				t.Fatal(err)
			}
			if declared.Key != test.name || declared.Title != test.title || declared.Version != "0.1.0" || !declared.UI.Pages {
				t.Fatalf("declared module identity/title/pages = %#v", declared)
			}
			provider, err := parser.ParseFile(token.NewFileSet(), "provider.go", files["providers/"+test.name+"_provider.go"], 0)
			if err != nil {
				t.Fatal(err)
			}
			values := map[string]map[string]string{}
			ast.Inspect(provider, func(node ast.Node) bool {
				literal, ok := node.(*ast.CompositeLit)
				if !ok {
					return true
				}
				kind, ok := literal.Type.(*ast.SelectorExpr)
				if !ok || kind.Sel.Name != "WorkspaceApp" && kind.Sel.Name != "Catalogue" {
					return true
				}
				fields := map[string]string{}
				for _, element := range literal.Elts {
					pair, ok := element.(*ast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := pair.Key.(*ast.Ident)
					if !ok {
						continue
					}
					value, ok := pair.Value.(*ast.BasicLit)
					if !ok || value.Kind != token.STRING {
						continue
					}
					text, err := strconv.Unquote(value.Value)
					if err != nil {
						t.Fatal(err)
					}
					fields[key.Name] = text
				}
				values[kind.Sel.Name] = fields
				return true
			})
			if got := values["WorkspaceApp"]; got["Key"] != test.name || got["Name"] != test.title || got["Href"] != "/"+test.name || got["Icon"] != "documents" {
				t.Fatalf("rendered launcher disagrees with its declared identity: %#v", got)
			}
			if got := values["Catalogue"]["Namespace"]; got != test.name {
				t.Fatalf("rendered catalogue namespace = %q", got)
			}
		})
	}
}

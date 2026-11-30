package scaffold

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	corecontracts "github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

func TestRenderedCatalogueMetadataExportsWithItsLauncher(t *testing.T) {
	for _, test := range []struct {
		name, group, defaultGroup string
	}{
		{"inventory", "stock", "stock"},
		{"inventory", "", "custom"},
		{"custom", "", "extensions"},
	} {
		t.Run(test.name+"/"+test.group, func(t *testing.T) {
			files, err := Render(test.name, test.group, "example.test/starter")
			if err != nil {
				t.Fatal(err)
			}
			metadata := renderedCatalogueMetadata(t, files["module.go"])
			if metadata.DefaultGroup != test.defaultGroup || !reflect.DeepEqual(metadata.Launcher, []string{test.name}) {
				t.Fatalf("rendered default group and launcher = %q, %v", metadata.DefaultGroup, metadata.Launcher)
			}
			manifests, err := catalogue.BuildManifests([]module.ModuleSnapshot{{
				Key: test.name, Metadata: metadata,
				Catalogues: []module.CatalogueSnapshot{{Namespace: test.name, Title: test.name + ".app_name"}},
			}}, []corecontracts.WorkspaceApp{{Key: test.name, Name: test.name + ".app_name", Icon: "documents"}})
			if err != nil {
				t.Fatalf("rendered metadata cannot produce a valid live manifest: %v", err)
			}
			if len(manifests) != 1 || !reflect.DeepEqual(manifests[0].Icons, []string{"documents"}) {
				t.Fatalf("rendered metadata did not export its live launcher: %#v", manifests)
			}
			raw, err := json.Marshal(manifests[0])
			if err != nil {
				t.Fatal(err)
			}
			var declared struct {
				UI map[string][]string `json:"ui"`
			}
			if err := json.Unmarshal(raw, &declared); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(declared.UI, map[string][]string{"react": {}}) {
				t.Fatalf("generated live UI support = %#v", declared.UI)
			}
		})
	}
}

func renderedCatalogueMetadata(t *testing.T, source []byte) module.CatalogueMetadata {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "module.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	var literal *ast.CompositeLit
	ast.Inspect(file, func(node ast.Node) bool {
		value, ok := node.(*ast.CompositeLit)
		if !ok {
			return true
		}
		kind, ok := value.Type.(*ast.SelectorExpr)
		if !ok || kind.Sel.Name != "CatalogueMetadata" {
			return true
		}
		if literal != nil {
			t.Fatal("generated descriptor has multiple catalogue metadata declarations")
		}
		literal = value
		return false
	})
	if literal == nil {
		t.Fatal("generated descriptor has no catalogue metadata")
	}
	stringValue := func(expression ast.Expr) string {
		value, ok := expression.(*ast.BasicLit)
		if !ok || value.Kind != token.STRING {
			t.Fatal("generated catalogue text must be a string literal")
		}
		unquoted, err := strconv.Unquote(value.Value)
		if err != nil {
			t.Fatal(err)
		}
		return unquoted
	}
	var metadata module.CatalogueMetadata
	value := reflect.ValueOf(&metadata).Elem()
	for _, element := range literal.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			t.Fatal("generated catalogue metadata must name its fields")
		}
		key, ok := pair.Key.(*ast.Ident)
		if !ok {
			t.Fatal("generated catalogue field is not an identifier")
		}
		field := value.FieldByName(key.Name)
		switch field.Kind() {
		case reflect.String:
			field.SetString(stringValue(pair.Value))
		case reflect.Bool:
			boolean, ok := pair.Value.(*ast.Ident)
			if !ok || boolean.Name != "true" && boolean.Name != "false" {
				t.Fatal("generated catalogue flag must be a boolean literal")
			}
			field.SetBool(boolean.Name == "true")
		case reflect.Slice:
			list, ok := pair.Value.(*ast.CompositeLit)
			if !ok || field.Type().Elem().Kind() != reflect.String {
				t.Fatal("generated catalogue list must contain string literals")
			}
			for _, entry := range list.Elts {
				field.Set(reflect.Append(field, reflect.ValueOf(stringValue(entry))))
			}
		case reflect.Map:
			object, ok := pair.Value.(*ast.CompositeLit)
			if !ok || field.Type() != reflect.TypeFor[map[string][]string]() {
				t.Fatal("generated catalogue UI must map kits to page lists")
			}
			ui := map[string][]string{}
			for _, entry := range object.Elts {
				item, ok := entry.(*ast.KeyValueExpr)
				if !ok {
					t.Fatal("generated UI entry must name its kit")
				}
				list, ok := item.Value.(*ast.CompositeLit)
				if !ok {
					t.Fatal("generated UI pages must be a list")
				}
				pages := []string{}
				for _, page := range list.Elts {
					pages = append(pages, stringValue(page))
				}
				ui[stringValue(item.Key)] = pages
			}
			field.Set(reflect.ValueOf(ui))
		default:
			t.Fatalf("unsupported generated catalogue field %q", key.Name)
		}
	}
	return metadata
}

func TestGenerateWritesLiveManifestAndLocalProvenance(t *testing.T) {
	for _, test := range []struct {
		name, group, defaultGroup string
	}{
		{"inventory", "stock", "stock"},
		{"inventory", "", "custom"},
		{"custom", "", "extensions"},
	} {
		t.Run(test.name+"/"+test.group, func(t *testing.T) {
			root := fixture(t)
			previous, err := catalogue.DecodeLock(strings.NewReader(scaffoldLockFixture))
			if err != nil {
				t.Fatal(err)
			}
			existingGroup := ""
			if test.group != "" {
				existingGroup = "legacy"
			}
			writeModule(t, root, filepath.Join(existingGroup, "upstream"))
			previous.Source.Ref = "reviewed-baseline"
			previous.Modules["upstream"] = catalogue.LockedModule{
				Origin: "catalogue", Version: "2.1.0", Group: existingGroup, From: "catalogue/source/upstream", InstalledAt: "2026-11-17",
				Files: map[string]string{"module.go": "sha256:" + strings.Repeat("a", 64)},
			}
			previous.Retired["removed"] = catalogue.RetiredModule{
				RemovedAt: "2026-11-17", Tables: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"removed_items"}},
				Migrations: catalogue.ScopedNames{Landlord: []string{}, Tenant: []string{"20261117000000_create_removed_items"}},
			}
			lockBytes, err := json.MarshalIndent(previous, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			writeScaffoldFile(t, root, "modules.lock.json", string(lockBytes))
			if err := os.Chmod(filepath.Join(root, "modules.lock.json"), 0600); err != nil {
				t.Fatal(err)
			}
			observed, err := os.Stat(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			manifestBytes := scaffoldManifest(t, test.name, test.defaultGroup)
			want, err := catalogue.DecodeManifest(bytes.NewReader(manifestBytes))
			if err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(root, "modules", test.group, test.name)
			sync := func(_ context.Context, root string) error {
				composition, err := os.ReadFile(filepath.Join(root, "bootstrap/modules.go"))
				if err != nil || !strings.Contains(string(composition), test.name+"module.Module()") {
					return errors.New("sync ran before the module entered composition")
				}
				writeScaffoldFile(t, root, "tsconfig.json", "synced TypeScript\n")
				writeScaffoldFile(t, root, "tygo.yaml", "synced props\n")
				return nil
			}
			describe := func(_ context.Context, describedRoot, key string) ([]byte, error) {
				if describedRoot != root || key != test.name {
					return nil, fmt.Errorf("described unexpected module %q at %q", key, describedRoot)
				}
				if _, err := os.Stat(filepath.Join(destination, "module.go")); err != nil {
					return nil, err
				}
				configuration, err := os.ReadFile(filepath.Join(root, "tsconfig.json"))
				if err != nil || string(configuration) != "synced TypeScript\n" {
					return nil, errors.New("description ran before configuration sync")
				}
				return append(append([]byte("["), manifestBytes...), ']'), nil
			}
			if err := generate(t.Context(), root, test.name, test.group, sync, describe); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(destination, "module.json"))
			if err != nil {
				t.Fatalf("live manifest was not written: %v", err)
			}
			got, err := catalogue.DecodeManifest(bytes.NewReader(raw))
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("saved manifest differs from live output: %v\ngot=%#v\nwant=%#v", err, got, want)
			}
			raw, err = os.ReadFile(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			}
			updated, err := catalogue.DecodeLock(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if updated.Source != previous.Source || updated.ModulePath != previous.ModulePath ||
				!reflect.DeepEqual(updated.Modules["upstream"], previous.Modules["upstream"]) || !reflect.DeepEqual(updated.Retired, previous.Retired) {
				t.Fatal("generation changed existing source provenance or retired records")
			}
			local, exists := updated.Modules[test.name]
			if !exists || len(updated.Modules) != len(previous.Modules)+1 || local.Origin != "local" || local.Group != test.group || local.Version != want.Version || local.From != "" || len(local.Files) != 0 {
				t.Fatalf("local provenance entry = %#v (exists=%v)", local, exists)
			}
			info, err := os.Stat(filepath.Join(root, "modules.lock.json"))
			if err != nil {
				t.Fatal(err)
			} else if info.Mode().Perm() != observed.Mode().Perm() {
				t.Fatalf("provenance permissions changed from %v to %v", observed.Mode().Perm(), info.Mode().Perm())
			}
		})
	}
}

func TestGenerateDescriptionFailureRollsBack(t *testing.T) {
	manifest := string(scaffoldManifest(t, "inventory", "stock"))
	failure := errors.New("synthetic child failure")
	for _, test := range []struct {
		name, output string
		failure      error
	}{
		{"child failure", "", failure},
		{"invalid JSON", "not JSON", nil},
		{"missing manifest", "[]", nil},
		{"object instead of array", manifest, nil},
		{"multiple manifests", "[" + manifest + "," + manifest + "]", nil},
		{"different key", "[" + string(scaffoldManifest(t, "another", "stock")) + "]", nil},
		{"trailing document", "[" + manifest + "] {}", nil},
		{"duplicate manifest field", "[" + strings.Replace(manifest, `"schema":1`, `"schema":1,"schema":1`, 1) + "]", nil},
		{"unknown manifest field", "[" + strings.Replace(manifest, `"schema":1`, `"schema":1,"unknown":true`, 1) + "]", nil},
		{"invalid manifest", "[" + strings.Replace(manifest, `"version":"0.1.0"`, `"version":"unfinished"`, 1) + "]", nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := fixture(t)
			before := scaffoldTree(t, root)
			attempted := false
			err := generate(t.Context(), root, "inventory", "stock", func(_ context.Context, root string) error {
				writeScaffoldFile(t, root, "tsconfig.json", "synced TypeScript\n")
				writeScaffoldFile(t, root, "tygo.yaml", "synced props\n")
				return nil
			}, func(context.Context, string, string) ([]byte, error) {
				attempted = true
				return []byte(test.output), test.failure
			})
			if !attempted {
				t.Error("generation never requested its live description")
			}
			if err == nil || test.failure != nil && !errors.Is(err, test.failure) {
				t.Errorf("description failure was not returned: %v", err)
			}
			assertScaffoldTree(t, root, before)
		})
	}
}

func TestGenerateRefusesManifestSymlinkAfterSync(t *testing.T) {
	root := fixture(t)
	outside := t.TempDir()
	writeScaffoldFile(t, outside, "keep.json", "outside content\n")
	before, external := scaffoldTree(t, root), scaffoldTree(t, outside)
	err := generate(t.Context(), root, "inventory", "stock", func(_ context.Context, root string) error {
		return os.Symlink(filepath.Join(outside, "keep.json"), filepath.Join(root, "modules/stock/inventory/module.json"))
	}, func(context.Context, string, string) ([]byte, error) {
		return append(append([]byte("["), scaffoldManifest(t, "inventory", "stock")...), ']'), nil
	})
	if err == nil {
		t.Error("generation accepted a symlink in place of its manifest")
	}
	assertScaffoldTree(t, root, before)
	assertScaffoldTree(t, outside, external)
}

func scaffoldManifest(t *testing.T, key, group string) []byte {
	t.Helper()
	manifests, err := catalogue.BuildManifests([]module.ModuleSnapshot{{
		Key: key,
		Metadata: module.CatalogueMetadata{
			Area: "work", Version: "0.1.0", Starter: ">=1.0.0", DefaultGroup: group,
			Summary: "Observed module metadata.", Vocabulary: "neutral", Retainable: true, Launcher: []string{key},
		},
		Catalogues: []module.CatalogueSnapshot{{Namespace: key, Title: "Live " + key}},
		Routes:     []module.RouteSnapshot{{Method: "GET", Path: "/" + key, Name: key + ".items.index"}},
	}}, []corecontracts.WorkspaceApp{{Key: key, Name: "Live " + key, Icon: "documents"}})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(manifests[0])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalogue.DecodeManifest(bytes.NewReader(raw)); err != nil {
		t.Fatalf("invalid live-description fixture: %v", err)
	}
	return raw
}

func describeFixture(t *testing.T, group string) func(context.Context, string, string) ([]byte, error) {
	t.Helper()
	return func(_ context.Context, _, key string) ([]byte, error) {
		return append(append([]byte("["), scaffoldManifest(t, key, group)...), ']'), nil
	}
}

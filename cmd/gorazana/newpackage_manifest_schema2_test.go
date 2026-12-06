package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func standaloneManifestFiles(packagePath string) map[string][]byte {
	return map[string][]byte{
		"go.mod":                 []byte("module " + packagePath + "\n\ngo 1.26.11\n\nrequire github.com/gorazana/core v0.8.0\n"),
		"go.sum":                 []byte("source dependency checksums are unchanged\n"),
		"resources/lang/en.json": []byte(`{"app_name":"Inventory"}`),
		"providers/inventory.go": []byte("provider source is unchanged\n"),
	}
}

func TestPackageManifestSchema2(t *testing.T) {
	for _, storage := range []string{"plain", "tenant"} {
		t.Run(storage, func(t *testing.T) {
			files := standaloneManifestFiles("github.com/example/inventory")
			raw, err := packageManifest("inventory", "github.com/example/inventory", storage, files)
			if err != nil {
				t.Fatal(err)
			}
			m, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("generated manifest is not valid schema 2: %v\n%s", err, raw)
			}
			if m.Schema != 2 || m.Key != "inventory" || m.Package != "github.com/example/inventory" || m.Version != "0.1.0" || m.Core != "^0.8.1" || m.Title != "Inventory" {
				t.Fatalf("generated identity and release metadata = %#v", m)
			}
			wantProvides := []manifest.Capability{{Capability: "inventory.controller", Version: manifest.APIVersion{Major: 1}}}
			if !reflect.DeepEqual(m.Provides, wantProvides) {
				t.Fatalf("provided controller capability = %#v, want %#v", m.Provides, wantProvides)
			}
			wantRequirements := []string{"security.current_identity", "security.permission_checker", "workspace.actors", "workspace.registry"}
			wantSummary := "Application-owned items."
			if storage == "tenant" {
				wantRequirements = append(wantRequirements, "security.tenant_permissions", "tenancy.database", "tenancy.operations")
				wantSummary = "Tenant-owned items."
			}
			slices.Sort(wantRequirements)
			var gotRequirements []string
			for _, requirement := range m.Requires {
				gotRequirements = append(gotRequirements, requirement.Capability)
				if requirement.Range != "^1" || requirement.Optional {
					t.Fatalf("required published API is not mandatory at version 1: %#v", requirement)
				}
			}
			if !reflect.DeepEqual(gotRequirements, wantRequirements) {
				t.Fatalf("required capabilities = %v, want %v", gotRequirements, wantRequirements)
			}
			if m.Summary != wantSummary || !m.UI.Pages || len(m.UI.Special) != 0 {
				t.Fatalf("generated description and standard pages = %#v", m)
			}
			if storage == "plain" {
				if !reflect.DeepEqual(m.Storage.Installation, []string{"inventory_items"}) || len(m.Storage.Scoped) != 0 {
					t.Fatalf("installation data ownership = %#v", m.Storage)
				}
			} else if !reflect.DeepEqual(m.Storage.Scoped, []string{"inventory_items"}) || len(m.Storage.Installation) != 0 {
				t.Fatalf("scoped data ownership = %#v", m.Storage)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(raw, &fields); err != nil {
				t.Fatal(err)
			}
			wantFields := []string{"core", "key", "package", "provides", "requires", "schema", "storage", "summary", "title", "ui", "version"}
			var gotFields []string
			for name := range fields {
				gotFields = append(gotFields, name)
			}
			slices.Sort(gotFields)
			if !reflect.DeepEqual(gotFields, wantFields) {
				t.Fatalf("manifest fields = %v, want %v", gotFields, wantFields)
			}
			if !bytes.HasSuffix(raw, []byte("\n")) || bytes.HasSuffix(raw, []byte("\n\n")) {
				t.Fatalf("manifest must end with one newline: %q", raw)
			}
		})
	}
}

func TestPackageManifestSourceIdentity(t *testing.T) {
	for _, tt := range []struct {
		name, key, packagePath, source string
	}{
		{"repository", "inventory", "github.com/example/inventory", "module github.com/example/inventory\n"},
		{"key differs from repository", "sales_reports", "example.org/products/reporting", "module example.org/products/reporting\n"},
		{"versioned module", "inventory", "example.org/inventory/v2", "module example.org/inventory/v2\n"},
		{"quoted module and CRLF", "inventory", "example.org/inventory", "// publication identity\r\nmodule \"example.org/inventory\"\r\n"},
		{"exact case", "inventory", "example.org/Inventory", "module example.org/Inventory\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := standaloneManifestFiles(tt.packagePath)
			files["go.mod"] = []byte(tt.source)
			raw, err := packageManifest(tt.key, tt.packagePath, "plain", files)
			if err != nil {
				t.Fatal(err)
			}
			m, err := manifest.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatal(err)
			}
			if m.Key != tt.key || m.Package != tt.packagePath {
				t.Fatalf("source identity was inferred or rewritten: key=%q package=%q", m.Key, m.Package)
			}
		})
	}
}

func TestPackageManifestRejectsSourceIdentity(t *testing.T) {
	for _, tt := range []struct {
		name, packagePath, source, problem string
	}{
		{"missing source", "example.org/inventory", "", "module declaration"},
		{"missing declaration", "example.org/inventory", "go 1.26.11\n", "module declaration"},
		{"invalid source", "example.org/inventory", "module (\n", "go.mod"},
		{"repeated declaration", "example.org/inventory", "module example.org/inventory\nmodule example.org/other\n", "go.mod"},
		{"different repository", "example.org/inventory", "module example.org/other\n", "identity"},
		{"parent module is not subpackage identity", "example.org/app/modules/work/inventory", "module example.org/app\n", "identity"},
		{"subpackage is not parent module identity", "example.org/app", "module example.org/app/modules/work/inventory\n", "identity"},
		{"different case", "example.org/inventory", "module example.org/Inventory\n", "identity"},
		{"empty expected identity", "", "module example.org/inventory\n", "identity"},
		{"invalid module path", "example.org/../inventory", "module example.org/../inventory\n", "module path"},
		{"URL is not module path", "https://example.org/inventory", "module https://example.org/inventory\n", "module path"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := standaloneManifestFiles(tt.packagePath)
			if tt.source == "" {
				delete(files, "go.mod")
			} else {
				files["go.mod"] = []byte(tt.source)
			}
			raw, err := packageManifest("inventory", tt.packagePath, "plain", files)
			if err == nil || !strings.Contains(err.Error(), tt.problem) || len(raw) != 0 {
				t.Fatalf("got bytes=%q error=%v; want no bytes and %q error", raw, err, tt.problem)
			}
		})
	}
}

func TestPackageManifestRejectsInvalidInputs(t *testing.T) {
	for _, tt := range []struct {
		name, key, storage, catalogue, problem string
	}{
		{"empty storage", "inventory", "", `{"app_name":"Inventory"}`, "storage"},
		{"unknown storage", "inventory", "shared", `{"app_name":"Inventory"}`, "storage"},
		{"invalid catalogue", "inventory", "plain", `{`, "catalogue"},
		{"missing title", "inventory", "plain", `{}`, "title"},
		{"blank title", "inventory", "plain", `{"app_name":" "}`, "title"},
		{"invalid key", "Inventory", "plain", `{"app_name":"Inventory"}`, "key"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			files := standaloneManifestFiles("example.org/inventory")
			files["resources/lang/en.json"] = []byte(tt.catalogue)
			raw, err := packageManifest(tt.key, "example.org/inventory", tt.storage, files)
			if err == nil || !strings.Contains(err.Error(), tt.problem) || len(raw) != 0 {
				t.Fatalf("got bytes=%q error=%v; want no bytes and %q error", raw, err, tt.problem)
			}
		})
	}
}

func TestPackageManifestPreservesSourcesAndDeterminism(t *testing.T) {
	files := standaloneManifestFiles("github.com/example/inventory")
	before := make(map[string][]byte, len(files))
	for name, data := range files {
		before[name] = bytes.Clone(data)
	}
	first, err := packageManifest("inventory", "github.com/example/inventory", "tenant", files)
	if err != nil {
		t.Fatal(err)
	}
	second, err := packageManifest("inventory", "github.com/example/inventory", "tenant", files)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("repeated output differs:\n%s\n%s", first, second)
	}
	if !reflect.DeepEqual(files, before) {
		t.Fatal("manifest generation changed source files")
	}
	first[0] = '!'
	if second[0] != '{' {
		t.Fatal("separate outputs share mutable bytes")
	}
}

func TestPackageManifestUsesSourceVersionIndependentOfDependencyProvenance(t *testing.T) {
	files := standaloneManifestFiles("example.org/inventory")
	files["go.mod"] = bytes.ReplaceAll(files["go.mod"], []byte("v0.8.0"), []byte("v0.7.1-0.20261201010203-abcdef012345"))
	raw, err := packageManifest("inventory", "example.org/inventory", "plain", files)
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil || declaration.Core != "^"+module.CoreVersion {
		t.Fatalf("Core compatibility guessed from dependency provenance: %q, %v", declaration.Core, err)
	}
}

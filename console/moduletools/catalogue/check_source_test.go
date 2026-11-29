package catalogue

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSourceChecksReportEvidenceWithoutCompilingModuleBodies(t *testing.T) {
	root, manifests := commandFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	before := commandFiles(t, root)
	if diagnostics, coverage := CheckSourceFiles(root, []InventoryEntry{entry}); len(diagnostics) != 0 || len(coverage) == 0 {
		t.Fatalf("baseline diagnostics=%v coverage=%v", diagnostics, coverage)
	}
	if !reflect.DeepEqual(before, commandFiles(t, root)) {
		t.Fatal("source checks wrote to the inspected tree")
	}
	for _, test := range []struct {
		name, file, content, code string
	}{
		{"missing app name", "resources/lang/en.json", "{}", "source.app_name"},
		{"placeholder drift", "resources/lang/en.json", "{\"app_name\":\"Payroll {name}\"}", "source.placeholders"},
		{"duplicate message", "resources/lang/en.json", "{\"app_name\":\"A\",\"app_name\":\"B\"}", "source.catalogue"},
		{"null message", "resources/lang/en.json", "{\"app_name\":null}", "source.catalogue"},
		{"foreign module import", "module.go", "package payroll\nimport _ \"example.test/product/modules/hr/people/contracts\"\nINVALID BODY\n", "source.cross_module_import"},
		{"foreign catalogue import", "module.go", "package payroll\nimport _ \"example.test/product/catalogue/hr/people/contracts\"\nINVALID BODY\n", "source.cross_module_import"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root, manifests := commandFixture(t)
			entry.Manifest = &manifests[0]
			if err := os.WriteFile(filepath.Join(root, entry.Path, test.file), []byte(test.content), 0644); err != nil {
				t.Fatal(err)
			}
			diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry})
			if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == test.code && d.Module == entry.Key }) {
				t.Fatalf("wanted %s, got %v", test.code, diagnostics)
			}
		})
	}
}

func TestSourceCandidateImportsCannotReachOtherCatalogueModules(t *testing.T) {
	root, _ := commandFixture(t)
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "catalogue/pay/payroll"}
	for _, test := range []struct {
		name    string
		foreign bool
	}{
		{"example.test/product/catalogue/pay/payroll/contracts", false},
		{"example.test/product/modules/hr/payroll/contracts", false},
		{"example.test/product/modules/payroll/contracts", false},
		{"example.test/product/core/contracts", false},
		{"example.test/product/catalogue/pay/other/contracts", true},
		{"example.test/product/catalogue/hr/payroll_extra/contracts", true},
		{"example.test/product/modules/hr/other/contracts", true},
	} {
		writeInventoryFile(t, root, entry.Path+"/module.go", "package payroll\nimport _ \""+test.name+"\"\nINVALID BODY\n")
		diagnostics := checkSourceImports(root, "example.test/product", entry)
		found := slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "source.cross_module_import" })
		if found != test.foreign || (!test.foreign && len(diagnostics) != 0) {
			t.Errorf("%s foreign=%v, want %v: %v", test.name, found, test.foreign, diagnostics)
		}
	}
}

func TestSourceChecksRequireDeclaredRoleArtworkAndLicences(t *testing.T) {
	root, manifests := commandFixture(t)
	manifests[0].Icons = []string{"payroll"}
	manifests[0].Licences = []string{"LICENSE"}
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry})
	for _, code := range []string{"source.icon", "source.licence"} {
		if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == code }) {
			t.Fatalf("missing %s: %v", code, diagnostics)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "core/resources/brand/icons"), 0755); err != nil {
		t.Fatal(err)
	}
	for file, contents := range map[string]string{
		"core/resources/brand/icons/payroll.svg": "<svg xmlns=\"http://www.w3.org/2000/svg\"/>",
		entry.Path + "/LICENSE":                  "Synthetic fixture licence",
	} {
		if err := os.WriteFile(filepath.Join(root, file), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry}); len(diagnostics) != 0 {
		t.Fatal(diagnostics)
	}
	outside := filepath.Join(t.TempDir(), "private.svg")
	if err := os.WriteFile(outside, []byte("<svg/>"), 0600); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(root, "core/resources/brand/icons/payroll.svg")
	if err := os.Remove(icon); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, icon); err != nil {
		t.Fatal(err)
	}
	if diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry}); !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "inventory.symlink" }) {
		t.Fatalf("followed an icon symlink: %v", diagnostics)
	}
}

// A module's own artwork (RS2-2.6) satisfies its icon role; core keeps the
// shared roles. Found during the Phase 4 removal proof.
func TestSourceChecksFindModuleOwnedRoleArtwork(t *testing.T) {
	root, manifests := commandFixture(t)
	manifests[0].Icons = []string{"payroll"}
	entry := InventoryEntry{Key: "payroll", Group: "hr", Path: "modules/hr/payroll", Manifest: &manifests[0]}
	writeInventoryFile(t, root, entry.Path+"/resources/brand/icons/payroll.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\"/>")
	if diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry}); slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "source.icon" }) {
		t.Fatalf("module-owned artwork not found: %v", diagnostics)
	}
	writeInventoryFile(t, root, entry.Path+"/resources/brand/icons/payroll.svg", "not artwork")
	if diagnostics, _ := CheckSourceFiles(root, []InventoryEntry{entry}); !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool {
		return d.Code == "source.icon" && d.Path == entry.Path+"/resources/brand/icons/payroll.svg"
	}) {
		t.Fatalf("invalid module artwork accepted: %v", diagnostics)
	}
}

func TestSourceOptionsUseTargetMetadataAndNeverExposeEnvironmentValues(t *testing.T) {
	root, _ := commandFixture(t)
	t.Setenv("PAYROLL_REQUIRED", "")
	t.Setenv("PAYROLL_PROCESS", "synthetic-process-secret")
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("PAYROLL_REQUIRED=synthetic-file-secret\nPAYROLL_FILE=present\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "core/module/version.go"), []byte("package module\nconst StarterVersion = \"2027.3.0\"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	options, diagnostics := sourceCheckOptions(root)
	if len(diagnostics) != 0 || options.StarterVersion != "2027.3.0" || options.EnvironmentKeys["PAYROLL_REQUIRED"] || !options.EnvironmentKeys["PAYROLL_PROCESS"] || !options.EnvironmentKeys["PAYROLL_FILE"] {
		t.Fatalf("options=%+v diagnostics=%v", options, diagnostics)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("PAYROLL_REQUIRED=\"synthetic-secret-unclosed\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, diagnostics = sourceCheckOptions(root)
	encoded, _ := json.Marshal(diagnostics)
	if len(diagnostics) == 0 || strings.Contains(string(encoded), "synthetic-secret") {
		t.Fatalf("invalid environment was accepted or exposed: %s", encoded)
	}
}

func TestSourceOptionsRejectNullPackageMetadata(t *testing.T) {
	root, _ := commandFixture(t)
	writeInventoryFile(t, root, "package.json", "null")
	_, diagnostics := sourceCheckOptions(root)
	if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "source.npm" && d.Path == "package.json" }) {
		t.Fatalf("null package metadata was accepted as an empty dependency set: %v", diagnostics)
	}
}

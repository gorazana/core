package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorazana/core/internal/upgradepkg"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/archtest"
)

const packageTableManifestFixture = `{
  "schema":1,"key":"invoices","package":"example.test/invoices","area":"features",
  "version":"0.7.0","core":"^0.7.0","title":"Invoices","summary":"Historical tables.",
  "defaultGroup":"features","starter":">=1.0.0",
  "requires":{"modules":[],"bindings":[]},"enhances":{"modules":[],"bindings":[]},
  "conflicts":[],"provides":{"bindings":[],"corePorts":[]},"runtimeRequires":[],
  "configRoot":"invoices","env":[],"settings":[],"permissions":[],
  "tables":{"landlord":["orders"],"tenant":[]},
  "migrations":{"landlord":[],"tenant":[]},"seeders":{"required":[],"demo":[]},
  "routes":{"web":[],"api":[],"admin":[]},"launcher":[],"icons":[],"catalogue":"invoices",
  "registries":{"jobTypes":[],"auditTypes":[],"features":[],"scheduledTasks":[],"sequences":[]},
  "licences":[],"legacyNames":[],"vocabulary":"neutral","data":{"retainable":false}
}`

func TestUpgradePackageHistoricalTableBaselineTransaction(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOTOOLCHAIN", "local")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	for _, mode := range []string{"default", "relative", "absolute", "merge existing"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			selected := ""
			switch mode {
			case "relative":
				selected = "architecture/known"
			case "absolute":
				selected = filepath.Join(t.TempDir(), "known")
			}
			dir := selected
			if dir == "" {
				dir = "testing/archtest/baseline"
			}
			if !filepath.IsAbs(dir) {
				dir = filepath.Join(root, dir)
			}
			baselinePath := filepath.Join(dir, "P-3.json")
			manifestPath := filepath.Join(root, "module.json")
			writePackageTableFixture(t, manifestPath, []byte(packageTableManifestFixture))
			writePackageTableFixture(t, filepath.Join(root, "go.mod"), []byte("module example.test/invoices\n\ngo 1.26.11\n"))
			writePackageTableFixture(t, filepath.Join(root, "database", "migrations", "orders.go"), []byte("package migrations\ntype schema struct{}\nfunc(schema) Create(string, any)error{return nil}\nfunc Up()error{return (schema{}).Create(\"orders\",nil)}\n"))
			var existing []byte
			if mode == "merge existing" {
				existing = []byte(`[{"rule":"P-3","path":"providers/route.go","symbol":"Route","detail":"registered name must start with invoices.: old.route","line":17}]`)
				writePackageTableFixture(t, baselinePath, existing)
			}
			plan, err := planPackageManifest(root, upgradepkg.Source{File: manifestPath, Data: []byte(packageTableManifestFixture)}, "example.test/invoices", "v0.8.0", "", selected)
			if err != nil || len(plan.Edits) != 2 || len(plan.Diagnostics) != 0 {
				t.Fatalf("table conversion: %d edits, reports=%+v, error=%v", len(plan.Edits), plan.Diagnostics, err)
			}
			if plan.Edits[1].File != baselinePath {
				t.Fatalf("selected baseline path = %q, want %q", plan.Edits[1].File, baselinePath)
			}
			// Planning must not create directories or update either input.
			assertPackageTableBytes(t, manifestPath, []byte(packageTableManifestFixture))
			if existing == nil {
				if _, err := os.Lstat(dir); !os.IsNotExist(err) {
					t.Fatalf("planning created the baseline directory: %v", err)
				}
			} else {
				assertPackageTableBytes(t, baselinePath, existing)
			}
			var edits []packageEdit
			for _, edit := range plan.Edits {
				edits = append(edits, packageEdit{edit.File, edit.Before, edit.After})
			}
			if err := writePackageEdits(edits); err != nil {
				t.Fatal(err)
			}
			updated, err := os.ReadFile(manifestPath)
			if err != nil {
				t.Fatal(err)
			}
			m, err := manifest.Decode(bytes.NewReader(updated))
			if err != nil || len(m.Storage.Installation) != 1 || m.Storage.Installation[0] != "orders" {
				t.Fatalf("manifest conversion changed physical table identity: %+v, %v", m.Storage, err)
			}
			raw, err := os.ReadFile(baselinePath)
			if err != nil {
				t.Fatal(err)
			}
			var records []map[string]any
			if err := json.Unmarshal(raw, &records); err != nil {
				t.Fatal(err)
			}
			wantRecords := 1
			if existing != nil {
				wantRecords++
				if len(records) == 0 || records[0]["path"] != "providers/route.go" || records[0]["line"] != float64(17) {
					t.Fatalf("unrelated P-3 record was overwritten: %s", raw)
				}
			}
			if len(records) != wantRecords || records[len(records)-1]["detail"] != "registered name must start with invoices_: orders" {
				t.Fatalf("unexpected historical table records: %s", raw)
			}
			archtest.Package(t, archtest.Options{Key: "invoices", Dir: root, BaselineDir: selected})
			assertNoPackageUpgradeFiles(t, root)
		})
	}
}

func TestUpgradePackageTableBaselineFailureDoesNotWriteManifest(t *testing.T) {
	root := t.TempDir()
	manifestPath := filepath.Join(root, "module.json")
	writePackageTableFixture(t, manifestPath, []byte(packageTableManifestFixture))
	baselinePath := filepath.Join(root, "testing", "archtest", "baseline", "P-3.json")
	const stale = `[{"rule":"P-3","path":"module.json","symbol":"storage.installation","detail":"registered name must start with invoices_: removed"}]`
	writePackageTableFixture(t, baselinePath, []byte(stale))
	plan, err := planPackageManifest(root, upgradepkg.Source{File: manifestPath, Data: []byte(packageTableManifestFixture)}, "example.test/invoices", "v0.8.0", "", "")
	if err == nil || len(plan.Edits) != 0 || !strings.Contains(err.Error(), "stale or conflicting") {
		t.Fatalf("stale baseline produced an upgrade: %d edits, %v", len(plan.Edits), err)
	}
	assertPackageTableBytes(t, manifestPath, []byte(packageTableManifestFixture))
	assertPackageTableBytes(t, baselinePath, []byte(stale))
}

func TestUpgradePackageAcceptsBaselineDirectoryFlag(t *testing.T) {
	if err := upgradePackage([]string{"--baseline-dir", "architecture/known"}); err == nil || !strings.Contains(err.Error(), "--to is required") {
		t.Fatalf("baseline selector did not reach normal target validation: %v", err)
	}
}

func writePackageTableFixture(t *testing.T, name string, raw []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func assertPackageTableBytes(t *testing.T, name string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s changed unexpectedly: %q, %v", name, got, err)
	}
}

func assertNoPackageUpgradeFiles(t *testing.T, root string) {
	t.Helper()
	if err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".gorazana-upgrade-") {
			t.Errorf("upgrade left temporary file %s", path)
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
}

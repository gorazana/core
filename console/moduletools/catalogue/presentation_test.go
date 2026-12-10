package catalogue

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

// presentationFixture uses the package declaration that static tooling reads,
// without a runtime module or the former catalogue metadata contract.
func presentationFixture(t *testing.T) (string, []manifest.Manifest) {
	t.Helper()
	root := t.TempDir()
	m, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"payroll","package":"example.test/payroll","version":"1.2.0","core":"^0.7","title":"Payroll","summary":"Prepare pay runs.","kind":"module"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	for file, contents := range map[string]string{
		"go.mod":                                    "module example.test/product\n\ngo 1.26.11\n",
		"modules/hr/payroll/module.go":              "package payroll\nTHIS IS INTENTIONALLY NOT VALID GO\n",
		"modules/hr/payroll/module.json":            string(raw),
		"modules/hr/payroll/resources/lang/en.json": `{"app_name":"Payroll"}`,
		"modules/hr/payroll/resources/lang/fr.json": `{"app_name":"Paie"}`,
		"package.json":                              `{"dependencies":{},"devDependencies":{}}`,
		"config/app.go":                             "package config\nfunc defaults(){config.Env(\"APP_NAME\", \"Starter\");config.Env(\"APP_TENANT_LABEL\", \"Organisation\");config.Env(\"APP_TENANT_LABEL_PLURAL\", \"Organisations\")}\n",
	} {
		filename := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Fixtures review no exceptions; tests that need one set their own.
	setVocabularyPolicy(t, []byte(`{"schema":1,"exceptions":[]}`))
	return root, []manifest.Manifest{m}
}

func TestModuleListingShowsCurrentManifestMetadataAndProvenance(t *testing.T) {
	_, manifests := presentationFixture(t)
	installed := manifests[0]
	available := installed
	available.Title, available.Summary, available.Kind, available.Version = "Next payroll", "Preview pay runs.", "integration", "2.0.0"
	optionalKind := available
	optionalKind.Key, optionalKind.Title, optionalKind.Kind = "benefits", "Benefits", ""
	inventory := Inventory{
		Installed: []InventoryEntry{{Key: "payroll", Group: "finance", Manifest: &installed, Baseline: true, ChangedFiles: []string{"module.go"}}},
		Available: []InventoryEntry{{Key: "payroll", Group: "hr", Manifest: &available}, {Key: "benefits", Group: "hr", Manifest: &optionalKind}},
		Lock:      &Lock{Modules: map[string]LockedModule{"payroll": {Origin: "local"}}, Retired: map[string]RetiredModule{"retired": {}}},
	}
	result := listModules(inventory, commandOptions{})
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Modules []map[string]any `json:"modules"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if len(wire.Modules) != 3 || wire.Modules[0]["key"] != "benefits" || wire.Modules[1]["key"] != "payroll" || wire.Modules[2]["key"] != "retired" {
		t.Fatalf("list order or retained evidence = %s", raw)
	}
	row := wire.Modules[1]
	for key, want := range map[string]any{
		"key": "payroll", "title": "Payroll", "summary": "Prepare pay runs.", "kind": "module", "version": "1.2.0", "group": "finance",
		"installedVersion": "1.2.0", "availableVersion": "2.0.0", "state": "modified", "origin": "local", "baseline": true,
	} {
		if row[key] != want {
			t.Errorf("%s = %v, want %v; row = %v", key, row[key], want, row)
		}
	}
	if !reflect.DeepEqual(row["changedFiles"], []any{"module.go"}) || !reflect.DeepEqual(row["missingFiles"], []any{}) {
		t.Errorf("source evidence changed: %v", row)
	}
	for _, row := range wire.Modules {
		for _, key := range []string{"key", "title", "summary", "kind", "version", "group"} {
			if _, present := row[key]; !present {
				t.Errorf("missing presentation field %s: %v", key, row)
			}
		}
		for _, removed := range []string{"area", "icons", "launcher", "requires"} {
			if _, present := row[removed]; present {
				t.Errorf("obsolete field %s in list: %v", removed, row)
			}
		}
	}
	if wire.Modules[0]["kind"] != "" || wire.Modules[0]["version"] != "2.0.0" || wire.Modules[2]["title"] != "" {
		t.Fatalf("listing invented metadata: %s", raw)
	}
	filtered := listModules(inventory, commandOptions{group: "finance", installed: true})
	if len(filtered.Modules) != 1 || filtered.Modules[0].Key != "payroll" {
		t.Fatalf("installed/group filtering changed: %+v", filtered)
	}
	var out bytes.Buffer
	if err := writeModuleList(&out, filtered); err != nil {
		t.Fatal(err)
	}
	want := "payroll\tPayroll\tPrepare pay runs.\tmodule\t1.2.0\tfinance\tmodified\t1.2.0\t2.0.0\n"
	if out.String() != want {
		t.Fatalf("plain listing = %q, want %q", out.String(), want)
	}
}

func TestModuleListWriterKeepsProfileEvidenceAndWriterErrors(t *testing.T) {
	_, manifests := presentationFixture(t)
	result := listModules(Inventory{Installed: []InventoryEntry{{Key: "payroll", Manifest: &manifests[0], Group: "hr"}}}, commandOptions{})
	result.Profile, result.Variant, result.VariantTitle = "sample", "large", "Large"
	result.Modules[0].Mark, result.Modules[0].Reason = MarkRequired, "Pay runs."
	var out bytes.Buffer
	if err := writeModuleList(&out, result); err != nil {
		t.Fatal(err)
	}
	want := "Profile sample, variant large (Large)\npayroll\tPayroll\tPrepare pay runs.\tmodule\t1.2.0\thr\tinstalled\trequired\tPay runs.\n"
	if out.String() != want {
		t.Fatalf("profile listing = %q, want %q", out.String(), want)
	}
	failure := errors.New("synthetic writer failure")
	if err := writeModuleList(presentationFailedWriter{failure}, result); !errors.Is(err, failure) {
		t.Fatalf("writer error = %v, want %v", err, failure)
	}
}

type presentationFailedWriter struct{ err error }

func (w presentationFailedWriter) Write([]byte) (int, error) { return 0, w.err }

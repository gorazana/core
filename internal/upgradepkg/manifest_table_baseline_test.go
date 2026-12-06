package upgradepkg

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func historicalTableFixture() []byte {
	raw := strings.Replace(historicalManifestFixture, `"landlord": ["sample_runs"], "tenant": ["sample_items"]`, `"landlord": ["orders", "sample_runs"], "tenant": ["line_items"]`, 1)
	// Historical aliases are removed derived data, never table authority.
	return []byte(strings.Replace(raw, `"legacyNames": []`, `"legacyNames": ["unrelated_table"]`, 1))
}

func TestPlanManifestRecordsHistoricalTablesWithoutRenaming(t *testing.T) {
	source := Source{File: filepath.Join("checkout", "module.json"), Data: historicalTableFixture()}
	before := bytes.Clone(source.Data)
	plan, err := PlanManifest(source, manifestTestOptions())
	if err != nil || len(plan.Diagnostics) != 0 || len(plan.Edits) != 2 {
		t.Fatalf("manifest and historical table baseline must be one plan: %d edits, diagnostics=%+v, error=%v", len(plan.Edits), plan.Diagnostics, err)
	}
	m, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
	if err != nil || !reflect.DeepEqual(m.Storage.Installation, []string{"orders", "sample_runs"}) || !reflect.DeepEqual(m.Storage.Scoped, []string{"line_items"}) {
		t.Fatalf("conversion renamed or dropped physical tables: %#v, %v", m, err)
	}
	baseline := plan.Edits[1]
	if baseline.File != filepath.Join("checkout", "testing", "archtest", "baseline", "P-3.json") || baseline.Before != nil {
		t.Fatalf("new baseline path or creation state: %#v", baseline)
	}
	var records []map[string]any
	if err := json.Unmarshal(baseline.After, &records); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{
		{"rule": "P-3", "path": "module.json", "symbol": "storage.installation", "detail": "registered name must start with sample_: orders"},
		{"rule": "P-3", "path": "module.json", "symbol": "storage.scoped", "detail": "registered name must start with sample_: line_items"},
	}
	if !reflect.DeepEqual(records, want) || !bytes.Equal(source.Data, before) || bytes.Contains(plan.Edits[0].After, []byte("legacyNames")) {
		t.Fatalf("baseline must contain only unchanged schema-1 table exceptions: %s", baseline.After)
	}
}

func TestPlanManifestHistoricalTablesRetainManifestValidation(t *testing.T) {
	for _, tables := range []string{
		`"landlord":["orders","orders"],"tenant":[]`,
		`"landlord":[""],"tenant":[]`,
		`"landlord":["  "],"tenant":[]`,
		`"landlord":[null],"tenant":[]`,
		`"landlord":[42],"tenant":[]`,
	} {
		raw := strings.Replace(historicalManifestFixture, `"landlord": ["sample_runs"], "tenant": ["sample_items"]`, tables, 1)
		plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
		if err == nil || len(plan.Edits) != 0 {
			t.Fatalf("unsafe or repeated table produced an upgrade/baseline: %s: %d edits, %v", tables, len(plan.Edits), err)
		}
	}
}

func TestPlanManifestKeepsLiteralPhysicalTableNames(t *testing.T) {
	// Schema validation allows literal identifiers, including punctuation, and
	// the same module can own a table in both stores. Conversion must not turn
	// those names into SQL, paths, aliases, or a stricter naming grammar.
	raw := strings.Replace(historicalManifestFixture, `"landlord": ["sample_runs"], "tenant": ["sample_items"]`, `"landlord": ["odd\"name", "semi;colon"], "tenant": ["odd\"name"]`, 1)
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
	if err != nil || len(plan.Edits) != 2 {
		t.Fatalf("literal physical names did not survive conversion: %d edits, %v", len(plan.Edits), err)
	}
	m, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
	if err != nil || !reflect.DeepEqual(m.Storage.Installation, []string{`odd"name`, "semi;colon"}) || !reflect.DeepEqual(m.Storage.Scoped, []string{`odd"name`}) {
		t.Fatalf("physical names changed: %+v, %v", m.Storage, err)
	}
	var records []map[string]any
	if err := json.Unmarshal(plan.Edits[1].After, &records); err != nil || len(records) != 3 {
		t.Fatalf("literal baseline records = %s, %v", plan.Edits[1].After, err)
	}
}

func TestPlanManifestMergesHistoricalTableBaselineWithoutReplacingOtherFindings(t *testing.T) {
	source := Source{File: "module.json", Data: historicalTableFixture()}
	opts := manifestTestOptions()
	opts.TableBaseline = Source{File: filepath.Join("architecture", "known", "P-3.json"), Data: []byte(`[
  {"rule":"P-3","path":"providers/routes.go","symbol":"storage.Route","detail":"registered name must start with sample.: old.route","line":19},
  {"rule":"P-3","path":"module.json","symbol":"storage.scoped","detail":"registered name must start with sample_: line_items","line":42}
]`)}
	before := bytes.Clone(opts.TableBaseline.Data)
	plan, err := PlanManifest(source, opts)
	if err != nil || len(plan.Edits) != 2 {
		t.Fatalf("merge plan = %#v, %v", plan, err)
	}
	edit := plan.Edits[1]
	if edit.File != opts.TableBaseline.File || !bytes.Equal(edit.Before, before) || !bytes.Equal(opts.TableBaseline.Data, before) {
		t.Fatal("baseline merge lost its selected location or changed existing input")
	}
	var old, got []map[string]any
	if err := json.Unmarshal(before, &old); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(edit.After, &got); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || !reflect.DeepEqual(got[:2], old) || got[2]["detail"] != "registered name must start with sample_: orders" {
		t.Fatalf("merge replaced, reordered, or duplicated existing records: %s", edit.After)
	}
	// A retry against schema 1 recognizes the exact existing table records and
	// does not reformat or rewrite the unrelated record or line annotations.
	opts.TableBaseline.Data = edit.After
	again, err := PlanManifest(source, opts)
	if err != nil || len(again.Edits) != 1 || again.Edits[0].File != "module.json" {
		t.Fatalf("same historical conversion duplicated baseline debt: %#v, %v", again, err)
	}
}

func TestPlanManifestRejectsInvalidExistingTableBaselineWithoutEdits(t *testing.T) {
	const known = `{"rule":"P-3","path":"module.json","symbol":"storage.installation","detail":"registered name must start with sample_: orders"}`
	for name, raw := range map[string]string{
		"null array":              "null",
		"object":                  "{}",
		"empty existing file":     "",
		"trailing document":       "[] []",
		"duplicate JSON field":    `[{"rule":"P-3","rule":"P-3","path":"module.json","detail":"duplicate"}]`,
		"unknown field":           `[{"rule":"P-3","path":"module.json","detail":"unknown","extra":true}]`,
		"wrong rule":              `[ {"rule":"P-4","path":"module.json","detail":"wrong rule"} ]`,
		"duplicate table record":  "[" + known + "," + known + "]",
		"removed table":           "[" + strings.Replace(known, "orders", "removed", 1) + "]",
		"wrong storage scope":     "[" + strings.Replace(known, "storage.installation", "storage.scoped", 1) + "]",
		"wrong module key":        "[" + strings.Replace(known, "sample_", "other_", 1) + "]",
		"noncanonical table path": "[" + strings.Replace(known, "module.json", "./module.json", 1) + "]",
		"advisory table":          "[" + strings.Replace(known, `"rule":"P-3"`, `"rule":"P-3","warning":true`, 1) + "]",
		"unknown storage symbol":  "[" + strings.Replace(known, "storage.installation", "storage.tenant", 1) + "]",
		"null warning":            "[" + strings.Replace(known, `"rule":"P-3"`, `"rule":"P-3","warning":null`, 1) + "]",
	} {
		t.Run(name, func(t *testing.T) {
			opts := manifestTestOptions()
			opts.TableBaseline = Source{File: "P-3.json", Data: []byte(raw)}
			before := bytes.Clone(opts.TableBaseline.Data)
			plan, err := PlanManifest(Source{File: "module.json", Data: historicalTableFixture()}, opts)
			if err == nil || len(plan.Edits) != 0 || !bytes.Equal(opts.TableBaseline.Data, before) {
				t.Fatalf("invalid existing baseline was overwritten: %#v, %v", plan, err)
			}
		})
	}
}

func TestPlanManifestDoesNotBaselineNewSchema2Tables(t *testing.T) {
	raw := strings.Replace(currentManifestFixture, `"env":`, `"storage":{"installation":["orders"]},"env":`, 1)
	opts := manifestTestOptions()
	opts.TableBaseline = Source{File: "P-3.json", Data: []byte("[]\n")}
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, opts)
	if err != nil || len(plan.Edits) != 1 || plan.Edits[0].File != "module.json" {
		t.Fatalf("schema-2 table acquired historical authority: %#v, %v", plan, err)
	}
	before080 := manifestTestOptions()
	before080.Release = "v0.7.0"
	plan, err = PlanManifest(Source{File: "module.json", Data: historicalTableFixture()}, before080)
	if err != nil || len(plan.Edits) != 1 || plan.Edits[0].File != "module.json" {
		t.Fatalf("baseline emitted before the schema conversion: %#v, %v", plan, err)
	}
}

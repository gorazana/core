package upgradepkg

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

const historicalManifestFixture = `{
  "schema": 1,
  "key": "sample",
  "package": "example.test/sample",
  "area": "features",
  "version": "9.4.0",
  "core": "^0.6.0",
  "title": "Sample",
  "summary": "A package fixture.",
  "defaultGroup": "features",
  "starter": ">=1.0.0",
  "requires": {"modules": ["optional"], "bindings": ["security.current_identity"]},
  "enhances": {"modules": ["optional"], "bindings": ["optional.extras"]},
  "conflicts": [],
  "provides": {"bindings": ["sample.reader"], "corePorts": []},
  "runtimeRequires": ["optional.runtime"],
  "configRoot": "sample",
  "env": [{"name": "SAMPLE_SETTING", "default": false, "required": false, "secret": true}],
  "settings": ["sample.preference"],
  "permissions": ["sample.read"],
  "tables": {"landlord": ["sample_runs"], "tenant": ["sample_items"]},
  "migrations": {"landlord": [], "tenant": []},
  "seeders": {"required": [], "demo": []},
  "routes": {"web": [], "api": [], "admin": []},
  "launcher": [],
  "icons": [],
  "catalogue": "sample",
  "registries": {"jobTypes": [], "auditTypes": [], "features": [], "scheduledTasks": [], "sequences": []},
  "licences": ["LICENSE"],
  "legacyNames": [],
  "vocabulary": "neutral",
  "data": {"retainable": false},
  "ui": {"react": ["Detail"]}
}`

const currentManifestFixture = `{
  "schema": 2,
  "key": "sample", "package": "example.test/sample", "version": "9.4.0",
  "core": "^0.7.0", "title": "Sample", "summary": "A package fixture.",
  "provides": [{"capability":"sample.reader","version":"8.3"}],
  "requires": [{"capability":"security.current_identity","range":"^4"}],
  "env": [{"name":"SAMPLE_SETTING","default":9007199254740993}]
}`

const manifestTableFixture = `{
  "schema": 1, "release": "v0.8.0",
  "capabilities": [{"name":"security.current_identity","version":"3.2","previous_names":[]}]
}`

func manifestTestOptions() ManifestOptions {
	return ManifestOptions{Release: "v0.8.0", Package: "example.test/sample", CoreTable: Source{File: "core/module/manifest/capabilities.json", Data: []byte(manifestTableFixture)}}
}

func TestPlanManifestConvertsHistoricalMetadata(t *testing.T) {
	source := Source{File: "module.json", Data: []byte(historicalManifestFixture)}
	before := bytes.Clone(source.Data)
	plan, err := PlanManifest(source, manifestTestOptions())
	if err != nil || len(plan.Diagnostics) != 0 || len(plan.Edits) != 1 {
		t.Fatalf("conversion = %#v, %v", plan, err)
	}
	if !bytes.Equal(source.Data, before) || !bytes.Equal(plan.Edits[0].Before, before) || plan.Edits[0].File != source.File {
		t.Fatal("planning changed the input or lost the exact source edit")
	}
	m, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
	if err != nil {
		t.Fatal(err)
	}
	if m.Schema != 2 || m.Key != "sample" || m.Package != "example.test/sample" || m.Version != "9.4.0" || m.Core != "^0.8.0" {
		t.Fatalf("converted identity = %#v", m)
	}
	if !reflect.DeepEqual(m.Provides, []manifest.Capability{{Capability: "sample.reader", Version: manifest.APIVersion{Major: 1}}}) ||
		!reflect.DeepEqual(m.Requires, []manifest.Requirement{{Capability: "security.current_identity", Range: "^3"}}) {
		t.Fatalf("capabilities = %#v / %#v", m.Provides, m.Requires)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(plan.Edits[0].After, &fields); err != nil {
		t.Fatal(err)
	}
	for _, removed := range []string{"starter", "defaultGroup", "area", "enhances", "runtimeRequires", "permissions", "settings", "migrations", "facades", "legacyNames", "data"} {
		if _, found := fields[removed]; found {
			t.Errorf("retained obsolete field %q", removed)
		}
	}
	var storage struct{ Installation, Scoped []string }
	if err := json.Unmarshal(fields["storage"], &storage); err != nil || !reflect.DeepEqual(storage.Installation, []string{"sample_runs"}) || !reflect.DeepEqual(storage.Scoped, []string{"sample_items"}) {
		t.Fatalf("storage = %#v, %v", storage, err)
	}
	var ui struct{ Special map[string][]string }
	if err := json.Unmarshal(fields["ui"], &ui); err != nil || !reflect.DeepEqual(ui.Special, map[string][]string{"react": {"Detail"}}) {
		t.Fatalf("UI = %#v, %v", ui, err)
	}
	if len(plan.Notes) == 0 || !strings.Contains(strings.Join(plan.Notes, " "), "enhances") {
		t.Fatalf("missing derived-metadata notes: %#v", plan.Notes)
	}
	if notes := strings.Join(plan.Notes, " "); !strings.Contains(notes, "defaultGroup") || !strings.Contains(notes, "gorazana add") || !strings.Contains(notes, "--group") || !strings.Contains(notes, "module:move") {
		t.Fatalf("removed placement has no manual installation guidance: %#v", plan.Notes)
	}
}

func TestPlanManifestPreservesEnvironmentScalarLexemes(t *testing.T) {
	for _, literal := range []string{`false`, `0`, `-0`, `""`, `null`, `9007199254740993`, `1e400`, `1.2500`, `"\u0061<&"`} {
		t.Run(literal, func(t *testing.T) {
			raw := strings.Replace(historicalManifestFixture, `"default": false`, `"default": `+literal, 1)
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
			if err != nil || len(plan.Edits) != 1 {
				t.Fatalf("plan = %#v, %v", plan, err)
			}
			var got struct {
				Env []struct{ Default json.RawMessage }
			}
			if err := json.Unmarshal(plan.Edits[0].After, &got); err != nil || len(got.Env) != 1 || string(got.Env[0].Default) != literal {
				t.Fatalf("default = %#v, error = %v; want exact %s", got.Env, err, literal)
			}
		})
	}
}

func TestPlanManifestRangeOnlyStages(t *testing.T) {
	for _, test := range []struct{ name, raw, release, old, next string }{
		{"historical", historicalManifestFixture, "v0.7.0", `"^0.6.0"`, `"^0.7.0"`},
		{"current", currentManifestFixture, "v0.8.0", `"^0.7.0"`, `"^0.8.0"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(test.raw)}, ManifestOptions{Release: test.release, Package: "example.test/sample"})
			if err != nil || len(plan.Diagnostics) != 0 || len(plan.Edits) != 1 {
				t.Fatalf("range plan = %#v, %v", plan, err)
			}
			if got, want := string(plan.Edits[0].After), strings.Replace(test.raw, test.old, test.next, 1); got != want {
				t.Fatalf("range-only stage changed other bytes:\n%s", got)
			}
		})
	}
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(strings.Replace(currentManifestFixture, `"^0.7.0"`, `"^0.8.0"`, 1))}, manifestTestOptions())
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 0 {
		t.Fatalf("already converted retry = %#v, %v", plan, err)
	}
}

func TestPlanManifestRejectsHistoricalAmbiguity(t *testing.T) {
	for name, raw := range map[string]string{
		"duplicate":         strings.Replace(historicalManifestFixture, `"key": "sample"`, `"key": "sample", "key": "sample"`, 1),
		"escaped duplicate": strings.Replace(historicalManifestFixture, `"key": "sample"`, `"key": "sample", "\u006bey": "sample"`, 1),
		"nested duplicate":  strings.Replace(historicalManifestFixture, `"secret": true`, `"secret": true, "secret": true`, 1),
		"wrong case":        strings.Replace(historicalManifestFixture, `"key":`, `"Key":`, 1),
		"nested wrong case": strings.Replace(historicalManifestFixture, `"required": false`, `"Required": false`, 1),
		"unknown":           strings.Replace(historicalManifestFixture, `"schema": 1`, `"schema": 1, "future": true`, 1),
		"null collection":   strings.Replace(historicalManifestFixture, `"conflicts": []`, `"conflicts": null`, 1),
		"null object":       strings.Replace(historicalManifestFixture, `"retainable": false`, `"retainable": null`, 1),
		"trailing":          historicalManifestFixture + ` {}`,
		"trailing comma":    strings.Replace(historicalManifestFixture, `"retainable": false}`, `"retainable": false,}`, 1),
		"bad schema":        strings.Replace(historicalManifestFixture, `"schema": 1`, `"schema": 1.5`, 1),
		"array default":     strings.Replace(historicalManifestFixture, `"default": false`, `"default": []`, 1),
		"missing field":     strings.Replace(historicalManifestFixture, `"title": "Sample",`, ``, 1),
		"duplicate value":   strings.Replace(historicalManifestFixture, `"sample.reader"`, `"sample.reader", "sample.reader"`, 1),
		"package mismatch":  strings.Replace(historicalManifestFixture, `"example.test/sample"`, `"example.test/other"`, 1),
	} {
		t.Run(name, func(t *testing.T) {
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
			if err == nil || len(plan.Edits) != 0 {
				t.Fatalf("invalid input accepted: %#v, %v", plan, err)
			}
		})
	}
}

func TestPlanManifestUnknownSchemaIsLocatedManual(t *testing.T) {
	raw := strings.Replace(historicalManifestFixture, `"schema": 1`, `"schema": 3`, 1)
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
		t.Fatalf("unknown schema = %#v, %v", plan, err)
	}
	d := plan.Diagnostics[0]
	if d.RuleID != "v0.8.0-manifest-schema" || d.Line != 2 || d.Column != 13 || d.File != "module.json" || d.Guide == "" {
		t.Fatalf("unknown schema location = %#v", d)
	}
}

func TestPlanManifestRequiresIndependentPackageIdentity(t *testing.T) {
	without := strings.Replace(historicalManifestFixture, `  "package": "example.test/sample",`+"\n", "", 1)
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(without)}, manifestTestOptions())
	if err != nil || len(plan.Edits) != 1 {
		t.Fatalf("historical identity derivation = %#v, %v", plan, err)
	}
	m, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
	if err != nil || m.Package != "example.test/sample" {
		t.Fatalf("derived identity = %#v, %v", m, err)
	}
	for _, raw := range []string{currentManifestFixture, strings.Replace(currentManifestFixture, `"package": "example.test/sample",`, "", 1)} {
		opts := manifestTestOptions()
		opts.Package = "example.test/other"
		if plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, opts); err == nil || len(plan.Edits) != 0 {
			t.Fatalf("invalid identity accepted: %#v, %v", plan, err)
		}
	}
}

func TestSetCoreRangeValidatesResultingCurrentSchema(t *testing.T) {
	// Shared range parsing and the schema-2 wire grammar both limit whitespace
	// to space, tab, CR and LF.
	if _, err := SetCoreRange([]byte(currentManifestFixture), "example.test/sample", ">=0.8.0\v<0.9.0"); err == nil {
		t.Fatal("accepted a changed range that the strict schema-2 decoder rejects")
	}
}

func TestPlanManifestPreservesUnresolvedStaticDeclarations(t *testing.T) {
	for name, replacement := range map[string]string{
		"conflicts": `"conflicts": ["other"]`,
		"target":    `"conflicts": [], "kind":"target", "target":{"files":[{"source":"stubs/main.go","destination":"cmd/host/main.go","executable":true}]}`,
		"sync":      `"conflicts": [], "sync":{"entities":[{"key":"sample_items","idField":"id","revisionField":"revision","conflictPolicy":"manual"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			raw := strings.Replace(historicalManifestFixture, `"conflicts": []`, replacement, 1)
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, manifestTestOptions())
			if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 || plan.Diagnostics[0].RuleID != "v0.8.0-manifest-"+name {
				t.Fatalf("unresolved %s metadata = %#v, %v", name, plan, err)
			}
		})
	}
}

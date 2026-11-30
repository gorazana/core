package catalogue

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
)

const payrollManifest = `{
  "schema": 1,
  "key": "payroll",
  "area": "hr",
  "version": "1.0.0",
  "title": "Payroll",
  "summary": "Pay runs and payslips for members.",
  "defaultGroup": "hr",
  "starter": ">=1.0.0",
  "requires": {"modules": ["people"], "bindings": ["people.directory"]},
  "enhances": {"modules": ["reports"], "bindings": ["reports.registry"]},
  "conflicts": [],
  "provides": {"bindings": ["payroll.runs"], "corePorts": []},
  "runtimeRequires": ["settings.secrets"],
  "configRoot": "payroll",
  "env": [{"name": "PAYROLL_CURRENCY", "default": "", "required": false, "secret": false}],
  "settings": ["payroll.runs.default_cycle"],
  "permissions": ["payroll.runs.view"],
  "tables": {"landlord": [], "tenant": ["payroll_runs"]},
  "migrations": {"landlord": [], "tenant": ["20270101000000_create_payroll_tables"]},
  "seeders": {"required": ["PayrollPermissionSeeder"], "demo": []},
  "routes": {"web": ["/payroll"], "api": ["/api/payroll"], "admin": []},
  "launcher": ["payroll"],
  "icons": ["payroll"],
  "catalogue": "payroll",
  "registries": {"jobTypes": ["payroll.run.compute"], "auditTypes": ["payroll.run.*"], "features": ["payroll.runs"], "scheduledTasks": ["payroll.run.prepare"], "sequences": ["payroll.run"]},
  "licences": ["resources/data/LICENCE.txt"],
  "legacyNames": [],
  "vocabulary": "neutral",
  "data": {"retainable": true}
}`

func TestDecodeManifestPreservesMetadata(t *testing.T) {
	manifest, err := DecodeManifest(strings.NewReader(payrollManifest))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Key != "payroll" || manifest.Version != "1.0.0" || manifest.Starter != ">=1.0.0" {
		t.Fatalf("release metadata = %#v", manifest)
	}
	if len(manifest.RuntimeRequires) != 1 || manifest.RuntimeRequires[0] != "settings.secrets" {
		t.Fatalf("runtime binding requirements = %#v", manifest.RuntimeRequires)
	}
	if len(manifest.Registries.ScheduledTasks) != 1 || manifest.Registries.ScheduledTasks[0] != "payroll.run.prepare" || len(manifest.Registries.Sequences) != 1 || manifest.Registries.Sequences[0] != "payroll.run" {
		t.Fatalf("registry metadata = %#v", manifest.Registries)
	}
	if err := manifest.Validate(); err != nil {
		t.Fatalf("decoded manifest is invalid: %v", err)
	}
}

func TestDecodeManifestPreservesScalarEnvironmentDefaults(t *testing.T) {
	for _, literal := range []string{`false`, `0`, `""`, `null`, `9007199254740993`, `1.25`, `"USD"`} {
		t.Run(literal, func(t *testing.T) {
			input := strings.Replace(payrollManifest, `"default": ""`, `"default": `+literal, 1)
			manifest, err := DecodeManifest(strings.NewReader(input))
			if err != nil {
				t.Fatal(err)
			}
			if string(manifest.Env[0].Default) != literal {
				t.Fatalf("default = %s, want exact scalar %s", manifest.Env[0].Default, literal)
			}
			encoded, err := json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
			again, err := DecodeManifest(strings.NewReader(string(encoded)))
			if err != nil {
				t.Fatal(err)
			}
			if string(again.Env[0].Default) != literal {
				t.Fatalf("round-trip default = %s, want %s", again.Env[0].Default, literal)
			}
		})
	}
}

func TestDecodeManifestAllowsAbsentEnvironmentDefault(t *testing.T) {
	input := strings.Replace(payrollManifest, `"default": "", "required": false, "secret": false`, `"required": true, "secret": true`, 1)
	manifest, err := DecodeManifest(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Env[0].Default != nil || !manifest.Env[0].Required || !manifest.Env[0].Secret {
		t.Fatalf("external-only environment metadata = %#v", manifest.Env[0])
	}
	encoded, err := json.Marshal(manifest.Env[0])
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"default"`) {
		t.Fatalf("absent default was invented: %s", encoded)
	}
}

func TestDecodeManifestRejectsAmbiguousOrMalformedJSON(t *testing.T) {
	cases := map[string]string{
		"empty":              "",
		"null document":      "null",
		"array document":     "[]",
		"truncated":          strings.TrimSuffix(payrollManifest, "}"),
		"second document":    payrollManifest + " {}",
		"trailing garbage":   payrollManifest + " invalid",
		"unknown field":      strings.Replace(payrollManifest, `"schema": 1`, `"schema": 1, "future": true`, 1),
		"unknown nested":     strings.Replace(payrollManifest, `"retainable": true`, `"retainable": true, "future": true`, 1),
		"duplicate field":    strings.Replace(payrollManifest, `"key": "payroll"`, `"key": "other", "key": "payroll"`, 1),
		"duplicate nested":   strings.Replace(payrollManifest, `"retainable": true`, `"retainable": false, "retainable": true`, 1),
		"incorrect casing":   strings.Replace(payrollManifest, `"key": "payroll"`, `"Key": "payroll"`, 1),
		"null collection":    strings.Replace(payrollManifest, `"conflicts": []`, `"conflicts": null`, 1),
		"null object":        strings.Replace(payrollManifest, `"data": {"retainable": true}`, `"data": null`, 1),
		"null boolean":       strings.Replace(payrollManifest, `"retainable": true`, `"retainable": null`, 1),
		"wrong scalar type":  strings.Replace(payrollManifest, `"schema": 1`, `"schema": "1"`, 1),
		"fractional schema":  strings.Replace(payrollManifest, `"schema": 1`, `"schema": 1.1`, 1),
		"missing field":      strings.Replace(payrollManifest, `"title": "Payroll",`, "", 1),
		"missing nested":     strings.Replace(payrollManifest, `"required": false, `, "", 1),
		"object default":     strings.Replace(payrollManifest, `"default": ""`, `"default": {"value": "USD"}`, 1),
		"array default":      strings.Replace(payrollManifest, `"default": ""`, `"default": []`, 1),
		"unknown env field":  strings.Replace(payrollManifest, `"default": ""`, `"default": "", "derived": true`, 1),
		"non-string binding": strings.Replace(payrollManifest, `"settings.secrets"`, `false`, 1),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeManifest(strings.NewReader(input)); err == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}

func TestDecodeManifestRejectsInvalidMetadata(t *testing.T) {
	cases := []struct{ name, old, replacement string }{
		{"schema version", `"schema": 1`, `"schema": 2`},
		{"key format", `"key": "payroll"`, `"key": "pay-roll"`},
		{"reserved key", `"key": "payroll"`, `"key": "platform"`},
		{"group format", `"defaultGroup": "hr"`, `"defaultGroup": "HR"`},
		{"reserved group", `"defaultGroup": "hr"`, `"defaultGroup": "core"`},
		{"same key and group", `"defaultGroup": "hr"`, `"defaultGroup": "payroll"`},
		{"foreign config root", `"configRoot": "payroll"`, `"configRoot": "billing"`},
		{"missing area", `"area": "hr"`, `"area": ""`},
		{"blank title", `"title": "Payroll"`, `"title": "  "`},
		{"blank summary", `"summary": "Pay runs and payslips for members."`, `"summary": ""`},
		{"missing version", `"version": "1.0.0"`, `"version": ""`},
		{"invalid version", `"version": "1.0.0"`, `"version": "1.0"`},
		{"missing starter", `"starter": ">=1.0.0"`, `"starter": ""`},
		{"missing catalogue", `"catalogue": "payroll"`, `"catalogue": ""`},
		{"invalid module reference", `"modules": ["people"]`, `"modules": ["People"]`},
		{"reserved module reference", `"modules": ["people"]`, `"modules": ["core"]`},
		{"duplicate module reference", `"modules": ["people"]`, `"modules": ["people", "people"]`},
		{"empty binding", `"settings.secrets"`, `""`},
		{"duplicate binding", `"settings.secrets"`, `"settings.secrets", "settings.secrets"`},
		{"invalid env name", `"name": "PAYROLL_CURRENCY"`, `"name": "payroll.currency"`},
		{"invalid vocabulary", `"vocabulary": "neutral"`, `"vocabulary": "custom"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.Replace(payrollManifest, tc.old, tc.replacement, 1)
			if _, err := DecodeManifest(strings.NewReader(input)); err == nil {
				t.Fatal("invalid metadata accepted")
			}
		})
	}
}

func TestDecodeManifestAcceptsExistingNameExceptionsAndLegacyMetadata(t *testing.T) {
	input := strings.ReplaceAll(payrollManifest, "payroll", "api")
	input = strings.Replace(input, `"defaultGroup": "hr"`, `"defaultGroup": "platform"`, 1)
	input = strings.Replace(input, `"legacyNames": []`, `"legacyNames": ["public.pages", "NOTIFY_*"]`, 1)
	input = strings.Replace(input, `"vocabulary": "neutral"`, `"vocabulary": "industry:finance"`, 1)
	if _, err := DecodeManifest(strings.NewReader(input)); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeManifestGlueRequiresModuleTriggers(t *testing.T) {
	for _, tc := range []struct {
		name, fields string
		valid        bool
	}{
		{"ordinary module", "", true},
		{"glue", `"kind": "glue", "autoWith": ["people", "reports"],`, true},
		{"unknown kind", `"kind": "ordinary",`, false},
		{"missing triggers", `"kind": "glue",`, false},
		{"single trigger", `"kind": "glue", "autoWith": ["people"],`, false},
		{"duplicate trigger", `"kind": "glue", "autoWith": ["people", "people"],`, false},
		{"invalid trigger", `"kind": "glue", "autoWith": ["people", "core"],`, false},
		{"missing kind", `"autoWith": ["people", "reports"],`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := strings.Replace(payrollManifest, `"schema": 1,`, `"schema": 1,`+tc.fields, 1)
			_, err := DecodeManifest(strings.NewReader(input))
			if (err == nil) != tc.valid {
				t.Fatalf("valid = %t, error = %v", tc.valid, err)
			}
		})
	}
}

func TestDecodeManifestLicencesStayRelativeToModule(t *testing.T) {
	for _, path := range []string{"../LICENCE", "/LICENCE", "resources/../../LICENCE", "C:/LICENCE", `resources\LICENCE`, "https://example.test/LICENCE", ".", "resources//LICENCE"} {
		t.Run(path, func(t *testing.T) {
			literal, err := json.Marshal(path)
			if err != nil {
				t.Fatal(err)
			}
			input := strings.Replace(payrollManifest, `"resources/data/LICENCE.txt"`, string(literal), 1)
			if _, err := DecodeManifest(strings.NewReader(input)); err == nil {
				t.Fatal("non-local licence path accepted")
			}
		})
	}
}

func TestValidateManifestRejectsInvalidProgrammaticValues(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"foreign config root", func(m *Manifest) { m.ConfigRoot = "billing" }},
		{"invalid module key", func(m *Manifest) { m.Key = "core" }},
		{"invalid default JSON", func(m *Manifest) { m.Env[0].Default = json.RawMessage(`invalid`) }},
		{"nested default", func(m *Manifest) { m.Env[0].Default = json.RawMessage(`{"value": 1}`) }},
		{"nil collection", func(m *Manifest) { m.Conflicts = nil }},
		{"duplicate env name", func(m *Manifest) { m.Env = append(m.Env, m.Env[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifest, err := DecodeManifest(strings.NewReader(payrollManifest))
			if err != nil {
				t.Fatal(err)
			}
			tc.mutate(&manifest)
			if err := manifest.Validate(); err == nil {
				t.Fatal("invalid programmatic manifest accepted")
			}
		})
	}
}

func TestDecodeManifestPreservesReadErrors(t *testing.T) {
	want := errors.New("manifest read failed")
	_, err := DecodeManifest(failingReader{want})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want wrapped reader failure", err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

var _ io.Reader = failingReader{}

func TestManifestCoreRangeValidation(t *testing.T) {
	for _, c := range []struct {
		value string
		ok    bool
	}{{`"^0.6"`, true}, {`">=0.6.1 <0.7.0"`, true}, {`""`, false}, {`null`, false}, {`"^0.6 ||"`, false}, {`"latest"`, false}} {
		raw := strings.Replace(payrollManifest, `"schema":`, `"core":`+c.value+`,"schema":`, 1)
		_, err := DecodeManifest(strings.NewReader(raw))
		if (err == nil) != c.ok {
			t.Errorf("range %s: %v", c.value, err)
		}
	}
}

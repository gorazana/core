package catalogue

import (
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

const payrollManifest = `{
  "schema": 2,
  "key": "payroll",
  "package": "example.test/payroll",
  "version": "1.0.0",
  "core": ">=0.8.0",
  "title": "Payroll",
  "summary": "Pay runs and payslips for members.",
  "requires": [{"capability": "people.directory", "range": "^1"}, {"capability": "reports.registry", "range": "^1", "optional": true}],
  "provides": [{"capability": "payroll.runs", "version": "1.2"}],
  "conflicts": [],
  "storage": {"installation": [], "scoped": ["payroll_runs"]},
  "env": [{"name": "PAYROLL_CURRENCY", "default": "", "secret": false}],
  "licences": ["resources/data/LICENCE.txt"]
}`

func TestDecodeManifestPreservesMetadata(t *testing.T) {
	m, err := manifest.Decode(strings.NewReader(payrollManifest))
	if err != nil {
		t.Fatal(err)
	}
	if m.Key != "payroll" || m.Package != "example.test/payroll" || m.Version != "1.0.0" || m.Core != ">=0.8.0" {
		t.Fatalf("release metadata = %#v", m)
	}
	if !reflect.DeepEqual(m.Provides, []manifest.Capability{{Capability: "payroll.runs", Version: manifest.APIVersion{Major: 1, Minor: 2}}}) ||
		!reflect.DeepEqual(m.Requires, []manifest.Requirement{{Capability: "people.directory", Range: "^1"}, {Capability: "reports.registry", Range: "^1", Optional: true}}) ||
		!reflect.DeepEqual(m.Storage.Scoped, []string{"payroll_runs"}) {
		t.Fatalf("declaration = %#v", m)
	}
	if err := manifest.Validate(m); err != nil {
		t.Fatal(err)
	}
}

func TestDecodeManifestPreservesScalarEnvironmentDefaults(t *testing.T) {
	for _, literal := range []string{`false`, `0`, `""`, `null`, `9007199254740993`, `1.25`, `"USD"`} {
		t.Run(literal, func(t *testing.T) {
			input := strings.Replace(payrollManifest, `"default": ""`, `"default": `+literal, 1)
			decode := func(raw string) manifest.Manifest {
				t.Helper()
				m, err := manifest.Decode(strings.NewReader(raw))
				if err != nil || len(m.Env) != 1 || string(m.Env[0].Default) != literal {
					t.Fatalf("default %s was lost or changed: %+v, %v", literal, m.Env, err)
				}
				return m
			}
			encoded, err := json.Marshal(decode(input))
			if err != nil {
				t.Fatal(err)
			}
			decode(string(encoded))
		})
	}
}

func TestDecodeManifestAllowsAbsentEnvironmentDefault(t *testing.T) {
	input := strings.Replace(payrollManifest, `"default": "", "secret": false`, `"secret": true`, 1)
	m, err := manifest.Decode(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if m.Env[0].Default != nil || !m.Env[0].Secret {
		t.Fatalf("external-only environment metadata = %#v", m.Env[0])
	}
	encoded, err := json.Marshal(m.Env[0])
	if err != nil || strings.Contains(string(encoded), `"default"`) {
		t.Fatalf("absent default was invented: %s, %v", encoded, err)
	}
}

func TestManifestReadersRejectAmbiguousAndInvalidMetadata(t *testing.T) {
	for _, test := range []struct{ name, old, replacement string }{
		{"schema version", `"schema": 2`, `"schema": 1`},
		{"null object", `"storage": {"installation": [], "scoped": ["payroll_runs"]}`, `"storage": null`},
		{"unknown field", `"schema": 2`, `"schema": 2, "future": true`},
		{"unknown nested", `"optional": true`, `"optional": true, "future": true`},
		{"duplicate field", `"key": "payroll"`, `"key": "other", "key": "payroll"`},
		{"duplicate nested", `"optional": true`, `"optional": false, "optional": true`},
		{"incorrect casing", `"key": "payroll"`, `"Key": "payroll"`},
		{"null collection", `"conflicts": []`, `"conflicts": null`},
		{"null boolean", `"optional": true`, `"optional": null`},
		{"wrong scalar type", `"schema": 2`, `"schema": "2"`},
		{"fractional schema", `"schema": 2`, `"schema": 2.1`},
		{"missing field", `"title": "Payroll",`, ""},
		{"missing nested", `"range": "^1", `, ""},
		{"object default", `"default": ""`, `"default": {"value": "USD"}`},
		{"array default", `"default": ""`, `"default": []`},
		{"unknown env field", `"default": ""`, `"default": "", "derived": true`},
		{"non-string capability", `"people.directory"`, `false`},
		{"invalid key", `"key": "payroll"`, `"key": "pay-roll"`},
		{"reserved key", `"key": "payroll"`, `"key": "platform"`},
		{"blank title", `"title": "Payroll"`, `"title": "  "`},
		{"blank summary", `"summary": "Pay runs and payslips for members."`, `"summary": ""`},
		{"missing version", `"version": "1.0.0"`, `"version": ""`},
		{"invalid version", `"version": "1.0.0"`, `"version": "1.0"`},
		{"invalid capability", `"people.directory"`, `"People"`},
		{"duplicate requirement", `"reports.registry"`, `"people.directory"`},
		{"empty capability", `"payroll.runs"`, `""`},
		{"invalid env name", `"PAYROLL_CURRENCY"`, `"payroll.currency"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := strings.Replace(payrollManifest, test.old, test.replacement, 1)
			if input == payrollManifest {
				t.Fatal("invalid fixture mutation did not apply")
			}
			if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
				t.Fatal("invalid saved metadata accepted")
			}
			if _, err := DecodeDescriptions(strings.NewReader("[" + input + "]")); err == nil {
				t.Fatal("invalid live metadata accepted")
			}
		})
	}
	for _, input := range []string{"", "null", "[]", strings.TrimSuffix(payrollManifest, "}"), payrollManifest + " {}", payrollManifest + " invalid"} {
		if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
			t.Fatalf("malformed manifest accepted: %s", input)
		}
	}
}

func TestManifestReadersRejectRemovedPresentationAndAcquisitionFields(t *testing.T) {
	for _, field := range []string{"defaultGroup", "area", "configRoot", "legacyNames", "vocabulary", "starter", "catalogue", "autoWith", "enhances", "runtimeRequires", "facades"} {
		input := strings.Replace(payrollManifest, `"schema": 2`, `"schema": 2, "`+field+`": []`, 1)
		if _, err := manifest.Decode(strings.NewReader(input)); err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("obsolete %s accepted or misdiagnosed: %v", field, err)
		}
	}
}

func TestDecodeManifestLicencesStayRelativeToModule(t *testing.T) {
	for _, path := range []string{"../LICENCE", "/LICENCE", "resources/../../LICENCE", "C:/LICENCE", `resources\LICENCE`, "https://example.test/LICENCE", ".", "resources//LICENCE"} {
		t.Run(path, func(t *testing.T) {
			value, err := json.Marshal(path)
			if err != nil {
				t.Fatal(err)
			}
			input := strings.Replace(payrollManifest, `"resources/data/LICENCE.txt"`, string(value), 1)
			if _, err := manifest.Decode(strings.NewReader(input)); err == nil {
				t.Fatal("non-local licence path accepted")
			}
		})
	}
}

func TestValidateManifestRejectsInvalidProgrammaticValues(t *testing.T) {
	for _, mutate := range []func(*manifest.Manifest){
		func(m *manifest.Manifest) { m.Key = "core" },
		func(m *manifest.Manifest) { m.Env[0].Default = json.RawMessage(`invalid`) },
		func(m *manifest.Manifest) { m.Env[0].Default = json.RawMessage(`{"value": 1}`) },
		func(m *manifest.Manifest) { m.Env = append(m.Env, m.Env[0]) },
		func(m *manifest.Manifest) { m.Provides = append(m.Provides, m.Provides[0]) },
	} {
		m, err := manifest.Decode(strings.NewReader(payrollManifest))
		if err != nil {
			t.Fatal(err)
		}
		mutate(&m)
		if err := manifest.Validate(m); err == nil {
			t.Fatal("invalid programmatic manifest accepted")
		}
	}
}

func TestDecodeManifestPreservesReadErrors(t *testing.T) {
	want := errors.New("manifest read failed")
	_, err := manifest.Decode(failingReader{want})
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
		raw := strings.Replace(payrollManifest, `"core": ">=0.8.0"`, `"core":`+c.value, 1)
		_, err := manifest.Decode(strings.NewReader(raw))
		if (err == nil) != c.ok {
			t.Errorf("range %s: %v", c.value, err)
		}
	}
}

package upgradepkg

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strconv"
	"strings"
	"testing"

	currentmanifest "github.com/gorazana/core/module/manifest"
)

// These historical documents are authored independently of the planner and
// generators. Package versions deliberately differ from interface versions.
const acceptanceHistoricalManifest = `{
  "schema": 1,
  "key": "billing",
  "area": "finance",
  "version": "19.6.0",
  "title": "billing.title",
  "summary": "billing.summary",
  "defaultGroup": "finance",
  "core": "^0.6.0",
  "starter": ">=1.0.0",
  "requires": {"modules": ["directory"], "bindings": ["core.clock"]},
  "enhances": {"modules": ["reports"], "bindings": ["reports.index"]},
  "conflicts": [],
  "provides": {"bindings": ["billing.invoices"], "corePorts": ["core.legacy"]},
  "runtimeRequires": ["settings.legacy"],
  "configRoot": "billing",
  "env": [{"name": "BILLING_MODE", "default": "", "required": false, "secret": true}],
  "settings": ["billing.default_cycle"],
  "permissions": ["billing.invoices.view"],
  "tables": {"landlord": ["billing_installations"], "tenant": ["billing_invoices"]},
  "migrations": {"landlord": [], "tenant": ["20261203000000_create_billing_invoices"]},
  "seeders": {"required": ["BillingPermissionSeeder"], "demo": []},
  "routes": {"web": ["/billing"], "api": ["/api/billing"], "admin": []},
  "launcher": ["billing"],
  "icons": ["billing"],
  "catalogue": "billing",
  "registries": {"jobTypes": ["billing.invoice.compute"], "auditTypes": ["billing.invoice.*"], "features": ["billing.invoices"], "scheduledTasks": ["billing.invoice.prepare"], "sequences": ["billing.invoice"]},
  "licences": ["resources/LICENSE.txt"],
  "legacyNames": [],
  "vocabulary": "neutral",
  "data": {"retainable": true}
}`

const acceptanceCurrentManifest = `{
  "schema": 2,
  "key": "billing",
  "package": "example.test/billing",
  "version": "19.6.0",
  "core": "^0.7.0",
  "title": "billing.title",
  "summary": "billing.summary",
  "provides": [{"capability": "billing.invoices", "version": "3.7"}],
  "requires": [{"capability": "directory.people", "range": ">=5.6 <6", "optional": true}],
  "storage": {"scoped": ["billing_invoices"], "installation": ["billing_installations"]},
  "env": [{"name": "BILLING_MODE", "default": "", "secret": true}],
  "ui": {"pages": true, "special": {"react": ["react.invoice"]}},
  "sync": {"events": ["billing.invoice.*"]},
  "licences": ["resources/LICENSE.txt"]
}`

const acceptanceCapabilityTable = `{
  "schema": 1,
  "release": "v0.8.0",
  "capabilities": [
    {"name": "core.clock", "version": "7.4", "previous_names": ["core.time"]},
    {"name": "core.workflow", "removed": true, "guide": "docs/guide/upgrade-v0.8.0.md#workflow"}
  ]
}`

const acceptanceInstalledProvider = `{
  "schema": 2,
  "key": "directory",
  "package": "example.test/directory",
  "version": "31.9.0",
  "core": "^0.8.0",
  "title": "directory.title",
  "summary": "directory.summary",
  "provides": [{"capability": "directory.people", "version": "5.6"}]
}`

func TestManifestAcceptanceHistoricalOwnAndReservedCapabilities(t *testing.T) {
	for _, binding := range []string{"core.clock", "core.time"} {
		t.Run(binding, func(t *testing.T) {
			input := acceptanceReplace(t, acceptanceHistoricalManifest, `"core.clock"`, strconv.Quote(binding))
			source := Source{File: "billing/module.json", Data: []byte(input)}
			plan, err := acceptancePlan(t, source, acceptanceOptions())
			after := acceptanceOneEdit(t, source, plan, err)
			got := acceptanceDecodeCurrent(t, after)
			if got.Schema != 2 || got.Key != "billing" || got.Package != "example.test/billing" || got.Version != "19.6.0" || got.Core != "^0.8.0" {
				t.Fatalf("converted identity/release = %#v", got)
			}
			wantProvides := []currentmanifest.Capability{{Capability: "billing.invoices", Version: currentmanifest.APIVersion{Major: 1}}}
			wantRequires := []currentmanifest.Requirement{{Capability: "core.clock", Range: "^7"}}
			if !reflect.DeepEqual(got.Provides, wantProvides) || !reflect.DeepEqual(got.Requires, wantRequires) {
				t.Fatalf("capabilities = provides %#v, requires %#v; want %#v, %#v", got.Provides, got.Requires, wantProvides, wantRequires)
			}
			fields := acceptanceObject(t, after)
			for _, dropped := range []string{"enhances", "runtimeRequires", "configRoot", "starter"} {
				if _, present := fields[dropped]; present {
					t.Errorf("schema-2 output retained obsolete field %q", dropped)
				}
			}
			for _, field := range []string{"requires.modules", "enhances", "runtimeRequires", "corePorts"} {
				if !strings.Contains(strings.Join(plan.Notes, "\n"), field) {
					t.Errorf("dropped %s has no informational note: %q", field, plan.Notes)
				}
			}
		})
	}
}

func TestManifestAcceptanceInstalledProviderVersionAuthority(t *testing.T) {
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"core.clock"`, `"directory.people"`)
	source := Source{File: "billing/module.json", Data: []byte(input)}
	opts := acceptanceOptions()
	opts.Providers = []ManifestProvider{{Package: "example.test/directory", Source: Source{File: "cache/directory/module.json", Data: []byte(acceptanceInstalledProvider)}}}
	plan, err := acceptancePlan(t, source, opts)
	got := acceptanceDecodeCurrent(t, acceptanceOneEdit(t, source, plan, err))
	want := []currentmanifest.Requirement{{Capability: "directory.people", Range: "^5"}}
	if !reflect.DeepEqual(got.Requires, want) {
		t.Fatalf("requires = %#v; want interface version 5.6 converted to %#v, independently of package 31.9.0", got.Requires, want)
	}
}

func TestManifestAcceptanceCanonicalRequirements(t *testing.T) {
	for _, tc := range []struct {
		name, bindings, provides, capability, versionRange string
	}{
		{"current-and-previous", `["core.clock", "core.time"]`, `["billing.invoices"]`, "core.clock", "^7"},
		{"reserved-provide-and-require", `["core.clock"]`, `["billing.invoices", "core.clock"]`, "core.clock", "^7"},
		{"own-provide-and-require", `["billing.invoices"]`, `["billing.invoices"]`, "billing.invoices", "^1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := acceptanceReplace(t, acceptanceHistoricalManifest, `"bindings": ["core.clock"]`, `"bindings": `+tc.bindings)
			input = acceptanceReplace(t, input, `"provides": {"bindings": ["billing.invoices"]`, `"provides": {"bindings": `+tc.provides)
			source := Source{File: "billing/module.json", Data: []byte(input)}
			opts := acceptanceOptions()
			if tc.name == "own-provide-and-require" {
				opts.CoreTable = Source{}
			}
			plan, err := acceptancePlan(t, source, opts)
			got := acceptanceDecodeCurrent(t, acceptanceOneEdit(t, source, plan, err))
			wantRequires := []currentmanifest.Requirement{{Capability: tc.capability, Range: tc.versionRange}}
			wantProvides := []currentmanifest.Capability{{Capability: "billing.invoices", Version: currentmanifest.APIVersion{Major: 1}}}
			if !reflect.DeepEqual(got.Requires, wantRequires) || !reflect.DeepEqual(got.Provides, wantProvides) {
				t.Fatalf("canonical capabilities = provides %#v, requires %#v; want %#v, %#v", got.Provides, got.Requires, wantProvides, wantRequires)
			}
		})
	}
}

func TestManifestAcceptanceConflictingCanonicalRequirementIsLocatedManual(t *testing.T) {
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"bindings": ["core.clock"]`, "\"bindings\": [\n      \"core.directory\",\n      \"directory.people\"\n    ]")
	source := Source{File: "billing/module.json", Data: []byte(input)}
	opts := acceptanceOptions()
	opts.CoreTable.Data = []byte(`{
  "schema": 1,
  "release": "v0.8.0",
  "capabilities": [{"name": "directory.people", "version": "7.4", "previous_names": ["core.directory"]}]
}`)
	opts.Providers = []ManifestProvider{{Package: "example.test/directory", Source: Source{File: "cache/directory/module.json", Data: []byte(acceptanceInstalledProvider)}}}
	plan, err := acceptancePlan(t, source, opts)
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
		t.Fatalf("conflicting canonical capability plan = %#v, error = %v; want one manual diagnostic and zero edits", plan, err)
	}
	acceptanceDiagnostic(t, source, plan.Diagnostics[0], `"directory.people"`, "v0.8.0-manifest-conflicting-capability", "docs/guide/upgrade-v0.8.0.md#capabilities")
	for _, detail := range []string{"directory.people", "^7", "^5"} {
		if !strings.Contains(plan.Diagnostics[0].Message, detail) {
			t.Errorf("conflict diagnostic omits %q: %s", detail, plan.Diagnostics[0].Message)
		}
	}
}

func TestManifestAcceptanceManualCapabilityStopsWholeEdit(t *testing.T) {
	for _, tc := range []struct {
		name, binding, rule, guide string
	}{
		{"removed", "core.workflow", "v0.8.0-manifest-removed-capability", "docs/guide/upgrade-v0.8.0.md#workflow"},
		{"unknown-reserved", "core.undocumented", "v0.8.0-manifest-unresolved-capability", "docs/guide/upgrade-v0.8.0.md#capabilities"},
		{"unknown-provider", "directory.people", "v0.8.0-manifest-unresolved-capability", "docs/guide/upgrade-v0.8.0.md#capabilities"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := acceptanceReplace(t, acceptanceHistoricalManifest, `"bindings": ["core.clock"]`, "\"bindings\": [\n      \"core.clock\",\n      "+strconv.Quote(tc.binding)+"\n    ]")
			source := Source{File: "billing/module.json", Data: []byte(input)}
			plan, err := acceptancePlan(t, source, acceptanceOptions())
			if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
				t.Fatalf("manual plan = %#v, error = %v; want one diagnostic and no partial edit", plan, err)
			}
			acceptanceDiagnostic(t, source, plan.Diagnostics[0], strconv.Quote(tc.binding), tc.rule, tc.guide)
			if !strings.Contains(plan.Diagnostics[0].Message, tc.binding) {
				t.Errorf("manual diagnostic does not identify %q: %q", tc.binding, plan.Diagnostics[0].Message)
			}
		})
	}
}

func TestManifestAcceptanceUnsupportedSchemaIsLocatedManual(t *testing.T) {
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"schema": 1`, `"schema": 3`)
	source := Source{File: "billing/module.json", Data: []byte(input)}
	plan, err := acceptancePlan(t, source, acceptanceOptions())
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
		t.Fatalf("unsupported schema plan = %#v, error = %v; want manual diagnostic without edits", plan, err)
	}
	// The schema diagnostic identifies the unsupported value, not its key.
	acceptanceDiagnostic(t, source, plan.Diagnostics[0], "3,\n", "v0.8.0-manifest-schema", "docs/guide/upgrade-v0.8.0.md#manifest")
}

func TestManifestAcceptanceMissingAuthorityOnlyBlocksDependentConversion(t *testing.T) {
	opts := acceptanceOptions()
	opts.CoreTable = Source{}
	source := Source{File: "billing/module.json", Data: []byte(acceptanceHistoricalManifest)}
	plan, err := acceptancePlan(t, source, opts)
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
		t.Fatalf("missing Core authority plan = %#v, error = %v; want a manual blocker", plan, err)
	}
	acceptanceDiagnostic(t, source, plan.Diagnostics[0], `"core.clock"`, "v0.8.0-manifest-unresolved-capability", "docs/guide/upgrade-v0.8.0.md#capabilities")

	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"bindings": ["core.clock"]`, `"bindings": []`)
	source.Data = []byte(input)
	plan, err = acceptancePlan(t, source, opts)
	got := acceptanceDecodeCurrent(t, acceptanceOneEdit(t, source, plan, err))
	if len(got.Requires) != 0 || !reflect.DeepEqual(got.Provides, []currentmanifest.Capability{{Capability: "billing.invoices", Version: currentmanifest.APIVersion{Major: 1}}}) {
		t.Fatalf("own capability conversion without external authority = %#v", got)
	}
}

func TestManifestAcceptanceRangeOnlyRetainsHistoricalAndCurrentMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, input, release, core string
	}{
		{"historical-before-cutover", acceptanceHistoricalManifest, "v0.7.0", "^0.7.0"},
		{"already-current", acceptanceCurrentManifest, "v0.8.0", "^0.8.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := Source{File: "billing/module.json", Data: []byte(tc.input)}
			opts := acceptanceOptions()
			opts.Release = tc.release
			// These sources are irrelevant to a range-only edit and must not be read.
			opts.CoreTable.Data = []byte(`not a table`)
			opts.Providers = []ManifestProvider{{Package: "unneeded.invalid/provider", Source: Source{File: "unused/module.json", Data: []byte(`not a manifest`)}}}
			plan, err := acceptancePlan(t, source, opts)
			after := acceptanceOneEdit(t, source, plan, err)
			beforeFields, afterFields := acceptanceObject(t, source.Data), acceptanceObject(t, after)
			if string(afterFields["core"]) != strconv.Quote(tc.core) {
				t.Fatalf("core = %s; want %q", afterFields["core"], tc.core)
			}
			delete(beforeFields, "core")
			delete(afterFields, "core")
			if !reflect.DeepEqual(acceptanceCanonical(t, beforeFields), acceptanceCanonical(t, afterFields)) {
				t.Fatalf("range-only edit changed other metadata\nbefore: %s\nafter: %s", acceptanceCanonical(t, beforeFields), acceptanceCanonical(t, afterFields))
			}
			if tc.name == "already-current" {
				got := acceptanceDecodeCurrent(t, after)
				if len(got.Provides) != 1 || got.Provides[0].Version != (currentmanifest.APIVersion{Major: 3, Minor: 7}) || len(got.Requires) != 1 || got.Requires[0].Range != ">=5.6 <6" || !got.Requires[0].Optional {
					t.Fatalf("schema-2 capability declarations changed: %#v", got)
				}
			}
			retry, err := acceptancePlan(t, Source{File: source.File, Data: after}, opts)
			if err != nil || len(retry.Edits) != 0 || len(retry.Diagnostics) != 0 {
				t.Fatalf("range-only retry is not idempotent: %#v, %v", retry, err)
			}
		})
	}
}

func TestManifestAcceptancePreservesExactScalarDefaults(t *testing.T) {
	for _, schema := range []string{"historical", "current"} {
		for _, tc := range []struct{ name, value string }{
			{"absent", ""}, {"null", "null"}, {"false", "false"}, {"zero", "0"},
			{"empty-string", `""`}, {"large-integer", "9007199254740993"}, {"decimal", "1.234567890123456789"},
		} {
			t.Run(schema+"/"+tc.name, func(t *testing.T) {
				input := acceptanceHistoricalManifest
				if schema == "current" {
					input = acceptanceCurrentManifest
				}
				if tc.name == "absent" {
					input = acceptanceReplace(t, input, `"default": "", `, "")
				} else {
					input = acceptanceReplace(t, input, `"default": ""`, `"default": `+tc.value)
				}
				source := Source{File: "billing/module.json", Data: []byte(input)}
				plan, err := acceptancePlan(t, source, acceptanceOptions())
				after := acceptanceOneEdit(t, source, plan, err)
				acceptanceDecodeCurrent(t, after)
				var variables []map[string]json.RawMessage
				if err := json.Unmarshal(acceptanceObject(t, after)["env"], &variables); err != nil || len(variables) != 1 {
					t.Fatalf("environment = %#v, error = %v", variables, err)
				}
				got, present := variables[0]["default"]
				if present != (tc.name != "absent") || string(got) != tc.value {
					t.Errorf("default = %s, present = %v; want exact %q, present = %v", got, present, tc.value, tc.name != "absent")
				}
				if string(variables[0]["secret"]) != "true" {
					t.Errorf("environment secret flag was lost: %s", variables[0]["secret"])
				}
			})
		}
	}
}

func TestManifestAcceptanceRejectsAmbiguousOrMalformedDocuments(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement string }{
		{"duplicate-root", `"schema": 1`, `"schema": 1, "schema": 1`},
		{"escaped-duplicate-root", `"schema": 1`, `"schema": 1, "\u0073chema": 1`},
		{"duplicate-nested", `"default": ""`, `"default": "", "default": false`},
		{"escaped-duplicate-nested", `"default": ""`, `"default": "", "\u0064efault": false`},
		{"wrong-case-root", `"schema": 1`, `"Schema": 1`},
		{"wrong-case-nested", `"secret": true`, `"Secret": true`},
		{"unknown-nested", `"secret": true`, `"secret": true, "future": true`},
		{"noninteger-schema", `"schema": 1`, `"schema": 1.5`},
		{"string-schema", `"schema": 1`, `"schema": "1"`},
		{"null-required-object", `"data": {"retainable": true}`, `"data": null`},
		{"trailing-comma", `"data": {"retainable": true}`, `"data": {"retainable": true},`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := acceptanceReplace(t, acceptanceHistoricalManifest, tc.old, tc.replacement)
			acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(input)}, acceptanceOptions())
		})
	}
	for _, suffix := range []string{` {}`, ` null`} {
		t.Run("trailing-document"+suffix, func(t *testing.T) {
			acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(acceptanceHistoricalManifest + suffix)}, acceptanceOptions())
		})
	}
}

func TestManifestAcceptanceLegalEscapedFieldNames(t *testing.T) {
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"schema": 1`, `"\u0073chema": 1`)
	input = acceptanceReplace(t, input, `"default": ""`, `"\u0064efault": false`)
	source := Source{File: "billing/module.json", Data: []byte(input)}
	plan, err := acceptancePlan(t, source, acceptanceOptions())
	got := acceptanceDecodeCurrent(t, acceptanceOneEdit(t, source, plan, err))
	if len(got.Env) != 1 || string(got.Env[0].Default) != "false" {
		t.Fatalf("legal escaped field lost its default: %#v", got.Env)
	}
}

func TestManifestAcceptanceRangeOnlyStillValidatesCurrentDocument(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement string }{
		{"escaped-nested-duplicate", `"default": ""`, `"default": "", "\u0064efault": false`},
		{"incorrectly-cased-capability", `"capability": "billing.invoices"`, `"Capability": "billing.invoices"`},
		{"unknown-nested-field", `"optional": true`, `"optional": true, "future": false`},
		{"historical-provides-shape", `"provides": [{"capability": "billing.invoices", "version": "3.7"}]`, `"provides": {"bindings": ["billing.invoices"], "corePorts": []}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := acceptanceReplace(t, acceptanceCurrentManifest, tc.old, tc.replacement)
			acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(input)}, acceptanceOptions())
		})
	}
}

func TestManifestAcceptanceProviderRequiresStrictIdentityAndSchema(t *testing.T) {
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"core.clock"`, `"directory.people"`)
	for _, tc := range []struct{ name, old, replacement string }{
		{"identity-mismatch", `"package": "example.test/directory"`, `"package": "example.test/other"`},
		{"historical-provider-schema", `"schema": 2`, `"schema": 1`},
		{"unsupported-provider-schema", `"schema": 2`, `"schema": 3`},
		{"unversioned-provider", `"version": "5.6"`, `"version": ""`},
		{"duplicate-provider-capability-field", `"version": "5.6"`, `"version": "5.6", "\u0076ersion": "9.1"`},
		{"wrong-case-provider-field", `"provides":`, `"Provides":`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := acceptanceOptions()
			opts.Providers = []ManifestProvider{{Package: "example.test/directory", Source: Source{File: "cache/directory/module.json", Data: []byte(acceptanceReplace(t, acceptanceInstalledProvider, tc.old, tc.replacement))}}}
			acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(input)}, opts)
		})
	}
	t.Run("valid-provider-does-not-declare-required-capability", func(t *testing.T) {
		opts := acceptanceOptions()
		opts.Providers = []ManifestProvider{{Package: "example.test/directory", Source: Source{File: "cache/directory/module.json", Data: []byte(acceptanceReplace(t, acceptanceInstalledProvider, `"directory.people"`, `"directory.locations"`))}}}
		source := Source{File: "billing/module.json", Data: []byte(input)}
		plan, err := acceptancePlan(t, source, opts)
		if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
			t.Fatalf("unknown provider version plan = %#v, error = %v", plan, err)
		}
		acceptanceDiagnostic(t, source, plan.Diagnostics[0], `"directory.people"`, "v0.8.0-manifest-unresolved-capability", "docs/guide/upgrade-v0.8.0.md#capabilities")
	})
}

func TestManifestAcceptanceCapabilityTableIsStrictAndReleaseBound(t *testing.T) {
	for _, tc := range []struct{ name, old, replacement string }{
		{"wrong-release", `"release": "v0.8.0"`, `"release": "v0.7.0"`},
		{"wrong-schema", `"schema": 1`, `"schema": 2`},
		{"duplicate-version", `"version": "7.4"`, `"version": "7.4", "version": "1.0"`},
		{"escaped-duplicate-version", `"version": "7.4"`, `"version": "7.4", "\u0076ersion": "1.0"`},
		{"wrong-case-name", `"name": "core.clock"`, `"Name": "core.clock"`},
		{"unknown-entry-field", `"version": "7.4"`, `"version": "7.4", "future": true`},
		{"missing-interface-version", `"version": "7.4", `, ""},
		{"trailing-comma", `"previous_names": ["core.time"]`, `"previous_names": ["core.time"],`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := acceptanceOptions()
			opts.CoreTable.Data = []byte(acceptanceReplace(t, acceptanceCapabilityTable, tc.old, tc.replacement))
			acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(acceptanceHistoricalManifest)}, opts)
		})
	}
	t.Run("trailing-document", func(t *testing.T) {
		opts := acceptanceOptions()
		opts.CoreTable.Data = []byte(acceptanceCapabilityTable + ` {}`)
		acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(acceptanceHistoricalManifest)}, opts)
	})
}

func TestManifestAcceptanceChecksTargetPackageIdentity(t *testing.T) {
	for _, input := range []string{
		acceptanceReplace(t, acceptanceHistoricalManifest, `"schema": 1`, `"schema": 1, "package": "example.test/other"`),
		acceptanceReplace(t, acceptanceCurrentManifest, `"package": "example.test/billing"`, `"package": "example.test/other"`),
	} {
		acceptanceReject(t, Source{File: "billing/module.json", Data: []byte(input)}, acceptanceOptions())
	}
	input := acceptanceReplace(t, acceptanceHistoricalManifest, `"schema": 1`, `"schema": 1, "package": "example.test/billing"`)
	source := Source{File: "billing/module.json", Data: []byte(input)}
	plan, err := acceptancePlan(t, source, acceptanceOptions())
	got := acceptanceDecodeCurrent(t, acceptanceOneEdit(t, source, plan, err))
	if got.Package != "example.test/billing" {
		t.Fatalf("matching historical identity was not retained: %q", got.Package)
	}
}

func acceptanceOptions() ManifestOptions {
	return ManifestOptions{Release: "v0.8.0", Package: "example.test/billing", CoreTable: Source{File: "core-capabilities.json", Data: []byte(acceptanceCapabilityTable)}}
}

// Every positive and negative case checks the pure planner's input contract.
func acceptancePlan(t *testing.T, source Source, opts ManifestOptions) (ManifestPlan, error) {
	t.Helper()
	beforeSource := Source{File: source.File, Data: bytes.Clone(source.Data)}
	beforeOptions := opts
	beforeOptions.CoreTable.Data = bytes.Clone(opts.CoreTable.Data)
	if opts.Providers != nil {
		beforeOptions.Providers = make([]ManifestProvider, len(opts.Providers))
		for i, provider := range opts.Providers {
			beforeOptions.Providers[i] = provider
			beforeOptions.Providers[i].Source.Data = bytes.Clone(provider.Source.Data)
		}
	}
	plan, err := PlanManifest(source, opts)
	if !reflect.DeepEqual(source, beforeSource) || !reflect.DeepEqual(opts, beforeOptions) {
		t.Error("PlanManifest mutated the input document, capability table, or provider metadata")
	}
	return plan, err
}

func acceptanceOneEdit(t *testing.T, source Source, plan ManifestPlan, err error) []byte {
	t.Helper()
	if err != nil || len(plan.Diagnostics) != 0 || len(plan.Edits) != 1 {
		t.Fatalf("plan = %#v, error = %v; want exactly one edit without diagnostics", plan, err)
	}
	edit := plan.Edits[0]
	if edit.File != source.File || !bytes.Equal(edit.Before, source.Data) || bytes.Equal(edit.After, source.Data) {
		t.Fatalf("edit does not preserve the original file and bytes: %#v", edit)
	}
	return edit.After
}

func acceptanceReject(t *testing.T, source Source, opts ManifestOptions) {
	t.Helper()
	plan, err := acceptancePlan(t, source, opts)
	if err == nil || len(plan.Edits) != 0 {
		t.Fatalf("invalid input plan = %#v, error = %v; want an error and zero edits", plan, err)
	}
}

func acceptanceDecodeCurrent(t *testing.T, data []byte) currentmanifest.Manifest {
	t.Helper()
	m, err := currentmanifest.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("planner output is not a strict current manifest: %v\n%s", err, data)
	}
	return m
}

func acceptanceObject(t *testing.T, data []byte) map[string]json.RawMessage {
	t.Helper()
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	return fields
}

// UseNumber avoids making unequal high-precision metadata look equal through
// float64 rounding when comparing the untouched part of range-only edits.
func acceptanceCanonical(t *testing.T, fields map[string]json.RawMessage) []byte {
	t.Helper()
	encoded, err := json.Marshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	encoded, err = json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func acceptanceDiagnostic(t *testing.T, source Source, got Diagnostic, token, rule, guide string) {
	t.Helper()
	input := string(source.Data)
	if strings.Count(input, token) != 1 {
		t.Fatalf("diagnostic fixture has an ambiguous token %s", token)
	}
	offset := strings.Index(input, token)
	line := strings.Count(input[:offset], "\n") + 1
	column := offset - strings.LastIndex(input[:offset], "\n")
	if got.Release != "v0.8.0" || got.RuleID != rule || got.File != source.File || got.Line != line || got.Column != column || got.Guide != guide || got.Message == "" {
		t.Fatalf("diagnostic = %#v; want v0.8.0 / %s / %s:%d:%d / %s with actionable message", got, rule, source.File, line, column, guide)
	}
}

func acceptanceReplace(t *testing.T, input, old, replacement string) string {
	t.Helper()
	if strings.Count(input, old) != 1 {
		t.Fatalf("fixture replacement %q must match exactly once", old)
	}
	return strings.Replace(input, old, replacement, 1)
}

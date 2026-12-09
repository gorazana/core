package upgradepkg

import (
	"bytes"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestPlanManifestUnresolvedCapabilityHasNoEdits(t *testing.T) {
	raw := strings.Replace(historicalManifestFixture, "security.current_identity", "goravel.orm", 1)
	plan, err := PlanManifest(Source{File: "nested/module.json", Data: []byte(raw)}, manifestTestOptions())
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 {
		t.Fatalf("unresolved = %#v, %v", plan, err)
	}
	d := plan.Diagnostics[0]
	before := raw[:strings.Index(raw, `"goravel.orm"`)]
	column := len(before) - strings.LastIndex(before, "\n")
	if d.RuleID != "v0.8.0-manifest-unresolved-capability" || d.File != "nested/module.json" || d.Line != strings.Count(before, "\n")+1 || d.Column != column || !strings.Contains(d.Message, "goravel.orm") {
		t.Fatalf("diagnostic = %#v", d)
	}
}

func TestPlanManifestCapabilityAuthority(t *testing.T) {
	provider := Source{File: "cache/directory/module.json", Data: []byte(`{"schema":2,"key":"directory","package":"example.test/directory","version":"31.9.0","core":"^0.8","title":"Directory","summary":"Provider","provides":[{"capability":"directory.people","version":"5.6"}]}`)}
	for _, test := range []struct {
		name, binding, table, capability, version string
		removed                                   bool
	}{
		{"renamed reserved", "security.old_identity", `{"name":"security.current_identity","version":"7.4","previous_names":["security.old_identity"]}`, "security.current_identity", "^7", false},
		{"provider", "directory.people", `{"name":"directory.people","removed":true,"guide":"docs/guide/upgrade-v0.8.0.md#directory"}`, "directory.people", "^5", false},
		{"removed reserved", "security.old_identity", `{"name":"security.old_identity","removed":true,"guide":"docs/guide/upgrade-v0.8.0.md#identity"}`, "", "", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			opts := manifestTestOptions()
			opts.CoreTable.Data = []byte(`{"schema":1,"release":"v0.8.0","capabilities":[` + test.table + `]}`)
			opts.Providers = []ManifestProvider{{Package: "example.test/directory", Source: provider}}
			raw := strings.Replace(historicalManifestFixture, "security.current_identity", test.binding, 1)
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(raw)}, opts)
			if err != nil {
				t.Fatal(err)
			}
			if test.removed {
				if len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 || plan.Diagnostics[0].RuleID != "v0.8.0-manifest-removed-capability" || plan.Diagnostics[0].Guide != "docs/guide/upgrade-v0.8.0.md#identity" {
					t.Fatalf("removed = %#v", plan)
				}
				return
			}
			if len(plan.Edits) != 1 || len(plan.Diagnostics) != 0 {
				t.Fatalf("plan = %#v", plan)
			}
			m, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
			if err != nil || len(m.Requires) != 1 || m.Requires[0].Capability != test.capability || m.Requires[0].Range != test.version {
				t.Fatalf("resolved = %#v, %v", m.Requires, err)
			}
		})
	}
}

func TestPlanManifestTypedProviderVersions(t *testing.T) {
	maximum := strconv.Itoa(int(^uint(0) >> 1))
	for _, test := range []struct{ name, version, want string }{
		{"zero major", `"0.19"`, "^0"},
		{"multiple digits", `"17.42"`, "^17"},
		{"largest components", strconv.Quote(maximum + "." + maximum), "^" + maximum},
		{"overflow major", strconv.Quote(maximum + "0.1"), ""},
		{"overflow minor", strconv.Quote("1." + maximum + "0"), ""},
		{"object is not wire version", `{"Major":17,"Minor":42}`, ""},
		{"number is not wire version", `17.42`, ""},
		{"null is not wire version", `null`, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := Source{File: "module.json", Data: []byte(strings.Replace(historicalManifestFixture, "security.current_identity", "directory.people", 1))}
			provider := Source{File: "cache/directory/module.json", Data: []byte(`{"schema":2,"key":"directory","package":"example.test/directory","version":"31.9.0","core":"^0.8","title":"Directory","summary":"Provider","provides":[{"capability":"directory.people","version":` + test.version + `}]}`)}
			beforeSource, beforeProvider := bytes.Clone(source.Data), bytes.Clone(provider.Data)
			opts := ManifestOptions{Release: "v0.8.0", Package: "example.test/sample", Providers: []ManifestProvider{{Package: "example.test/directory", Source: provider}}}
			plan, err := PlanManifest(source, opts)
			if !bytes.Equal(source.Data, beforeSource) || !bytes.Equal(provider.Data, beforeProvider) {
				t.Fatal("planning changed source or provider bytes")
			}
			if test.want == "" {
				if err == nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 0 {
					t.Fatalf("invalid provider version accepted: %#v, %v", plan, err)
				}
				return
			}
			if err != nil || len(plan.Edits) != 1 || len(plan.Diagnostics) != 0 {
				t.Fatalf("plan = %#v, %v", plan, err)
			}
			got, err := manifest.Decode(bytes.NewReader(plan.Edits[0].After))
			if err != nil || len(got.Requires) != 1 || got.Requires[0].Capability != "directory.people" || got.Requires[0].Range != test.want {
				t.Fatalf("provider interface range = %#v, %v; want %q", got.Requires, err, test.want)
			}
			if len(got.Provides) != 1 || got.Provides[0].Version != (manifest.APIVersion{Major: 1}) {
				t.Fatalf("own contract version = %#v; want first schema-2 version 1.0", got.Provides)
			}
			var wire struct {
				Provides []struct {
					Version json.RawMessage `json:"version"`
				} `json:"provides"`
			}
			if err := json.Unmarshal(plan.Edits[0].After, &wire); err != nil || len(wire.Provides) != 1 || string(wire.Provides[0].Version) != `"1.0"` {
				t.Fatalf("provided version changed JSON representation: %#v, %v", wire, err)
			}
		})
	}
}

func TestPlanManifestRejectsUntrustworthyAuthority(t *testing.T) {
	for name, table := range map[string]string{
		"wrong release":         strings.Replace(manifestTableFixture, "v0.8.0", "v0.9.0", 1),
		"duplicate field":       strings.Replace(manifestTableFixture, `"schema": 1`, `"schema": 1,"schema":1`, 1),
		"escaped duplicate":     strings.Replace(manifestTableFixture, `"schema": 1`, `"schema": 1,"\u0073chema":1`, 1),
		"wrong case":            strings.Replace(manifestTableFixture, `"version"`, `"Version"`, 1),
		"trailing":              manifestTableFixture + ` {}`,
		"package version":       strings.Replace(manifestTableFixture, `"3.2"`, `"3.2.1"`, 1),
		"leading zero":          strings.Replace(manifestTableFixture, `"3.2"`, `"03.2"`, 1),
		"alias collision":       `{"schema":1,"release":"v0.8.0","capabilities":[{"name":"core.first","version":"1.0","previous_names":["core.shared"]},{"name":"core.second","version":"2.0","previous_names":["core.shared"]}]}`,
		"removed version":       `{"schema":1,"release":"v0.8.0","capabilities":[{"name":"core.first","removed":true,"version":"1.0","guide":"docs/guide/upgrade-v0.8.0.md#first"}]}`,
		"removed guide missing": `{"schema":1,"release":"v0.8.0","capabilities":[{"name":"core.first","removed":true}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			opts := manifestTestOptions()
			opts.CoreTable.Data = []byte(table)
			plan, err := PlanManifest(Source{File: "module.json", Data: []byte(historicalManifestFixture)}, opts)
			if err == nil || len(plan.Edits) != 0 {
				t.Fatalf("authority accepted = %#v, %v", plan, err)
			}
		})
	}
	provider := Source{File: "cache/module.json", Data: []byte(strings.Replace(currentManifestFixture, `"example.test/sample"`, `"example.test/foreign"`, 1))}
	opts := manifestTestOptions()
	opts.Providers = []ManifestProvider{{Package: "example.test/sample", Source: provider}}
	if plan, err := PlanManifest(Source{File: "module.json", Data: []byte(historicalManifestFixture)}, opts); err == nil || len(plan.Edits) != 0 {
		t.Fatalf("provider identity accepted = %#v, %v", plan, err)
	}
}

func TestPublishedCapabilityTableIsStageCorrect(t *testing.T) {
	raw, err := os.ReadFile("../../module/manifest/capabilities.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Schema       int
		Release      string
		Capabilities []struct {
			Name, Version, Guide string
			Removed              bool
			Previous             []string `json:"previous_names"`
		}
	}
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if table.Schema != 1 || table.Release != "v0.9.0" || len(table.Capabilities) != 48 {
		t.Fatalf("table = %#v", table)
	}
	live, removed := 0, 0
	previous := ""
	for _, entry := range table.Capabilities {
		if entry.Name <= previous {
			t.Fatalf("table is not uniquely sorted: %q then %q", previous, entry.Name)
		}
		previous = entry.Name
		if entry.Removed {
			removed++
			if entry.Version != "" || entry.Guide == "" {
				t.Fatalf("invalid removal %#v", entry)
			}
		} else {
			live++
			// ADR-23 R53: the four security ports and the two tenancy ports
			// rename the step-5 bindings.
			renames := map[string]string{"security.identity": "security.current_identity", "security.permissions": "security.permission_checker",
				"security.catalogue": "security.tenant_permissions", "security.accounts": "security.landlord_accounts,security.tenant_accounts",
				"tenancy.stores": "tenancy.database", "tenancy.tenants": "tenancy.operations"}
			if entry.Version != "1.0" || strings.Join(entry.Previous, ",") != renames[entry.Name] {
				t.Fatalf("invented version/rename %#v", entry)
			}
		}
		for _, future := range []string{"tenancy.purges", "audit.recorder", "search.searcher", "files.attachments", "core.modules", "core.subjects"} {
			if entry.Name == future {
				t.Fatalf("future capability %q", future)
			}
		}
	}
	if live != 29 || removed != 19 {
		t.Fatalf("live/removed = %d/%d", live, removed)
	}
	opts := manifestTestOptions()
	opts.Release = "v0.9.0"
	opts.CoreTable.Data = raw
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(historicalManifestFixture)}, opts)
	if err != nil || len(plan.Edits) != 1 || len(plan.Diagnostics) != 0 {
		t.Fatalf("published table unusable = %#v, %v", plan, err)
	}
}

func TestPlanManifestMissingAuthorityIsManual(t *testing.T) {
	plan, err := PlanManifest(Source{File: "module.json", Data: []byte(historicalManifestFixture)}, ManifestOptions{Release: "v0.8.0", Package: "example.test/sample"})
	if err != nil || len(plan.Edits) != 0 || len(plan.Diagnostics) != 1 || plan.Diagnostics[0].RuleID != "v0.8.0-manifest-unresolved-capability" {
		t.Fatalf("missing authority = %#v, %v", plan, err)
	}
}

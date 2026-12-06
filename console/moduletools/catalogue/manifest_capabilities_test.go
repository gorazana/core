package catalogue

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestManifestCapabilityChecksUseSelectedCoreAndActualRanges(t *testing.T) {
	core := capabilityManifest(t, "core", `"provides":[{"capability":"core.storage","version":"1.4"}]`)
	consumer := capabilityManifest(t, "consumer", `"requires":[{"capability":"core.storage","range":">=1.2 <2"}]`)
	// The selected source release is deliberately different from the Core
	// binary running this static command. Its descriptor is authoritative.
	core.Version, core.Core, consumer.Core = "1.7.0", "^1.7", "^1.7"
	input := []manifest.Manifest{consumer, core}
	before, _ := json.Marshal(input)
	if diagnostics := CheckManifests(input, ManifestCheckOptions{}); len(diagnostics) != 0 {
		t.Fatalf("valid selected-source capabilities remained pending or used the compiled Core version: %v", diagnostics)
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) {
		t.Fatal("manifest check mutated its caller's declarations")
	}
	core.Provides[0].Version = manifest.APIVersion{Major: 2}
	diagnostics := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{})
	if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool {
		return d.Code == "core.capability.version" && d.Module == "consumer" && strings.Contains(d.Message, "core.storage") && strings.Contains(d.Message, ">=1.2 <2")
	}) || diagnosticError(diagnostics) == nil {
		t.Fatalf("incompatible interface version was not a fatal engine diagnostic: %v", diagnostics)
	}
}

func TestManifestCapabilityAmbiguityIsVisibleAdviceAndOtherFailuresStayFatal(t *testing.T) {
	core := capabilityManifest(t, "core", "")
	alpha := capabilityManifest(t, "alpha", `"provides":[{"capability":"shared.reader","version":"1.0"}]`)
	beta := capabilityManifest(t, "beta", `"provides":[{"capability":"shared.reader","version":"1.1"}]`)
	consumer := capabilityManifest(t, "consumer", `"requires":[{"capability":"shared.reader","range":"^1"}]`)
	input := []manifest.Manifest{beta, core, consumer, alpha}
	diagnostics := CheckManifests(input, ManifestCheckOptions{})
	if len(diagnostics) != 1 || diagnostics[0].Code != "core.capability.ambiguous" || diagnosticError(diagnostics) != nil {
		t.Fatalf("ambiguity was hidden, chosen automatically or treated as a static failure: %v", diagnostics)
	}
	for _, detail := range []string{"shared.reader", "alpha", "beta", "config/core.go", "core.capabilities", `"shared.reader": "<module>",`} {
		if !strings.Contains(diagnostics[0].Message, detail) {
			t.Errorf("ambiguity advice lacks %q: %v", detail, diagnostics)
		}
	}
	if again := CheckManifests([]manifest.Manifest{alpha, consumer, core, beta}, ManifestCheckOptions{}); !reflect.DeepEqual(again, diagnostics) {
		t.Fatalf("diagnostics depended on caller order: %v / %v", diagnostics, again)
	}
	consumer.Requires = append(consumer.Requires, manifest.Requirement{Capability: "missing.writer", Range: "^1"})
	diagnostics = CheckManifests([]manifest.Manifest{core, alpha, beta, consumer}, ManifestCheckOptions{})
	if !slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "core.capability.ambiguous" }) ||
		!slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Code == "core.capability.missing" && d.Module == "consumer" }) || diagnosticError(diagnostics) == nil {
		t.Fatalf("advice masked a separate fatal failure: %v", diagnostics)
	}
}

func TestManifestCapabilityChecksAcceptOptionalAbsenceAndKeepHostChecks(t *testing.T) {
	core := capabilityManifest(t, "core", "")
	consumer := capabilityManifest(t, "consumer", `"requires":[{"capability":"missing.reader","range":"^1","optional":true}],"storage":{"scoped":["consumer_items"]}`)
	if diagnostics := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{}); len(diagnostics) != 0 {
		t.Fatalf("optional capability became a prerequisite: %v", diagnostics)
	}
	diagnostics := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{NPMPackages: []string{"@consumer/client"}})
	if len(diagnostics) != 1 || diagnostics[0].Code != "manifest.npm_scope" || diagnosticError(diagnostics) == nil {
		t.Fatalf("host npm ownership check was lost: %v", diagnostics)
	}
}

func capabilityManifest(t *testing.T, key, fields string) manifest.Manifest {
	t.Helper()
	packagePath := "example.test/" + key
	if key == "core" {
		packagePath = manifest.CorePackage
	}
	if fields != "" {
		fields = "," + fields
	}
	m, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"` + key + `","package":"` + packagePath + `","version":"0.9.0","core":"^0.9.0","title":"` + key + `","summary":"Synthetic package"` + fields + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

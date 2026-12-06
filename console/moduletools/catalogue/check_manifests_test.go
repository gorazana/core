package catalogue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestCheckManifestsPreservesCoreCapabilityAndHostOwnershipEvidence(t *testing.T) {
	core := capabilityManifest(t, "core", `"provides":[{"capability":"workspace.registry","version":"1.0"}],"storage":{"installation":["jobs"]}`)
	consumer := capabilityManifest(t, "consumer", `"requires":[{"capability":"workspace.registry","range":"^1"}],"storage":{"installation":["consumer_items"]}`)
	if got := CheckManifests([]manifest.Manifest{consumer, core}, ManifestCheckOptions{}); got == nil || len(got) != 0 {
		t.Fatalf("valid Core declaration rejected: %#v", got)
	}
	core.Provides = nil
	declaredCheckDiagnostic(t, CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{}), "core.capability.missing", "consumer", "workspace.registry")
	consumer.Storage.Installation = []string{"jobs"}
	got := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "core.storage.duplicate_table", "", "jobs", "consumer,core")
	if len(got) != 2 || diagnosticError(got) == nil {
		t.Fatalf("table ownership must fail beside the missing capability: %#v", got)
	}
}

func TestCheckManifestsDoesNotReadDeploymentValues(t *testing.T) {
	t.Setenv("SHARED_SECRET", "do-not-print-this-value")
	consumer := capabilityManifest(t, "consumer", `"env":[{"name":"SHARED_SECRET","secret":true}]`)
	if got := checkDeclared(t, []manifest.Manifest{consumer}, ManifestCheckOptions{}); len(got) != 0 {
		t.Fatalf("static check required a deployment value: %#v", got)
	}
	other := capabilityManifest(t, "other", `"env":[{"name":"SHARED_SECRET","secret":true}]`)
	got := checkDeclared(t, []manifest.Manifest{consumer, other}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "manifest.collision", "other", "SHARED_SECRET")
	encoded, _ := json.Marshal(got)
	if strings.Contains(string(encoded), "do-not-print-this-value") {
		t.Fatal("diagnostic exposed deployment value")
	}
}

func TestCheckManifestsKeepsSharedCycleAndConflictFailures(t *testing.T) {
	alpha := capabilityManifest(t, "alpha", `"provides":[{"capability":"alpha.reader","version":"1.0"}],"requires":[{"capability":"beta.reader","range":"^1"}]`)
	beta := capabilityManifest(t, "beta", `"provides":[{"capability":"beta.reader","version":"1.0"}],"requires":[{"capability":"alpha.reader","range":"^1"}]`)
	got := checkDeclared(t, []manifest.Manifest{alpha, beta}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "core.module.dependency_cycle", "", "alpha", "beta")
	if diagnosticError(got) == nil {
		t.Fatal("shared engine cycle was advisory")
	}
}

func TestCheckManifestsSelectedCoreVersions(t *testing.T) {
	for _, test := range []struct {
		version, constraint string
		accept              bool
	}{
		{"1.4.0", "1.4.0", true}, {"1.4.0", ">=1 <2", true}, {"1.4.0", "^1", true},
		{"1.4.0", "~1.4", true},
		{"1.4.0", ">1.4", false}, {"1.4.0", "<1.4", false}, {"1.4.0", ">=2 <3", false},
	} {
		t.Run(test.version+"/"+test.constraint, func(t *testing.T) {
			core := capabilityManifest(t, "core", "")
			core.Version, core.Core = test.version, ">=0"
			consumer := capabilityManifest(t, "consumer", "")
			consumer.Core = test.constraint
			got := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{})
			if test.accept {
				if len(got) != 0 {
					t.Fatalf("compatible Core rejected: %#v", got)
				}
				return
			}
			declaredCheckDiagnostic(t, got, "core.module.incompatible_core", "", "consumer", test.constraint, test.version)
			if diagnosticError(got) == nil {
				t.Fatal("incompatible Core was advisory")
			}
		})
	}
}

func TestLocalCatalogueHintsNeverSatisfyOrSelectCapabilities(t *testing.T) {
	core := capabilityManifest(t, "core", "")
	consumer := capabilityManifest(t, "consumer", `"requires":[{"capability":"shared.reader","range":"^1"}]`)
	available := capabilityManifest(t, "available", `"provides":[{"capability":"shared.reader","version":"1.4"}]`)
	unrelated := capabilityManifest(t, "unrelated", `"provides":[{"capability":"other.reader","version":"1.0"}]`)
	options := ManifestCheckOptions{Available: []manifest.Manifest{unrelated, available, available}}
	before, _ := json.Marshal(options)
	for _, installed := range []bool{false, true} {
		selection := []manifest.Manifest{core, consumer}
		code := "core.capability.missing"
		if installed {
			wrong := capabilityManifest(t, "wrong", `"provides":[{"capability":"shared.reader","version":"2.0"}]`)
			selection = append(selection, wrong)
			code = "core.capability.version"
		}
		got := CheckManifests(selection, options)
		declaredCheckDiagnostic(t, got, code, "consumer", "local catalogue", "available", "example.test/available", "API 1.4", "explicitly")
		if len(got) != 1 || diagnosticError(got) == nil || strings.Contains(got[0].Message, "unrelated") || strings.Count(got[0].Message, "API 1.4") != 1 {
			t.Fatalf("hints changed selection or duplicated providers: %#v", got)
		}
	}
	after, _ := json.Marshal(options)
	if string(before) != string(after) {
		t.Fatal("hints mutated source facts")
	}
}

func TestCheckManifestsRequiresCanonicalSelectedCoreDescriptor(t *testing.T) {
	consumer := capabilityManifest(t, "consumer", "")
	if got := CheckManifests([]manifest.Manifest{consumer}, ManifestCheckOptions{}); diagnosticError(got) == nil {
		t.Fatalf("missing Core descriptor was accepted: %#v", got)
	}
	for _, version := range []string{"v0.8.0", "0.8.0+build.7", "unknown", ""} {
		core := capabilityManifest(t, "core", "")
		core.Version = version
		got := CheckManifests([]manifest.Manifest{core, consumer}, ManifestCheckOptions{})
		declaredCheckDiagnostic(t, got, "core.module.invalid_core_version", "")
		if diagnosticError(got) == nil {
			t.Fatalf("invalid Core version %q became advice: %#v", version, got)
		}
	}
}

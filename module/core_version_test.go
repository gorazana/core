package module

import (
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

func TestRegistryFinalCoreCompatibilityUsesPackageSemver(t *testing.T) {
	for _, tc := range []struct {
		constraint string
		ok         bool
	}{
		{"^0.9", true}, {"^0.8", false}, {"^1", false},
		{"~0.9", true}, {"~0.8", false}, {"=0.8.1", false}, {"=0.9.0", true},
		{">=0.9.0 <0.10", true}, {">=0.9.1 <0.10", false}, {">=0.7 <0.10", true},
		{">=v0.9.0+build.1 <0.10", true}, {"^0.8 || ^0.9", true},
		{"^0", true}, {"^0.0", false}, {"~0", true},
		{">=0.9.0-rc.1 <0.10", true}, {"<999999999999999999999999999999", true},
	} {
		t.Run(tc.constraint, func(t *testing.T) {
			raw := strings.Replace(string(finalManifest("alpha", "")), `"core":"^0.9.0"`, `"core":"`+tc.constraint+`"`, 1)
			r := finalRegistry(New([]byte(raw)))
			if (r.Err() == nil) != tc.ok {
				t.Fatalf("core constraint %s: %v", tc.constraint, r.Err())
			}
			if !tc.ok && !errs.Is(r.Err(), "core.module.incompatible_core") {
				t.Fatalf("missing compatibility diagnostic: %v", r.Err())
			}
		})
	}
}

type finalRangeModule struct {
	Module
	metadata manifest.Manifest
}

func (m finalRangeModule) Manifest() manifest.Manifest { return m.metadata }

func TestRegistryRangeValidationUsesTheFinalParser(t *testing.T) {
	for _, source := range []string{"core", "requirement"} {
		t.Run(source, func(t *testing.T) {
			base := finalModule("alpha")
			metadata := base.Manifest()
			if source == "core" {
				metadata.Core = "broken"
			} else {
				metadata.Requires = []manifest.Requirement{{Capability: "optional.reader", Range: "broken", Optional: true}}
			}
			// Decode intentionally returns no partial metadata on failure. A
			// custom Module lets the registry itself see the malformed range.
			r := finalRegistry(finalRangeModule{Module: base, metadata: metadata})
			if !errs.Is(r.Err(), "core.module.invalid_manifest") || !errs.Is(r.Err(), "core.module.invalid_range") {
				t.Fatalf("%s parser diagnostics missing: %v", source, r.Err())
			}
			if !errs.Is(r.Finalize(), "core.module.invalid_range") {
				t.Fatal("finalization lost invalid range")
			}
		})
	}
}

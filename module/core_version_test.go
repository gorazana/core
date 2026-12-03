package module

import (
	"strings"
	"testing"

	"github.com/gorazana/core/kernel/errs"
)

func TestRegistryFinalCoreCompatibilityUsesPackageSemver(t *testing.T) {
	for _, tc := range []struct {
		constraint string
		ok         bool
	}{
		{"^0.8", true}, {"^0.7", false}, {"^1", false},
		{"~0.8", true}, {"~0.7", false}, {"=0.8.0", true},
		{">=0.8.1 <0.9", false}, {">=0.7 <0.9", true},
		{">=v0.8.0+build.1 <0.9", true}, {"^0.7 || ^0.8", true},
	} {
		t.Run(tc.constraint, func(t *testing.T) {
			raw := strings.Replace(string(finalManifest("alpha", "")), `"core":"^0.8"`, `"core":"`+tc.constraint+`"`, 1)
			r := NewRegistry(New([]byte(raw)))
			if (r.Err() == nil) != tc.ok {
				t.Fatalf("core constraint %s: %v", tc.constraint, r.Err())
			}
			if !tc.ok && !errs.Is(r.Err(), "core.module.incompatible_core") {
				t.Fatalf("missing compatibility diagnostic: %v", r.Err())
			}
		})
	}
}

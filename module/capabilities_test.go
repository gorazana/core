package module

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/config"
	"github.com/gorazana/core/kernel/errs"
)

type finalConfig struct {
	config.Config
	selections map[string]string
}

func (c finalConfig) Get(key string, defaults ...any) any {
	if key == "core.capabilities" {
		return c.selections
	}
	return c.Config.Get(key, defaults...)
}

func TestRegistryFinalCapabilityErrorsAreCompleteAndStable(t *testing.T) {
	r := finalRegistry(
		finalDeclaredModule(finalManifest("alpha", `,"provides":[{"capability":"sample.shared","version":"1.0"}],"requires":[{"capability":"missing.first","range":"^1"},{"capability":"missing.second","range":"^1"},{"capability":"beta.reader","range":">=1.2 <2"}]`)),
		finalDeclaredModule(finalManifest("beta", `,"provides":[{"capability":"sample.shared","version":"1.0"},{"capability":"beta.reader","version":"2.0"}]`)),
	)
	err := r.Err()
	for _, code := range []string{"core.capability.ambiguous", "core.capability.missing", "core.capability.version"} {
		if !errs.Is(err, code) {
			t.Errorf("missing capability problem %s in %v", code, err)
		}
	}
	for _, detail := range []string{"missing.first", "missing.second", "beta.reader", "sample.shared"} {
		if err == nil || !strings.Contains(err.Error(), detail) {
			t.Errorf("missing independent problem %s in %v", detail, err)
		}
	}
	for range 4 {
		if got := r.Err(); got.Error() != err.Error() {
			t.Fatalf("capability diagnostics changed: %v", got)
		}
	}
}

func TestRegistryFinalCapabilityRangesAndOptionalDependencies(t *testing.T) {
	for _, tc := range []struct {
		constraint string
		version    string
		ok         bool
	}{
		{"^1", "1.0", true}, {"^1", "1.9", true}, {"^1", "2.0", false},
		{">=1.2 <2", "1.2", true}, {">=1.2 <2", "1.1", false},
		{"~1.2", "1.2", true}, {"~1.2", "1.3", false},
		{"=1.2", "1.2", true}, {">1.2", "1.2", false},
		{"^1 || >=2.3 <3", "2.3", true}, {"^1 || >=2.3 <3", "2.2", false},
		{"^0.1", "0.9", true}, {"^0.1", "1.0", false},
		{"^0.0.3", "0.1", true}, {"^0.0.3", "0.0", false},
		{"<999999999999999999999999999999", "1.0", true},
	} {
		t.Run(tc.constraint+"/"+tc.version, func(t *testing.T) {
			r := finalRegistry(
				finalDeclaredModule(finalManifest("alpha", `,"requires":[{"capability":"beta.reader","range":"`+tc.constraint+`"},{"capability":"optional.absent","range":"^1","optional":true}]`)),
				finalDeclaredModule(finalManifest("beta", `,"provides":[{"capability":"beta.reader","version":"`+tc.version+`"}]`)),
			)
			if (r.Err() == nil) != tc.ok {
				t.Fatalf("%s against %s: %v", tc.version, tc.constraint, r.Err())
			}
			if errs.Is(r.Err(), "core.capability.missing") {
				t.Fatal("absent optional dependency became required")
			}
		})
	}
}

func TestRegistryFinalDependencyCyclesKeepEveryModuleAndReport(t *testing.T) {
	r := finalRegistry(
		finalDeclaredModule(finalManifest("alpha", `,"provides":[{"capability":"alpha.reader","version":"1.0"}],"requires":[{"capability":"beta.reader","range":"^1"}]`)),
		finalDeclaredModule(finalManifest("beta", `,"provides":[{"capability":"beta.reader","version":"1.0"}],"requires":[{"capability":"alpha.reader","range":"^1"}]`)),
		finalModule("gamma"),
	)
	if !errs.Is(r.Err(), "core.module.dependency_cycle") {
		t.Fatalf("cycle accepted: %v", r.Err())
	}
	var keys []string
	for _, m := range r.Modules() {
		keys = append(keys, m.Manifest().Key)
	}
	if !slices.Equal(keys, []string{"core", "gamma", "alpha", "beta"}) {
		t.Fatalf("cycle lost modules or order: %v", keys)
	}
}

func TestRegistryFinalProvidersResolveConfiguredCapabilityGraph(t *testing.T) {
	r := finalRegistry(
		finalDeclaredModule(finalManifest("client", `,"requires":[{"capability":"example.reader","range":"^1"}]`)),
		finalDeclaredModule(finalManifest("first", `,"provides":[{"capability":"example.reader","version":"1.1"}]`)),
		finalDeclaredModule(finalManifest("second", `,"provides":[{"capability":"example.reader","version":"2.0"}]`)),
	)
	if !errs.Is(r.Err(), "core.capability.ambiguous") {
		t.Fatal("ambiguous providers were accepted without config")
	}
	app := newFinalApp()
	app.cfg = finalConfig{Config: frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")), selections: map[string]string{"example.reader": "first"}}
	Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatalf("configured version was not selected: %v", err)
	}
	keys := []string{}
	for _, m := range r.Modules() {
		keys = append(keys, m.Manifest().Key)
	}
	if len(keys) != 4 || slices.Index(keys, "first") > slices.Index(keys, "client") {
		t.Fatalf("selection erased installed modules or wrong dependency order: %v", keys)
	}
}

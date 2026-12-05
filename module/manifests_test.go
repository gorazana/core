package module

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module/manifest"
)

func checkedCore(version string) manifest.Manifest {
	return manifest.Manifest{
		Schema: 2, Key: "core", Package: manifest.CorePackage, Version: version,
		Core: "^" + version, Title: "Core", Summary: "Static Core fixture",
	}
}

func checkedManifest(t *testing.T, key, extra string) manifest.Manifest {
	t.Helper()
	m, err := manifest.Decode(strings.NewReader(string(finalManifest(key, extra))))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCheckManifestsStaticContract(t *testing.T) {
	core := checkedCore(CoreVersion)
	plain := checkedManifest(t, "alpha", "")
	reader := checkedManifest(t, "alpha", `,"requires":[{"capability":"example.reader","range":"^1"}]`)
	optional := checkedManifest(t, "alpha", `,"requires":[{"capability":"example.reader","range":"^1","optional":true}]`)
	first := checkedManifest(t, "first", `,"provides":[{"capability":"example.reader","version":"1.2"}]`)
	second := checkedManifest(t, "second", `,"provides":[{"capability":"example.reader","version":"2.0"}]`)
	conflict := checkedManifest(t, "alpha", `,"conflicts":[{"capability":"example.reader"}]`)
	old := plain
	old.Core = "^0.7"
	reserved := plain
	reserved.Key = "config"
	invalidCore := core
	invalidCore.Version = "broken"
	invalidRange := plain
	invalidRange.Core = "broken"
	selectedCore := checkedCore("0.9.0")
	selectedModule := plain
	selectedModule.Core = "^0.9"
	for _, tc := range []struct {
		name      string
		manifests []manifest.Manifest
		selection map[string]string
		codes     []string
	}{
		{"empty", nil, nil, nil},
		{"core only", []manifest.Manifest{core}, nil, nil},
		{"ordinary", []manifest.Manifest{plain, core}, nil, nil},
		{"providerless declarations", []manifest.Manifest{reader, first, core}, nil, nil},
		{"optional absent", []manifest.Manifest{optional, core}, nil, nil},
		{"selected core source", []manifest.Manifest{selectedModule, selectedCore}, nil, nil},
		{"missing core", []manifest.Manifest{plain}, nil, []string{"core.module.invalid_core_version"}},
		{"invalid core version", []manifest.Manifest{plain, invalidCore}, nil, []string{"core.module.invalid_manifest", "core.module.invalid_core_version"}},
		{"duplicate core", []manifest.Manifest{core, core}, nil, []string{"core.module.duplicate"}},
		{"duplicate module", []manifest.Manifest{plain, core, plain}, nil, []string{"core.module.duplicate"}},
		{"invalid identity", []manifest.Manifest{reserved, core}, nil, []string{"core.module.invalid_manifest"}},
		{"invalid range", []manifest.Manifest{invalidRange, core}, nil, []string{"core.module.invalid_manifest", "core.module.invalid_range"}},
		{"incompatible core", []manifest.Manifest{old, core}, nil, []string{"core.module.incompatible_core"}},
		{"missing requirement", []manifest.Manifest{reader, core}, nil, []string{"core.capability.missing"}},
		{"incompatible requirement", []manifest.Manifest{reader, second, core}, nil, []string{"core.capability.version"}},
		{"incompatible optional", []manifest.Manifest{optional, second, core}, nil, []string{"core.capability.version"}},
		{"conflict", []manifest.Manifest{conflict, first, core}, nil, []string{"core.module.capability_conflict"}},
		{"ambiguity is advice alone", []manifest.Manifest{reader, first, second, core}, nil, []string{"core.capability.ambiguous"}},
		{"chosen compatible", []manifest.Manifest{reader, first, second, core}, map[string]string{"example.reader": "first"}, nil},
		{"chosen incompatible", []manifest.Manifest{reader, first, second, core}, map[string]string{"example.reader": "second"}, []string{"core.capability.version"}},
		{"only provider selected", []manifest.Manifest{reader, first, core}, map[string]string{"example.reader": "first"}, nil},
		{"unknown capability", []manifest.Manifest{core}, map[string]string{"unknown.reader": "core"}, []string{"core.capability.selection"}},
		{"uninstalled module", []manifest.Manifest{first, core}, map[string]string{"example.reader": "absent"}, []string{"core.capability.selection"}},
		{"installed nonprovider", []manifest.Manifest{reader, first, core}, map[string]string{"example.reader": "alpha"}, []string{"core.capability.selection"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckManifests(tc.manifests, tc.selection)
			if len(tc.codes) == 0 && err != nil {
				t.Fatalf("valid static manifests rejected: %v", err)
			}
			for _, code := range tc.codes {
				if !errs.Is(err, code) {
					t.Errorf("missing %s: %v", code, err)
				}
			}
			if len(tc.codes) != 0 {
				var typed *errs.Error
				if !errors.As(err, &typed) || typed.Kind != errs.Invalid {
					t.Fatalf("untyped manifest failure: %v", err)
				}
			}
			if errs.Is(err, "core.capability.undeclared") || errs.Is(err, "core.capability.inseparable") {
				t.Fatalf("static check invented provider information: %v", err)
			}
			if tc.name == "ambiguity is advice alone" && (errs.Is(err, "core.capability.missing") || errs.Is(err, "core.capability.version")) {
				t.Fatalf("ambiguity became a missing or chosen-version failure: %v", err)
			}
			if tc.selection == nil {
				var modules []Module
				for _, metadata := range tc.manifests {
					modules = append(modules, finalRangeModule{Module: finalModule("unused"), metadata: metadata})
				}
				if got := NewRegistry(modules...).Err(); !slices.Equal(manifestCodes(got), manifestCodes(err)) {
					t.Fatalf("constructor/static diagnostics diverged: %v and %v", got, err)
				}
			}
		})
	}
}

func TestCheckManifestsSharesConstructorDiagnosticsAndTargetValidation(t *testing.T) {
	core := checkedCore(CoreVersion)
	alpha := checkedManifest(t, "alpha", `,"requires":[{"capability":"missing.reader","range":"^1"}]`)
	beta := checkedManifest(t, "beta", `,"kind":"target","target":{"modes":[{"name":"client","capabilities":["device"]}],"files":[{"source":"stubs/app.go","destination":"cmd/app/main.go","template":false,"executable":false}]}`)
	beta.Target.Files[0].Destination = "../escape.go"
	metadata := []manifest.Manifest{alpha, beta, core}
	var modules []Module
	for _, m := range metadata {
		modules = append(modules, finalRangeModule{Module: finalModule("unused"), metadata: m})
	}
	want := CheckManifests(metadata, nil)
	r := NewRegistry(modules...)
	got := r.Err()
	if want == nil || got == nil || !slices.Equal(manifestCodes(got), manifestCodes(want)) {
		t.Fatalf("constructor diverged from static checker:\nwant %v\ngot %v", want, got)
	}
	if !strings.Contains(got.Error(), `"beta" (module.finalRangeModule)`) {
		t.Fatalf("invalid wrapped Module lost its key or Go type: %v", got)
	}
	if !errs.Is(want, "core.module.invalid_manifest") || !errs.Is(want, "core.capability.missing") {
		t.Fatalf("independent target and requirement errors not joined: %v", want)
	}
	r.Providers(finalConfig{})
	if err := r.Finalize(); !slices.Equal(manifestCodes(err), manifestCodes(want)) || !strings.Contains(err.Error(), `"beta" (module.finalRangeModule)`) {
		t.Fatalf("replanning lost static diagnostics or Module context: %v", err)
	}
}

func manifestCodes(err error) []string {
	var codes []string
	var visit func(error)
	visit = func(err error) {
		if typed, ok := err.(*errs.Error); ok {
			codes = append(codes, typed.Code)
		}
		switch wrapped := err.(type) {
		case interface{ Unwrap() []error }:
			for _, cause := range wrapped.Unwrap() {
				visit(cause)
			}
		case interface{ Unwrap() error }:
			visit(wrapped.Unwrap())
		}
	}
	visit(err)
	slices.Sort(codes)
	return codes
}

func TestCheckManifestsDetectsCyclesThroughCore(t *testing.T) {
	core := checkedCore(CoreVersion)
	core.Provides = []manifest.Capability{{Capability: "core.reader", Version: manifest.APIVersion{Major: 1}}}
	core.Requires = []manifest.Requirement{{Capability: "alpha.reader", Range: "^1"}}
	alpha := checkedManifest(t, "alpha", `,"provides":[{"capability":"alpha.reader","version":"1.0"}],"requires":[{"capability":"core.reader","range":"^1"}]`)
	if err := CheckManifests([]manifest.Manifest{alpha, core}, nil); !errs.Is(err, "core.module.dependency_cycle") {
		t.Fatalf("Core dependency cycle accepted: %v", err)
	}
	r := NewRegistry(finalRangeModule{Module: finalModule("unused"), metadata: alpha}, finalRangeModule{Module: finalModule("unused"), metadata: core})
	if !errs.Is(r.Err(), "core.module.dependency_cycle") || len(r.Modules()) != 2 || r.Modules()[0].Manifest().Key != "core" {
		t.Fatalf("cycle detection changed Core-first inventory: modules=%v error=%v", r.Modules(), r.Err())
	}
}

func TestRegistryWrappedInvalidManifestKeepsTypeAndDirectCauseBoundary(t *testing.T) {
	direct := New([]byte(`{"schema":1}`)).(*descriptor)
	if direct.err == nil {
		t.Fatal("fixture is not an invalid descriptor")
	}
	if err := finalRegistry(direct).Err(); !errors.Is(err, direct.err) || !strings.Contains(err.Error(), "*module.descriptor") {
		t.Fatalf("direct descriptor lost its original cause or type: %v", err)
	}
	wrapped := &finalCustomModule{Module: direct}
	r := finalRegistry(wrapped)
	for _, err := range []error{r.Err(), r.Finalize()} {
		if !errs.Is(err, "core.module.invalid_manifest") || !strings.Contains(err.Error(), `"" (*module.finalCustomModule)`) {
			t.Fatalf("wrapped invalid manifest lost its readable key or Go type: %v", err)
		}
		if errors.Is(err, direct.err) {
			t.Fatal("wrapper acquired a hidden decode-cause carrier")
		}
	}
}

func TestRegistryRejectsDuplicateRunningPrivateAndFrameworkBindings(t *testing.T) {
	for _, name := range []string{"alpha.private", "goravel.shared"} {
		t.Run(name, func(t *testing.T) {
			first := &finalBindingProvider{bindings: []string{name}}
			second := &finalBindingProvider{bindings: []string{name}}
			r := finalRegistry(New(finalManifest("alpha", ""), first, second))
			if err := r.Err(); err != nil {
				t.Fatalf("provider-specific check ran at construction: %v", err)
			}
			if got := r.Providers(finalConfig{}); len(got) != 0 || !errs.Is(r.Err(), "core.module.duplicate_binding") {
				t.Fatalf("running binding collision accepted: %v (%v)", got, r.Err())
			}
			if !errs.Is(r.Finalize(), "core.module.duplicate_binding") {
				t.Fatal("finalization discarded the binding collision")
			}
		})
	}
}

func TestCheckManifestsDoesNotMutateAndReportsEveryProblemStably(t *testing.T) {
	alpha := checkedManifest(t, "alpha", `,"requires":[{"capability":"missing.first","range":"^1"},{"capability":"missing.second","range":"^1"}],"storage":{"installation":["alpha_rows"]}`)
	alpha.Core = "^0.7"
	metadata := []manifest.Manifest{alpha, checkedCore(CoreVersion), alpha}
	selection := map[string]string{"zeta.reader": "absent", "alpha.reader": "absent"}
	before, _ := json.Marshal(metadata)
	selectionBefore, _ := json.Marshal(selection)
	first := CheckManifests(metadata, selection)
	for _, code := range []string{"core.module.duplicate", "core.module.incompatible_core", "core.capability.missing", "core.capability.selection"} {
		if !errs.Is(first, code) {
			t.Errorf("missing independent %s: %v", code, first)
		}
	}
	for _, capability := range []string{"missing.first", "missing.second", "zeta.reader", "alpha.reader"} {
		if first == nil || !strings.Contains(first.Error(), capability) {
			t.Errorf("missing independent capability %s: %v", capability, first)
		}
	}
	for range 4 {
		if next := CheckManifests(metadata, selection); next == nil || next.Error() != first.Error() {
			t.Fatalf("diagnostics changed across reads: %v then %v", first, next)
		}
	}
	after, _ := json.Marshal(metadata)
	selectionAfter, _ := json.Marshal(selection)
	if !reflect.DeepEqual(before, after) || !reflect.DeepEqual(selectionBefore, selectionAfter) {
		t.Fatal("static checking mutated caller-owned manifests or selection")
	}
}

type checkedProvider struct {
	finalBindingProvider
	relationships int
}

func (p *checkedProvider) Relationship() binding.Relationship {
	p.relationships++
	return p.finalBindingProvider.Relationship()
}

func TestRegistryKeepsProviderChecksAtSelection(t *testing.T) {
	provider := &checkedProvider{finalBindingProvider: finalBindingProvider{bindings: []string{"alpha.other"}}}
	m := New(finalManifest("alpha", `,"provides":[{"capability":"alpha.reader","version":"1.0"}]`), provider)
	r := NewRegistry(finalRangeModule{Module: finalModule("unused"), metadata: checkedCore(CoreVersion)}, m)
	if err := r.Err(); err != nil || provider.relationships != 0 {
		t.Fatalf("constructor ran a provider check: calls=%d, error=%v", provider.relationships, err)
	}
	if got := r.Providers(finalConfig{}); len(got) != 0 || provider.relationships != 1 || !errs.Is(r.Err(), "core.capability.undeclared") {
		t.Fatalf("selection did not check the provider: providers=%v calls=%d error=%v", got, provider.relationships, r.Err())
	}
	if !errs.Is(r.Finalize(), "core.capability.undeclared") {
		t.Fatal("finalization discarded the provider-selection problem")
	}
}

func TestRegistryCannotSkipRequiredProviderSelection(t *testing.T) {
	for _, provider := range []foundation.ServiceProvider{nil, &finalProvider{}} {
		t.Run(map[bool]string{true: "declaration without provider", false: "provider present"}[provider == nil], func(t *testing.T) {
			extra := `,"provides":[{"capability":"alpha.reader","version":"1.0"}]`
			var providers []foundation.ServiceProvider
			if provider != nil {
				extra = ""
				providers = append(providers, provider)
			}
			r := NewRegistry(finalRangeModule{Module: finalModule("unused"), metadata: checkedCore(CoreVersion)}, New(finalManifest("alpha", extra), providers...))
			if err := r.Err(); err != nil {
				t.Fatal(err)
			}
			if err := r.Finalize(); !errs.Is(err, "core.module.invalid_provider") {
				t.Fatalf("finalized without required provider selection: %v", err)
			}
		})
	}
	if err := NewRegistry().Finalize(); err != nil {
		t.Fatalf("empty isolated registry requires invented metadata: %v", err)
	}
	if err := NewRegistry(finalRangeModule{Module: finalModule("unused"), metadata: checkedCore(CoreVersion)}, finalModule("alpha")).Finalize(); err != nil {
		t.Fatalf("providerless registry unexpectedly needs selection: %v", err)
	}
	if err := NewRegistry(finalModule("alpha")).Finalize(); !errs.Is(err, "core.module.invalid_core_version") {
		t.Fatalf("nonempty registry without Core failed open: %v", err)
	}
}

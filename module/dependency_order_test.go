package module_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func orderingManifest(t *testing.T, name, digest string) manifest.Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("../internal/apppackages/testdata/manifests", name))
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != digest {
		t.Fatalf("published manifest %s changed: %s", name, got)
	}
	m, err := manifest.Decode(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	// The captures name the core of their release; the ordering they prove
	// is evaluated against this core.
	m.Core = "^" + module.CoreVersion
	return m
}

func orderingDeclaredModule(t *testing.T, metadata manifest.Manifest, extra ...foundation.ServiceProvider) module.Module {
	t.Helper()
	base := &selectionProvider{name: metadata.Key}
	for _, provided := range metadata.Provides {
		base.bindings = append(base.bindings, provided.Capability)
	}
	for _, required := range metadata.Requires {
		if !required.Optional {
			base.dependencies = append(base.dependencies, required.Capability)
		}
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		t.Fatal(err)
	}
	return module.New(raw, append([]foundation.ServiceProvider{base}, extra...)...)
}

func orderingPublishedPair(t *testing.T) (module.Module, module.Module, module.Module, []*selectionIntegration) {
	t.Helper()
	security := orderingManifest(t, "security-provider-r29.json", "b59470f399eee0945e65afdad8af970ff4e88b82598b2485b24d2c19fd834af0")
	tenant := orderingManifest(t, "tenancy.json", "6ebc695d6c04c6dc541824b8a33d673ff0f895399f320923d7819bef0f886799")
	core := selectionModule(t, "core", map[string]string{"workspace.registry": "1.0", "read_sources.registry": "1.0"}, nil,
		&selectionProvider{name: "core", bindings: []string{"workspace.registry", "read_sources.registry"}})
	var integrations []*selectionIntegration
	var providers []foundation.ServiceProvider
	for _, capability := range []string{"tenancy.database", "tenancy.operations", "tenancy.urls"} {
		integration := &selectionIntegration{
			selectionProvider: &selectionProvider{name: capability, dependencies: []string{capability}},
			needs:             []string{capability},
		}
		integrations = append(integrations, integration)
		providers = append(providers, integration)
	}
	return core, orderingDeclaredModule(t, security, providers...), orderingDeclaredModule(t, tenant), integrations
}

func orderingMetadata(modules []module.Module) []manifest.Manifest {
	var metadata []manifest.Manifest
	for _, m := range modules {
		metadata = append(metadata, m.Manifest())
	}
	return metadata
}

func orderingKeys(registry *module.Registry) []string {
	var keys []string
	for _, m := range registry.Modules() {
		keys = append(keys, m.Manifest().Key)
	}
	return keys
}

func TestRegistryRequiredOrderAcceptsPublishedPair(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(fmt.Sprintf("reverse=%v", reverse), func(t *testing.T) {
			core, security, tenant, integrations := orderingPublishedPair(t)
			modules := []module.Module{security, tenant, core}
			if reverse {
				modules[0], modules[1] = modules[1], modules[0]
			}
			if err := module.CheckManifests(orderingMetadata(modules), nil); err != nil {
				t.Fatalf("published pair failed static preflight: %v", err)
			}
			r := module.NewRegistry(modules...)
			want := []string{"core", "access", "tenancy"}
			if err := r.Err(); err != nil || !slices.Equal(orderingKeys(r), want) {
				t.Fatalf("published pair constructor order = %v, %v", orderingKeys(r), err)
			}
			app, cfg := selectionApp(t, r, map[string]any{})
			providers := r.Providers(cfg)
			for _, integration := range integrations {
				if !slices.Contains(providers, foundation.ServiceProvider(integration)) {
					t.Fatalf("present integration %s was omitted: %v", integration.name, r.Err())
				}
			}
			selectionRun(t, app, r, providers)
			if !slices.Equal(orderingKeys(r), want) {
				t.Fatalf("published pair runtime order = %v", orderingKeys(r))
			}
			for _, integration := range integrations {
				if integration.configures != 1 || integration.registers != 1 || integration.boots != 1 {
					t.Fatalf("integration lifecycle changed: %+v", integration.selectionProvider)
				}
			}
		})
	}
}

func TestRegistryRequiredDependencyOrderAndCycles(t *testing.T) {
	for _, tc := range []struct {
		name               string
		input, want        []string
		required, optional map[string][]string
		cycle              string
	}{
		{name: "required cycle", input: []string{"beta", "alpha"}, required: map[string][]string{"alpha": {"beta"}, "beta": {"alpha"}}, cycle: "alpha, beta"},
		{name: "optional cycle", input: []string{"alpha", "beta"}, optional: map[string][]string{"alpha": {"beta"}, "beta": {"alpha"}}, want: []string{"alpha", "beta"}},
		{name: "optional cycle reversed", input: []string{"beta", "alpha"}, optional: map[string][]string{"alpha": {"beta"}, "beta": {"alpha"}}, want: []string{"beta", "alpha"}},
		{name: "mixed chain", input: []string{"alpha", "beta", "gamma"}, required: map[string][]string{"alpha": {"beta"}, "beta": {"gamma"}}, optional: map[string][]string{"gamma": {"alpha"}}, want: []string{"gamma", "beta", "alpha"}},
		{name: "required back-edge", input: []string{"gamma", "beta", "alpha"}, required: map[string][]string{"alpha": {"beta"}, "beta": {"gamma"}, "gamma": {"alpha"}}, cycle: "alpha, beta, gamma"},
		{name: "newly ready input priority", input: []string{"alpha", "beta", "gamma"}, required: map[string][]string{"alpha": {"beta"}}, want: []string{"beta", "alpha", "gamma"}},
		{name: "cycle excludes blocked dependent", input: []string{"gamma", "beta", "alpha"}, required: map[string][]string{"alpha": {"beta"}, "beta": {"alpha"}, "gamma": {"alpha"}}, cycle: "alpha, beta"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var modules []module.Module
			for _, key := range tc.input {
				var requires []manifest.Requirement
				for _, dependency := range tc.required[key] {
					requires = append(requires, selectionRequires(dependency+".reader", "^1", false))
				}
				for _, dependency := range tc.optional[key] {
					requires = append(requires, selectionRequires(dependency+".reader", "^1", true))
				}
				m := selectionModule(t, key, map[string]string{key + ".reader": "1.0"}, requires)
				modules = append(modules, orderingDeclaredModule(t, m.Manifest()))
			}
			modules = append(modules, observationCore())
			static := module.CheckManifests(orderingMetadata(modules), nil)
			r := module.NewRegistry(modules...)
			app, cfg := selectionApp(t, r, map[string]any{})
			if tc.cycle != "" {
				for _, err := range []error{static, r.Err()} {
					orderingCycle(t, err, tc.cycle)
				}
				if got := r.Providers(cfg); len(got) != 0 {
					t.Fatalf("required cycle returned providers: %v", got)
				}
				orderingCycle(t, r.Err(), tc.cycle)
				if len(r.Modules()) != len(modules) || orderingKeys(r)[0] != "core" {
					t.Fatalf("cycle changed the Core-first installed inventory: %v", orderingKeys(r))
				}
				return
			}
			want := append([]string{"core"}, tc.want...)
			if static != nil || r.Err() != nil || !slices.Equal(orderingKeys(r), want) {
				t.Fatalf("constructor order = %v, static=%v, registry=%v; want %v", orderingKeys(r), static, r.Err(), want)
			}
			selectionRun(t, app, r, r.Providers(cfg))
			if !slices.Equal(orderingKeys(r), want) {
				t.Fatalf("runtime order = %v; want %v", orderingKeys(r), want)
			}
		})
	}
}

func orderingCycle(t *testing.T, err error, members string) {
	t.Helper()
	problems := selectionErrors(err)
	if len(problems) != 1 || problems[0].Code != "core.module.dependency_cycle" || problems[0].Kind != errs.Invalid {
		t.Fatalf("required cycle diagnostic = %v", err)
	}
	if want := "capability dependency cycle among " + members + ":"; !strings.Contains(err.Error(), want) {
		t.Fatalf("cycle members = %v; want %q", err, want)
	}
}

func TestRegistryRequiredOrderStillChecksPresentOptionalVersion(t *testing.T) {
	core, security, tenant, _ := orderingPublishedPair(t)
	metadata := security.Manifest()
	for i := range metadata.Requires {
		if metadata.Requires[i].Capability == "tenancy.database" {
			metadata.Requires[i].Range = "^2"
		}
	}
	modules := []module.Module{tenant, orderingDeclaredModule(t, metadata), core}
	static := module.CheckManifests(orderingMetadata(modules), nil)
	r := module.NewRegistry(modules...)
	_, cfg := selectionApp(t, r, map[string]any{})
	for _, err := range []error{static, r.Err()} {
		selectionProblem(t, err, "core.capability.version", map[string]string{"module": "access", "capability": "tenancy.database", "range": "^2", "provider_module": "tenancy", "version": "1.0"})
		if errs.Is(err, "core.module.dependency_cycle") {
			t.Fatalf("optional version failure became a cycle: %v", err)
		}
	}
	if got := r.Providers(cfg); len(got) != 0 || !errs.Is(r.Err(), "core.capability.version") || errs.Is(r.Err(), "core.module.dependency_cycle") {
		t.Fatalf("optional version failure returned providers or a cycle: %v, %v", got, r.Err())
	}
}

func TestRegistryRequiredOrderIsDeterministicAndApplicationLocal(t *testing.T) {
	point := extension.Define("core.dependency_order", extension.Options[string]{Key: func(value string) string { return value }, Keys: extension.SharedKeys})
	type result struct{ modules, providers, contributions []string }
	read := func(r *module.Registry, providers []foundation.ServiceProvider) result {
		got := result{modules: orderingKeys(r), contributions: point.All(r)}
		for _, provider := range providers {
			got.providers = append(got.providers, provider.(*selectionProvider).name)
		}
		return got
	}
	run := func(input []string) (*module.Registry, []foundation.ServiceProvider, result) {
		var modules []module.Module
		for _, key := range input {
			other := "alpha"
			if key == "alpha" {
				other = "beta"
			}
			first := &selectionProvider{name: key + ".first", bindings: []string{key + ".reader"}, register: func(app foundation.Application) {
				point.Add(module.For(app, key), key+".first")
			}}
			second := &selectionProvider{name: key + ".second", register: func(app foundation.Application) {
				point.Add(module.For(app, key), key+".second")
			}}
			modules = append(modules, selectionModule(t, key, map[string]string{key + ".reader": "1.0"}, []manifest.Requirement{selectionRequires(other+".reader", "^1", true)}, first, second))
		}
		core := &selectionProvider{name: "core.first", register: func(app foundation.Application) {
			point.Add(module.For(app, "core"), "core.first")
		}}
		modules = append(modules, observationCore(core))
		if err := module.CheckManifests(orderingMetadata(modules), nil); err != nil {
			t.Fatal(err)
		}
		r := module.NewRegistry(modules...)
		app, cfg := selectionApp(t, r, map[string]any{})
		providers := r.Providers(cfg)
		selectionRun(t, app, r, providers)
		return r, providers, read(r, providers)
	}
	first, providers, got := run([]string{"alpha", "beta"})
	_, _, repeated := run([]string{"alpha", "beta"})
	want := result{
		modules:       []string{"core", "alpha", "beta"},
		providers:     []string{"core.first", "alpha.first", "alpha.second", "beta.first", "beta.second"},
		contributions: []string{"core.first", "alpha.first", "alpha.second", "beta.first", "beta.second"},
	}
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(got, repeated) {
		t.Fatalf("repeated module/provider/contribution order = %#v, %#v; want %#v", got, repeated, want)
	}
	_, _, reversed := run([]string{"beta", "alpha"})
	want.modules = []string{"core", "beta", "alpha"}
	want.providers = []string{"core.first", "beta.first", "beta.second", "alpha.first", "alpha.second"}
	want.contributions = slices.Clone(want.providers)
	if !reflect.DeepEqual(reversed, want) || !reflect.DeepEqual(read(first, providers), got) {
		t.Fatalf("one application's input changed another's order: reverse=%#v, first=%#v", reversed, read(first, providers))
	}
}

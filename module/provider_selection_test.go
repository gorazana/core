package module_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestProviderSelectionRejectsInseparableBindings(t *testing.T) {
	for _, kept := range []string{"sample.x", "alpha.internal"} {
		t.Run(kept, func(t *testing.T) {
			alpha := &selectionProvider{name: "alpha", bindings: []string{"sample.y", kept}}
			beta := &selectionProvider{name: "beta", bindings: []string{"sample.y"}}
			provided := map[string]string{"sample.y": "1.0"}
			var requirements []manifest.Requirement
			if kept == "sample.x" {
				provided[kept] = "1.0"
				requirements = []manifest.Requirement{selectionRequires(kept, "^1", false)}
			}
			r := module.NewRegistry(
				selectionModule(t, "alpha", provided, nil, alpha),
				selectionModule(t, "beta", map[string]string{"sample.y": "1.0"}, nil, beta),
				selectionModule(t, "client", nil, requirements),
			)
			_, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
			if got := r.Providers(cfg); len(got) != 0 {
				t.Fatalf("inseparable provider returned: %#v", got)
			}
			selectionProblem(t, r.Err(), "core.capability.inseparable", map[string]string{
				"module": "alpha", "provider": "*module_test.selectionProvider", "capability": "sample.y", "bindings": kept,
			})
			if alpha.configures+beta.configures+alpha.registers+beta.registers+alpha.boots+beta.boots != 0 {
				t.Fatal("invalid selection ran a provider")
			}
			if !errs.Is(r.Finalize(), "core.capability.inseparable") {
				t.Fatal("Finalize lost the selection error")
			}
		})
	}
}

func TestProviderSelectionRunsWholeSplitProviders(t *testing.T) {
	modules, ax, ay, by := selectionSplit(t, "1.0")
	r := module.NewRegistry(modules...)
	app, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
	providers := r.Providers(cfg)
	if !slices.Equal(providers, []foundation.ServiceProvider{ax, by}) {
		t.Fatalf("surviving providers/order = %#v", providers)
	}
	selectionRun(t, app, r, providers)
	for key, want := range map[string]string{"sample.x": "alpha-x", "sample.y": "beta-y"} {
		got, err := app.Make(key)
		if err != nil || got != want {
			t.Errorf("container %s = %v, %v; want %s", key, got, err, want)
		}
		claims := 0
		for _, provider := range providers {
			if slices.Contains(provider.(foundation.ServiceProviderWithRelations).Relationship().Bindings, key) {
				claims++
			}
		}
		if claims != 1 {
			t.Errorf("%s has %d running claims", key, claims)
		}
	}
	if ax.configures != 1 || by.configures != 1 || ay.configures+ay.registers+ay.boots != 0 {
		t.Fatal("provider Configure/Register/Boot selection disagrees")
	}
}

func TestProviderSelectionReportsAmbiguousModulesAndConfig(t *testing.T) {
	modules, _, _, _ := selectionSplit(t, "1.0")
	r := module.NewRegistry(modules...)
	_, cfg := selectionApp(t, r, map[string]string{})
	if got := r.Providers(cfg); len(got) != 0 {
		t.Fatal("ambiguous providers returned")
	}
	problem := selectionProblem(t, r.Err(), "core.capability.ambiguous", map[string]string{"capability": "sample.y", "modules": "alpha,beta"})
	if !strings.Contains(problem.Params["config"], `"sample.y":`) || !strings.Contains(problem.Params["config"], `"<module>"`) {
		t.Fatalf("missing config selection line: %#v", problem.Params)
	}
}

func TestProviderSelectionKeepsOmittedModuleLifecycle(t *testing.T) {
	modules, ax, ay, by := selectionSplit(t, "1.0")
	wrapped := &selectionLifecycle{Module: modules[2]}
	modules[2] = wrapped
	by.register = func(app foundation.Application) {
		settings.Definitions.Add(module.For(app, "beta"), settings.Definition{Key: "beta.feature", Type: settings.TypeBool})
	}
	r := module.NewRegistry(modules...)
	app, cfg := selectionApp(t, r, map[string]string{"sample.y": "alpha"})
	providers := r.Providers(cfg)
	if !slices.Equal(providers, []foundation.ServiceProvider{ax, ay}) {
		t.Fatalf("wrong providers: %#v", providers)
	}
	selectionRun(t, app, r, providers)
	installed, ok := r.Module("beta")
	if !ok || installed != wrapped {
		t.Fatal("omitted provider removed or replaced its installed module")
	}
	if _, ok := installed.(module.Remover); !ok {
		t.Fatal("omission erased the lifecycle interface")
	}
	if by.configures+by.registers+by.boots != 0 || len(settings.Definitions.ByOwner(r, "beta")) != 0 {
		t.Fatal("omitted module provider ran or contributed")
	}
}

func TestProviderSelectionValidatesExactInputTypesAndEntries(t *testing.T) {
	for _, tc := range []struct {
		name, capability, owner, reason string
		value                           any
	}{
		{name: "only provider any map", value: map[string]any{"sample.y": "beta"}},
		{name: "only provider string map", value: map[string]string{"sample.y": "beta"}},
		{name: "unknown capability", value: map[string]string{"unknown.cap": "beta"}, capability: "unknown.cap", owner: "beta", reason: "unknown_capability"},
		{name: "uninstalled module", value: map[string]string{"sample.y": "absent"}, capability: "sample.y", owner: "absent", reason: "not_installed"},
		{name: "non provider", value: map[string]string{"sample.y": "client"}, capability: "sample.y", owner: "client", reason: "not_a_provider"},
		{name: "wrong value", value: map[string]any{"sample.y": 123}, capability: "sample.y", reason: "bad_type"},
		{name: "wrong map", value: map[string]int{"sample.y": 123}, reason: "bad_type"},
		{name: "not a map", value: "beta", reason: "bad_type"},
		{name: "nil value", value: nil, reason: "bad_type"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			provider := &selectionProvider{name: "beta", bindings: []string{"sample.y"}}
			r := module.NewRegistry(selectionModule(t, "client", nil, nil), selectionModule(t, "beta", map[string]string{"sample.y": "1.0"}, nil, provider))
			app, cfg := selectionApp(t, r, tc.value)
			got := r.Providers(cfg)
			if tc.reason == "" {
				if !slices.Equal(got, []foundation.ServiceProvider{provider}) {
					t.Fatalf("redundant valid selection changed providers: %#v; %v", got, r.Err())
				}
				selectionRun(t, app, r, got)
				return
			}
			selectionProblem(t, r.Err(), "core.capability.selection", map[string]string{"capability": tc.capability, "module": tc.owner, "reason": tc.reason})
			if len(got) != 0 || provider.configures != 0 {
				t.Fatal("invalid selection returned or configured providers")
			}
		})
	}
}

func TestProviderSelectionChecksOwnUseDeclarationsAndVersions(t *testing.T) {
	for _, selected := range []bool{false, true} {
		t.Run(fmt.Sprintf("missing requires selected=%v", selected), func(t *testing.T) {
			modules, ax, _, _ := selectionSplit(t, "1.0")
			ax.dependencies = []string{"sample.y"}
			r := module.NewRegistry(modules...)
			selection := map[string]string{}
			if selected {
				selection["sample.y"] = "beta"
			}
			_, cfg := selectionApp(t, r, selection)
			r.Providers(cfg)
			selectionProblem(t, r.Err(), "core.capability.undeclared", map[string]string{"module": "alpha", "capability": "sample.y", "reason": "not_in_requires"})
		})
	}
	t.Run("replacement must satisfy own use", func(t *testing.T) {
		modules, ax, ay, _ := selectionSplit(t, "2.0")
		ax.dependencies = []string{"sample.y"}
		modules[1] = selectionModule(t, "alpha", map[string]string{"sample.x": "1.0", "sample.y": "1.0"}, []manifest.Requirement{selectionRequires("sample.y", "^1", false)}, ax, ay)
		r := module.NewRegistry(modules...)
		_, cfg := selectionApp(t, r, map[string]string{"sample.y": "beta"})
		r.Providers(cfg)
		selectionProblem(t, r.Err(), "core.capability.version", map[string]string{"module": "alpha", "capability": "sample.y", "range": "^1", "provider_module": "beta", "version": "2.0"})
	})
	t.Run("same module does not form a dependency cycle", func(t *testing.T) {
		provider := &selectionProvider{name: "core", bindings: []string{"workspace.registry"}}
		reader := &selectionProvider{name: "workspace", dependencies: []string{"workspace.registry"}}
		r := module.NewRegistry(selectionModule(t, "core", map[string]string{"workspace.registry": "1.0"}, []manifest.Requirement{selectionRequires("workspace.registry", "^1", false)}, provider, reader))
		app, cfg := selectionApp(t, r, map[string]any{})
		providers := r.Providers(cfg)
		if !slices.Equal(providers, []foundation.ServiceProvider{provider, reader}) {
			t.Fatalf("own use order = %#v, %v", providers, r.Err())
		}
		selectionRun(t, app, r, providers)
	})
	t.Run("a provider's own binding needs no requirement", func(t *testing.T) {
		provider := &selectionProvider{name: "alpha", bindings: []string{"sample.x"}, dependencies: []string{"sample.x"}}
		r := module.NewRegistry(selectionModule(t, "alpha", map[string]string{"sample.x": "1.0"}, nil, provider))
		app, cfg := selectionApp(t, r, map[string]any{})
		selectionRun(t, app, r, r.Providers(cfg))
	})
}

type selectionRouteTable struct {
	route.Route
	infos []contractshttp.Info
}

func (r *selectionRouteTable) GetRoutes() []contractshttp.Info { return slices.Clone(r.infos) }

func TestProviderSelectionOmitsSettingsAndRoutesWithProvider(t *testing.T) {
	modules, ax, ay, _ := selectionSplit(t, "1.0")
	table := &selectionRouteTable{}
	routes := extension.Define[func(route.Router)]("core.routes", extension.Options[func(route.Router)]{Keys: extension.Unkeyed})
	for _, entry := range []struct {
		provider *selectionProvider
		key      string
	}{{ax, "alpha.x"}, {ay, "alpha.y"}} {
		entry.provider.register = func(app foundation.Application) {
			settings.Definitions.Add(module.For(app, "alpha"), settings.Definition{Key: entry.key, Type: settings.TypeBool})
			routes.Add(module.For(app, "alpha"), func(route.Router) {
				table.infos = append(table.infos, contractshttp.Info{Method: "GET", Path: "/" + entry.key, Name: entry.key})
			})
		}
	}
	r := module.NewRegistry(modules...)
	app, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
	app.Instance(binding.Route, table)
	providers := r.Providers(cfg)
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	for _, provider := range providers {
		provider.Register(app)
	}
	for _, callback := range routes.All(r) {
		callback(table)
	}
	for _, provider := range providers {
		provider.Boot(app)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	definitions := settings.Definitions.All(r)
	if len(definitions) != 1 || definitions[0].Key != "alpha.x" || len(routes.All(r)) != 1 {
		t.Fatalf("omitted contributions survived: settings=%#v routes=%d", definitions, len(routes.All(r)))
	}
	if _, err := r.NamedRoute("alpha.x"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.NamedRoute("alpha.y"); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("omitted route exists: %v", err)
	}
}

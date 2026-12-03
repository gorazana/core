package module_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func TestProviderSelectionConfiguresOnlySurvivorsAndRejectsSelectionEdits(t *testing.T) {
	for _, mutate := range []string{"replace", "in place"} {
		t.Run(mutate, func(t *testing.T) {
			modules, _, ay, by := selectionSplit(t, "1.0")
			by.configure = func(cfg config.Config) error {
				if mutate == "replace" {
					cfg.Add("core.capabilities", map[string]string{"sample.y": "alpha"})
				} else {
					cfg.Get("core.capabilities").(map[string]any)["sample.y"] = "alpha"
				}
				return nil
			}
			r := selectionRegistry(modules...)
			_, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
			if got := r.Providers(cfg); len(got) != 0 {
				t.Fatalf("mutated selection returned providers: %#v", got)
			}
			if mutate == "replace" {
				// R19 refuses a foreign Add before it changes the application.
				selectionProblem(t, r.Err(), "core.config.foreign_write", map[string]string{"module": "beta", "key": "core.capabilities", "owner": "application"})
			} else {
				selectionProblem(t, r.Err(), "core.capability.selection", map[string]string{"module": "beta", "capability": "sample.y", "reason": "changed_by_configurer"})
			}
			if ay.configures != 0 || by.configures != 1 {
				t.Fatal("wrong configurer ran")
			}
		})
	}
	t.Run("configure cause is preserved and never retried", func(t *testing.T) {
		sentinel := errors.New("configuration sentinel")
		provider := &selectionProvider{name: "alpha", configure: func(config.Config) error { return sentinel }}
		r := selectionRegistry(selectionModule(t, "alpha", nil, nil, provider))
		_, cfg := selectionApp(t, r, map[string]any{})
		if len(r.Providers(cfg)) != 0 || !errors.Is(r.Err(), sentinel) {
			t.Fatalf("configure error lost: %v", r.Err())
		}
		if len(r.Providers(cfg)) != 0 || provider.configures != 1 || !errors.Is(r.Finalize(), sentinel) {
			t.Fatal("failed configuration was retried or cause lost")
		}
	})
}

func TestProviderSelectionIntegrationFixpointAndDeclarations(t *testing.T) {
	for _, present := range []bool{false, true} {
		t.Run(fmt.Sprintf("available=%v", present), func(t *testing.T) {
			integration := &selectionIntegration{selectionProvider: &selectionProvider{name: "adapter", bindings: []string{"alpha.adapter"}}, needs: []string{"sample.y"}}
			modules := []module.Module{selectionModule(t, "alpha", nil, []manifest.Requirement{selectionRequires("sample.y", "^1", true)}, integration)}
			if present {
				modules = append(modules, selectionModule(t, "beta", map[string]string{"sample.y": "1.0"}, nil, &selectionProvider{name: "beta", bindings: []string{"sample.y"}}))
			}
			r := selectionRegistry(modules...)
			app, cfg := selectionApp(t, r, map[string]any{})
			providers := r.Providers(cfg)
			if slices.Contains(providers, foundation.ServiceProvider(integration)) != present {
				t.Fatalf("integration inclusion = %#v, %v", providers, r.Err())
			}
			selectionRun(t, app, r, providers)
			if (integration.configures == 1) != present || (integration.registers == 1) != present || (integration.boots == 1) != present {
				t.Fatal("integration lifecycle did not match availability")
			}
		})
	}
	for _, required := range []bool{false, true} {
		t.Run(fmt.Sprintf("two integration chain required=%v", required), func(t *testing.T) {
			first := &selectionIntegration{selectionProvider: &selectionProvider{name: "alpha", bindings: []string{"sample.x"}, dependencies: []string{"sample.y"}}, needs: []string{"sample.y"}}
			second := &selectionIntegration{selectionProvider: &selectionProvider{name: "alpha-y", bindings: []string{"sample.y"}, dependencies: []string{"sample.z"}}, needs: []string{"sample.z"}}
			modules := []module.Module{
				selectionModule(t, "alpha", map[string]string{"sample.x": "1.0", "sample.y": "1.0"}, []manifest.Requirement{selectionRequires("sample.y", "^1", true), selectionRequires("sample.z", "^1", true)}, first, second),
			}
			if required {
				modules = append(modules, selectionModule(t, "client", nil, []manifest.Requirement{selectionRequires("sample.x", "^1", false)}))
			}
			r := selectionRegistry(modules...)
			app, cfg := selectionApp(t, r, map[string]any{})
			providers := r.Providers(cfg)
			if len(providers) != 0 || first.configures+second.configures != 0 {
				t.Fatal("integration fixpoint left a provider active")
			}
			if required {
				selectionProblem(t, r.Err(), "core.capability.missing", map[string]string{"module": "client", "capability": "sample.x"})
			} else {
				selectionRun(t, app, r, providers)
			}
		})
	}
	for _, declared := range []bool{false, true} {
		t.Run(fmt.Sprintf("not optional declared=%v", declared), func(t *testing.T) {
			integration := &selectionIntegration{selectionProvider: &selectionProvider{name: "alpha"}, needs: []string{"sample.y"}}
			var requirements []manifest.Requirement
			if declared {
				requirements = []manifest.Requirement{selectionRequires("sample.y", "^1", false)}
			}
			r := selectionRegistry(selectionModule(t, "alpha", nil, requirements, integration))
			_, cfg := selectionApp(t, r, map[string]any{})
			r.Providers(cfg)
			selectionProblem(t, r.Err(), "core.capability.undeclared", map[string]string{"module": "alpha", "capability": "sample.y", "reason": "integration_not_optional"})
		})
	}
}

func TestProviderSelectionAggregatesDeterministicallyWithoutMutatingInputs(t *testing.T) {
	t.Run("ordered independent errors", func(t *testing.T) {
		var diagnostics []string
		for range 2 {
			first := &selectionProvider{name: "foreign", bindings: []string{"sample.y"}}
			second := &selectionProvider{name: "reader", dependencies: []string{"missing.capability"}}
			inputProviders := []foundation.ServiceProvider{first, second}
			modules := []module.Module{
				selectionModule(t, "zeta", map[string]string{"sample.x": "1.0"}, nil),
				selectionModule(t, "client", nil, []manifest.Requirement{selectionRequires("missing.capability", "^1", false)}),
				selectionModule(t, "beta", map[string]string{"sample.y": "1.0"}, nil, &selectionProvider{name: "beta", bindings: []string{"sample.y"}}),
				&selectionDirectModule{metadata: selectionModule(t, "alpha", nil, nil).Manifest(), providers: inputProviders},
			}
			before := make([][]byte, len(modules))
			for i, m := range modules {
				before[i], _ = json.Marshal(m.Manifest())
			}
			r := selectionRegistry(modules...)
			_, cfg := selectionApp(t, r, map[string]any{})
			if len(r.Providers(cfg)) != 0 {
				t.Fatal("invalid declarations returned providers")
			}
			var got []string
			for _, problem := range selectionErrors(r.Err()) {
				if strings.HasPrefix(problem.Code, "core.capability.") {
					got = append(got, strings.Join([]string{problem.Params["module"], problem.Params["capability"], problem.Params["reason"]}, ":"))
				}
			}
			want := []string{"alpha:sample.y:not_in_provides", "alpha:missing.capability:not_in_requires", "client:missing.capability:", "zeta:sample.x:not_bound"}
			if !slices.Equal(got, want) {
				t.Fatalf("diagnostic order = %v; want %v; %v", got, want, r.Err())
			}
			for _, code := range []string{"core.capability.undeclared", "core.capability.missing"} {
				if !errs.Is(r.Err(), code) {
					t.Fatal(code)
				}
			}
			diagnostics = append(diagnostics, r.Err().Error())
			for i, m := range modules {
				after, _ := json.Marshal(m.Manifest())
				if string(after) != string(before[i]) {
					t.Fatal("registry mutated manifest")
				}
			}
			if !slices.Equal(inputProviders, []foundation.ServiceProvider{first, second}) || !slices.Equal(first.bindings, []string{"sample.y"}) || !slices.Equal(second.dependencies, []string{"missing.capability"}) {
				t.Fatal("registry mutated provider input")
			}
		}
		if diagnostics[0] != diagnostics[1] {
			t.Fatalf("diagnostics vary across runs:\n%s\n%s", diagnostics[0], diagnostics[1])
		}
	})
	for _, owner := range []string{"alpha", "beta"} {
		t.Run("isolated "+owner, func(t *testing.T) {
			t.Parallel()
			modules, _, _, _ := selectionSplit(t, "1.0")
			r := selectionRegistry(modules...)
			app, cfg := selectionApp(t, r, map[string]string{"sample.y": owner})
			selectionRun(t, app, r, r.Providers(cfg))
			got, err := app.Make("sample.y")
			if err != nil || got != owner+"-y" {
				t.Fatalf("application selection leaked: %v %v", got, err)
			}
		})
	}
}

func TestProviderSelectionCachesInstancesAndConfiguration(t *testing.T) {
	modules, ax, _, by := selectionSplit(t, "1.0")
	r := selectionRegistry(modules...)
	app, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
	first := r.Providers(cfg)
	want := []foundation.ServiceProvider{ax, by}
	if !slices.Equal(first, want) {
		t.Fatalf("first providers = %#v, %v", first, r.Err())
	}
	first[0] = nil
	cfg.Add("core.capabilities", "changed after selection")
	second := r.Providers(cfg)
	if !slices.Equal(second, want) || ax.configures != 1 || by.configures != 1 {
		t.Fatal("second call recomputed, exposed storage, or reconfigured")
	}
	selectionRun(t, app, r, second)
	if !slices.Equal(r.Providers(cfg), want) {
		t.Fatal("finalized read lost first result")
	}
	t.Run("first call after finalization is rejected", func(t *testing.T) {
		provider := &selectionProvider{name: "alpha"}
		late := selectionRegistry(selectionModule(t, "alpha", nil, nil, provider))
		_, cfg := selectionApp(t, late, map[string]any{})
		if err := late.Finalize(); !errs.Is(err, "core.module.invalid_provider") {
			t.Fatalf("finalization accepted skipped provider selection: %v", err)
		}
		if len(late.Providers(cfg)) != 0 || provider.configures != 0 || !errs.Is(late.Err(), "core.module.finalized") {
			t.Fatalf("late selection mutated frozen registry: %v", late.Err())
		}
	})
}

func TestProviderSelectionAllowsAllBindingsSelectedAway(t *testing.T) {
	losing := &selectionProvider{name: "alpha", bindings: []string{"sample.x", "sample.y"}}
	winner := &selectionProvider{name: "beta", bindings: []string{"sample.x", "sample.y"}}
	provided := map[string]string{"sample.x": "1.0", "sample.y": "1.0"}
	r := selectionRegistry(selectionModule(t, "alpha", provided, nil, losing), selectionModule(t, "beta", provided, nil, winner))
	app, cfg := selectionApp(t, r, map[string]string{"sample.x": "beta", "sample.y": "beta"})
	providers := r.Providers(cfg)
	if !slices.Equal(providers, []foundation.ServiceProvider{winner}) {
		t.Fatalf("all-selected-away provider was treated as inseparable: %#v, %v", providers, r.Err())
	}
	selectionRun(t, app, r, providers)
	if losing.configures+losing.registers+losing.boots != 0 {
		t.Fatal("losing whole provider ran")
	}
}

func TestProviderSelectionRejectsEvenRestoredConfigurerMutation(t *testing.T) {
	modules, ax, _, by := selectionSplit(t, "1.0")
	ax.configure = func(cfg config.Config) error {
		cfg.Get("core.capabilities").(map[string]any)["sample.y"] = "alpha"
		return nil
	}
	by.configure = func(cfg config.Config) error {
		cfg.Get("core.capabilities").(map[string]any)["sample.y"] = "beta"
		return nil
	}
	r := selectionRegistry(modules...)
	_, cfg := selectionApp(t, r, map[string]any{"sample.y": "beta"})
	if len(r.Providers(cfg)) != 0 || ax.configures != 1 || by.configures != 1 {
		t.Fatalf("mutation did not fail closed after both configurers: %v", r.Err())
	}
	selectionProblem(t, r.Err(), "core.capability.selection", map[string]string{"module": "alpha", "capability": "sample.y", "reason": "changed_by_configurer"})
}

func TestProviderSelectionValidatesOmittedIntegrationDeclarations(t *testing.T) {
	for _, declared := range []bool{false, true} {
		t.Run(fmt.Sprintf("declared=%v", declared), func(t *testing.T) {
			omitted := &selectionIntegration{selectionProvider: &selectionProvider{name: "alpha", bindings: []string{"sample.y"}}, needs: []string{"sample.z"}}
			winner := &selectionProvider{name: "beta", bindings: []string{"sample.y", "sample.z"}}
			var requirements []manifest.Requirement
			if declared {
				requirements = []manifest.Requirement{selectionRequires("sample.z", "^1", false)}
			}
			r := selectionRegistry(selectionModule(t, "alpha", map[string]string{"sample.y": "1.0"}, requirements, omitted), selectionModule(t, "beta", map[string]string{"sample.y": "1.0", "sample.z": "1.0"}, nil, winner))
			_, cfg := selectionApp(t, r, map[string]string{"sample.y": "beta"})
			if len(r.Providers(cfg)) != 0 {
				t.Fatal("invalid omitted integration returned providers")
			}
			selectionProblem(t, r.Err(), "core.capability.undeclared", map[string]string{"module": "alpha", "capability": "sample.z", "reason": "integration_not_optional"})
			if omitted.configures+omitted.registers+omitted.boots+winner.configures+winner.registers+winner.boots != 0 {
				t.Fatal("invalid declaration allowed a provider lifecycle")
			}
		})
	}
}

func TestProviderSelectionRejectsDuplicateOwnClaims(t *testing.T) {
	first := &selectionProvider{name: "first", bindings: []string{"sample.x"}}
	second := &selectionProvider{name: "second", bindings: []string{"sample.x"}}
	r := selectionRegistry(selectionModule(t, "alpha", map[string]string{"sample.x": "1.0"}, nil, first, second))
	_, cfg := selectionApp(t, r, map[string]any{})
	if len(r.Providers(cfg)) != 0 || first.configures+second.configures != 0 {
		t.Fatal("duplicate claims allowed providers to run")
	}
	selectionProblem(t, r.Err(), "core.capability.undeclared", map[string]string{"module": "alpha", "capability": "sample.x", "reason": "bound_twice"})
}

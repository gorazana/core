package module

import (
	"reflect"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
)

func TestDescribeModulesReportsOptionalAndRuntimeDependencies(t *testing.T) {
	items := []Module{
		Definition{Key: "alpha", Catalogue: CatalogueMetadata{RuntimeRequires: []string{"beta.runtime"}, SoftBindings: []string{"gamma.extra", "beta.optional", "framework.optional"}}, Services: []foundation.ServiceProvider{
			provider{relations: binding.Relationship{Bindings: []string{"alpha.service"}, Dependencies: []string{"framework.config"}}},
			optionalProvider{provider: provider{relations: binding.Relationship{Dependencies: []string{"gamma.service", "alpha.service"}}}, requires: []string{"gamma.service"}},
		}},
		Definition{Key: "beta", Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"beta.runtime", "beta.optional"}}}}},
		Definition{Key: "gamma", Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"gamma.service", "gamma.extra"}}}}},
		Definition{Key: "core", Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"framework.config", "framework.optional"}}}}},
	}
	got := DescribeModules(items)
	if len(got) != 4 || !reflect.DeepEqual(got[0].Requires, []string{"beta"}) || !reflect.DeepEqual(got[0].Enhances, []string{"gamma"}) {
		t.Fatalf("module classes = %+v", got)
	}
	r := New("alpha", "beta", "gamma", "core")
	r.SetDescriptors(items)
	snapshots, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	bindings := DescribeModuleBindings(snapshots[0], map[string]string{"alpha.service": "alpha", "beta.runtime": "beta", "beta.optional": "beta", "gamma.service": "gamma", "gamma.extra": "gamma", "framework.config": "core", "framework.optional": "core"})
	if !reflect.DeepEqual(bindings.Requires, got[0].Requires) || !reflect.DeepEqual(bindings.Enhances, got[0].Enhances) || !reflect.DeepEqual(bindings.RequiredBindings, []string{"beta.runtime", "framework.config"}) || !reflect.DeepEqual(bindings.EnhancedBindings, []string{"beta.optional", "framework.optional", "gamma.extra", "gamma.service"}) {
		t.Fatalf("manifest and enablement facts disagree: %+v, %+v", bindings, got[0])
	}
}

func TestRuntimeRequirementsNeedAnEnabledProvider(t *testing.T) {
	modules := []Module{Definition{Key: "alpha", Catalogue: CatalogueMetadata{RuntimeRequires: []string{"beta.runtime", "framework.config"}}}}
	missing := []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{"alpha.service"}}}}
	if err := ValidateRuntimeRequirements(modules, missing, "framework.config"); err == nil || !strings.Contains(err.Error(), "alpha") || !strings.Contains(err.Error(), "beta.runtime") {
		t.Fatalf("missing runtime binding not attributed: %v", err)
	}
	available := append(missing, provider{relations: binding.Relationship{Bindings: []string{"beta.runtime"}}})
	if err := ValidateRuntimeRequirements(modules, available, "framework.config"); err != nil {
		t.Fatal(err)
	}
	optional := append(missing, optionalProvider{provider: provider{relations: binding.Relationship{Bindings: []string{"beta.runtime"}}}, requires: []string{"uninstalled.gate"}})
	if err := ValidateRuntimeRequirements(modules, EnabledProviders(optional), "framework.config"); err == nil {
		t.Fatal("a disabled optional provider satisfied a mandatory runtime binding")
	}
	if err := ValidateRuntimeRequirements([]Module{Definition{Key: "alpha"}}, nil); err != nil {
		t.Fatalf("a module without runtime requirements must remain valid: %v", err)
	}
}

func TestModuleGraphRegistrationAndReadsCopyBothRelationClasses(t *testing.T) {
	r := New("alpha")
	input := []corecontracts.ModuleInfo{{Key: "alpha", Requires: []string{"beta"}, Enhances: []string{"gamma"}}}
	r.SetModules(input)
	input[0].Requires[0], input[0].Enhances[0] = "changed", "changed"
	first := r.ModuleList()
	if first[0].Requires[0] != "beta" || first[0].Enhances[0] != "gamma" {
		t.Fatal("caller changed the registered graph")
	}
	first[0].Requires[0], first[0].Enhances[0] = "changed", "changed"
	again := r.ModuleList()
	if again[0].Requires[0] != "beta" || again[0].Enhances[0] != "gamma" {
		t.Fatal("caller changed a later graph read")
	}
}

func TestSecurityContractRuntimeGraphTracksTheSelectedProvider(t *testing.T) {
	for _, key := range []string{"access", "fakeauth"} {
		items := []Module{
			Definition{Key: key, Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Bindings: []string{corecontracts.LandlordAccountsBinding}}}}},
			Definition{Key: "tenancy", Services: []foundation.ServiceProvider{provider{relations: binding.Relationship{Dependencies: []string{corecontracts.LandlordAccountsBinding}}}}},
		}
		got := DescribeModules(items)
		if !reflect.DeepEqual(got[1].Requires, []string{key}) {
			t.Fatalf("runtime graph lost selected provider: %+v", got)
		}
		r := New(key, "tenancy")
		r.SetDescriptors(items)
		if err := r.Validate(); err != nil {
			t.Fatal(err)
		}
	}
}

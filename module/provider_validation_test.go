package module

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
)

type finalBindingProvider struct {
	bindings     []string
	dependencies []string
	registered   []string
}

func (p *finalBindingProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: slices.Clone(p.bindings), Dependencies: slices.Clone(p.dependencies)}
}
func (p *finalBindingProvider) Register(app foundation.Application) {
	for _, key := range p.registered {
		app.Instance(key, struct{}{})
	}
}
func (*finalBindingProvider) Boot(foundation.Application) {}

func finalDeclaredModule(raw []byte) Module {
	var declaration struct {
		Provides []struct {
			Capability string `json:"capability"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(raw, &declaration); err != nil {
		return New(raw)
	}
	provider := &finalBindingProvider{}
	for _, provided := range declaration.Provides {
		provider.bindings = append(provider.bindings, provided.Capability)
	}
	return New(raw, provider)
}

func TestRegistryFinalCapabilityNeedsItsProviderRelationship(t *testing.T) {
	r := finalRegistry(New(finalManifest("alpha", `,"provides":[{"capability":"alpha.reader","version":"1.0"}]`), &finalBindingProvider{bindings: []string{"alpha.other"}}))
	r.Providers(finalConfig{})
	if err := r.Err(); !errs.Is(err, "core.capability.undeclared") {
		t.Fatalf("manifest claim has no matching provider relationship: %v", err)
	}
}

func TestRegistryFinalCapabilityMustActuallyBeRegistered(t *testing.T) {
	for _, register := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "registered"}[register], func(t *testing.T) {
			provider := &finalBindingProvider{bindings: []string{"alpha.reader"}}
			if register {
				provider.registered = []string{"alpha.reader"}
			}
			r := finalRegistry(New(finalManifest("alpha", `,"provides":[{"capability":"alpha.reader","version":"1.0"}]`), provider))
			app := newFinalApp()
			Bind(app, r)
			providers := r.Providers(frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")))
			if err := r.Err(); err != nil {
				t.Fatal(err)
			}
			for _, selected := range providers {
				selected.Register(app)
			}
			err := r.Finalize()
			if register && err != nil {
				t.Fatalf("registered capability rejected: %v", err)
			}
			if !register && !errs.Is(err, "core.module.unregistered_binding") {
				t.Fatalf("unregistered capability accepted: %v", err)
			}
		})
	}
}

func TestRegistryFinalProviderDependenciesUseActualFrameworkBindings(t *testing.T) {
	for _, register := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing at finalization", true: "framework registers after Bind"}[register], func(t *testing.T) {
			provider := &finalBindingProvider{dependencies: []string{"framework.external"}}
			r := finalRegistry(New(finalManifest("alpha", ""), provider))
			app := &finalBindingOnlyApp{finalApp: newFinalApp()}
			// Goravel runs WithConfig and Bind before framework providers Register.
			Bind(app, r)
			r.Providers(frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")))
			if err := r.Err(); err != nil {
				t.Errorf("Bind rejected a dependency before providers could register: %v", err)
			}
			if register {
				app.Instance("framework.external", struct{}{})
			}
			err := r.Finalize()
			if register && err != nil {
				t.Fatalf("registered framework dependency retained a stale boot error: %v", err)
			}
			if !register && !errs.Is(err, "core.module.unregistered_binding") {
				t.Fatalf("missing relationship dependency accepted: %v", err)
			}
			if app.resolved != 0 {
				t.Fatalf("binding validation resolved %d services", app.resolved)
			}
		})
	}
}

type finalBindingOnlyApp struct {
	*finalApp
	resolved int
}

func (a *finalBindingOnlyApp) Make(key any) (any, error) {
	a.resolved++
	return a.finalApp.Make(key)
}

type finalEntitlements struct {
	contracts.Entitlements
	allowed bool
	panics  bool
}

func (e *finalEntitlements) ModuleEnabled(context.Context, string) bool {
	if e.panics {
		panic("private entitlement failure")
	}
	return e.allowed
}

type finalErrorApp struct{ *finalApp }

func (a finalErrorApp) Make(key any) (any, error) {
	if key == contracts.EntitlementsBinding {
		return nil, errors.New("private resolver failure")
	}
	return a.finalApp.Make(key)
}

func TestRegistryFinalEnablementFailsClosedForInvalidService(t *testing.T) {
	for _, tc := range []struct {
		name    string
		service any
		want    bool
	}{
		{"allowed", &finalEntitlements{allowed: true}, true},
		{"denied", &finalEntitlements{}, false},
		{"wrong type", struct{}{}, false},
		{"nil", nil, false},
		{"typed nil", (*finalEntitlements)(nil), false},
		{"panic", &finalEntitlements{panics: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := finalRegistry(finalModule("alpha"))
			app := newFinalApp()
			Bind(app, r)
			app.Instance(contracts.EntitlementsBinding, tc.service)
			if err := r.Finalize(); err != nil {
				t.Fatal(err)
			}
			if got := r.Enabled(context.Background(), "alpha"); got != tc.want {
				t.Fatalf("enablement = %v; want %v", got, tc.want)
			}
		})
	}
	r := finalRegistry(finalModule("alpha"))
	app := finalErrorApp{newFinalApp()}
	Bind(app, r)
	app.Instance(contracts.EntitlementsBinding, struct{}{})
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	if r.Enabled(context.Background(), "alpha") {
		t.Fatal("errored service resolution enabled a module")
	}
}

func TestRegistryFinalEnablementRequiresFinalization(t *testing.T) {
	r := finalRegistry(finalModule("alpha"))
	app := newFinalApp()
	Bind(app, r)
	for _, owner := range []string{"core", "alpha"} {
		if r.Enabled(context.Background(), owner) {
			t.Errorf("unfinalized registry enabled %s", owner)
		}
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []string{"core", "alpha"} {
		if !r.Enabled(context.Background(), owner) {
			t.Errorf("finalized registry disabled %s without an entitlement provider", owner)
		}
	}
}

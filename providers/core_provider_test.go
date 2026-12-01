package providers

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
)

type registryProviderConfig struct{ config.Config }

func (registryProviderConfig) GetString(_ string, fallback ...string) string {
	if len(fallback) > 0 {
		return fallback[0]
	}
	return ""
}

type registryProviderApp struct {
	foundation.Application
	container *frameworkfoundation.Container
	makeError error
}

func (a *registryProviderApp) Make(key any) (any, error) {
	if a.makeError != nil {
		return nil, a.makeError
	}
	return a.container.Make(key)
}
func (a *registryProviderApp) MakeConfig() config.Config { return registryProviderConfig{} }
func (a *registryProviderApp) Instance(key, value any)   { a.container.Instance(key, value) }
func (a *registryProviderApp) Fresh(keys ...any)         { a.container.Fresh(keys...) }
func (a *registryProviderApp) Bindings() []any           { return a.container.Bindings() }
func (a *registryProviderApp) Singleton(key any, callback func(foundation.Application) (any, error)) {
	a.container.Singleton(key, callback)
}

func registryProviderApplication(t *testing.T) *registryProviderApp {
	t.Helper()
	app := &registryProviderApp{container: frameworkfoundation.NewContainer()}
	previous := frameworkfoundation.App
	frameworkfoundation.App = app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	return app
}

func TestCoreProviderRegistersIntoItsExplicitApplication(t *testing.T) {
	defaultApp := registryProviderApplication(t)
	explicitApp := &registryProviderApp{container: frameworkfoundation.NewContainer()}
	defaultRegistry, explicitRegistry := module.New("core"), module.New("core")
	defaultApp.Instance("core.modules", defaultRegistry)
	explicitApp.Instance("core.modules", explicitRegistry)
	(&CoreProvider{}).Register(explicitApp)
	if !explicitRegistry.HasCommand("module:describe") || defaultRegistry.HasCommand("module:describe") {
		t.Fatal("provider contributions used the default application rather than its explicit application")
	}
	if !slices.Contains((&CoreProvider{}).Relationship().Bindings, "core.modules") {
		t.Fatal("provider relationship does not declare the module registry binding")
	}
}

func TestCoreProviderCapturesWorkspaceValidationRegistry(t *testing.T) {
	firstApp := registryProviderApplication(t)
	secondApp := &registryProviderApp{container: frameworkfoundation.NewContainer()}
	firstRegistry, secondRegistry := module.New("core", "alpha"), module.New("core", "beta")
	firstRegistry.SetDescriptors([]module.Module{module.Definition{Key: "alpha", Catalogue: module.CatalogueMetadata{Launcher: []string{"alpha"}}}})
	secondRegistry.SetDescriptors([]module.Module{module.Definition{Key: "beta", Catalogue: module.CatalogueMetadata{Launcher: []string{"beta"}}}})
	firstApp.Instance("core.modules", firstRegistry)
	secondApp.Instance("core.modules", secondRegistry)
	(&CoreProvider{}).Register(firstApp)
	frameworkfoundation.App = secondApp
	value, err := firstApp.Make(contracts.WorkspaceRegistryBinding)
	if err != nil {
		t.Fatal(err)
	}
	registry := value.(contracts.WorkspaceRegistry)
	if err := registry.Register(contracts.WorkspaceApp{Key: "alpha", Name: "Alpha", Icon: "box", Ability: "alpha.items.view"}); err != nil {
		t.Fatalf("deferred validator lost the provider's registry: %v", err)
	}
	if err := registry.Register(contracts.WorkspaceApp{Key: "beta", Name: "Beta", Icon: "box", Ability: "beta.items.view"}); err == nil {
		t.Fatal("deferred validator used another application's descriptor")
	}
}

func TestCoreProviderDoesNotAdoptAnotherApplicationsRegistry(t *testing.T) {
	defaultApp := registryProviderApplication(t)
	defaultRegistry := module.New("core", "alpha")
	defaultApp.Instance("core.modules", defaultRegistry)
	explicitApp := &registryProviderApp{container: frameworkfoundation.NewContainer()}
	(&CoreProvider{}).Register(explicitApp)
	value, err := explicitApp.Make("core.modules")
	registry, ok := value.(*module.Registry)
	if err != nil || !ok || registry == nil || registry == defaultRegistry {
		t.Fatalf("unconfigured explicit application adopted the default registry: value=%T, error=%v", value, err)
	}
	if !registry.HasCommand("module:describe") || defaultRegistry.HasCommand("module:describe") {
		t.Fatal("provider registrations leaked between application instances")
	}
}

func TestCoreProviderPreservesUnconfiguredDefaultContributions(t *testing.T) {
	app := registryProviderApplication(t)
	frameworkfoundation.App = nil
	module.Reset("core")
	fallback := module.Current()
	fallback.SetDescriptors([]module.Module{module.Definition{Key: "core", Catalogue: module.CatalogueMetadata{Launcher: []string{"core-before"}}}})
	frameworkfoundation.App = app
	t.Cleanup(func() {
		frameworkfoundation.App = nil
		module.Reset("core")
		frameworkfoundation.App = app
	})
	(&CoreProvider{}).Register(app)
	value, err := app.Make("core.modules")
	if err != nil || value != fallback || module.Current() != fallback {
		t.Fatalf("legacy preconfiguration contributions were replaced: value=%T, error=%v", value, err)
	}
	if err := fallback.ValidateWorkspaceApp(contracts.WorkspaceApp{Key: "core-before"}); err != nil {
		t.Fatalf("legacy descriptor was lost: %v", err)
	}
}

func TestCoreProviderConsumesStandaloneFallbackOnlyOnce(t *testing.T) {
	firstApp := registryProviderApplication(t)
	frameworkfoundation.App = nil
	module.Reset("core")
	fallback := module.Current()
	frameworkfoundation.App = firstApp
	t.Cleanup(func() {
		frameworkfoundation.App = nil
		module.Reset("core")
		frameworkfoundation.App = firstApp
	})
	(&CoreProvider{}).Register(firstApp)
	secondApp := &registryProviderApp{container: frameworkfoundation.NewContainer()}
	frameworkfoundation.App = secondApp
	(&CoreProvider{}).Register(secondApp)
	first, firstErr := firstApp.Make("core.modules")
	second, secondErr := secondApp.Make("core.modules")
	if firstErr != nil || secondErr != nil || first != fallback || second == fallback || first == second {
		t.Fatalf("successive defaults shared a consumed fallback: first=%T, second=%T, errors=%v/%v", first, second, firstErr, secondErr)
	}
	if err := first.(*module.Registry).Validate(); err != nil {
		t.Fatalf("second application changed first application's contributions: %v", err)
	}
	if err := second.(*module.Registry).Validate(); err != nil {
		t.Fatalf("second application's contributions are invalid: %v", err)
	}
}

func TestCoreProviderRefusesInvalidRegistryBinding(t *testing.T) {
	sentinel := errors.New("synthetic registry failure")
	for _, item := range []struct {
		name  string
		value any
		err   error
	}{
		{name: "wrong type", value: "invalid"},
		{name: "nil"},
		{name: "typed nil", value: (*module.Registry)(nil)},
		{name: "resolution failure", err: sentinel},
		{name: "same-key factory failure", err: frameworkfoundation.NewBindingNotFoundError("core.modules")},
		{name: "missing dependency", err: fmt.Errorf("dependency: %w", frameworkfoundation.NewBindingNotFoundError("core.other"))},
	} {
		t.Run(item.name, func(t *testing.T) {
			app := registryProviderApplication(t)
			app.Instance("core.modules", item.value)
			app.makeError = item.err
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				(&CoreProvider{}).Register(app)
			}()
			if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "core.modules") {
				t.Fatalf("invalid registry binding was hidden: %v", recovered)
			}
			if item.err == sentinel {
				err, ok := recovered.(error)
				if !ok || !errors.Is(err, sentinel) {
					t.Fatalf("binding failure cause was lost: %v", recovered)
				}
			}
		})
	}
}

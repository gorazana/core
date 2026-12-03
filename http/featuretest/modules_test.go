package featuretest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func fixtureModules(t *testing.T, app foundation.Application, keys ...string) {
	t.Helper()
	modules := []module.Module{featureCoreModule()}
	for _, key := range keys {
		modules = append(modules, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":"example.test/fixture","version":"0.5.0","core":"^0.8.0","title":"Fixture","summary":"Installed module fixture"}`, key))))
	}
	registry := module.NewRegistry(modules...)
	module.Bind(app, registry)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
}

func featureCoreModule() module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":%q,"core":"^0.8.0","title":"Core","summary":"Selected Core fixture"}`, module.CoreVersion)))
}

func TestModuleInstalledUsesOwningApplicationAndExplicitRebind(t *testing.T) {
	global := frameworkfoundation.App
	first, second := fakes.App(t), fakes.App(t)
	fixtureModules(t, first, "alpha")
	fixtureModules(t, second, "bravo")
	if !ModuleInstalled(first, "alpha") || ModuleInstalled(first, "bravo") || !ModuleInstalled(second, "bravo") || ModuleInstalled(second, "alpha") {
		t.Fatal("module membership crossed application containers")
	}
	if ModuleInstalled(first, "missing") {
		t.Fatal("unknown module was reported installed")
	}
	fixtureModules(t, first, "charlie")
	if ModuleInstalled(first, "alpha") || !ModuleInstalled(first, "charlie") || !ModuleInstalled(second, "bravo") {
		t.Fatal("module membership retained stale or foreign registry state")
	}
	if frameworkfoundation.App != global {
		t.Fatal("module membership changed the process application")
	}
}

func TestModuleInstalledFailsClosedForUnavailableOrInvalidRegistry(t *testing.T) {
	if ModuleInstalled(nil, "alpha") {
		t.Fatal("nil application reported a module")
	}
	for _, name := range []string{"wrong_type", "typed_nil", "factory_error", "factory_panic", "invalid_registry"} {
		t.Run(name, func(t *testing.T) {
			app := fakes.App(t)
			switch name {
			case "wrong_type":
				app.Instance("core.modules", "invalid")
			case "typed_nil":
				var registry *module.Registry
				app.Instance("core.modules", registry)
			case "factory_error":
				app.Bind("core.modules", func(foundation.Application) (any, error) {
					return nil, errors.New("synthetic private container failure")
				})
			case "factory_panic":
				app.Bind("core.modules", func(foundation.Application) (any, error) {
					panic("synthetic private container failure")
				})
			case "invalid_registry":
				declaration := module.New([]byte(`{"schema":2,"key":"alpha","package":"example.test/fixture","version":"0.5.0","core":"^0.8.0","title":"Fixture","summary":"Invalid duplicate fixture"}`))
				registry := module.NewRegistry(featureCoreModule(), declaration, declaration)
				module.Bind(app, registry)
				if registry.Finalize() == nil {
					t.Fatal("invalid fixture registry unexpectedly finalized")
				}
			}
			app.Fresh("core.modules")
			if ModuleInstalled(app, "alpha") {
				t.Fatal("unavailable or invalid registry reported a module")
			}
		})
	}
}

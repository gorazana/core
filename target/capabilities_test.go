package target

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

const fixtureModes = `[
 {"name":"local","capabilities":["store.local","app.embedded","background","device"]},
 {"name":"client","capabilities":["device"]},
 {"name":"remote-db","capabilities":["store.remote","app.embedded","background","device"]},
 {"name":"synced","capabilities":["store.local","app.embedded","background","sync","device"]}
]`

func staticManifest(key, extra string) []byte {
	return []byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.9.0","title":%q,"summary":%q%s}`, key, "example.test/"+key, key+".title", key+".summary", extra))
}

func targetModule(key, modes string) module.Module {
	return module.New(staticManifest(key, `,"kind":"target","target":{"modes":`+modes+`}`))
}

func coreModule() module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":"core","package":%q,"version":%q,"core":%q,"title":"core.title","summary":"core.summary"}`, manifest.CorePackage, module.CoreVersion, "^"+module.CoreVersion)))
}

func fixtureRegistry() *module.Registry {
	return module.NewRegistry(coreModule(), targetModule("fixture", fixtureModes))
}

func validatedOptions(t *testing.T, r *module.Registry, options Options) Options {
	t.Helper()
	if err := options.Validate(r); err != nil {
		t.Fatal(err)
	}
	return options
}

type targetApplication struct {
	foundation.Application
	cfg       config.Config
	instances map[any]any
	cached    map[any]any
}

func newTargetApplication(cfg config.Config, r *module.Registry) *targetApplication {
	app := &targetApplication{cfg: cfg, instances: map[any]any{}, cached: map[any]any{}}
	module.Bind(app, r)
	return app
}

func (a *targetApplication) Instance(key, value any) { a.instances[key] = value }
func (a *targetApplication) Make(key any) (any, error) {
	if value, ok := a.cached[key]; ok {
		return value, nil
	}
	value, ok := a.instances[key]
	if !ok {
		return nil, errors.New("binding is absent")
	}
	a.cached[key] = value
	return value, nil
}
func (a *targetApplication) MakeConfig() config.Config { return a.cfg }
func (a *targetApplication) Fresh(keys ...any) {
	for _, key := range keys {
		delete(a.cached, key)
	}
}
func (a *targetApplication) Bindings() []any {
	keys := make([]any, 0, len(a.instances))
	for key := range a.instances {
		keys = append(keys, key)
	}
	return keys
}

func TestTargetCapabilityVocabulary(t *testing.T) {
	got := []Capability{LocalStore, RemoteStore, Embedded, Background, Sync, Device}
	want := []Capability{"store.local", "store.remote", "app.embedded", "background", "sync", "device"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("target capability wire names changed: %v", got)
	}
	definition := Definition{Name: "fixture", Modes: []Mode{{Name: "local", Capabilities: got}}}
	if definition.Modes[0].Name != "local" || len(definition.Modes[0].Capabilities) != 6 {
		t.Fatalf("target mode lost its declared capabilities: %#v", definition)
	}
}

func TestTargetSelectionIsScopedAndReturnsIndependentValues(t *testing.T) {
	oneRegistry, twoRegistry := fixtureRegistry(), fixtureRegistry()
	one := newTargetApplication(testConfig(t), oneRegistry)
	two := newTargetApplication(testConfig(t), twoRegistry)
	if err := validatedOptions(t, oneRegistry, Options{Name: "fixture", Mode: "local"}).ApplyConfiguration(one); err != nil {
		t.Fatal(err)
	}
	if err := validatedOptions(t, twoRegistry, Options{Name: "fixture", Mode: "remote-db"}).ApplyConfiguration(two); err != nil {
		t.Fatal(err)
	}
	definition, selected := Current(one)
	if definition.Name != "fixture" || selected.Name != "local" || !Has(one, LocalStore) || Has(one, RemoteStore) || !Has(two, RemoteStore) || Has(two, LocalStore) {
		t.Fatalf("application target selection leaked: %#v, %#v", definition, selected)
	}
	definition.Name = "changed"
	definition.Modes[0].Name = "changed"
	definition.Modes[0].Capabilities[0] = "changed"
	selected.Capabilities[0] = "changed"
	one.cfg.Add("target.mode", "client")
	again, mode := Current(one)
	if again.Name != "fixture" || again.Modes[0].Name != "local" || mode.Name != "local" || !Has(one, LocalStore) {
		t.Fatalf("published target state changed through a caller or config: %#v, %#v", again, mode)
	}
	// A second explicit setup replaces the cached app-local value. It does not
	// retain a stale container result or modify another application's selection.
	if err := validatedOptions(t, oneRegistry, Options{Name: "fixture", Mode: "synced"}).ApplyConfiguration(one); err != nil {
		t.Fatal(err)
	}
	if !Has(one, Sync) || Has(two, Sync) {
		t.Fatal("explicit selection retained a stale cache or affected another app")
	}
}

func TestTargetSelectionFailsClosedWithoutItsRegistryAndState(t *testing.T) {
	var typedNil *targetApplication
	unselected := newTargetApplication(testConfig(t), fixtureRegistry())
	wrongState := newTargetApplication(testConfig(t), fixtureRegistry())
	wrongState.Instance("core.target", "not a target selection")
	for _, app := range []foundation.Application{nil, typedNil, unselected, wrongState} {
		definition, selected := Current(app)
		if definition.Name != "" || selected.Name != "" || Has(app, Embedded) || Has(app, Background) {
			t.Fatalf("missing state enabled target capabilities: %#v, %#v", definition, selected)
		}
	}
	r := fixtureRegistry()
	app := newTargetApplication(testConfig(t), r)
	if err := validatedOptions(t, r, Options{Name: "fixture", Mode: "local"}).ApplyConfiguration(app); err != nil {
		t.Fatal(err)
	}
	module.Bind(app, fixtureRegistry())
	if definition, mode := Current(app); definition.Name != "" || mode.Name != "" || Has(app, Embedded) {
		t.Fatal("selection survived replacement of its accepted module registry")
	}
}

func TestTargetBackendDecisionUsesDeclaredCapabilities(t *testing.T) {
	r := module.NewRegistry(coreModule(), targetModule("fixture", `[
	 {"name":"client","capabilities":["app.embedded"]},
	 {"name":"remote-shell","capabilities":["device"]}
	]`))
	app := newTargetApplication(testConfig(t), r)
	if err := validatedOptions(t, r, Options{Name: "fixture", Mode: "client"}).ApplyConfiguration(app); err != nil {
		t.Fatalf("mode name overrode embedded capability: %v", err)
	}
	called := false
	otherRegistry := module.NewRegistry(coreModule(), targetModule("fixture", `[{"name":"remote-shell","capabilities":["device"]}]`))
	other := newTargetApplication(testConfig(t), otherRegistry)
	options := Options{Name: "fixture", Mode: "remote-shell", Configure: func(config.Config) error { called = true; return nil }}
	if err := options.Validate(otherRegistry); err != nil {
		t.Fatalf("static selection of a non-embedded host failed: %v", err)
	}
	if err := options.ApplyConfiguration(other); err == nil || called || Has(other, Device) {
		t.Fatalf("non-embedded mode configured a backend: %v, callback=%t", err, called)
	}
}

func TestDefaultServerKeepsOnlyDecidedCapabilities(t *testing.T) {
	r := module.NewRegistry()
	app := newTargetApplication(testConfig(t), r)
	if err := validatedOptions(t, r, Options{}).ApplyConfiguration(app); err != nil {
		t.Fatal(err)
	}
	definition, mode := Current(app)
	if definition.Name != "web" || mode.Name != "server" || !Has(app, Embedded) || !Has(app, Background) {
		t.Fatalf("default server capabilities were lost: %#v, %#v", definition, mode)
	}
	// Store placement is not inferred from a database driver. The owner's
	// default-server placement ruling is a separate release prerequisite.
	if Has(app, LocalStore) || Has(app, RemoteStore) || Has(app, Device) || Has(app, Sync) {
		t.Fatal("default server invented an unconfigured capability")
	}
}

type selectionProvider struct{}

func (*selectionProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{"sample.reader"}}
}
func (*selectionProvider) Register(foundation.Application) {}
func (*selectionProvider) Boot(foundation.Application)     {}

func TestTargetValidationPrecedesConfiguredCapabilitySelection(t *testing.T) {
	r := module.NewRegistry(
		coreModule(),
		targetModule("fixture", fixtureModes),
		module.New(staticManifest("alpha", `,"provides":[{"capability":"sample.reader","version":"1.0"}]`), &selectionProvider{}),
		module.New(staticManifest("beta", `,"provides":[{"capability":"sample.reader","version":"1.0"}]`), &selectionProvider{}),
	)
	if !errs.Is(r.Err(), "core.capability.ambiguous") {
		t.Fatalf("fixture has no provisional selection error: %v", r.Err())
	}
	options := Options{Name: "fixture", Mode: "local"}
	if err := options.Validate(r); err != nil {
		t.Fatalf("target selection consulted provisional provider errors: %v", err)
	}
	cfg := testConfig(t)
	cfg.Add("core.capabilities", map[string]string{"sample.reader": "alpha"})
	app := newTargetApplication(cfg, r)
	r.Providers(cfg)
	if err := r.Err(); err != nil {
		t.Fatalf("provider selection did not resolve configured capabilities: %v", err)
	}
	if err := options.ApplyConfiguration(app); err != nil || !Has(app, Embedded) {
		t.Fatalf("configured target could not be selected: %v", err)
	}
}

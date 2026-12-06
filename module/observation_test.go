package module_test

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

func observationCore(providers ...foundation.ServiceProvider) module.Module {
	return module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Core observation fixture"}`), providers...)
}

func TestObserveRequiresSuccessfulFinalization(t *testing.T) {
	r := module.NewRegistry(observationCore(), selectionModule(t, "alpha", nil, nil))
	if got, err := r.Observe(); got != nil || !errs.Is(err, "core.modules.not_finalized") {
		t.Fatalf("unfinalized observation = %#v, %v", got, err)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	want := []module.Observation{{Module: "core", Points: map[string][]string{}}, {Module: "alpha", Points: map[string][]string{}}}
	if got, err := r.Observe(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("empty installed module was omitted: %#v, %v", got, err)
	}
	for _, invalid := range []*module.Registry{nil, {}} {
		if got, err := invalid.Observe(); got != nil || !errs.Is(err, "core.modules.unavailable") {
			t.Fatalf("unavailable registry observation = %#v, %v", got, err)
		}
	}
}

func TestObservePreservesDependencyAndRegistrationOrder(t *testing.T) {
	keys := extension.Define("core.observation_keys", extension.Options[string]{Key: func(v string) string { return v }})
	migrations := extension.Define("core.migrations", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	scoped := extension.Define("core.migrations.scoped", extension.Options[string]{Key: func(v string) string { return v }, Keys: extension.SharedKeys})
	unkeyed := extension.Define("core.observation_unkeyed", extension.Options[string]{Keys: extension.Unkeyed})
	alphaFirst := &selectionProvider{name: "alpha-first", dependencies: []string{"beta.reader"}, register: func(app foundation.Application) {
		registrar := module.For(app, "alpha")
		keys.Add(registrar, "alpha.z", "alpha.a")
		migrations.Add(registrar, "z_parent", "a_child")
		scoped.Add(registrar, "scoped_parent", "scoped_child")
		unkeyed.Add(registrar, "not-an-observed-key")
	}}
	alphaSecond := &selectionProvider{name: "alpha-second", register: func(app foundation.Application) {
		keys.Add(module.For(app, "alpha"), "alpha.m")
	}}
	betaProvider := &selectionProvider{name: "beta", bindings: []string{"beta.reader"}, register: func(app foundation.Application) {
		keys.Add(module.For(app, "beta"), "beta.item")
	}}
	coreProvider := &selectionProvider{name: "core", register: func(app foundation.Application) {
		keys.Add(module.For(app, "core"), "core.item")
	}}
	alpha := &selectionLifecycle{Module: selectionModule(t, "alpha", nil, []manifest.Requirement{selectionRequires("beta.reader", "^1", false)}, alphaFirst, alphaSecond)}
	beta := selectionModule(t, "beta", map[string]string{"beta.reader": "1.0"}, nil, betaProvider)
	core := observationCore(coreProvider)
	r := module.NewRegistry(alpha, core, beta)
	app, cfg := selectionApp(t, r, map[string]any{})
	running := r.Providers(cfg)
	if err := r.Err(); err != nil {
		t.Fatalf("observation fixture failed provider selection: %v", err)
	}
	wantProviders := []foundation.ServiceProvider{coreProvider, betaProvider, alphaFirst, alphaSecond}
	if !slices.Equal(running, wantProviders) {
		t.Fatalf("provider identity/order changed: %#v", running)
	}
	selectionRun(t, app, r, running)
	want := []module.Observation{
		{Module: "core", Points: map[string][]string{keys.Name(): {"core.item"}}},
		{Module: "beta", Points: map[string][]string{keys.Name(): {"beta.item"}}},
		{Module: "alpha", Points: map[string][]string{
			keys.Name():       {"alpha.z", "alpha.a", "alpha.m"},
			migrations.Name(): {"z_parent", "a_child"},
			scoped.Name():     {"scoped_parent", "scoped_child"},
		}},
	}
	for range 3 {
		if got, err := r.Observe(); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("ordered observations = %#v, %v; want %#v", got, err, want)
		}
	}
	if got, ok := r.Module("alpha"); !ok || got != alpha {
		t.Fatal("observation erased the module's concrete lifecycle value")
	}
	if !slices.Equal(alpha.Providers(), []foundation.ServiceProvider{alphaFirst, alphaSecond}) {
		t.Fatal("observation replaced declared provider instances")
	}
	for _, provider := range []*selectionProvider{coreProvider, betaProvider, alphaFirst, alphaSecond} {
		if provider.registers != 1 || provider.boots != 1 || provider.configures != 1 {
			t.Fatalf("observation reran provider methods: %+v", provider)
		}
	}
}

func TestObserveCapturesKeysOnceAndReturnsIndependentCopies(t *testing.T) {
	type item struct{ name string }
	calls := 0
	point := extension.Define("core.observation_keys", extension.Options[*item]{Key: func(value *item) string {
		calls++
		return value.name
	}})
	r := module.NewRegistry(observationCore(), selectionModule(t, "alpha", nil, nil))
	value := &item{name: "alpha.registered"}
	point.Add(r.Registrar("alpha"), value)
	value.name = "alpha.changed_after_registration"
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	want := []module.Observation{{Module: "core", Points: map[string][]string{}}, {Module: "alpha", Points: map[string][]string{point.Name(): {"alpha.registered"}}}}
	got, err := r.Observe()
	if err != nil || !reflect.DeepEqual(got, want) || calls != 1 {
		t.Fatalf("observation recomputed registered keys: %#v, %v, calls=%d", got, err, calls)
	}
	got[1].Module = "changed"
	got[1].Points[point.Name()][0] = "changed"
	got[1].Points["another.point"] = []string{"changed"}
	delete(got[1].Points, point.Name())
	if got, err := r.Observe(); err != nil || !reflect.DeepEqual(got, want) || calls != 1 {
		t.Fatalf("caller changed immutable observations: %#v, %v, calls=%d", got, err, calls)
	}
}

func TestObserveExcludesSelectedAwayProviderContributions(t *testing.T) {
	modules, ax, ay, by := selectionSplit(t, "1.0")
	keys := extension.Define("core.observation_keys", extension.Options[string]{Key: func(v string) string { return v }})
	ax.register = func(app foundation.Application) { keys.Add(module.For(app, "alpha"), "alpha.x") }
	ay.register = func(app foundation.Application) { keys.Add(module.For(app, "alpha"), "alpha.y") }
	by.register = func(app foundation.Application) { keys.Add(module.For(app, "beta"), "beta.y") }
	r := module.NewRegistry(append([]module.Module{observationCore()}, modules...)...)
	app, cfg := selectionApp(t, r, map[string]string{"sample.y": "beta"})
	selectionRun(t, app, r, r.Providers(cfg))
	want := []module.Observation{
		{Module: "core", Points: map[string][]string{}},
		{Module: "alpha", Points: map[string][]string{keys.Name(): {"alpha.x"}}},
		// R30 preserves the earlier input's priority once alpha makes it ready.
		{Module: "client", Points: map[string][]string{}},
		{Module: "beta", Points: map[string][]string{keys.Name(): {"beta.y"}}},
	}
	if got, err := r.Observe(); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("selected-away provider appeared in observations: %#v, %v", got, err)
	}
	if ay.registers != 0 || !slices.Equal(modules[1].Providers(), []foundation.ServiceProvider{ax, ay}) {
		t.Fatal("selection ran the losing provider or erased its descriptor identity")
	}
}

func TestObserveFailsClosedWithoutLosingFinalizationCauses(t *testing.T) {
	cause := errors.New("invalid contribution")
	point := extension.Define("core.observation_keys", extension.Options[string]{
		Key:      func(v string) string { return v },
		Validate: func(string, string) error { return cause },
	})
	r := module.NewRegistry(observationCore(), selectionModule(t, "alpha", nil, nil))
	point.Add(r.Registrar("alpha"), "alpha.invalid")
	if err := r.Finalize(); !errors.Is(err, cause) {
		t.Fatalf("fixture lost its validation cause: %v", err)
	}
	for range 3 {
		if got, err := r.Observe(); got != nil || !errors.Is(err, cause) || !errs.Is(err, "core.extension.invalid_item") {
			t.Fatalf("failed boot produced an observation or lost its cause: %#v, %v", got, err)
		}
	}
}

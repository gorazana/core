package module

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

func finalManifest(key, extra string) []byte {
	return []byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.2.3","core":"^0.9.0","title":%q,"summary":%q%s}`, key, "example.test/"+key, key+".title", key+".summary", extra))
}

func finalModule(key string) Module { return New(finalManifest(key, "")) }

// finalRegistry composes explicit Core metadata for each populated test app.
func finalRegistry(modules ...Module) *Registry {
	core := finalRangeModule{Module: finalModule("unused"), metadata: checkedCore(CoreVersion)}
	return NewRegistry(append([]Module{core}, modules...)...)
}

type finalProvider struct{ calls int }

func (p *finalProvider) Register(foundation.Application) { p.calls++ }
func (p *finalProvider) Boot(foundation.Application)     { p.calls++ }

type finalCustomModule struct{ Module }

func (*finalCustomModule) Marker() string { return "custom" }

// This fixture implements only the instance boundary exercised by the registry.
// It has no package state and does not resolve factories through Goravel's App.
type finalApp struct {
	foundation.Application
	instances map[any]any
	cfg       config.Config
	router    route.Route
}

func newFinalApp() *finalApp                { return &finalApp{instances: map[any]any{}} }
func (a *finalApp) Instance(key, value any) { a.instances[key] = value }
func (a *finalApp) Make(key any) (any, error) {
	value, ok := a.instances[key]
	if !ok {
		return nil, errors.New("fixture binding is absent")
	}
	return value, nil
}
func (a *finalApp) MakeConfig() config.Config { return a.cfg }
func (a *finalApp) MakeRoute() route.Route    { return a.router }
func (a *finalApp) Fresh(...any)              {}
func (a *finalApp) Bindings() []any {
	var keys []any
	for key := range a.instances {
		keys = append(keys, key)
	}
	return keys
}

type finalCachedApp struct {
	*finalApp
	cached map[any]any
}

func (a *finalCachedApp) Make(key any) (any, error) {
	if value, ok := a.cached[key]; ok {
		return value, nil
	}
	value, err := a.finalApp.Make(key)
	if err == nil {
		a.cached[key] = value
	}
	return value, err
}

func (a *finalCachedApp) Fresh(keys ...any) {
	for _, key := range keys {
		delete(a.cached, key)
	}
}

func TestRegistryFinalExplicitRebindReplacesCachedInstance(t *testing.T) {
	app := &finalCachedApp{finalApp: newFinalApp(), cached: map[any]any{}}
	first, second := finalRegistry(finalModule("alpha")), finalRegistry(finalModule("beta"))
	Bind(app, first)
	if got, err := Of(app); err != nil || got != first {
		t.Fatalf("first binding = %p, %v", got, err)
	}
	Bind(app, second)
	if got, err := Of(app); err != nil || got != second {
		t.Fatalf("rebind retained stale registry: %p, %v", got, err)
	}
}

func TestRegistryFinalModulePreservesInputValues(t *testing.T) {
	p := &finalProvider{}
	providers := []foundation.ServiceProvider{p}
	raw := finalManifest("sample", `,"storage":{"installation":["sample_rows"]}`)
	m := New(raw, providers...)
	raw[0] = '!'
	providers[0] = nil
	if got := m.Manifest(); got.Key != "sample" || len(got.Storage.Installation) != 1 {
		t.Fatalf("constructor retained caller storage: %#v", got)
	}
	gotProviders := m.Providers()
	gotProviders[0] = nil
	if got := m.Providers(); len(got) != 1 || got[0] != p || p.calls != 0 {
		t.Fatalf("provider identity or no-start construction changed: %#v, calls=%d", got, p.calls)
	}
	first := m.Manifest()
	first.Storage.Installation[0] = "changed"
	if got := m.Manifest().Storage.Installation[0]; got != "sample_rows" {
		t.Fatalf("manifest read mutated descriptor: %s", got)
	}
	custom := &finalCustomModule{Module: m}
	r := finalRegistry(custom)
	if got, ok := r.Module("sample"); !ok || got != custom {
		t.Fatalf("registry erased concrete Module: %#v, %v", got, ok)
	}
	modules := r.Modules()
	modules[1] = nil
	if got := r.Modules(); len(got) != 2 || got[0].Manifest().Key != "core" || got[1] != custom {
		t.Fatalf("Modules exposed registry slice: %#v", got)
	}
}

func TestRegistryFinalCollectsConstructorAndContributionProblems(t *testing.T) {
	r := finalRegistry(nil, New([]byte(`{"schema":1}`)), finalModule("alpha"), finalModule("alpha"))
	sentinel := errors.New("validator sentinel")
	p := extension.Define("alpha.items", extension.Options[string]{
		Key: func(item string) string { return item },
		Validate: func(_ string, item string) error {
			if strings.HasSuffix(item, ".broken") {
				return sentinel
			}
			return nil
		},
	})
	p.Add(r.Registrar("missing"), "missing.item")
	p.Add(r.Registrar("alpha"), "other.foreign", "alpha.broken", "alpha.good", "alpha.good")
	wantCodes := []string{"core.module.invalid_module", "core.module.invalid_manifest", "core.module.duplicate", "core.extension.unknown_owner", "core.extension.foreign_key", "core.extension.invalid_item", "core.extension.duplicate_key"}
	err := r.Err()
	for _, code := range wantCodes {
		if !errs.Is(err, code) {
			t.Errorf("missing %s in %v", code, err)
		}
	}
	if !errors.Is(err, sentinel) {
		t.Fatal("joined errors lost original validator cause")
	}
	before := p.All(r)
	for range 5 {
		if got := r.Err(); got == nil || got.Error() != err.Error() || !errors.Is(got, sentinel) {
			t.Fatalf("repeated error reads changed diagnostics: %v", got)
		}
		if !slices.Equal(p.All(r), before) {
			t.Fatal("validation changed contributions")
		}
	}
	first := r.Finalize()
	for range 3 {
		if got := r.Finalize(); got == nil || got.Error() != first.Error() || !errors.Is(got, sentinel) {
			t.Fatalf("repeated finalization changed diagnostics: %v", got)
		}
	}
}

func TestRegistryFinalPointIdentityAndAllIndependentDefinitions(t *testing.T) {
	r := finalRegistry(finalModule("alpha"), finalModule("beta"))
	first := extension.Define("alpha.items", extension.Options[string]{Key: func(s string) string { return s }, Keys: extension.SharedKeys})
	second := extension.Define("alpha.items", extension.Options[string]{Key: func(s string) string { return s }, Keys: extension.SharedKeys})
	first.Add(r.Registrar("alpha"), "first")
	first.Add(r.Registrar("beta"), "second")
	second.Add(r.Registrar("beta"))
	r.Registrar("alpha").Contribute(extension.Descriptor{Name: "alpha.manual", Keys: extension.Unkeyed}, nil)
	bad := extension.Define[string]("broken/name", extension.Options[string]{})
	bad.Add(r.Registrar("alpha"))
	for _, code := range []string{"core.extension.duplicate_point", "core.extension.undefined_point", "core.extension.invalid_point"} {
		if !errs.Is(r.Err(), code) {
			t.Errorf("missing %s: %v", code, r.Err())
		}
	}
	if got := first.All(r); !slices.Equal(got, []string{"first", "second"}) {
		t.Fatalf("different definition changed stored contributions: %v", got)
	}
	if !strings.Contains(r.Err().Error(), "alpha") || !strings.Contains(r.Err().Error(), "beta") {
		t.Fatalf("duplicate point error omitted owners: %v", r.Err())
	}
}

func TestRegistryFinalContributionOrderOwnershipAndCopies(t *testing.T) {
	alpha := finalDeclaredModule(finalManifest("alpha", `,"requires":[{"capability":"beta.reader","range":"^1"}]`))
	beta := finalDeclaredModule(finalManifest("beta", `,"provides":[{"capability":"beta.reader","version":"1.2"}]`))
	r := finalRegistry(alpha, beta)
	p := extension.Define("core.items", extension.Options[string]{Key: func(s string) string { return s }})
	p.Add(r.Registrar("alpha"), "alpha.first")
	p.Add(r.Registrar("beta"), "beta.first")
	p.Add(r.Registrar("core"), "units.core", "security.core")
	p.Add(r.Registrar("alpha"), "alpha.second")
	want := []string{"units.core", "security.core", "beta.first", "alpha.first", "alpha.second"}
	if got := p.All(r); !slices.Equal(got, want) {
		t.Fatalf("dependency and registration order = %v; want %v", got, want)
	}
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	list := r.Contributions(p.Name())
	list[0] = extension.Contribution{Owner: "bad", Item: "bad"}
	if got := p.All(r); !slices.Equal(got, want) {
		t.Fatalf("caller changed contribution slice: %v", got)
	}
	if got := p.ByOwner(r, "alpha"); !slices.Equal(got, []string{"alpha.first", "alpha.second"}) {
		t.Fatalf("owner projection = %v", got)
	}
	p.Add(r.Registrar("core"), "foreign.item")
	if !errs.Is(r.Err(), "core.extension.foreign_key") {
		t.Fatalf("core acquired an unreserved owner: %v", r.Err())
	}
}

func TestRegistryFinalUnkeyedKeepsDuplicatesAndRejectsNil(t *testing.T) {
	r := finalRegistry(finalModule("alpha"))
	p := extension.Define[any]("alpha.values", extension.Options[any]{Keys: extension.Unkeyed})
	p.Add(r.Registrar("alpha"), "same", "same", nil)
	if got := p.All(r); !reflect.DeepEqual(got, []any{"same", "same"}) {
		t.Fatalf("unkeyed sequence = %#v", got)
	}
	if !errs.Is(r.Err(), "core.extension.invalid_item") {
		t.Fatalf("nil contribution accepted: %v", r.Err())
	}
}

func TestRegistryFinalBindingIsApplicationLocalAndUnavailableFailsClosed(t *testing.T) {
	for _, app := range []foundation.Application{nil, newFinalApp()} {
		if _, err := Of(app); !errs.Is(err, "core.modules.unavailable") || errs.KindOf(err) != errs.Unavailable {
			t.Fatalf("missing binding = %v", err)
		}
		p := extension.Define("alpha.safe", extension.Options[string]{Key: func(s string) string { return s }})
		p.Add(For(app, "alpha"), "alpha.no_registry")
	}
	for _, value := range []any{nil, (*Registry)(nil), "wrong"} {
		app := newFinalApp()
		app.Instance("core.modules", value)
		if _, err := Of(app); !errs.Is(err, "core.modules.unavailable") {
			t.Fatalf("invalid binding %T accepted: %v", value, err)
		}
	}
	for _, key := range []string{"alpha", "beta"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			app := newFinalApp()
			r := finalRegistry(finalModule(key))
			Bind(app, r)
			if got, err := Of(app); got != r || err != nil {
				t.Fatalf("app did not retain its registry: %p %v", got, err)
			}
			p := extension.Define("core.local", extension.Options[string]{Keys: extension.Unkeyed})
			p.Add(For(app, key), key)
			if got := p.All(r); !slices.Equal(got, []string{key}) {
				t.Fatalf("application contributions leaked: %v", got)
			}
			if r.Enabled(context.Background(), "unknown") || NewRegistry().Enabled(context.Background(), key) {
				t.Fatal("unknown enablement did not fail closed")
			}
		})
	}
}

func TestRegistryFinalConcurrentReadsAndLateWritesKeepFrozenValues(t *testing.T) {
	r := finalRegistry(finalModule("alpha"))
	p := extension.Define("alpha.items", extension.Options[string]{Key: func(s string) string { return s }})
	p.Add(r.Registrar("alpha"), "alpha.first")
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 24 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				items := p.All(r)
				if !slices.Equal(items, []string{"alpha.first"}) {
					t.Errorf("frozen sequence = %v", items)
					return
				}
				items[0] = "caller.mutation"
				_ = r.Err()
			}
			if i%4 == 0 {
				p.Add(r.Registrar("alpha"), fmt.Sprintf("alpha.late%d", i))
			}
		}()
	}
	wg.Wait()
	if !errs.Is(r.Err(), "core.extension.finalized") || !slices.Equal(p.All(r), []string{"alpha.first"}) {
		t.Fatalf("late contribution changed frozen state or lost error: %v, %v", p.All(r), r.Err())
	}
}

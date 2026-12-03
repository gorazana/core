package subjects_test

import (
	"errors"
	"strings"
	"testing"

	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/subjects"
)

type resolvingApp struct {
	contractsfoundation.Application
	make func(any) (any, error)
}

func (app *resolvingApp) Make(key any) (any, error) { return app.make(key) }

type nilRegistry struct{ subject.Registry }

func TestOfRejectsUnavailableBindings(t *testing.T) {
	private := errors.New("secret container detail")
	var appPointer *resolvingApp
	var registryPointer *nilRegistry
	for _, tt := range []struct {
		name  string
		app   contractsfoundation.Application
		cause error
	}{
		{name: "nil app"},
		{name: "typed nil app", app: appPointer},
		{name: "wrong binding", app: &resolvingApp{make: func(any) (any, error) { return 1, nil }}},
		{name: "nil binding", app: &resolvingApp{make: func(any) (any, error) { return nil, nil }}},
		{name: "typed nil binding", app: &resolvingApp{make: func(any) (any, error) { return registryPointer, nil }}},
		{name: "make error", app: &resolvingApp{make: func(any) (any, error) { return nil, private }}, cause: private},
		{name: "make panic", app: &resolvingApp{make: func(any) (any, error) { panic(private) }}, cause: private},
	} {
		t.Run(tt.name, func(t *testing.T) {
			registry, err := subjects.Of(tt.app)
			if registry != nil {
				t.Fatalf("Of() returned unusable registry %#v", registry)
			}
			assertError(t, err, errs.Unavailable, "core.subjects.unavailable")
			if tt.cause != nil && !errors.Is(err, tt.cause) {
				t.Fatal("Of lost the container failure cause")
			}
			if strings.Contains(err.Error(), "secret") {
				t.Fatalf("Of exposed a container detail: %v", err)
			}
		})
	}
	want := subjects.New(source(nil, nil))
	app := &resolvingApp{make: func(key any) (any, error) {
		if key != "core.subjects" {
			t.Fatalf("Of resolved %v", key)
		}
		return want, nil
	}}
	if got, err := subjects.Of(app); err != nil || got != want {
		t.Fatalf("Of() = %#v, %v; want configured registry", got, err)
	}
}

func TestBindRequiresAnExplicitModuleRegistry(t *testing.T) {
	app := &foundation.Application{Container: foundation.NewContainer()}
	assertError(t, subjects.Bind(app), errs.Unavailable, "core.subjects.unavailable")
	if _, err := app.Make("core.subjects"); err == nil {
		t.Fatal("Bind registered subjects without an explicit module registry")
	}
	assertError(t, subjects.Bind(nil), errs.Unavailable, "core.subjects.unavailable")
}

func TestBindReadsTheApplicationsCurrentRegistry(t *testing.T) {
	global := foundation.App
	app := &foundation.Application{Container: foundation.NewContainer()}
	first := module.NewRegistry()
	module.Bind(app, first)
	stale := subjects.New(source([]subject.Type{{Kind: "core.stale"}}, nil))
	app.Instance("core.subjects", stale)
	if _, err := app.Make("core.subjects"); err != nil {
		t.Fatal(err)
	}
	if err := subjects.Bind(app); err != nil {
		t.Fatal(err)
	}
	early, err := subjects.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := early.Type("core.stale"); ok {
		t.Fatal("Bind retained a cached subjects instance")
	}
	subject.Types.Add(module.For(app, "core"), subject.Type{Kind: "core.first"})
	if _, ok := early.Type("core.first"); !ok {
		t.Fatal("an early resolution froze an empty source")
	}
	second := module.NewRegistry()
	module.Bind(app, second)
	subject.Types.Add(module.For(app, "core"), subject.Type{Kind: "core.second"})
	current, err := subjects.Of(app)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := current.Type("core.second"); !ok {
		t.Fatal("new resolution did not use the application's rebound registry")
	}
	if _, ok := current.Type("core.first"); ok {
		t.Fatal("new resolution retained the previous module registry")
	}
	if got, err := module.Of(app); err != nil || got != second {
		t.Fatalf("module.Of() = %#v, %v", got, err)
	}
	if first.Err() != nil || second.Err() != nil {
		t.Fatalf("fixture registries failed: %v / %v", first.Err(), second.Err())
	}
	if foundation.App != global {
		t.Fatal("binding changed the process application")
	}
}

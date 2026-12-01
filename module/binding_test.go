package module

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
)

type registryTestApp struct {
	foundation.Application
	container *frameworkfoundation.Container
	makeError error
}

type registryMissBarrierApp struct {
	*registryTestApp
	misses  atomic.Int32
	ready   sync.WaitGroup
	release chan struct{}
}

func (a *registryMissBarrierApp) Make(key any) (any, error) {
	value, err := a.registryTestApp.Make(key)
	if name, ok := key.(string); ok && name == "core.modules" && err != nil && a.misses.Add(1) <= 2 {
		// Both readers retain a real initial miss before either may create
		// the binding. A second lookup must observe the winning instance.
		a.ready.Done()
		<-a.release
	}
	return value, err
}

func (a *registryTestApp) Make(key any) (any, error) {
	if a.makeError != nil {
		return nil, a.makeError
	}
	return a.container.Make(key)
}
func (a *registryTestApp) Instance(key, value any) { a.container.Instance(key, value) }
func (a *registryTestApp) Fresh(keys ...any)       { a.container.Fresh(keys...) }
func (a *registryTestApp) Bindings() []any         { return a.container.Bindings() }

func registryTestApplication(t *testing.T) *registryTestApp {
	t.Helper()
	app := &registryTestApp{container: frameworkfoundation.NewContainer()}
	previousApp, previousFallback := frameworkfoundation.App, current
	previousConsumed := currentConsumed.Load()
	frameworkfoundation.App = app
	current = New("core")
	currentConsumed.Store(false)
	t.Cleanup(func() {
		frameworkfoundation.App, current = previousApp, previousFallback
		currentConsumed.Store(previousConsumed)
	})
	return app
}

func TestResetBindsRegistryAndReplacesCachedInstance(t *testing.T) {
	app := registryTestApplication(t)
	Reset("core", "first")
	first := Current()
	value, err := app.Make("core.modules")
	if err != nil || value != first {
		t.Fatalf("reset did not bind the registry: value=%T, error=%v", value, err)
	}
	Commands("first", command{name: "first:run"})
	Reset("core", "second")
	second := Current()
	value, err = app.Make("core.modules")
	if err != nil || value != second || second == first {
		t.Fatalf("reset retained a cached registry: value=%T, error=%v", value, err)
	}
	if second.HasCommand("first:run") || !first.HasCommand("first:run") {
		t.Fatal("reset reused or mutated the previous registry")
	}
	Commands("second", command{name: "second:run"})
	if !second.HasCommand("second:run") || first.HasCommand("second:run") {
		t.Fatal("legacy command wrapper did not use the replacement binding")
	}
}

func TestConcurrentFirstCurrentReturnsOneRegistry(t *testing.T) {
	app := &registryMissBarrierApp{registryTestApp: registryTestApplication(t), release: make(chan struct{})}
	app.ready.Add(2)
	frameworkfoundation.App = app
	type result struct {
		registry *Registry
		panic    any
	}
	results := make(chan result, 2)
	for range 2 {
		go func() {
			var got result
			defer func() {
				got.panic = recover()
				results <- got
			}()
			got.registry = Current()
		}()
	}
	app.ready.Wait()
	close(app.release)
	first, second := <-results, <-results
	value, err := app.Make("core.modules")
	if first.panic != nil || second.panic != nil {
		t.Fatalf("concurrent initial misses panicked: %v / %v", first.panic, second.panic)
	}
	if err != nil || first.registry == nil || first.registry != second.registry || value != first.registry {
		t.Fatalf("concurrent readers selected different registries: first=%p, second=%p, bound=%p, error=%v", first.registry, second.registry, value, err)
	}
}

func TestCurrentUsesDefaultApplicationsBinding(t *testing.T) {
	firstApp := registryTestApplication(t)
	secondApp := &registryTestApp{container: frameworkfoundation.NewContainer()}
	first, second := New("core", "first"), New("core", "second")
	firstApp.Instance("core.modules", first)
	secondApp.Instance("core.modules", second)
	current = New("core", "fallback")
	for _, item := range []struct {
		app      *registryTestApp
		registry *Registry
	}{{firstApp, first}, {secondApp, second}, {firstApp, first}} {
		frameworkfoundation.App = item.app
		if got := Current(); got != item.registry {
			t.Fatalf("Current selected another application's registry: got=%p, want=%p", got, item.registry)
		}
	}
	first.named = map[string]NamedRoute{"first.home": {Name: "first.home", Owner: "first", Path: "/first"}}
	if URL("first.home", nil) != "/first" || len(NamedRoutes()) != 1 {
		t.Fatal("route readers bypassed the current application binding")
	}
	UIRoutes("first", UIRoute{Key: "first.home"})
	if len(first.uiRoutes) != 1 || len(second.uiRoutes) != 0 || len(current.uiRoutes) != 0 {
		t.Fatal("UI route wrapper bypassed the current application binding")
	}
	APIOperations("first", APIOperation{Method: "GET", Path: "/api/first", OperationID: "first.list", Summary: "List", Status: 204})
	if _, ok := APIOperationFor("GET", "/api/first"); !ok || len(first.apiOperations) != 1 || len(current.apiOperations) != 0 {
		t.Fatal("API wrappers bypassed the current application binding")
	}
}

func TestCurrentPreservesPreconfigurationFallback(t *testing.T) {
	app := registryTestApplication(t)
	current = New("core")
	fallback := current
	Commands("core", command{name: "core:before"})
	if Current() != fallback || !fallback.HasCommand("core:before") {
		t.Fatal("unconfigured compatibility registration was lost")
	}
	if value, err := app.Make("core.modules"); err != nil || value != fallback {
		t.Fatalf("preconfiguration fallback was not adopted by its first application: value=%T, error=%v", value, err)
	}
	frameworkfoundation.App = nil
	Reset("core", "detached")
	Commands("detached", command{name: "detached:run"})
	if !Current().HasCommand("detached:run") {
		t.Fatal("compatibility registration without an application was lost")
	}
}

func TestCurrentRefusesInvalidBindings(t *testing.T) {
	sentinel := errors.New("synthetic binding failure")
	for _, item := range []struct {
		name  string
		value any
		err   error
	}{
		{name: "wrong type", value: "invalid registry"},
		{name: "nil value"},
		{name: "typed nil", value: (*Registry)(nil)},
		{name: "factory error", err: sentinel},
		{name: "same-key factory error", err: frameworkfoundation.NewBindingNotFoundError("core.modules")},
		{name: "different missing binding", err: fmt.Errorf("dependency: %w", frameworkfoundation.NewBindingNotFoundError("core.other"))},
	} {
		t.Run(item.name, func(t *testing.T) {
			app := registryTestApplication(t)
			app.Instance("core.modules", item.value)
			app.makeError = item.err
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				Current()
			}()
			if recovered == nil || !strings.Contains(fmt.Sprint(recovered), "core.modules") {
				t.Fatalf("invalid binding was hidden: %v", recovered)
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

func TestResetAfterContainerRefreshRunsBeforeRegistrations(t *testing.T) {
	app := registryTestApplication(t)
	Reset("core", "first")
	first := Current()
	Commands("first", command{name: "first:run"})
	// Goravel Refresh clears cached instances, retains bindings, and then
	// Build runs the configuration callback before provider registration.
	app.Fresh()
	Reset("core", "second")
	value, err := app.Make("core.modules")
	if err != nil || value != Current() || value == first {
		t.Fatalf("configuration did not replace the retained binding: value=%T, error=%v", value, err)
	}
	Commands("second", command{name: "second:run"})
	if Current().HasCommand("first:run") || !Current().HasCommand("second:run") {
		t.Fatal("provider registration did not use the refreshed registry")
	}
}

func TestExplicitContainerRegistriesRemainIndependent(t *testing.T) {
	firstApp := registryTestApplication(t)
	Reset("core", "first")
	first := Current()
	secondApp := &registryTestApp{container: frameworkfoundation.NewContainer()}
	frameworkfoundation.App = secondApp
	Reset("core", "second")
	second := Current()
	var done sync.WaitGroup
	for _, item := range []struct {
		app      *registryTestApp
		registry *Registry
		owner    string
	}{{firstApp, first, "first"}, {secondApp, second, "second"}} {
		done.Go(func() {
			for i := range 20 {
				value, err := item.app.Make("core.modules")
				if err != nil || value != item.registry {
					t.Errorf("explicit app resolved another registry: value=%T, error=%v", value, err)
					return
				}
				value.(*Registry).Commands(item.owner, command{name: fmt.Sprintf("%s:run%d", item.owner, i)})
			}
		})
	}
	done.Wait()
	if len(first.commands) != 20 || len(second.commands) != 20 || first.HasCommand("second:run0") || second.HasCommand("first:run0") {
		t.Fatal("explicit app registrations leaked between registries")
	}
}

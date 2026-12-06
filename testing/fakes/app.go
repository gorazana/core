package fakes

import (
	"context"
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"

	"github.com/gorazana/core/module"
	"github.com/gorazana/core/subjects"
)

// App creates an isolated application container with its own configuration,
// finalized empty module registry, subjects service, and the test's context.
// Tests that contribute points explicitly bind a new registry, select and
// register its providers, then finalize it. The framework provider repository
// and Build/Boot lifecycle remain outside this fixture's supported surface.
func App(t testing.TB) contractsfoundation.Application {
	t.Helper()
	app := &application{
		Application: &foundation.Application{Container: foundation.NewContainer()},
		ctx:         t.Context(),
	}
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	app.Instance(binding.Config, cfg)
	registry := module.NewRegistry()
	module.Bind(app, registry)
	for _, provider := range registry.Providers(cfg) {
		provider.Register(app)
	}
	if err := subjects.Bind(app); err != nil {
		t.Fatalf("create test application: %v", err)
	}
	if err := registry.Finalize(); err != nil {
		t.Fatalf("finalize test application: %v", err)
	}
	return app
}

type application struct {
	*foundation.Application
	ctx context.Context
}

func (app *application) Context() context.Context { return app.ctx }

// The framework container invokes factories with its process application.
// These wrappers inject the application that owns this test container instead.
func (app *application) Bind(key any, fn func(contractsfoundation.Application) (any, error)) {
	app.Application.Bind(key, func(contractsfoundation.Application) (any, error) {
		return fn(app)
	})
}

func (app *application) BindWith(key any, fn func(contractsfoundation.Application, map[string]any) (any, error)) {
	app.Application.BindWith(key, func(_ contractsfoundation.Application, params map[string]any) (any, error) {
		return fn(app, params)
	})
}

func (app *application) Singleton(key any, fn func(contractsfoundation.Application) (any, error)) {
	app.Application.Singleton(key, func(contractsfoundation.Application) (any, error) {
		return fn(app)
	})
}

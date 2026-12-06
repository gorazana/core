package fakes

import (
	"context"
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/subjects"
)

// Option changes what App binds.
type Option func(*options)

type options struct{ open bool }

// Open leaves the security ports unbound, so the application runs in open
// mode (every request as the system actor, every permission allowed).
func Open() Option { return func(o *options) { o.open = true } }

// Security returns the store behind the security fakes App bound, or nil in
// open mode.
func Security(app contractsfoundation.Application) *securityfake.Store {
	if owned, ok := app.(*application); ok {
		return owned.security
	}
	return nil
}

// App creates an isolated application container with its own configuration,
// finalized empty module registry, subjects service, and the test's context.
// The four security ports are bound to one fresh security fake store (deny by
// default) unless Open is given.
// Tests that contribute points explicitly bind a new registry, select and
// register its providers, then finalize it. The framework provider repository
// and Build/Boot lifecycle remain outside this fixture's supported surface.
func App(t testing.TB, opts ...Option) contractsfoundation.Application {
	t.Helper()
	var chosen options
	for _, opt := range opts {
		opt(&chosen)
	}
	app := &application{
		Application: &foundation.Application{Container: foundation.NewContainer()},
		ctx:         t.Context(),
	}
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	app.Instance(binding.Config, cfg)
	if !chosen.open {
		app.security = securityfake.NewStore()
		app.Instance(security.IdentityBinding, securityfake.NewIdentity(app.security))
		app.Instance(security.PermissionsBinding, securityfake.NewPermissions(app.security))
		app.Instance(security.CatalogueBinding, securityfake.NewCatalogue(app.security))
		app.Instance(security.AccountsBinding, securityfake.NewAccounts(app.security))
	}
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
	ctx      context.Context
	security *securityfake.Store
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

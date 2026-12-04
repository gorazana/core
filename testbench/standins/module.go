package standins

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	frameworkhttp "github.com/goravel/framework/contracts/http"
	coreconsole "github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/http/pipeline"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/requestcontext"
)

// Module builds a passive descriptor from explicit application inputs. The
// environment and disposable-bench ownership are checked during Configure.
func Module(c Config) module.Module {
	c.Capabilities = slices.Clone(c.Capabilities)
	c.Packages = slices.Clone(c.Packages)
	c.TenantPackages = slices.Clone(c.TenantPackages)
	identity := NewIdentity(nil)
	identity.packages = c.Packages
	identity.registryGrants = true
	provider := &Provider{config: c, identity: identity}
	d := manifest.Manifest{Schema: 2, Key: Key, Package: ImportPath, Version: "0.6.0", Core: "^0.8.0", Title: "Testbench stand-ins", Summary: "Disposable contract stand-ins"}
	// These retained neutral ports have published interface version 1.0.
	for _, name := range c.Capabilities {
		d.Provides = append(d.Provides, manifest.Capability{Capability: name, Version: manifest.APIVersion{Major: 1}})
	}
	encoded, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	return module.New(encoded, provider)
}

type Provider struct {
	config   Config
	identity *Identity
}

func (p *Provider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: slices.Clone(p.config.Capabilities), Dependencies: []string{binding.Config, binding.Orm, binding.Schema}}
}

func (p *Provider) Configure(cfg config.Config) error {
	if err := p.config.Validate(); err != nil {
		return err
	}
	return benchEnvironment(cfg)
}

func (p *Provider) Register(app foundation.Application) {
	p.identity.mu.Lock()
	p.identity.app = app
	p.identity.mu.Unlock()
	tenant := Tenant{Connection: app.MakeConfig().GetString("database.default")}
	for _, key := range p.config.Capabilities {
		var value any = p.identity
		switch key {
		case contracts.TenantDatabaseProviderBinding, contracts.TenantOperationsBinding, contracts.WorkspaceTenantsBinding:
			value = tenant
		}
		app.Singleton(key, func(foundation.Application) (any, error) { return value, nil })
	}
	registrar := module.For(app, Key)
	if p.config.Tenant() {
		pipeline.Middleware.Add(registrar, pipeline.Stage{When: pipeline.BeforeSession, Handler: &scopeMiddleware{app: app, config: p.config}})
	}
	if p.config.OwnsDatabase() {
		coreconsole.Commands.Add(registrar, &migrate{})
	}
}
func (*Provider) Boot(foundation.Application) {}

type scopeMiddleware struct {
	app    foundation.Application
	config Config
}

func (*scopeMiddleware) Signature() string { return "testbench.fixed_organisation" }
func (m *scopeMiddleware) Handle(ctx frameworkhttp.Context) {
	registry, err := module.Of(m.app)
	if err != nil {
		ctx.Request().Next()
		return
	}
	owner, err := registry.RouteOwner(ctx.Request().Method(), ctx.Request().OriginPath())
	if err != nil || !slices.Contains(m.config.TenantPackages, owner) {
		ctx.Request().Next()
		return
	}
	if kernelscope.From(ctx).Tenant != 0 {
		ctx.Request().Next()
		return
	}

	scoped := kernelscope.WithTenant(requestcontext.Detach(ctx), kernelscope.TenantID(OrganisationID))
	ctx.WithContext(scoped)
	ctx.Request().Next()
}

type migrate struct{}

func (*migrate) Signature() string            { return "testbench:migrate" }
func (*migrate) Description() string          { return "Migrate the fixed test-bench organisation" }
func (*migrate) Extend() command.Extend       { return command.Extend{Category: "testbench"} }
func (*migrate) Handle(console.Context) error { return Migrate(context.Background()) }

// Migrate applies the registered idempotent tenant migrations in the fixture.
func Migrate(ctx context.Context) error {
	if err := benchEnvironment(facades.Config()); err != nil {
		return err
	}
	registry, err := module.Of(facades.App())
	if err != nil {
		return err
	}
	if _, err := registry.Observe(); err != nil {
		return err
	}
	descriptor, installed := registry.Module(Key)
	if !installed {
		return nil
	}
	capabilities := descriptor.Manifest().Provides
	if !slices.ContainsFunc(capabilities, func(c manifest.Capability) bool { return c.Capability == contracts.TenantDatabaseProviderBinding }) {
		return nil
	}
	// The fixed fixture owns this connection. A consumer of tenancy.database
	// alone does not require a public tenancy.operations binding.
	connection := facades.Config().GetString("database.default")
	scoped, release, err := (Tenant{Connection: connection}).EnterTenant(ctx, OrganisationID)
	if err != nil {
		return err
	}
	defer release()
	migrations := database.ScopedMigrations.All(registry)
	schema := facades.Schema().Connection(connection)
	for _, m := range migrations {
		if err := m.Up(scoped, schema); err != nil {
			return fmt.Errorf("testbench migration %s: %w", m.Signature, err)
		}
	}
	return nil
}

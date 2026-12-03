package standins

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	frameworkhttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/path"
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

func Module() module.Module {
	c, err := load(path.Base())
	if err != nil {
		panic(err)
	}
	provider := &Provider{config: c, identity: NewIdentity(c.Permissions)}
	d := manifest.Manifest{Schema: 2, Key: Key, Package: ImportPath, Version: "0.6.0", Core: "^0.8.0", Title: "Testbench stand-ins", Summary: "Disposable contract stand-ins"}
	// These retained neutral ports have published interface version 1.0.
	for _, name := range c.Bindings {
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
	return binding.Relationship{Bindings: slices.Clone(p.config.Bindings), Dependencies: []string{binding.Config, binding.Orm, binding.Schema}}
}
func (p *Provider) Register(app foundation.Application) {
	if _, err := load(path.Base()); err != nil {
		panic(err)
	}
	if env := app.MakeConfig().GetString("app.env"); env != "local" && env != "testing" {
		panic("testbench stand-ins refuse app.env=" + env + "; use a disposable local or testing bench")
	}
	p.identity.mu.Lock()
	p.identity.app = app
	p.identity.mu.Unlock()
	tenant := Tenant{Connection: app.MakeConfig().GetString("database.default")}
	for _, key := range p.config.Bindings {
		var value any = p.identity
		switch key {
		case contracts.TenantDatabaseProviderBinding, contracts.TenantOperationsBinding, contracts.WorkspaceTenantsBinding:
			value = tenant
		}
		app.Singleton(key, func(foundation.Application) (any, error) { return value, nil })
	}
	registrar := module.For(app, Key)
	if p.config.Tenant() {
		pipeline.Middleware.Add(registrar, pipeline.Stage{When: pipeline.BeforeSession, Handler: &scopeMiddleware{config: p.config}})
	}
	if p.config.OwnsDatabase() {
		coreconsole.Commands.Add(registrar, &migrate{})
	}
}
func (*Provider) Boot(foundation.Application) {}

type scopeMiddleware struct{ config Config }

func (*scopeMiddleware) Signature() string { return "testbench.fixed_organisation" }
func (m *scopeMiddleware) Handle(ctx frameworkhttp.Context) {
	if !m.config.scopedRequest(ctx.Request().Path()) {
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
	c, err := load(path.Base())
	if err != nil {
		return err
	}
	if !c.OwnsDatabase() {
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
	registry, err := module.Of(facades.App())
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return err
	}
	migrations := database.ScopedMigrations.All(registry)
	schema := facades.Schema().Connection(connection)
	for _, m := range migrations {
		if err := m.Up(scoped, schema); err != nil {
			return fmt.Errorf("testbench migration %s: %w", m.Signature, err)
		}
	}
	return nil
}

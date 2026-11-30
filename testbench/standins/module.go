package standins

import (
	"context"
	"fmt"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"
	frameworkhttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/support/path"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/requestcontext"
	"slices"
)

func Module() module.Module {
	c, err := load(path.Base())
	if err != nil {
		panic(err)
	}
	provider := &Provider{config: c, identity: NewIdentity(c.Permissions)}
	d := module.Definition{Key: Key, Catalogue: module.CatalogueMetadata{Area: "development", Version: "0.6.0", DefaultGroup: "development", Summary: "Disposable contract stand-ins", Vocabulary: "neutral", LegacyNames: slices.Clone(c.Bindings), UI: map[string][]string{"react": {}}}, Services: []foundation.ServiceProvider{provider}}
	if c.Tenant() {
		d.BeforeSession = func() []frameworkhttp.Middleware { return []frameworkhttp.Middleware{&scopeMiddleware{config: c}} }
	}
	return d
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
	tenant := Tenant{Connection: app.MakeConfig().GetString("database.default")}
	for _, key := range p.config.Bindings {
		var value any = p.identity
		switch key {
		case contracts.TenantDatabaseProviderBinding, contracts.TenantOperationsBinding, contracts.WorkspaceTenantsBinding:
			value = tenant
		}
		app.Singleton(key, func(foundation.Application) (any, error) { return value, nil })
	}
	if p.config.OwnsDatabase() {
		module.Commands(Key, &migrate{})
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
	if _, alreadyScoped := contracts.TenantScopeFrom(ctx); alreadyScoped {
		ctx.Request().Next()
		return
	}

	scoped := contracts.WithTenantScope(requestcontext.Detach(ctx), contracts.TenantScope{TenantID: OrganisationID, Connection: facades.Config().GetString("database.default")})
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
	migrations, err := module.Current().TenantMigrationList()
	if err != nil {
		return err
	}
	schema := facades.Schema().Connection(connection)
	for _, m := range migrations {
		if err := m.Up(scoped, schema); err != nil {
			return fmt.Errorf("testbench migration %s: %w", m.Signature, err)
		}
	}
	return nil
}

package facades

import (
	"context"
	"errors"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/goravel/framework/contracts/database/orm"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/requestcontext"
	"github.com/gorazana/core/requestmemo"
)

// tenantProvider resolves the tenant database port (a seam for tests).
var tenantProvider = func() (contracts.TenantDatabaseProvider, error) {
	return Resolve[contracts.TenantDatabaseProvider](contracts.TenantDatabaseProviderBinding)
}

// namedOrm opens the ORM on a named connection (a seam for tests).
var namedOrm = func(name string) orm.Orm { return Orm().Connection(name) }

// tenantConnection is the ORM of a tenant's connection without a request
// context, and its table prefix.
type tenantConnection struct {
	orm    orm.Orm
	prefix string
}

// TenantDB opens Goravel's ORM on the connection of the tenant in ctx (shared
// or isolated), constrained to that tenant. Repositories use it for all
// tenant data; the operation lock must already be held.
//
// Within a request or job attempt, the memo keeps the provider's selected
// connection by tenant and unit. The provider owns physical-store selection
// and must install fresh request caches whenever it selects a different store,
// including a disposable restore for the same tenant. Without a memo every call
// resolves. The descriptor must match the canonical tenant and name a connection.
func TenantDB(ctx context.Context) (database.TenantDB, error) {
	// The returned handle and its queries hold a detached context
	// (requestcontext.Detach) carrying the tenant scope and the caller's
	// cancellation, never Goravel's pooled HTTP request wrapper (RACE-01).
	ctx = requestcontext.Detach(ctx)
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok {
		return database.TenantDB{}, errors.New("tenant data needs a tenant scope")
	}
	resolved, err := requestmemo.Load(ctx, requestmemo.KeyFor(ctx, "core.tenant_db", 0, ""), loadTenantConnection)
	if err != nil {
		return database.TenantDB{}, err
	}
	conn := resolved.orm.WithContext(ctx)
	return database.NewTenantDB(uint(scope.Tenant), resolved.prefix, conn.Query(), conn.Transaction), nil
}

// loadTenantConnection resolves the connection of the tenant in ctx. The
// result holds no request context: TenantDB binds each call's own.
func loadTenantConnection(ctx context.Context) (tenantConnection, error) {
	scope := kernelscope.From(ctx)
	provider, err := tenantProvider()
	if err != nil {
		return tenantConnection{}, err
	}
	// Resolving the tenant database also registers an isolated tenant's
	// connection before the ORM opens it.
	db, err := provider.TenantDatabase(ctx)
	if err != nil {
		return tenantConnection{}, err
	}
	if db.TenantID != uint(scope.Tenant) || db.Connection == "" {
		return tenantConnection{}, errors.New("tenant database scope mismatch")
	}
	c := namedOrm(db.Connection)
	return tenantConnection{orm: c, prefix: c.Config().Prefix}, nil
}

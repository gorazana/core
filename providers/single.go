package providers

import (
	"context"
	"strconv"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// SingleStoresProvider binds core's default tenancy.stores, and nothing else
// (ADR-23 R38): every tenant's rows live on the default connection. A module
// that provides tenancy.stores replaces it.
type SingleStoresProvider struct{}

func (*SingleStoresProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{tenancy.StoresBinding}, Dependencies: []string{binding.Config}}
}

func (*SingleStoresProvider) Register(app foundation.Application) {
	app.Singleton(tenancy.StoresBinding, func(foundation.Application) (any, error) {
		return database.SingleStore{App: app}, nil
	})
}

func (*SingleStoresProvider) Boot(foundation.Application) {}

// SingleTenantsProvider binds core's default tenancy.tenants, and nothing else
// (ADR-23 R38, R45): one tenant, id core.tenant.id (default 1), named after
// app.name, resolved for every host. A module that provides tenancy.tenants
// replaces it.
type SingleTenantsProvider struct{}

func (*SingleTenantsProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{tenancy.TenantsBinding}, Dependencies: []string{binding.Config}}
}

func (*SingleTenantsProvider) Register(app foundation.Application) {
	app.Singleton(tenancy.TenantsBinding, func(foundation.Application) (any, error) {
		cfg := app.MakeConfig()
		id, err := singleTenantID(cfg.Get("core.tenant.id"))
		if err != nil {
			return nil, err
		}
		return singleTenants{tenant: tenancy.Tenant{ID: id, Name: cfg.GetString("app.name"), Active: true}}, nil
	})
}

func (*SingleTenantsProvider) Boot(foundation.Application) {}

// singleTenantID reads core.tenant.id strictly: absent is 1; a positive
// integer, or its decimal text, is that id; anything else is
// core.tenant.invalid_id, so a typo never chooses another tenant's rows.
func singleTenantID(value any) (scope.TenantID, error) {
	var id uint64
	switch v := value.(type) {
	case nil:
		return 1, nil
	case int:
		if v > 0 {
			id = uint64(v)
		}
	case int64:
		if v > 0 {
			id = uint64(v)
		}
	case uint:
		id = uint64(v)
	case uint64:
		id = v
	case string:
		id, _ = strconv.ParseUint(v, 10, 64)
	}
	if id == 0 {
		return 0, errs.New(errs.Invalid, "core.tenant.invalid_id", "core.errors.invalid").
			With(errs.Field{Path: "core.tenant.id", Code: "core.tenant.invalid_id"})
	}
	return scope.TenantID(id), nil
}

// singleTenants is core's one-tenant tenancy.Tenants: no lock is taken,
// because one process serves one store.
type singleTenants struct{ tenant tenancy.Tenant }

// Single is (core.tenant.id, true, nil), always (ADR-23 R60.1).
func (s singleTenants) Single(ctx context.Context) (scope.TenantID, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	return s.tenant.ID, true, nil
}

func (s singleTenants) Find(ctx context.Context, ids ...scope.TenantID) (map[scope.TenantID]tenancy.Tenant, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	found := map[scope.TenantID]tenancy.Tenant{}
	for _, id := range ids {
		if id == s.tenant.ID {
			found[id] = s.tenant
		}
	}
	return found, nil
}

func (s singleTenants) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errs.New(errs.Invalid, "core.tenant.page_limit", "core.errors.invalid")
	}
	if after < s.tenant.ID {
		return []scope.TenantID{s.tenant.ID}, nil
	}
	return nil, nil
}

func (s singleTenants) Resolve(ctx context.Context, _ security.Request) (scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.tenant.ID, nil
}

func (s singleTenants) Enter(ctx context.Context, id scope.TenantID) (context.Context, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	switch {
	case id == 0:
		return nil, nil, errs.New(errs.Invalid, "core.scope.tenant_required", "core.errors.invalid")
	case id != s.tenant.ID:
		return nil, nil, errs.New(errs.NotFound, "core.tenant.not_found", "core.errors.not_found")
	}
	return scope.WithTenant(ctx, id), func() {}, nil
}

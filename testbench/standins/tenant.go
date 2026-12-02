package standins

import (
	"context"
	"fmt"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

// Tenant has one fixed organisation; caller-supplied IDs never create tenants.
type Tenant struct{ Connection string }

var (
	_ contracts.TenantOperations       = Tenant{}
	_ contracts.TenantDatabaseProvider = Tenant{}
	_ contracts.WorkspaceTenants       = Tenant{}
)

func (t Tenant) EnterTenant(ctx context.Context, id uint) (context.Context, func(), error) {
	if err := contextError(ctx); err != nil {
		return nil, nil, err
	}
	if id != OrganisationID || t.Connection == "" {
		return nil, nil, contracts.ErrTenantUnavailable
	}
	return kernelscope.WithTenant(ctx, kernelscope.TenantID(id)), func() {}, nil
}
func (t Tenant) Tenants(ctx context.Context) ([]uint, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return []uint{OrganisationID}, nil
}
func (t Tenant) TenantDatabase(ctx context.Context) (contracts.TenantDatabase, error) {
	if err := contextError(ctx); err != nil {
		return contracts.TenantDatabase{}, err
	}
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || uint(scope.Tenant) != OrganisationID || t.Connection == "" {
		return contracts.TenantDatabase{}, fmt.Errorf("testbench tenant scope mismatch")
	}
	orm := facades.Orm().Connection(t.Connection)
	db, err := orm.DB()
	if err != nil {
		return contracts.TenantDatabase{}, err
	}
	cfg := orm.Config()
	return contracts.TenantDatabase{DB: db, Driver: orm.Query().Driver(), Prefix: cfg.Prefix, Schema: cfg.Schema, TenantID: OrganisationID, Connection: t.Connection}, nil
}
func (t Tenant) ForUser(ctx context.Context, id uint) ([]contracts.WorkspaceTenant, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	if id != UserID {
		return []contracts.WorkspaceTenant{}, nil
	}
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	return []contracts.WorkspaceTenant{{ID: OrganisationID, Name: "Test organisation", Current: ok && uint(scope.Tenant) == OrganisationID}}, nil
}
func (t Tenant) Select(ctx context.Context, user, id uint) error {
	if err := contextError(ctx); err != nil {
		return err
	}
	if user != UserID || id != OrganisationID {
		return contracts.ErrTenantUnavailable
	}
	return nil
}

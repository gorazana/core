package console

import (
	"context"
	"errors"
	"fmt"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// MigrateScoped is migrate:scoped (ADR-23 R48): it walks every tenant
// (Tenants.After and Stores.Store), runs database.MigrateScoped once per
// distinct store (connection and prefix) and continues past a failing store.
// It is allowed in production.
type MigrateScoped struct{ App foundation.Application }

func (*MigrateScoped) Signature() string { return "migrate:scoped" }
func (*MigrateScoped) Description() string {
	return "Apply the scoped migrations to every tenant store"
}
func (*MigrateScoped) Extend() command.Extend { return command.Extend{Category: "migrate"} }

func (c *MigrateScoped) Handle(ctx console.Context) error {
	migrated, err := migrateScopedStores(ctx, c.App)
	for _, store := range migrated {
		ctx.Info("Migrated store " + storeName(store))
	}
	return err
}

// migrateScopedStores migrates every store a tenant uses, each once, and
// returns those that succeeded. A store that fails does not stop the others;
// the returned error joins one core.database.scoped_migration_failed per
// failed store, or reports the tenant whose store could not be read.
func migrateScopedStores(ctx context.Context, app foundation.Application) ([]tenancy.Store, error) {
	tenants, err := demoBinding[tenancy.Tenants](app, tenancy.TenantsBinding)
	if err != nil {
		return nil, err
	}
	stores, err := database.StoresOf(app)
	if err != nil {
		return nil, err
	}
	var problems []error
	var distinct []tenancy.Store
	seen := map[tenancy.Store]bool{}
	for after := scope.TenantID(0); ; {
		page, err := tenants.After(ctx, after, 100)
		if err != nil {
			return nil, err
		}
		for _, id := range page {
			store, err := stores.Store(ctx, id)
			if err != nil {
				failure := errs.Wrap(err, errs.KindOf(err), "core.database.store_unavailable")
				failure.Params = map[string]string{"tenant": fmt.Sprint(id)}
				problems = append(problems, failure)
				continue
			}
			if !seen[store] {
				seen[store] = true
				distinct = append(distinct, store)
			}
		}
		if len(page) < 100 {
			break
		}
		after = page[len(page)-1]
	}
	var migrated []tenancy.Store
	for _, store := range distinct {
		if err := database.MigrateScoped(ctx, app, store); err != nil {
			problems = append(problems, fmt.Errorf("store %s: %w", storeName(store), err))
			continue
		}
		migrated = append(migrated, store)
	}
	return migrated, errors.Join(problems...)
}

func storeName(store tenancy.Store) string {
	if store.Prefix == "" {
		return store.Connection
	}
	return store.Connection + " (prefix " + store.Prefix + ")"
}

package database

import (
	"context"
	"errors"
	"reflect"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
)

// TenantOwned is implemented by every tenant entity (the embedded
// TenantColumn does it): writes are refused unless the row belongs to the
// tenant in scope.
type TenantOwned interface {
	OwnerTenant() uint
}

// TenantColumn is embedded first in tenant entities. It is part of every
// tenant table's primary key, and it gives the entity Goravel's "tenant"
// global scope (see the ORM docs, "Setting Global Scope"): every model query,
// update and delete is constrained to the tenant in the query's context, and
// matches nothing when no tenant is in scope.
type TenantColumn struct {
	TenantID uint `gorm:"column:tenant_id;primaryKey;autoIncrement:false"`
}

func (c TenantColumn) OwnerTenant() uint { return c.TenantID }

// GlobalScopes implements Goravel's ModelWithGlobalScopes.
func (TenantColumn) GlobalScopes() map[string]func(contractsorm.Query) contractsorm.Query {
	return map[string]func(contractsorm.Query) contractsorm.Query{
		"tenant": func(query contractsorm.Query) contractsorm.Query {
			var tenant uint
			if scope := kernelscope.From(query.Context()); scope.Tenant != 0 {
				tenant = uint(scope.Tenant)
			}
			return query.Where("tenant_id = ?", tenant)
		},
	}
}

// ErrTenantMismatch is returned for a write of a row stamped for another
// tenant (or for none).
var ErrTenantMismatch = errors.New("the row does not belong to the tenant in scope")

// TenantDB is the only way repositories reach tenant data: Goravel's ORM on
// the tenant's own connection (shared or isolated), with every query
// constrained by tenant_id. It holds no request state beyond one operation;
// never keep it in a singleton.
type TenantDB struct {
	TenantID uint
	prefix   string
	query    contractsorm.Query
	// transaction runs fn in a transaction on the same connection.
	transaction func(fn func(contractsorm.Query) error) error
}

// NewTenantDB wraps an ORM query bound to the tenant's connection and context.
func NewTenantDB(tenantID uint, prefix string, query contractsorm.Query, transaction func(fn func(contractsorm.Query) error) error) TenantDB {
	return TenantDB{TenantID: tenantID, prefix: prefix, query: query, transaction: transaction}
}

// Name is a table's name on this connection (with its prefix), for
// subqueries written in a Where clause.
func (t TenantDB) Name(table string) string { return t.prefix + table }

// Model starts a query on a tenant entity's table; the entity's "tenant"
// global scope constrains it. Qualify tenant_id yourself in joins.
func (t TenantDB) Model(entity TenantOwned) contractsorm.Query {
	return t.query.Model(entity)
}

// Table starts a query on a table, constrained to the tenant through the
// table-qualified column.
func (t TenantDB) Table(table string) contractsorm.Query {
	return t.query.Table(table).Where(t.Name(table)+".tenant_id = ?", t.TenantID)
}

// Create inserts tenant entities (a pointer or a pointer to a slice) after
// checking each belongs to the tenant in scope.
func (t TenantDB) Create(entity any) error {
	if err := t.owns(entity); err != nil {
		return err
	}
	return t.query.Create(entity)
}

// Save inserts or updates a tenant entity by its primary key.
func (t TenantDB) Save(entity any) error {
	if err := t.owns(entity); err != nil {
		return err
	}
	return t.query.Save(entity)
}

// Raw runs a read statement; it must constrain tenant_id itself (pass
// TenantID as an argument).
func (t TenantDB) Raw(sql string, values ...any) contractsorm.Query {
	return t.query.Raw(sql, values...)
}

// Exec runs a write the builder cannot express (an INSERT … ON CONFLICT
// upsert); it must constrain tenant_id itself and stamp inserted rows with
// TenantID.
func (t TenantDB) Exec(sql string, values ...any) (*contractsdb.Result, error) {
	return t.query.Exec(sql, values...)
}

// Transaction runs fn with a TenantDB bound to one transaction.
func (t TenantDB) Transaction(fn func(tx TenantDB) error) error {
	return t.transaction(func(q contractsorm.Query) error {
		return fn(TenantDB{TenantID: t.TenantID, prefix: t.prefix, query: q, transaction: func(inner func(contractsorm.Query) error) error { return inner(q) }})
	})
}

// Context is the context the handle's queries run with (it carries the
// tenant scope).
func (t TenantDB) Context() context.Context { return t.query.Context() }

// ErrScopeChanged refuses a per-call context whose tenant scope is not the
// handle's own.
var ErrScopeChanged = errors.New("the context's tenant scope is not this handle's tenant")

// WithContext binds the handle to a per-call context (a shorter deadline or
// an earlier cancellation) for one operation, on the same connection and
// tenant. ctx must carry the handle's own tenant scope: a caller can never
// switch tenant, or drop the scope, by passing another context (MAINT-008).
// Pass a detached context (requestcontext.Detach), never Goravel's pooled
// HTTP request.
func (t TenantDB) WithContext(ctx context.Context) (TenantDB, error) {
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || uint(scope.Tenant) != t.TenantID {
		return TenantDB{}, ErrScopeChanged
	}
	rebindable, ok := t.query.(contractsorm.QueryWithContext)
	if !ok {
		return TenantDB{}, errors.New("the tenant query cannot take a per-call context")
	}
	query := rebindable.WithContext(ctx)
	transaction := t.transaction
	return TenantDB{TenantID: t.TenantID, prefix: t.prefix, query: query, transaction: func(fn func(contractsorm.Query) error) error {
		return transaction(func(q contractsorm.Query) error {
			if inner, ok := q.(contractsorm.QueryWithContext); ok {
				q = inner.WithContext(ctx)
			}
			return fn(q)
		})
	}}, nil
}

func (t TenantDB) owns(entity any) error {
	switch v := entity.(type) {
	case TenantOwned:
		if v.OwnerTenant() != t.TenantID {
			return ErrTenantMismatch
		}
		return nil
	}
	return ownsSlice(entity, t.TenantID)
}

// ownsSlice checks a pointer to a slice of tenant entities.
func ownsSlice(entity any, tenant uint) error {
	v := reflect.ValueOf(entity)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice {
		return ErrTenantMismatch
	}
	for i := range v.Len() {
		item := v.Index(i)
		if item.Kind() != reflect.Pointer {
			item = item.Addr()
		}
		owned, ok := item.Interface().(TenantOwned)
		if !ok || owned.OwnerTenant() != tenant {
			return ErrTenantMismatch
		}
	}
	return nil
}

package database

import (
	"context"
	"errors"
	"reflect"
	"strconv"

	contractsdb "github.com/goravel/framework/contracts/database/db"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"gorm.io/gorm/clause"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/requestcontext"
	"github.com/gorazana/core/requestmemo"
)

// Tx is the scoped data of one tenant on its store, within one operation or
// one transaction (ADR-23 R47). Every model query of an entity embedding
// Owned is constrained by Owned's global scope; Table constrains a table by
// its qualified tenant_id; Raw and Exec must constrain tenant_id themselves.
// Keep it no longer than the operation: never in a singleton.
type Tx interface {
	Tenant() scope.TenantID
	Context() context.Context
	Query() orm.Query                                            // model queries; Owned's global scope constrains them
	Table(name string) orm.Query                                 // constrained by "<prefixed name>.tenant_id = ?"
	Name(table string) string                                    // prefixed name, for raw SQL and joins
	Create(entity any) error                                     // refuses an entity of another tenant
	Save(entity any) error                                       // same check
	Raw(sql string, values ...any) orm.Query                     // must constrain tenant_id itself
	Exec(sql string, values ...any) (*contractsdb.Result, error) // same
}

// DB is a Tx that can open a transaction on the same store.
type DB interface {
	Tx
	Transaction(fn func(tx Tx) error) error
}

// Scoped opens the store of the tenant in ctx's scope (ADR-23 R47). The
// handle holds a detached context (requestcontext.Detach) carrying the scope
// and the caller's cancellation, never Goravel's pooled HTTP request.
//
// Within a request or job attempt the request memo keeps the resolved store
// (key core.scoped_db); a store owner that selects another store installs a
// fresh memo. Scoped takes no lock: callers are inside tenancy.Tenants.Enter.
//
// No tenant in scope is errs.Forbidden core.scope.tenant_required; a store
// that fails checkStore is errs.Internal core.database.store_mismatch; an
// error of tenancy.Stores.Locate is returned unchanged.
func Scoped(ctx context.Context) (DB, error) {
	ctx = requestcontext.Detach(ctx)
	tenant := scope.From(ctx).Tenant
	if tenant == 0 {
		return nil, errs.New(errs.Forbidden, "core.scope.tenant_required", "core.errors.forbidden")
	}
	resolved, err := requestmemo.Load(ctx, requestmemo.KeyFor(ctx, "core.scoped_db", 0, ""), loadStore)
	if err != nil {
		return nil, err
	}
	conn := resolved.orm.WithContext(ctx)
	return scopedDB{scopedTx: scopedTx{tenant: tenant, ctx: ctx, prefix: resolved.prefix, query: conn.Query()}, transaction: conn.Transaction}, nil
}

// Installation is the ORM of the default connection with a detached ctx, for
// installation data (no tenant_id).
func Installation(ctx context.Context) orm.Orm {
	return SafeOrm(currentApp().MakeOrm()).WithContext(requestcontext.Detach(ctx))
}

// currentApp is the running application (a seam for tests).
var currentApp = func() foundation.Application { return frameworkfoundation.App }

// openStore opens a store's connection (a seam for tests).
var openStore = func(app foundation.Application, connection string) orm.Orm {
	return SafeOrm(app.MakeOrm()).Connection(connection)
}

type resolvedStore struct {
	orm    orm.Orm
	prefix string
}

// loadStore asks tenancy.stores, or the single-store default when nothing is
// bound, for the store of the tenant in ctx. The result holds no request
// context: Scoped binds each call's own.
func loadStore(ctx context.Context) (resolvedStore, error) {
	app := currentApp()
	stores, err := StoresOf(app)
	if err != nil {
		return resolvedStore{}, err
	}
	tenant := scope.From(ctx).Tenant
	store, err := stores.Locate(ctx, tenant)
	if err != nil {
		return resolvedStore{}, err
	}
	if err := checkStore(app, store); err != nil {
		var mismatch *errs.Error
		if errors.As(err, &mismatch) {
			mismatch.Params["tenant"] = strconv.FormatUint(uint64(tenant), 10)
		}
		return resolvedStore{}, err
	}
	return resolvedStore{orm: openStore(app, store.Connection), prefix: store.Prefix}, nil
}

// checkStore reports a store core cannot use (ADR-23 R60.7), before anything
// is opened: an empty connection, a connection that is not registered in
// database.connections, or a prefix other than that connection's configured
// one (exact comparison, "" when absent). The error carries the returned
// connection and prefix, never a DSN or credential.
func checkStore(app foundation.Application, s tenancy.Store) error {
	mismatch := func() error {
		failure := errs.New(errs.Internal, "core.database.store_mismatch", "core.errors.internal")
		failure.Params = map[string]string{"connection": s.Connection, "prefix": s.Prefix}
		return failure
	}
	if s.Connection == "" {
		return mismatch()
	}
	cfg := app.MakeConfig()
	key := "database.connections." + s.Connection
	if value := cfg.Get(key); value == nil || reflect.ValueOf(value).Kind() != reflect.Map {
		return mismatch()
	}
	if cfg.GetString(key+".prefix") != s.Prefix {
		return mismatch()
	}
	return nil
}

// StoresOf resolves tenancy.stores; when nothing binds it the single store
// answers: the default connection for every tenant.
func StoresOf(app foundation.Application) (tenancy.Stores, error) {
	value, err := app.Make(tenancy.StoresBinding)
	if err != nil {
		var unbound *frameworkfoundation.BindingNotFoundError
		if errors.As(err, &unbound) {
			return SingleStore{App: app}, nil
		}
		return nil, errs.Wrap(err, errs.Unavailable, "core.tenancy.unavailable")
	}
	stores, ok := value.(tenancy.Stores)
	if !ok || isNil(stores) {
		return nil, errs.New(errs.Unavailable, "core.tenancy.unavailable", "core.errors.unavailable")
	}
	return stores, nil
}

// SingleStore is core's default tenancy.Stores (ADR-23 R38, R45): every
// tenant's rows live on the default connection, without a prefix of their own.
// Its one tenant is core.tenant.id (default 1), which After walks (R61.5).
type SingleStore struct{ App foundation.Application }

// After walks the one tenant, core.tenant.id. An id that is not a positive
// integer is errs.Invalid core.tenant.invalid_id, so a typo never chooses
// another tenant's rows.
func (s SingleStore) After(ctx context.Context, after scope.TenantID, limit int) ([]scope.TenantID, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if limit < 1 || limit > 1000 {
		return nil, errs.New(errs.Invalid, "core.tenant.page_limit", "core.errors.invalid")
	}
	id, err := singleTenantID(s.App.MakeConfig().Get("core.tenant.id"))
	if err != nil {
		return nil, err
	}
	if after < id {
		return []scope.TenantID{id}, nil
	}
	return nil, nil
}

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

func (s SingleStore) Locate(ctx context.Context, id scope.TenantID) (tenancy.Store, error) {
	if err := ctx.Err(); err != nil {
		return tenancy.Store{}, err
	}
	if id == 0 {
		return tenancy.Store{}, errs.New(errs.Invalid, "core.scope.tenant_required", "core.errors.invalid")
	}
	cfg := s.App.MakeConfig()
	connection := cfg.GetString("database.default")
	return tenancy.Store{Connection: connection, Prefix: cfg.GetString("database.connections." + connection + ".prefix")}, nil
}

func isNil(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	}
	return false
}

type scopedTx struct {
	tenant scope.TenantID
	ctx    context.Context
	prefix string
	query  orm.Query
}

type scopedDB struct {
	scopedTx
	transaction func(fn func(orm.Query) error) error
}

func (t scopedTx) Tenant() scope.TenantID   { return t.tenant }
func (t scopedTx) Context() context.Context { return t.ctx }
func (t scopedTx) Query() orm.Query         { return t.query }
func (t scopedTx) Name(table string) string { return t.prefix + table }

func (t scopedTx) Table(name string) orm.Query {
	return t.query.Table(name).Where(clause.Eq{Column: clause.Column{Table: t.Name(name), Name: "tenant_id"}, Value: t.tenant})
}

func (t scopedTx) Create(entity any) error {
	if err := owns(entity, t.tenant); err != nil {
		return err
	}
	return t.query.Create(entity)
}

func (t scopedTx) Save(entity any) error {
	if err := owns(entity, t.tenant); err != nil {
		return err
	}
	return t.query.Save(entity)
}

func (t scopedTx) Raw(sql string, values ...any) orm.Query { return t.query.Raw(sql, values...) }

func (t scopedTx) Exec(sql string, values ...any) (*contractsdb.Result, error) {
	return t.query.Exec(sql, values...)
}

// Transaction runs fn with a Tx bound to one transaction on the same store.
func (d scopedDB) Transaction(fn func(tx Tx) error) error {
	return d.transaction(func(q orm.Query) error {
		return fn(scopedTx{tenant: d.tenant, ctx: d.ctx, prefix: d.prefix, query: q})
	})
}

// owned is implemented by every entity embedding Owned.
type owned interface{ OwnerTenant() scope.TenantID }

// owns checks an entity, or a pointer to a slice of entities, belongs to tenant.
func owns(entity any, tenant scope.TenantID) error {
	mismatch := errs.New(errs.Forbidden, "core.database.tenant_mismatch", "core.errors.forbidden")
	if v, ok := entity.(owned); ok {
		if v.OwnerTenant() != tenant {
			return mismatch
		}
		return nil
	}
	v := reflect.ValueOf(entity)
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Slice {
		return mismatch
	}
	for i := range v.Len() {
		item := v.Index(i)
		if item.Kind() != reflect.Pointer {
			item = item.Addr()
		}
		row, ok := item.Interface().(owned)
		if !ok || row.OwnerTenant() != tenant {
			return mismatch
		}
	}
	return nil
}

// Owned is embedded first in scoped entities. It is part of every scoped
// table's primary key, and it gives the entity Goravel's "tenant" global
// scope: every model query, update and delete is constrained to the tenant in
// the query's context, and matches nothing when no tenant is in scope.
type Owned struct {
	TenantID scope.TenantID `gorm:"column:tenant_id;primaryKey;autoIncrement:false"`
}

// OwnerTenant is the tenant the row belongs to.
func (o Owned) OwnerTenant() scope.TenantID { return o.TenantID }

// GlobalScopes implements Goravel's ModelWithGlobalScopes.
func (Owned) GlobalScopes() map[string]func(orm.Query) orm.Query {
	return map[string]func(orm.Query) orm.Query{
		"tenant": func(query orm.Query) orm.Query {
			return query.Where("tenant_id = ?", scope.From(query.Context()).Tenant)
		},
	}
}

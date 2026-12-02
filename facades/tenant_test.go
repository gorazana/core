package facades

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	"github.com/stretchr/testify/mock"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/requestmemo"
)

// fakeTenantProvider answers the scope's own database, or err.
type fakeTenantProvider struct {
	calls  atomic.Int64
	err    error
	tenant uint // when set, answered instead of the canonical scope's tenant
}

func (p *fakeTenantProvider) TenantDatabase(ctx context.Context) (contracts.TenantDatabase, error) {
	p.calls.Add(1)
	if p.err != nil {
		return contracts.TenantDatabase{}, p.err
	}
	scope := kernelscope.From(ctx)
	connection, _ := ctx.Value(selectedStoreKey{}).(string)
	tenant := uint(scope.Tenant)
	if p.tenant != 0 {
		tenant = p.tenant
	}
	return contracts.TenantDatabase{TenantID: tenant, Connection: connection}, nil
}

// stubTenantSeams installs provider and a mocked named ORM; it returns the
// number of connections opened.
func stubTenantSeams(t *testing.T, provider *fakeTenantProvider) *atomic.Int64 {
	t.Helper()
	query := mocksorm.NewQuery(t)
	bound := mocksorm.NewOrm(t)
	bound.EXPECT().Query().Return(query).Maybe()
	root := mocksorm.NewOrm(t)
	root.EXPECT().Config().Return(contractsdatabase.Config{Prefix: "p_"}).Maybe()
	root.EXPECT().WithContext(mock.Anything).Return(bound).Maybe()
	var opened atomic.Int64
	previousProvider, previousOrm := tenantProvider, namedOrm
	tenantProvider = func() (contracts.TenantDatabaseProvider, error) { return provider, nil }
	namedOrm = func(string) orm.Orm { opened.Add(1); return root }
	t.Cleanup(func() { tenantProvider, namedOrm = previousProvider, previousOrm })
	return &opened
}

// The test provider owns its selected physical store, like a production tenancy
// provider. Switching it starts a new memo even when the tenant is unchanged.
type selectedStoreKey struct{}

func scopedRequest(ctx context.Context, tenant uint, connection string) context.Context {
	selected, _ := ctx.Value(selectedStoreKey{}).(string)
	if selected != connection && requestmemo.From(ctx) != nil {
		ctx = requestmemo.With(ctx)
	}
	ctx = context.WithValue(ctx, selectedStoreKey{}, connection)
	return kernelscope.WithTenant(ctx, kernelscope.TenantID(tenant))
}

// PERF-F15c (PA-24): one request resolves its tenant's connection once.
func TestTenantDBResolvesOncePerRequest(t *testing.T) {
	provider := &fakeTenantProvider{}
	opened := stubTenantSeams(t, provider)
	memo := requestmemo.With(context.Background())
	ctx := scopedRequest(memo, 1, "shared")
	var wg sync.WaitGroup
	for range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			db, err := TenantDB(ctx)
			if err != nil || db.TenantID != 1 || db.Name("x") != "p_x" {
				t.Errorf("TenantDB = %+v, %v", db, err)
			}
		}()
	}
	wg.Wait()
	// Concurrent first calls may each load before one stores; sequential
	// calls afterwards never load again.
	before := provider.calls.Load()
	for range 50 {
		if _, err := TenantDB(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if provider.calls.Load() != before || opened.Load() != before {
		t.Fatalf("%d provider calls and %d connections after a stored load, want %d", provider.calls.Load(), opened.Load(), before)
	}
}

func TestTenantDBSequentialCallsLoadOnce(t *testing.T) {
	provider := &fakeTenantProvider{}
	opened := stubTenantSeams(t, provider)
	memo := requestmemo.With(context.Background())
	ctx := scopedRequest(memo, 1, "shared")
	for range 50 {
		if _, err := TenantDB(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if provider.calls.Load() != 1 || opened.Load() != 1 {
		t.Fatalf("%d provider calls and %d connections for 50 calls, want 1 and 1", provider.calls.Load(), opened.Load())
	}
	// Another tenant or a provider-selected store receives its own cached result.
	TenantDB(scopedRequest(memo, 2, "shared"))
	TenantDB(scopedRequest(memo, 1, "tdb_moved"))
	if provider.calls.Load() != 3 {
		t.Fatalf("%d provider calls, want 3 (one per scope)", provider.calls.Load())
	}
	// After a write forgets the memo the next call resolves again.
	requestmemo.Forget(ctx)
	TenantDB(ctx)
	if provider.calls.Load() != 4 {
		t.Fatalf("%d provider calls after Forget, want 4", provider.calls.Load())
	}
}

// Without a memo (console, seeders) every call resolves.
func TestTenantDBWithoutMemoAlwaysLoads(t *testing.T) {
	provider := &fakeTenantProvider{}
	stubTenantSeams(t, provider)
	ctx := scopedRequest(context.Background(), 1, "shared")
	for range 3 {
		if _, err := TenantDB(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if provider.calls.Load() != 3 {
		t.Fatalf("%d provider calls, want 3", provider.calls.Load())
	}
}

// A mismatch or a provider error is returned and never stored.
func TestTenantDBErrorsAreNotStored(t *testing.T) {
	boom := errors.New("synthetic provider outage")
	provider := &fakeTenantProvider{err: boom}
	stubTenantSeams(t, provider)
	ctx := scopedRequest(requestmemo.With(context.Background()), 1, "shared")
	if _, err := TenantDB(ctx); !errors.Is(err, boom) {
		t.Fatalf("TenantDB = %v, want the provider error", err)
	}
	provider.err, provider.tenant = nil, 2
	if _, err := TenantDB(ctx); err == nil || err.Error() != "tenant database scope mismatch" {
		t.Fatalf("TenantDB = %v, want a mismatch", err)
	}
	provider.tenant = 0
	if _, err := TenantDB(ctx); err != nil {
		t.Fatal(err)
	}
	if provider.calls.Load() != 3 {
		t.Fatalf("%d provider calls, want 3 (errors are not stored)", provider.calls.Load())
	}
	if _, err := TenantDB(context.Background()); err == nil {
		t.Fatal("TenantDB without a scope succeeded")
	}
}

func TestTenantDBRejectsUnnamedProviderConnection(t *testing.T) {
	provider := &fakeTenantProvider{}
	opened := stubTenantSeams(t, provider)
	if _, err := TenantDB(scopedRequest(t.Context(), 1, "")); err == nil {
		t.Fatal("provider returned an unnamed connection without an error")
	}
	if opened.Load() != 0 {
		t.Fatal("an invalid descriptor reached the ORM")
	}
}

package facades

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/orm"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	"github.com/stretchr/testify/mock"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/requestmemo"
)

// fakeTenantProvider answers the scope's own database, or err.
type fakeTenantProvider struct {
	calls      atomic.Int64
	err        error
	connection string // when set, answered instead of the scope's
}

func (p *fakeTenantProvider) TenantDatabase(ctx context.Context) (contracts.TenantDatabase, error) {
	p.calls.Add(1)
	if p.err != nil {
		return contracts.TenantDatabase{}, p.err
	}
	scope, _ := contracts.TenantScopeFrom(ctx)
	connection := scope.Connection
	if p.connection != "" {
		connection = p.connection
	}
	return contracts.TenantDatabase{TenantID: scope.TenantID, Connection: connection}, nil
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

func scopedRequest(ctx context.Context, tenant uint, connection string) context.Context {
	return contracts.WithTenantScope(ctx, contracts.TenantScope{TenantID: tenant, Connection: connection})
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
	// Another tenant or connection in the same memo loads its own.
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
	provider.err, provider.connection = nil, "other"
	if _, err := TenantDB(ctx); err == nil || err.Error() != "tenant database scope mismatch" {
		t.Fatalf("TenantDB = %v, want a mismatch", err)
	}
	provider.connection = ""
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

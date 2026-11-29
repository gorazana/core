package requestmemo

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/gorazana/core/contracts"
)

func counter(n *atomic.Int64, value string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) {
		n.Add(1)
		return value, nil
	}
}

func TestLoadOncePerMemoUntilForget(t *testing.T) {
	ctx := With(context.Background())
	var loads atomic.Int64
	key := KeyFor(ctx, "settings.values", 7, "")
	for range 50 {
		if v, err := Load(ctx, key, counter(&loads, "a")); v != "a" || err != nil {
			t.Fatalf("load = %q, %v", v, err)
		}
	}
	if loads.Load() != 1 {
		t.Fatalf("%d loads for 50 lookups, want 1", loads.Load())
	}
	Forget(ctx)
	if v, _ := Load(ctx, key, counter(&loads, "b")); v != "b" || loads.Load() != 2 {
		t.Fatalf("after Forget = %q after %d loads, want a reload", v, loads.Load())
	}
	// Without a memo every lookup loads (console, seeders).
	plain := context.Background()
	Load(plain, key, counter(&loads, "c"))
	Load(plain, key, counter(&loads, "c"))
	if loads.Load() != 4 {
		t.Fatalf("loads without a memo = %d, want 4", loads.Load())
	}
}

// Values are never reused for another user, tenant, connection, realm or
// extra part, and a new memo (the next request) starts empty.
func TestKeysIsolateUsersTenantsAndRealms(t *testing.T) {
	root := With(context.Background())
	tenantA := contracts.WithTenantScope(root, contracts.TenantScope{TenantID: 1, Connection: "shared"})
	tenantB := contracts.WithTenantScope(root, contracts.TenantScope{TenantID: 2, Connection: "shared"})
	isolatedA := contracts.WithTenantScope(root, contracts.TenantScope{TenantID: 1, Connection: "tdb_a"})
	keys := []Key{
		KeyFor(root, "x", 1, ""), KeyFor(root, "x", 2, ""), KeyFor(root, "x", 1, "fr"), KeyFor(root, "y", 1, ""),
		KeyFor(tenantA, "x", 1, ""), KeyFor(tenantB, "x", 1, ""), KeyFor(isolatedA, "x", 1, ""),
	}
	seen := map[string]bool{}
	for i, key := range keys {
		v, _ := Load(root, key, func(context.Context) (string, error) { return fmt.Sprint(i), nil })
		if seen[v] {
			t.Fatalf("key %d reused value %s", i, v)
		}
		seen[v] = true
	}
	next := With(context.Background())
	if v, _ := Load(next, keys[0], func(context.Context) (string, error) { return "fresh", nil }); v != "fresh" {
		t.Fatalf("a new memo reused %q", v)
	}
}

// Errors are not stored; a load overtaken by Forget is returned but not
// stored, so a write made meanwhile is seen by the next lookup.
func TestErrorsAndOvertakenLoadsAreNotStored(t *testing.T) {
	ctx := With(context.Background())
	key := KeyFor(ctx, "x", 0, "")
	boom := errors.New("unavailable")
	if _, err := Load(ctx, key, func(context.Context) (string, error) { return "", boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if v, _ := Load(ctx, key, func(context.Context) (string, error) { return "after", nil }); v != "after" {
		t.Fatalf("error was stored: %q", v)
	}
	Forget(ctx)
	v, _ := Load(ctx, key, func(ctx context.Context) (string, error) {
		Forget(ctx) // a write lands while this read is in flight
		return "stale", nil
	})
	if v != "stale" {
		t.Fatal(v)
	}
	if v, _ := Load(ctx, key, func(context.Context) (string, error) { return "new", nil }); v != "new" {
		t.Fatalf("overtaken load was stored: %q", v)
	}
}

func TestMemoIsBoundedAndConcurrent(t *testing.T) {
	ctx := With(context.Background())
	var loads atomic.Int64
	var wg sync.WaitGroup
	for g := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 100 {
				key := KeyFor(ctx, "k", uint(i%10), "")
				if v, err := Load(ctx, key, counter(&loads, fmt.Sprint(i%10))); err != nil || v != fmt.Sprint(i%10) {
					t.Errorf("value %q, %v", v, err)
					return
				}
				if g == 0 && i%25 == 0 {
					Forget(ctx)
				}
			}
		}()
	}
	wg.Wait()
	for i := range MaxValues + 10 {
		Load(ctx, KeyFor(ctx, "bound", uint(i), ""), counter(&loads, "v"))
	}
	if n := len(From(ctx).values); n > MaxValues {
		t.Fatalf("%d values stored, limit %d", n, MaxValues)
	}
}

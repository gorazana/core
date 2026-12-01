package permissionset

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorazana/core/contracts"
)

type grants struct {
	mu    sync.Mutex
	calls int
	names map[Key][]string
	err   error
}

func (g *grants) load(ctx context.Context, user uint) ([]string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	if g.err != nil {
		return nil, g.err
	}
	return append([]string(nil), g.names[KeyFor(ctx, user)]...), nil
}

func (g *grants) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

func tenant(id uint, connection string) context.Context {
	return contracts.WithTenantScope(context.Background(), contracts.TenantScope{TenantID: id, Connection: connection})
}

func TestOneLoadForManyAbilities(t *testing.T) {
	ctx := With(context.Background())
	g := &grants{names: map[Key][]string{KeyFor(ctx, 7): {"a.b.c", "a.b.d"}}}
	for i := 0; i < 100; i++ {
		allowed, err := From(ctx).Allows(ctx, 7, fmt.Sprintf("a.b.p%d", i%10), g.load)
		if err != nil || allowed {
			t.Fatalf("check %d = %v, %v", i, allowed, err)
		}
	}
	if allowed, err := From(ctx).Allows(ctx, 7, "a.b.c", g.load); err != nil || !allowed {
		t.Fatalf("granted = %v, %v", allowed, err)
	}
	if g.count() != 1 {
		t.Fatalf("loads = %d, want 1", g.count())
	}
}

func TestDeniesMissingGrantAndEmptySet(t *testing.T) {
	cache := New()
	ctx := context.Background()
	g := &grants{names: map[Key][]string{KeyFor(ctx, 1): {"a.b.c"}}}
	if allowed, _ := cache.Allows(ctx, 1, "a.b.x", g.load); allowed {
		t.Fatal("missing grant allowed")
	}
	if allowed, _ := cache.Allows(ctx, 2, "a.b.c", g.load); allowed {
		t.Fatal("empty set allowed")
	}
}

func TestNoLoadForAnonymousOrEmptyPermission(t *testing.T) {
	cache := New()
	g := &grants{}
	if allowed, err := cache.Allows(context.Background(), 0, "a.b.c", g.load); allowed || err != nil {
		t.Fatal("user 0 allowed")
	}
	if allowed, err := cache.Allows(context.Background(), 1, "", g.load); allowed || err != nil {
		t.Fatal("empty permission allowed")
	}
	if g.count() != 0 {
		t.Fatalf("loads = %d", g.count())
	}
}

func TestNoCrossUserReuse(t *testing.T) {
	cache := New()
	ctx := context.Background()
	g := &grants{names: map[Key][]string{KeyFor(ctx, 1): {"a.b.c"}}}
	if allowed, _ := cache.Allows(ctx, 1, "a.b.c", g.load); !allowed {
		t.Fatal("user 1 denied")
	}
	if allowed, _ := cache.Allows(ctx, 2, "a.b.c", g.load); allowed {
		t.Fatal("user 2 reused user 1's set")
	}
	if g.count() != 2 {
		t.Fatalf("loads = %d, want 2", g.count())
	}
}

func TestNoCrossTenantOrRealmReuse(t *testing.T) {
	cache := New()
	landlord := context.Background()
	one, two, other := tenant(1, "shared"), tenant(2, "shared"), tenant(1, "other")
	// A scope without a connection is not a tenant scope: landlord realm.
	partial := contracts.WithTenantScope(context.Background(), contracts.TenantScope{TenantID: 1})
	g := &grants{names: map[Key][]string{KeyFor(one, 5): {"a.b.c"}}}
	if KeyFor(partial, 5) != KeyFor(landlord, 5) {
		t.Fatal("a scope without a connection must key as landlord")
	}
	for name, ctx := range map[string]context.Context{"landlord": landlord, "tenant 2": two, "other connection": other, "partial": partial} {
		if allowed, _ := cache.Allows(ctx, 5, "a.b.c", g.load); allowed {
			t.Fatalf("%s reused tenant 1's set", name)
		}
	}
	if allowed, _ := cache.Allows(one, 5, "a.b.c", g.load); !allowed {
		t.Fatal("tenant 1 denied")
	}
	if allowed, _ := cache.Allows(two, 5, "a.b.c", g.load); allowed {
		t.Fatal("tenant 2 reused tenant 1's set after it was stored")
	}
}

func TestForgetReloadsAndSeesChange(t *testing.T) {
	ctx := With(context.Background())
	key := KeyFor(ctx, 3)
	g := &grants{names: map[Key][]string{key: {"a.b.c"}}}
	if allowed, _ := From(ctx).Allows(ctx, 3, "a.b.c", g.load); !allowed {
		t.Fatal("denied before revoke")
	}
	g.mu.Lock()
	g.names[key] = nil
	g.mu.Unlock()
	before := From(ctx).Generation()
	Forget(ctx)
	if From(ctx).Generation() != before+1 {
		t.Fatal("generation not bumped")
	}
	if allowed, _ := From(ctx).Allows(ctx, 3, "a.b.c", g.load); allowed {
		t.Fatal("stale grant after Forget")
	}
	if g.count() != 2 {
		t.Fatalf("loads = %d, want 2", g.count())
	}
}

func TestForgetDuringLoadIsNotStored(t *testing.T) {
	cache := New()
	ctx := context.Background()
	calls := 0
	load := func(context.Context, uint) ([]string, error) {
		calls++
		if calls == 1 {
			cache.Forget() // a grant write lands while the set loads
		}
		return []string{"a.b.c"}, nil
	}
	if allowed, _ := cache.Allows(ctx, 1, "a.b.c", load); !allowed {
		t.Fatal("in-flight answer lost")
	}
	_, _ = cache.Allows(ctx, 1, "a.b.c", load)
	if calls != 2 {
		t.Fatalf("loads = %d, want 2 (the in-flight set must not be stored)", calls)
	}
}

func TestErrorsAreReturnedAndNotStored(t *testing.T) {
	for _, want := range []error{context.Canceled, errors.New("unavailable")} {
		cache := New()
		g := &grants{err: want}
		if _, err := cache.Allows(context.Background(), 1, "a.b.c", g.load); !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
		_, _ = cache.Allows(context.Background(), 1, "a.b.c", g.load)
		if g.count() != 2 {
			t.Fatalf("loads = %d, want 2", g.count())
		}
	}
}

func TestCapKeepsAnswersCorrect(t *testing.T) {
	cache := New()
	ctx := context.Background()
	names := map[Key][]string{}
	for u := uint(1); u <= MaxSets+10; u++ {
		if u%2 == 0 {
			names[KeyFor(ctx, u)] = []string{"a.b.c"}
		}
	}
	g := &grants{names: names}
	for round := 0; round < 2; round++ {
		for u := uint(1); u <= MaxSets+10; u++ {
			if allowed, _ := cache.Allows(ctx, u, "a.b.c", g.load); allowed != (u%2 == 0) {
				t.Fatalf("user %d = %v", u, allowed)
			}
		}
	}
	if len(cache.sets) != MaxSets {
		t.Fatalf("stored %d sets", len(cache.sets))
	}
	if g.count() != MaxSets+2*10 {
		t.Fatalf("loads = %d", g.count())
	}
}

func TestDerivedContextsShareTheCache(t *testing.T) {
	type derivedContextKey struct{}
	ctx := With(context.Background())
	cache := From(ctx)
	timeout, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	for name, derived := range map[string]context.Context{
		"value":   context.WithValue(ctx, derivedContextKey{}, 1),
		"timeout": timeout,
		"without": context.WithoutCancel(ctx),
	} {
		if From(derived) != cache {
			t.Fatalf("%s does not share the cache", name)
		}
	}
	if From(With(ctx)) == cache {
		t.Fatal("With must install a fresh cache")
	}
}

func TestNoCacheIsSafe(t *testing.T) {
	//lint:ignore SA1012 Verify the supported nil-context lookup without replacing the input.
	if From(context.Background()) != nil || From(nil) != nil {
		t.Fatal("unexpected cache")
	}
	Forget(context.Background())
}

func TestConcurrentChecksWithForget(t *testing.T) {
	ctx := With(tenant(1, "shared"))
	var loads atomic.Int64
	load := func(_ context.Context, user uint) ([]string, error) {
		loads.Add(1)
		if user%2 == 0 {
			return []string{"a.b.c"}, nil
		}
		return nil, nil
	}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				user := uint(i%4 + 1)
				if allowed, err := From(ctx).Allows(ctx, user, "a.b.c", load); err != nil || allowed != (user%2 == 0) {
					t.Errorf("user %d = %v, %v", user, allowed, err)
					return
				}
				if j%10 == 0 {
					Forget(ctx)
				}
			}
		}(i)
	}
	wg.Wait()
	if loads.Load() == 0 {
		t.Fatal("no loads")
	}
}

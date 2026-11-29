package permissionset

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts"
)

// PERF-F15a: Peek reads only sets already stored for the realm and user; it
// never loads or stores one.
func TestPeekReadsOnlyStoredSetsOfRealm(t *testing.T) {
	cache := New()
	landlord := context.Background()
	tenant := contracts.WithTenantScope(landlord, contracts.TenantScope{TenantID: 1, Connection: "shared"})
	if _, found := cache.Peek(tenant, 7, "a.b.c"); found {
		t.Fatal("found before any load")
	}
	loads := 0
	load := func(context.Context, uint) ([]string, error) { loads++; return []string{"a.b.c"}, nil }
	if ok, err := cache.Allows(tenant, 7, "a.b.c", load); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if allowed, found := cache.Peek(tenant, 7, "a.b.c"); !found || !allowed {
		t.Fatalf("stored set: %v %v", allowed, found)
	}
	if allowed, found := cache.Peek(tenant, 7, "x.y.z"); !found || allowed {
		t.Fatalf("missing permission in stored set: %v %v", allowed, found)
	}
	for name, ctx := range map[string]context.Context{"landlord": landlord, "other tenant": contracts.WithTenantScope(landlord, contracts.TenantScope{TenantID: 2, Connection: "shared"})} {
		if _, found := cache.Peek(ctx, 7, "a.b.c"); found {
			t.Fatalf("%s realm answered from tenant 1's set", name)
		}
	}
	if _, found := cache.Peek(tenant, 8, "a.b.c"); found {
		t.Fatal("other user answered")
	}
	if _, found := cache.Peek(tenant, 0, "a.b.c"); found {
		t.Fatal("user 0 answered")
	}
	var none *Cache
	if _, found := none.Peek(tenant, 7, "a.b.c"); found {
		t.Fatal("nil cache answered")
	}
	cache.Forget()
	if _, found := cache.Peek(tenant, 7, "a.b.c"); found || loads != 1 {
		t.Fatalf("after Forget found=%v loads=%d", found, loads)
	}
}

package permissionset

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/gorazana/core/contracts"
)

// actors is an identity loader that counts its calls and names each realm.
type actors struct {
	calls atomic.Int64
	err   error
	none  bool
}

func (a *actors) load(ctx context.Context, user uint) (*contracts.WorkspaceActor, error) {
	a.calls.Add(1)
	if a.err != nil {
		return nil, a.err
	}
	if a.none {
		return nil, nil
	}
	name := "landlord"
	if scope := kernelscope.From(ctx); scope.Tenant != 0 {
		name = scope.Unit + string(rune('0'+uint(scope.Tenant)))
	}
	return &contracts.WorkspaceActor{ID: user, Name: name, Roles: []string{"Editor"}}, nil
}

func TestActorLoadsOncePerRequest(t *testing.T) {
	ctx := With(context.Background())
	a := &actors{}
	for i := 0; i < 100; i++ {
		actor, err := From(ctx).Actor(ctx, 7, a.load)
		if err != nil || actor == nil || actor.ID != 7 {
			t.Fatalf("actor %d = %+v, %v", i, actor, err)
		}
	}
	if a.calls.Load() != 1 {
		t.Fatalf("loads = %d, want 1", a.calls.Load())
	}
}

func TestActorKeepsNoAccount(t *testing.T) {
	ctx := With(context.Background())
	a := &actors{none: true}
	for i := 0; i < 3; i++ {
		if actor, err := From(ctx).Actor(ctx, 7, a.load); err != nil || actor != nil {
			t.Fatalf("actor = %+v, %v", actor, err)
		}
	}
	if a.calls.Load() != 1 {
		t.Fatalf("loads = %d, want 1", a.calls.Load())
	}
}

func TestActorNeverStoresErrors(t *testing.T) {
	for _, failure := range []error{kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"), context.Canceled} {
		ctx := With(context.Background())
		a := &actors{err: failure}
		for i := 0; i < 2; i++ {
			if _, err := From(ctx).Actor(ctx, 7, a.load); !errors.Is(err, failure) {
				t.Fatalf("err = %v, want %v", err, failure)
			}
		}
		a.err = nil
		if actor, err := From(ctx).Actor(ctx, 7, a.load); err != nil || actor == nil {
			t.Fatalf("after failure = %+v, %v", actor, err)
		}
		if a.calls.Load() != 3 {
			t.Fatalf("loads = %d, want 3", a.calls.Load())
		}
	}
}

func TestActorForgetReloads(t *testing.T) {
	ctx := With(context.Background())
	a := &actors{}
	_, _ = From(ctx).Actor(ctx, 7, a.load)
	Forget(ctx)
	_, _ = From(ctx).Actor(ctx, 7, a.load)
	if a.calls.Load() != 2 {
		t.Fatalf("loads = %d, want 2", a.calls.Load())
	}
}

func TestActorForgetDuringLoadIsNotStored(t *testing.T) {
	ctx := With(context.Background())
	cache := From(ctx)
	loads := 0
	load := func(ctx context.Context, user uint) (*contracts.WorkspaceActor, error) {
		loads++
		if loads == 1 {
			cache.Forget()
		}
		return &contracts.WorkspaceActor{ID: user}, nil
	}
	_, _ = cache.Actor(ctx, 7, load)
	_, _ = cache.Actor(ctx, 7, load)
	if loads != 2 {
		t.Fatalf("loads = %d, want 2", loads)
	}
}

func TestActorIsNeverReusedAcrossUsersOrRealms(t *testing.T) {
	cache := New()
	a := &actors{}
	contexts := []context.Context{context.Background(), tenant(1, ""), tenant(2, ""), tenant(1, "organisations.department:3@1")}
	seen := map[string]bool{}
	for _, ctx := range contexts {
		for _, user := range []uint{7, 8} {
			actor, err := cache.Actor(ctx, user, a.load)
			if err != nil || actor.ID != user {
				t.Fatalf("actor = %+v, %v", actor, err)
			}
			seen[actor.Name] = true
		}
	}
	if a.calls.Load() != int64(len(contexts)*2) {
		t.Fatalf("loads = %d, want %d", a.calls.Load(), len(contexts)*2)
	}
	if len(seen) != len(contexts) {
		t.Fatalf("realm names = %v", seen)
	}
}

func TestActorUserZeroAndNilCacheAlwaysLoad(t *testing.T) {
	a := &actors{}
	cache := New()
	_, _ = cache.Actor(context.Background(), 0, a.load)
	_, _ = cache.Actor(context.Background(), 0, a.load)
	var none *Cache
	_, _ = none.Actor(context.Background(), 7, a.load)
	_, _ = none.Actor(context.Background(), 7, a.load)
	if a.calls.Load() != 4 {
		t.Fatalf("loads = %d, want 4", a.calls.Load())
	}
}

func TestActorAnswersAreCopies(t *testing.T) {
	ctx := With(context.Background())
	a := &actors{}
	first, _ := From(ctx).Actor(ctx, 7, a.load)
	first.Name = "changed"
	first.Roles[0] = "changed"
	second, _ := From(ctx).Actor(ctx, 7, a.load)
	if second.Name == "changed" || second.Roles[0] != "Editor" {
		t.Fatalf("cached answer changed: %+v", second)
	}
}

func TestActorRespectsCap(t *testing.T) {
	cache := New()
	a := &actors{}
	for user := uint(1); user <= MaxSets+10; user++ {
		_, _ = cache.Actor(context.Background(), user, a.load)
	}
	cache.mu.Lock()
	stored := len(cache.actors)
	cache.mu.Unlock()
	if stored != MaxSets {
		t.Fatalf("stored = %d, want %d", stored, MaxSets)
	}
	_, _ = cache.Actor(context.Background(), MaxSets+5, a.load)
	if a.calls.Load() != MaxSets+11 {
		t.Fatalf("loads = %d", a.calls.Load())
	}
}

func TestActorConcurrentWithForget(t *testing.T) {
	ctx := With(context.Background())
	a := &actors{}
	var wg sync.WaitGroup
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				if i%8 == 0 && j%10 == 0 {
					Forget(ctx)
				}
				actor, err := From(ctx).Actor(ctx, uint(1+j%4), a.load)
				if err != nil || actor == nil || actor.ID != uint(1+j%4) {
					t.Errorf("actor = %+v, %v", actor, err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

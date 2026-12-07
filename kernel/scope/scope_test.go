package scope_test

import (
	"context"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

func TestScopeSnapshotAndHelpers(t *testing.T) {
	t.Parallel()
	if got := scope.From(context.Background()); got != (scope.Scope{}) {
		t.Fatalf("absent scope = %#v", got)
	}
	want := scope.Scope{
		Tenant:      7,
		Unit:        "directory.unit:12@7",
		Actor:       scope.Actor{ID: 22, Kind: scope.Support, OnBehalfOf: 23},
		Correlation: "request-1", Causation: "event-2", Locale: "fr-CA", TimeZone: "America/Toronto",
	}
	s := want
	ctx := scope.With(context.Background(), s)
	s.Tenant = 99
	s.Actor.ID = 98
	if got := scope.From(ctx); got != want {
		t.Fatalf("With must store a snapshot: %#v", got)
	}
	read := scope.From(ctx)
	read.Tenant = 100
	read.Actor.OnBehalfOf = 101
	if got := scope.From(ctx); got != want {
		t.Fatalf("From must return a value snapshot: %#v", got)
	}
	other := scope.WithTenant(ctx, 8)
	otherWant := want
	otherWant.Tenant = 8
	if got := scope.From(other); got != otherWant || scope.From(ctx) != want {
		t.Fatalf("WithTenant must change only the child tenant: %#v", got)
	}
	actor := scope.Actor{ID: 44, Kind: scope.Service}
	other = scope.WithActor(ctx, actor)
	otherWant = want
	otherWant.Actor = actor
	if got := scope.From(other); got != otherWant || scope.From(ctx) != want {
		t.Fatalf("WithActor must change only the child actor: %#v", got)
	}
}

func TestWithPreservesContextLifetimeAndOtherValues(t *testing.T) {
	t.Parallel()
	type otherKey struct{}
	deadline := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
	parent, cancel := context.WithDeadline(context.WithValue(context.Background(), otherKey{}, "kept"), deadline)
	t.Cleanup(cancel)
	ctx := scope.With(parent, scope.Scope{Tenant: 5})
	if got, ok := ctx.Deadline(); !ok || !got.Equal(deadline) {
		t.Fatalf("deadline = %v, %t", got, ok)
	}
	if got := ctx.Value(otherKey{}); got != "kept" {
		t.Fatalf("parent value = %#v", got)
	}
	cancel()
	if ctx.Err() != context.Canceled {
		t.Fatalf("scope must retain cancellation: %v", ctx.Err())
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("scope must retain its parent's Done channel")
	}
}

func TestTenantRequired(t *testing.T) {
	t.Parallel()
	for _, ctx := range []context.Context{context.Background(), scope.With(context.Background(), scope.Scope{Actor: scope.Actor{Kind: scope.System}})} {
		id, err := scope.Tenant(ctx)
		if id != 0 || errs.KindOf(err) != errs.Forbidden || !errs.Is(err, "core.scope.tenant_required") {
			t.Errorf("Tenant without tenant = %d, %v", id, err)
		}
	}
	const maxID scope.TenantID = 1<<64 - 1
	id, err := scope.Tenant(scope.WithTenant(context.Background(), maxID))
	if err != nil || id != maxID {
		t.Fatalf("Tenant at uint64 boundary = %d, %v", id, err)
	}
}

func TestCacheKeySeparatesTenantsAndEscapesParts(t *testing.T) {
	t.Parallel()
	ctx := scope.WithTenant(context.Background(), 7)
	tests := []struct {
		parts []string
		want  string
	}{
		{nil, "t7:"},
		{[]string{"records", "42"}, "t7:records:42"},
		{[]string{"a:b", "c"}, "t7:a%3Ab:c"},
		{[]string{"a", "b:c"}, "t7:a:b%3Ac"},
		{[]string{"%3A", "x%y"}, "t7:%253A:x%25y"},
		{[]string{"", "a", ""}, "t7::a:"},
		{[]string{"a/b", "é"}, "t7:a/b:é"},
	}
	for _, tt := range tests {
		if got := scope.CacheKey(ctx, tt.parts...); got != tt.want {
			t.Errorf("CacheKey(%q) = %q, want %q", tt.parts, got, tt.want)
		}
	}
	parts := []string{"a:b", "%"}
	scope.CacheKey(ctx, parts...)
	if parts[0] != "a:b" || parts[1] != "%" {
		t.Fatal("CacheKey must not mutate the caller's parts")
	}
	first := scope.CacheKey(ctx, "records", "42")
	second := scope.CacheKey(scope.WithTenant(ctx, 8), "records", "42")
	if first == second {
		t.Fatal("tenant cache keys must be isolated")
	}
	if got := scope.CacheKey(context.Background(), "records"); got != "t0:records" {
		t.Fatalf("installation cache key = %q", got)
	}
}

func TestScopesRemainIndependentDuringConcurrentReads(t *testing.T) {
	t.Parallel()
	parent := scope.With(context.Background(), scope.Scope{Correlation: "root"})
	for id := scope.TenantID(1); id <= 16; id++ {
		t.Run(scope.CacheKey(scope.WithTenant(parent, id)), func(t *testing.T) {
			t.Parallel()
			ctx := scope.WithTenant(parent, id)
			for i := 0; i < 20; i++ {
				read := scope.From(ctx)
				if read.Tenant != id || read.Correlation != "root" || scope.From(parent).Tenant != 0 {
					t.Fatalf("scopes leaked across contexts: %#v", read)
				}
			}
		})
	}
}

func TestActorAccountNamesTheAccountOfTheRealmInScope(t *testing.T) {
	for _, tc := range []struct {
		actor scope.Actor
		id    scope.ActorID
		ok    bool
	}{
		{scope.Actor{}, 0, false},
		{scope.Actor{Kind: scope.System}, 0, false},
		{scope.Actor{Kind: scope.User, ID: 5}, 5, true},
		{scope.Actor{Kind: scope.Service, ID: 5}, 0, false},
		{scope.Actor{Kind: scope.Support, ID: 7}, 0, false},
		{scope.Actor{Kind: scope.Support, ID: 7, OnBehalfOf: 9}, 9, true},
	} {
		if id, ok := tc.actor.Account(); id != tc.id || ok != tc.ok {
			t.Errorf("%+v.Account() = %d, %v; want %d, %v", tc.actor, id, ok, tc.id, tc.ok)
		}
	}
}

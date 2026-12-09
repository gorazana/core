package system

import (
	"context"
	"testing"

	"github.com/gorazana/core/kernel/scope"
)

func TestActorIsSystem(t *testing.T) {
	if got := Actor(); got != (scope.Actor{Kind: scope.System}) {
		t.Fatalf("Actor() = %+v", got)
	}
}

type foreignKey struct{}

func TestContextReplacesOnlyTheActor(t *testing.T) {
	base := scope.Scope{
		Tenant: 4, Unit: "unit-1", Actor: scope.Actor{ID: 7, Kind: scope.User},
		Correlation: "corr", Causation: "cause", Locale: "fr", TimeZone: "Europe/Paris",
	}
	ctx := context.WithValue(scope.With(t.Context(), base), foreignKey{}, "kept")
	got := Context(ctx)
	want := base
	want.Actor = scope.Actor{Kind: scope.System}
	if s := scope.From(got); s != want {
		t.Fatalf("scope = %+v, want %+v", s, want)
	}
	if got.Value(foreignKey{}) != "kept" {
		t.Fatal("foreign context value lost")
	}
	if scope.From(ctx).Actor != base.Actor {
		t.Fatal("parent context changed")
	}
}

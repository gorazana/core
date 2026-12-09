package readsource_test

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/readsource"
)

func TestInScopeNamesOnlyTheActorInScope(t *testing.T) {
	for _, tc := range []struct {
		actor scope.Actor
		read  uint
		want  bool
	}{
		{scope.Actor{Kind: scope.User, ID: 5}, 5, true},
		{scope.Actor{Kind: scope.User, ID: 5}, 6, false},
		{scope.Actor{Kind: scope.User, ID: 5}, 0, false},
		{scope.Actor{Kind: scope.System}, 0, true},
		{scope.Actor{Kind: scope.System}, 5, false},
		{scope.Actor{Kind: scope.Support, ID: 7}, 0, true},
		{scope.Actor{Kind: scope.Support, ID: 7}, 7, false},
		{scope.Actor{Kind: scope.Support, ID: 7, OnBehalfOf: 9}, 9, true},
		{scope.Actor{}, 0, false},
	} {
		ctx := scope.With(context.Background(), scope.Scope{Tenant: 1, Actor: tc.actor})
		if got := readsource.InScope(ctx, contracts.ReadActor{UserID: tc.read}); got != tc.want {
			t.Errorf("%+v / {%d} = %v; want %v", tc.actor, tc.read, got, tc.want)
		}
	}
}

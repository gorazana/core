package readsource

import (
	"context"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
)

// InScope reports whether actor names the actor in ctx's scope: actor.UserID
// equals scope.Actor.Account() when the scoped actor has an account of the
// realm in scope, and is 0 when it has none (System, Service, Support without
// OnBehalfOf). Anonymous is never in scope. A read source authorises the
// actor already in scope and never substitutes it (ADR-23 R59.8.4); InScope
// is deleted with ReadActor in step 10.
func InScope(ctx context.Context, actor contracts.ReadActor) bool {
	current := scope.From(ctx).Actor
	if current.Kind == scope.Anonymous {
		return false
	}
	account, ok := current.Account()
	if !ok {
		return actor.UserID == 0
	}
	return uint64(actor.UserID) == uint64(account)
}

package system

import (
	"context"

	"github.com/gorazana/core/kernel/scope"
)

// Actor is the System actor (ADR-23 R59.7.4). In production code only
// core constructs it, and only through this package.
func Actor() scope.Actor { return scope.Actor{Kind: scope.System} }

// Context returns ctx with Actor() as the scope's actor. Tenant, unit,
// locale, time zone, correlation and causation in ctx are kept
// (scope.WithActor).
func Context(ctx context.Context) context.Context {
	return scope.WithActor(ctx, Actor())
}

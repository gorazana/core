package http

import (
	"context"

	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/kernel/scope"

	contractslog "github.com/goravel/framework/contracts/log"
)

// LogContext projects only correlation and tenant onto a fresh canonical scope.
// Goravel logs every context value, so the request context (credentials, session
// data, form input and permission caches) must never reach its log handler.
func LogContext(ctx context.Context) context.Context {
	resolved := scope.From(ctx)
	out := context.Background()
	if resolved.Correlation == "" && resolved.Tenant == 0 {
		return out
	}
	return scope.With(out, scope.Scope{Correlation: resolved.Correlation, Tenant: resolved.Tenant})
}

// Log is the request-aware logger: Goravel's logger over LogContext(ctx).
// Use it instead of facades.Log().WithContext(ctx).
func Log(ctx context.Context) contractslog.Log {
	return LogWith(facades.Log(), ctx)
}

// LogWith applies LogContext to an injected logger.
func LogWith(logger contractslog.Log, ctx context.Context) contractslog.Log {
	return logger.WithContext(LogContext(ctx))
}

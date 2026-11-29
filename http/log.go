package http

import (
	"context"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"

	contractslog "github.com/goravel/framework/contracts/log"
)

// LogField names the only request values a log entry may carry. Goravel's
// Log().WithContext writes every context value with %+v (docs digest D17),
// and request contexts hold credential stamps, flashed old input, session
// state, tenant records and permission memos. Logging therefore never uses
// the request context directly: LogContext projects it onto a fresh context
// holding only these fields.
type LogField string

const (
	LogCorrelation LogField = "correlation_id"
	LogTenant      LogField = "tenant_id"
)

// LogContext returns a context for log entries that carries only the
// request's correlation ID and resolved tenant ID. It is detached from the
// request context on purpose: nothing else stored there can reach a log.
func LogContext(ctx context.Context) context.Context {
	out := context.Background()
	if ctx == nil {
		return out
	}
	if id := CorrelationID(ctx); id != "" {
		out = context.WithValue(out, LogCorrelation, id)
	}
	if scope, ok := contracts.TenantScopeFrom(ctx); ok {
		out = context.WithValue(out, LogTenant, scope.TenantID)
	}
	return out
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

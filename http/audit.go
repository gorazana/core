package http

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"regexp"

	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/authz/permissionset"
	"github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/requestmemo"
)

// CorrelationHeader carries a request's correlation ID in and out.
const CorrelationHeader = "X-Request-ID"

var correlationPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{8,64}$`)

type correlationKey struct{}

// Correlation gives every request an ID: a well-formed incoming
// X-Request-ID (set by a trusted proxy) or a new random one. It is echoed in
// the response and recorded with audit events and logs.
func Correlation() contractshttp.Middleware { return &correlation{} }

type correlation struct{}

func (*correlation) Signature() string { return "core.correlation" }
func (*correlation) Handle(ctx contractshttp.Context) {
	id := ctx.Request().Header(CorrelationHeader)
	if !correlationPattern.MatchString(id) {
		id = newCorrelation()
	}
	ctx.WithValue(correlationKey{}, id)
	// Per-request failure state (PERF-F2): every context derived from this
	// request, Detach snapshots included, shares it.
	failures := coredatabase.NewRequestFailures()
	ctx.WithValue(coredatabase.FailuresKey(), failures)
	// Connections a panicking statement did not release go back to the
	// pool when the request ends, even when it ends in a panic.
	defer failures.CloseHeld()
	// Per-request permission sets (PERF-F4, PA-05): installed up front for
	// every method (a lazy install would write the shared values map while
	// other goroutines read it), fresh per request, shared by derived
	// contexts and Detach snapshots.
	ctx.WithValue(permissionset.ContextKey(), permissionset.New())
	// Per-request memo of settings, locale formats and overrides (PERF-F6),
	// installed up front for the same reason.
	ctx.WithValue(requestmemo.ContextKey(), requestmemo.New())
	// Keep the legacy key while making correlation available to new readers,
	// including when a later middleware refuses the request.
	ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Correlation: id}))
	ctx.Response().Header(CorrelationHeader, id)
	ctx.Request().Next()
}

func newCorrelation() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// CorrelationID is the request's correlation ID, or "" outside a request.
func CorrelationID(ctx context.Context) string {
	id, _ := ctx.Value(correlationKey{}).(string)
	return id
}

// Audit records an event when an Audit module is installed. Recording never
// fails the caller's request: errors are logged with the correlation ID. A
// write that failed because the request ended is not logged; one that failed
// because the store is unavailable is a rate-limited warning without a stack
// and does not mark the request (PERF-F2).
func Audit(ctx context.Context, event contracts.AuditEvent) {
	writer, err := facades.Resolve[contracts.AuditWriter](contracts.AuditWriterBinding)
	if err != nil {
		return
	}
	if err := writer.Record(ctx, event); err != nil {
		if coredatabase.Aborted(ctx, err) {
			return
		}
		if coredatabase.IsUnavailable(err) {
			LogUnavailable(ctx, "Audit event "+event.Type, err)
			return
		}
		Log(ctx).Errorf("Audit event %s was not recorded (correlation %s): %v", event.Type, CorrelationID(ctx), err)
	}
}

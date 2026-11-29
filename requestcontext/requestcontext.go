// Package requestcontext keeps Goravel's pooled HTTP request wrapper out of
// database work and background goroutines (RACE-01).
//
// Goravel's gin driver (v1.18.0) implements contracts/http.Context with a
// pooled struct whose Done, Err, Deadline and Value methods read the pooled
// *gin.Context on every call. Each middleware and the handler get their own
// wrapper, returned to the pool as soon as that step returns, and the gin
// context behind them is reused for the next request. database/sql watches
// every query context from a separate goroutine (Rows.awaitDone, which may
// start or wake after the call returned), so a query run with a wrapper, or
// with a context whose Done reaches one, reads memory another request is
// writing.
//
// Detach is a pure function: it stores nothing and keeps no reference to the
// wrapper. Call it on the goroutine that owns ctx (the request goroutine for
// a wrapper) before handing the context to the ORM or to another goroutine.
// Core adapters call it (facades.Orm().WithContext, facades.TenantDB);
// controllers and use cases that spawn goroutines or derive a timeout call
// it first, on the wrapper itself, never on a context derived from it.
package requestcontext

import (
	"context"
	"time"

	contractshttp "github.com/goravel/framework/contracts/http"
)

// Detach returns a context safe to watch from any goroutine. The contract,
// by the kind of ctx:
//
//   - nil: nil.
//   - Goravel's HTTP request wrapper (contracts/http.Context): an immutable
//     snapshot taken now, on the calling goroutine — Goravel's own
//     Context(): the net/http request context (cancelled by net/http when
//     the request ends; it is not pooled, so watching it afterwards is safe)
//     with every request value copied onto it (tenant scope, locale,
//     correlation, identity and session memos; Goravel's internal response
//     and session keys excepted). The result never reads the wrapper.
//   - a context already returned by Detach for a cancellable context: itself.
//   - any other context with no cancellation (ctx.Done() == nil, for example
//     context.WithoutCancel chains, Background, console and job roots):
//     ctx unchanged. It stays uncancelled.
//   - any other cancellable context: a context whose values are read through
//     ctx and whose cancellation is ctx's own: the channel ctx.Done() and
//     ctx.Deadline() are read once, now, and afterwards only that channel is
//     watched. Err is context.Canceled, or context.DeadlineExceeded once the
//     captured deadline has passed; Cause is Err. So
//     WithTimeout(WithoutCancel(x), d) is bounded by d alone and a context
//     derived from the request keeps the request's cancellation.
//
// Values of a derived context are still read through ctx: if ctx was derived
// from a live wrapper (context.WithValue(wrapper, ...)), those reads reach
// the wrapper, so detach the wrapper first and derive from the result.
func Detach(ctx context.Context) context.Context {
	switch c := ctx.(type) {
	case nil:
		return nil
	case *detached:
		return c
	case contractshttp.Context:
		if snapshot := c.Context(); snapshot != nil {
			return snapshot
		}
		return context.Background()
	}
	done := ctx.Done()
	if done == nil {
		return ctx
	}
	deadline, hasDeadline := ctx.Deadline()
	return &detached{values: context.WithoutCancel(ctx), done: done, deadline: deadline, hasDeadline: hasDeadline}
}

// detached is immutable once built. Its values context is
// context.WithoutCancel(parent), whose Value hides the standard library's
// cancel-context key, so contexts derived from a detached context, and
// context.Cause, never walk into the parent for cancellation.
type detached struct {
	values      context.Context
	done        <-chan struct{}
	deadline    time.Time
	hasDeadline bool
}

func (d *detached) Deadline() (time.Time, bool) { return d.deadline, d.hasDeadline }
func (d *detached) Done() <-chan struct{}       { return d.done }
func (d *detached) Value(key any) any           { return d.values.Value(key) }

func (d *detached) Err() error {
	select {
	case <-d.done:
		if d.hasDeadline && !time.Now().Before(d.deadline) {
			return context.DeadlineExceeded
		}
		return context.Canceled
	default:
		return nil
	}
}

func (d *detached) String() string { return "requestcontext.Detach" }

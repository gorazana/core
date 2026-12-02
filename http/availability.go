package http

import (
	"context"
	"fmt"
	"strconv"

	kernelerrs "github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"

	contractshttp "github.com/goravel/framework/contracts/http"

	corecontracts "github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	coresession "github.com/gorazana/core/session"
)

// Unavailable answers (PERF-F2, PA-02). When the database cannot answer, a
// request is "unavailable", never "signed out" or "not allowed": it answers
// 503 with Retry-After, keeps the session (no redirect to /login, no form
// flash) and logs once, without a stack trace and with no audit row.
//
// Each request carries a coredatabase.RequestFailures (installed by
// Correlation). Identity, Gate and ErrorResponse mark it when they meet an
// infrastructure failure; FailedResponse then turns the request's 401, 403,
// 404 and 500 answers into UnavailableResponse. A request whose own context
// ended (the client went away, the request time limit) gets a bare 503 and
// nothing is logged.

// RetryAfterSeconds is the Retry-After of every 503 for an unavailable store.
const RetryAfterSeconds = 5

// failureLimiter limits the request-level warnings per source and error kind.
var failureLimiter = coredatabase.NewLimiter(coredatabase.FailureLogWindow, coredatabase.FailureLogKeys, nil)

// warnFailure writes one infrastructure warning (a seam for tests).
var warnFailure = func(ctx context.Context, format string, args ...any) {
	Log(ctx).Warningf(format, args...)
}

// MarkUnavailable records an infrastructure failure for the request in ctx.
func MarkUnavailable(ctx context.Context, err error) {
	if err == nil {
		err = kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable")
	}
	coredatabase.FailuresFrom(ctx).Mark(err)
}

// Unavailable reports whether the request in ctx met an infrastructure
// failure.
func Unavailable(ctx context.Context) bool {
	return coredatabase.FailuresFrom(ctx).Err() != nil
}

// ReportFailure classifies err for the request in ctx. It returns true when
// err was handled as an infrastructure outcome: an aborted request (its own
// context ended: nothing is marked or logged) or an unavailable store (the
// request is marked and one warning per request is logged, rate-limited by
// source and error kind). It returns false for any other error, which the
// caller handles as before.
func ReportFailure(ctx context.Context, source string, err error) bool {
	if err == nil {
		return false
	}
	if coredatabase.Aborted(ctx, err) {
		return true
	}
	if !coredatabase.IsUnavailable(err) {
		return false
	}
	MarkUnavailable(ctx, err)
	LogUnavailable(ctx, source, err)
	return true
}

// LogUnavailable writes one warning for an infrastructure failure: at most
// once per request (shared with the statement logger) and once per source
// and error kind a minute, with the number suppressed. No stack trace.
func LogUnavailable(ctx context.Context, source string, err error) {
	if !coredatabase.FailuresFrom(ctx).LogOnce() {
		return
	}
	allowed, suppressed := failureLimiter.Allow(source + "|" + coredatabase.Kind(err))
	if !allowed {
		return
	}
	warnFailure(ctx, "%s is unavailable (correlation %s, %d similar suppressed in the last minute): %v", source, kernelscope.From(ctx).Correlation, suppressed, err)
}

// failureMode decides how FailedResponse answers: only authentication,
// authorization, not-found and internal failures can be consequences of an
// unavailable store; validation, conflicts and rate limits never change.
type failureMode int

const (
	failureAsIs failureMode = iota
	failureAborted
	failureUnavailable
)

func failureModeFor(status int, aborted, marked bool) failureMode {
	switch status {
	case contractshttp.StatusUnauthorized, contractshttp.StatusForbidden, contractshttp.StatusNotFound, contractshttp.StatusInternalServerError:
	default:
		return failureAsIs
	}
	if aborted {
		return failureAborted
	}
	if marked {
		return failureUnavailable
	}
	return failureAsIs
}

func unavailableHeaders(ctx contractshttp.Context) {
	ctx.Response().Header("Retry-After", strconv.Itoa(RetryAfterSeconds))
	ctx.Response().Header("Cache-Control", "no-store")
}

// UnavailableResponse answers 503 with Retry-After and no-store: JSON
// clients get {"message"}, browsers the core error page (without the
// workspace shell, which would query the store again). It never redirects
// and never flashes form state, so the session and input stay as they were.
// A request whose context ended gets an empty 503.
func UnavailableResponse(ctx contractshttp.Context) contractshttp.Response {
	unavailableHeaders(ctx)
	if ctx.Err() != nil || ctx.Request().Method() == contractshttp.MethodHead {
		return ctx.Response().Status(contractshttp.StatusServiceUnavailable).String("")
	}
	message := Text(ctx, "core.error_body_503", nil)
	if WantsJSON(ctx) {
		return ctx.Response().Json(contractshttp.StatusServiceUnavailable, corecontracts.APIErrorResponse{Message: message, ReferenceID: kernelscope.From(ctx).Correlation})
	}
	return ErrorPage(ctx, contractshttp.StatusServiceUnavailable, message)
}

// AbortUnavailable stops a middleware chain with a 503 and Retry-After.
func AbortUnavailable(ctx contractshttp.Context) {
	unavailableHeaders(ctx)
	if ctx.Err() == nil && WantsJSON(ctx) {
		ctx.Request().AbortWithStatusJson(contractshttp.StatusServiceUnavailable, corecontracts.APIErrorResponse{Message: Text(ctx, "core.error_body_503", nil), ReferenceID: kernelscope.From(ctx).Correlation})
		return
	}
	ctx.Request().AbortWithStatus(contractshttp.StatusServiceUnavailable)
}

// StatementFailureLog is the core/database.FailureLog CoreProvider installs:
// statement failure warnings through Log, whose context carries only the
// correlation and tenant IDs.
func StatementFailureLog() coredatabase.FailureLog { return statementFailureLog{} }

type statementFailureLog struct{}

func (statementFailureLog) Warningf(ctx context.Context, format string, args ...any) {
	warnFailure(ctx, format, args...)
}

// SessionUnavailable answers 503 with Retry-After, right after StartSession,
// when the session store could not be read (the database session driver
// leaves coresession.UnavailableKey instead of an error, which Goravel would
// swallow and continue as signed out). Nothing after it runs, so there is no
// redirect to /login and no CSRF failure, and the driver refuses to save
// that session, so the stored one is kept.
func SessionUnavailable() contractshttp.Middleware { return &sessionUnavailable{} }

type sessionUnavailable struct{}

func (*sessionUnavailable) Signature() string { return "core.session_unavailable" }
func (*sessionUnavailable) Handle(ctx contractshttp.Context) {
	request := ctx.Request()
	if request.HasSession() {
		if failure := request.Session().Get(coresession.UnavailableKey); failure != nil {
			err := kernelerrs.Wrap(fmt.Errorf("%v", failure), kernelerrs.Unavailable, "core.session.unavailable")
			if ctx.Err() == nil {
				MarkUnavailable(ctx, err)
				LogUnavailable(ctx, "Session", err)
			}
			AbortUnavailable(ctx)
			return
		}
	}
	request.Next()
}

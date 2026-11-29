package database

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	gormlogger "gorm.io/gorm/logger"
)

// Statement failure logging (PERF-F2, PA-02). Goravel's GORM logger writes
// every failed statement with Errorf, which adds a stack trace, and during an
// outage that is every statement of every request (1.5 GB of log in 11
// minutes). The driver wrappers (driver.go) replace it on every connection
// with statementLogger, which keeps Goravel's logger for successes, slow
// statements, "record not found", debug output and ordinary SQL failures
// (bugs, constraint violations: Error level, as before), and for
// infrastructure failures (IsUnavailable) and statements that ran into their
// context's time limit:
//   - drops statements whose caller went away (context cancelled);
//   - logs at most one such failure per request (shared with core/http,
//     which logs the request's 503 through the same RequestFailures.LogOnce);
//   - limits each statement shape and error kind to one Warning a minute,
//     with the number suppressed, keeping at most 512 shapes;
//   - writes the shape (literals replaced by ?), never the arguments, and no
//     stack trace.
// It never marks the request: a degradable read that only logs still
// answers 200.

// FailureLog writes infrastructure warnings. CoreProvider installs an
// adapter over core/http.Log, whose context carries only the correlation
// and tenant IDs (core/database cannot import core/http).
type FailureLog interface {
	Warningf(ctx context.Context, format string, args ...any)
}

type failureLogHolder struct{ log FailureLog }

var failureLog atomic.Pointer[failureLogHolder]

// SetFailureLog installs the warning writer.
func SetFailureLog(log FailureLog) {
	if log == nil {
		failureLog.Store(nil)
		return
	}
	failureLog.Store(&failureLogHolder{log: log})
}

// statementLimiter is shared by every connection of the process.
var statementLimiter = NewLimiter(FailureLogWindow, FailureLogKeys, nil)

type statementLogger struct {
	inner   gormlogger.Interface
	limiter *Limiter
}

// newStatementLogger wraps inner (Goravel's GORM logger) once.
func newStatementLogger(inner gormlogger.Interface) gormlogger.Interface {
	if inner == nil {
		inner = gormlogger.Default
	}
	if _, wrapped := inner.(*statementLogger); wrapped {
		return inner
	}
	return &statementLogger{inner: inner, limiter: statementLimiter}
}

func (l *statementLogger) LogMode(level gormlogger.LogLevel) gormlogger.Interface {
	return &statementLogger{inner: l.inner.LogMode(level), limiter: l.limiter}
}

func (l *statementLogger) Info(ctx context.Context, msg string, data ...any) {
	l.inner.Info(ctx, msg, data...)
}

func (l *statementLogger) Warn(ctx context.Context, msg string, data ...any) {
	l.inner.Warn(ctx, msg, data...)
}

func (l *statementLogger) Error(ctx context.Context, msg string, data ...any) {
	l.inner.Error(ctx, msg, data...)
}

func (l *statementLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	if err == nil || errors.Is(err, gormlogger.ErrRecordNotFound) {
		l.inner.Trace(ctx, begin, fc, err)
		return
	}
	message, kind := "Database statement failed", Kind(err)
	switch {
	case Aborted(ctx, err) && !errors.Is(ctx.Err(), context.DeadlineExceeded):
		// The caller went away: nothing to report.
		return
	case Aborted(ctx, err):
		// The statement ran into its context's time limit (the 30 s
		// request limit, a provider deadline): a runaway statement is
		// worth one line.
		message, kind = "Database statement exceeded its time limit", "time_limit"
	case IsUniqueViolation(err):
		// A duplicate key is how repositories detect "already stored"
		// (deduplicated notices, idempotent inserts): not logged here. A
		// caller that did not expect it returns the error, which its own
		// error handling reports (PERF-B: 687 such lines in one bench).
		return
	case !IsUnavailable(err):
		// An ordinary SQL failure (a bug, a constraint) keeps Goravel's
		// error log and does not use the request's one failure line.
		l.inner.Trace(ctx, begin, fc, err)
		return
	}
	if failures := FailuresFrom(ctx); failures != nil && !failures.LogOnce() {
		return
	}
	sql, _ := fc()
	shape := StatementShape(sql)
	allowed, suppressed := l.limiter.Allow(kind + "|" + shape)
	if !allowed {
		return
	}
	format, args := "%s (%s, %d similar suppressed in the last minute): %s: %v", []any{message, kind, suppressed, shape, err}
	if holder := failureLog.Load(); holder != nil {
		holder.log.Warningf(ctx, format, args...)
		return
	}
	l.inner.Warn(context.Background(), format, args...)
}

var (
	shapeStrings = regexp.MustCompile(`'(?:[^']|'')*'`)
	shapeNumbers = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
	shapeLists   = regexp.MustCompile(`\(\s*\?(?:\s*,\s*\?)+\s*\)`)
	shapeSpaces  = regexp.MustCompile(`\s+`)
)

// statementShapeMax bounds a logged shape.
const statementShapeMax = 200

// StatementShape is sql with its literals replaced by ?, IN lists collapsed
// to (?), whitespace collapsed and the result cut at 200 characters: the
// same statement with other arguments has the same shape, and no argument
// reaches a log.
func StatementShape(sql string) string {
	shape := shapeStrings.ReplaceAllString(sql, "?")
	shape = shapeNumbers.ReplaceAllString(shape, "?")
	shape = shapeLists.ReplaceAllString(shape, "(?)")
	shape = strings.TrimSpace(shapeSpaces.ReplaceAllString(shape, " "))
	if len(shape) > statementShapeMax {
		shape = shape[:statementShapeMax]
	}
	return shape
}

package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	"github.com/jackc/pgx/v5/pgconn"
	sqlite3 "github.com/ncruces/go-sqlite3"
)

// Availability (PERF-F2, PA-02): which database errors mean "the store could
// not answer" rather than "no such row" or "not allowed", and per-request
// failure state so one outage gives one 503 and one log line per request.

// ErrConnectionWait is returned when a web request could not obtain a
// database connection within the configured wait (DB_CONN_WAIT_TIMEOUT).
// It is wrapped with the kernel Unavailable classification.
var ErrConnectionWait = errors.New("timed out waiting for a database connection")

// IsUnavailable reports whether err means the database could not answer:
// connection failures (PostgreSQL classes 08 and 53, admin shutdown and
// cannot-connect-now, refused, reset or broken connections, timeouts), a
// connection wait that ran out, a cancelled statement (57014) or a busy or
// locked SQLite database. Constraint violations, missing tables,
// serialization failures and "record not found" are not.
func IsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if containsUnavailable(err) || errors.Is(err, ErrConnectionWait) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		code := pgErr.Code
		return strings.HasPrefix(code, "08") || strings.HasPrefix(code, "53") ||
			code == "57P01" || code == "57P02" || code == "57P03" || code == "57014"
	}
	var connectErr *pgconn.ConnectError
	if errors.As(err, &connectErr) {
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || pgconn.Timeout(err) {
		return true
	}
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, sql.ErrConnDone) || errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, net.ErrClosed) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	return errors.Is(err, sqlite3.BUSY) || errors.Is(err, sqlite3.LOCKED)
}

// Joined permission/authentication decisions may precede an availability error.
// A storage outage must remain an outage regardless of unwrap-tree ordering.
func containsUnavailable(err error) bool {
	if err == nil {
		return false
	}
	if kernelerrs.KindOf(err) == kernelerrs.Unavailable {
		return true
	}
	switch wrapped := err.(type) {
	case interface{ Unwrap() []error }:
		for _, cause := range wrapped.Unwrap() {
			if containsUnavailable(cause) {
				return true
			}
		}
	case interface{ Unwrap() error }:
		return containsUnavailable(wrapped.Unwrap())
	}
	return false
}

// IsCanceled reports whether err is a cancellation.
func IsCanceled(err error) bool { return errors.Is(err, context.Canceled) }

// Aborted reports whether err is the consequence of the caller's own context
// ending (the client went away, a provider's deadline, the request time
// limit): ctx is done and err is that cancellation or an infrastructure error
// it caused. Decided by the caller's ctx, so a search provider's expired
// deadline is aborted for the provider and not for the request around it.
// Aborted errors are neither denials nor failures worth logging.
func Aborted(ctx context.Context, err error) bool {
	if ctx == nil || err == nil || ctx.Err() == nil {
		return false
	}
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ctx.Err()) || IsUnavailable(err)
}

// Classify marks a storage failure with the kernel's Unavailable kind while
// preserving its private cause for errors.Is/As. Unknown storage failures must
// never become a successful "signed out" or "denied" answer. Nil, cancellations
// and already classified unavailable errors are returned unchanged.
func Classify(err error) error {
	if err == nil || IsCanceled(err) || kernelerrs.KindOf(err) == kernelerrs.Unavailable {
		return err
	}
	return kernelerrs.Wrap(err, kernelerrs.Unavailable, "core.database.unavailable")
}

// Kind is a short, stable label for err, used as part of log limiter keys.
// IsUniqueViolation reports a duplicate primary or unique key (PostgreSQL
// 23505, SQLite UNIQUE/PRIMARY KEY constraint). Repositories use it as an
// "already there" answer (deduplicated notifications, idempotent inserts).
func IsUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "23505"
	}
	return errors.Is(err, sqlite3.CONSTRAINT_UNIQUE) || errors.Is(err, sqlite3.CONSTRAINT_PRIMARYKEY)
}

func Kind(err error) string {
	var pgErr *pgconn.PgError
	var connectErr *pgconn.ConnectError
	var netErr net.Error
	switch {
	case err == nil:
		return "none"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, ErrConnectionWait):
		return "connection_wait"
	case errors.As(err, &pgErr):
		return "pg_" + pgErr.Code
	case errors.As(err, &connectErr):
		return "connect"
	case errors.Is(err, context.DeadlineExceeded), pgconn.Timeout(err):
		return "timeout"
	case errors.Is(err, driver.ErrBadConn), errors.Is(err, sql.ErrConnDone):
		return "bad_conn"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "refused"
	case errors.As(err, &netErr), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, syscall.ECONNRESET):
		return "network"
	case errors.Is(err, sqlite3.BUSY), errors.Is(err, sqlite3.LOCKED):
		return "sqlite_busy"
	case containsUnavailable(err):
		return "unavailable"
	default:
		return "error"
	}
}

// RequestFailures is one request's failure state. core/http.Correlation
// installs it in every request (under FailuresKey); every context derived
// from the request (Detach snapshots, search providers) shares the pointer.
// It is safe for concurrent use.
type RequestFailures struct {
	first  atomic.Pointer[error]
	logged atomic.Bool
	once   sync.Map
	// waited is set when a statement's connection wait ran out: the request
	// has used its one wait and later statements fail at once.
	waited atomic.Bool
	// held are the connections statements took (acquire.go) and have not
	// released yet; CloseHeld returns them when the request ends, so a
	// panic between acquire and release cannot leak a pool slot.
	held sync.Map
}

type failuresKey struct{}

// NewRequestFailures returns an empty state.
func NewRequestFailures() *RequestFailures { return &RequestFailures{} }

// FailuresKey is the context key, for adapters that store request values
// themselves (Goravel's http.Context.WithValue).
func FailuresKey() any { return failuresKey{} }

// WithRequestFailures returns ctx carrying a new state (tests, adapters).
func WithRequestFailures(ctx context.Context) (context.Context, *RequestFailures) {
	failures := NewRequestFailures()
	return context.WithValue(ctx, failuresKey{}, failures), failures
}

// FailuresFrom returns the request's state, or nil outside a web request
// (jobs, console commands).
func FailuresFrom(ctx context.Context) *RequestFailures {
	if ctx == nil {
		return nil
	}
	failures, _ := ctx.Value(failuresKey{}).(*RequestFailures)
	return failures
}

// Mark records that the request met an infrastructure failure. The first
// error wins.
func (f *RequestFailures) Mark(err error) {
	if f == nil || err == nil {
		return
	}
	f.first.CompareAndSwap(nil, &err)
}

// Err is the first failure, or nil.
func (f *RequestFailures) Err() error {
	if f == nil {
		return nil
	}
	if err := f.first.Load(); err != nil {
		return *err
	}
	return nil
}

// LogOnce reports true exactly once per request: infrastructure failures
// are logged once per request, whichever layer sees them first.
func (f *RequestFailures) LogOnce() bool {
	return f == nil || f.logged.CompareAndSwap(false, true)
}

// waitSpent reports whether the request may no longer wait for a
// connection: a wait already ran out, or the request met an outage.
func (f *RequestFailures) waitSpent() bool {
	return f.waited.Load() || IsUnavailable(f.Err())
}

func (f *RequestFailures) hold(conn *sql.Conn)    { f.held.Store(conn, struct{}{}) }
func (f *RequestFailures) release(conn *sql.Conn) { f.held.Delete(conn) }

// CloseHeld returns every connection a statement of this request took and
// did not release (a GORM callback panicked between acquire and release).
// core/http.Correlation calls it when the request ends. Closing waits for
// an operation still using the connection.
func (f *RequestFailures) CloseHeld() {
	if f == nil {
		return
	}
	f.held.Range(func(key, _ any) bool {
		f.held.Delete(key)
		if conn, ok := key.(*sql.Conn); ok {
			_ = conn.Close()
		}
		return true
	})
}

// Once reports true the first time key is seen in this request.
func (f *RequestFailures) Once(key string) bool {
	if f == nil {
		return true
	}
	_, seen := f.once.LoadOrStore(key, struct{}{})
	return !seen
}

// Limiter lets one event per key and window through and counts the rest.
// It keeps at most max keys; on overflow it starts again empty.
type Limiter struct {
	mu      sync.Mutex
	window  time.Duration
	max     int
	now     func() time.Time
	entries map[string]*limitEntry
}

type limitEntry struct {
	last       time.Time
	suppressed int
}

// Failure log limits: one line per key and minute, at most 512 keys.
const (
	FailureLogWindow = time.Minute
	FailureLogKeys   = 512
)

// NewLimiter returns a limiter; now may be nil (time.Now).
func NewLimiter(window time.Duration, max int, now func() time.Time) *Limiter {
	if now == nil {
		now = time.Now
	}
	if max < 1 {
		max = 1
	}
	return &Limiter{window: window, max: max, now: now, entries: map[string]*limitEntry{}}
}

// Allow reports whether an event for key may be logged now and how many
// events for key were suppressed since the last one that was.
func (l *Limiter) Allow(key string) (bool, int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	entry, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= l.max {
			l.entries = map[string]*limitEntry{}
		}
		l.entries[key] = &limitEntry{last: now}
		return true, 0
	}
	if now.Sub(entry.last) >= l.window {
		suppressed := entry.suppressed
		entry.last, entry.suppressed = now, 0
		return true, suppressed
	}
	entry.suppressed++
	return false, 0
}

// Len is the number of keys held.
func (l *Limiter) Len() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.entries)
}

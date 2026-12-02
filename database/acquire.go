package database

import (
	"context"
	"database/sql"
	"errors"
	"time"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	"gorm.io/gorm"
)

// Connection-wait limit (PERF-F2). database/sql waits for a free pooled
// connection until the statement's context ends, which for a web request is
// the 30 s request limit: in an exhausted pool every request queues for 30 s
// and then fails. These callbacks bound the wait for web requests only:
// before each Create, Query, Update, Delete and Raw (Exec) statement whose
// context carries the request's RequestFailures and whose connection pool is
// the connection's own *sql.DB (not a transaction), the statement takes a
// connection with db.Conn under a context limited to the wait, then runs on
// it with the full request context; the connection is released when the
// statement ends. A wait that runs out fails the statement with
// the kernel Unavailable kind and ErrConnectionWait (core/http answers 503).
// Each request has one wait: once a wait ran out, or the request was marked
// unavailable, its later statements fail at once, so a request never waits
// k x DB_CONN_WAIT_TIMEOUT. A connection not released because a callback
// panicked is returned when the request ends (RequestFailures.CloseHeld).
//
// Not bounded: jobs and console commands (no RequestFailures, whatever
// their deadlines), work that outlives its request (a context that cannot
// be cancelled), statements inside transactions, Row/Rows/Scan of raw
// SQL and Begin (they wait until the request context ends).

const (
	acquireCallback = "starter:acquire"
	releaseCallback = "starter:release"
)

type heldKey struct{}

// held is the connection one statement took; stmt guards against cloned
// statements (nested sessions copy Settings) releasing it.
type held struct {
	stmt     *gorm.Statement
	pool     gorm.ConnPool
	conn     *sql.Conn
	failures *RequestFailures
}

func registerAcquire(db *gorm.DB, wait time.Duration) error {
	if wait <= 0 {
		return nil
	}
	acquire := func(tx *gorm.DB) { acquireConnection(tx, wait) }
	callbacks := db.Callback()
	register := []error{
		callbacks.Create().Before("*").Register(acquireCallback, acquire),
		callbacks.Query().Before("*").Register(acquireCallback, acquire),
		callbacks.Update().Before("*").Register(acquireCallback, acquire),
		callbacks.Delete().Before("*").Register(acquireCallback, acquire),
		callbacks.Raw().Before("*").Register(acquireCallback, acquire),
		callbacks.Create().After("*").Register(releaseCallback, releaseConnection),
		callbacks.Query().After("*").Register(releaseCallback, releaseConnection),
		callbacks.Update().After("*").Register(releaseCallback, releaseConnection),
		callbacks.Delete().After("*").Register(releaseCallback, releaseConnection),
		callbacks.Raw().After("*").Register(releaseCallback, releaseConnection),
	}
	return errors.Join(register...)
}

func acquireConnection(tx *gorm.DB, wait time.Duration) {
	if tx.Error != nil || tx.DryRun || tx.Statement == nil {
		return
	}
	pool, ok := tx.Statement.ConnPool.(*sql.DB)
	if !ok {
		return
	}
	ctx := tx.Statement.Context
	// A context that can never be cancelled (context.WithoutCancel, as used
	// by work that outlives its request: account emails, outbox dispatch,
	// restores) is not the request's statement even when it carries the
	// request's values. Binding it would let the request's CloseHeld close
	// its connection mid-use at request end, and its wait is not the
	// request's (PERF-B).
	if ctx == nil || ctx.Done() == nil {
		return
	}
	failures := FailuresFrom(ctx)
	if failures == nil {
		return
	}
	// One wait per request: after a wait ran out, or once the request met
	// an outage, statements fail at once instead of waiting again.
	if failures.waitSpent() {
		_ = tx.AddError(kernelerrs.Wrap(ErrConnectionWait, kernelerrs.Unavailable, "core.database.connection_wait"))
		return
	}
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	conn, err := pool.Conn(waitCtx)
	cancel()
	if err != nil {
		switch {
		case ctx.Err() != nil:
			_ = tx.AddError(ctx.Err())
		case errors.Is(err, context.DeadlineExceeded):
			failures.waited.Store(true)
			_ = tx.AddError(kernelerrs.Wrap(errors.Join(ErrConnectionWait, err), kernelerrs.Unavailable, "core.database.connection_wait"))
		default:
			_ = tx.AddError(err)
		}
		return
	}
	failures.hold(conn)
	tx.Statement.Settings.Store(heldKey{}, &held{stmt: tx.Statement, pool: pool, conn: conn, failures: failures})
	tx.Statement.ConnPool = conn
}

func releaseConnection(tx *gorm.DB) {
	if tx.Statement == nil {
		return
	}
	value, ok := tx.Statement.Settings.Load(heldKey{})
	if !ok {
		return
	}
	h, ok := value.(*held)
	if !ok || h.stmt != tx.Statement {
		return
	}
	tx.Statement.Settings.Delete(heldKey{})
	if tx.Statement.ConnPool == h.conn {
		tx.Statement.ConnPool = h.pool
	}
	h.failures.release(h.conn)
	_ = h.conn.Close()
}

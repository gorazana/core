package database

import (
	"context"
	"sort"
	"sync"
	"sync/atomic"

	"github.com/goravel/framework/contracts/database/orm"
	gormio "gorm.io/gorm"
)

// Query audit (PERF-A1): a development-only statement counter. When it is
// enabled (DB_QUERY_AUDIT=true, never in production), every ORM statement run
// with a context that carries a QueryCounter is recorded in that counter. The
// request middleware (core/http.QueryAudit) puts one counter in each request;
// tests use CountQueries. Disabled, it costs one atomic load per Query().

var (
	queryAuditOn   atomic.Bool
	instrumentedDB sync.Map // GORM callback registry -> struct{}
)

// EnableQueryAudit turns statement recording on or off for the process.
func EnableQueryAudit(on bool) { queryAuditOn.Store(on) }

// QueryAuditEnabled reports whether statement recording is on.
func QueryAuditEnabled() bool { return queryAuditOn.Load() }

type queryCounterKey struct{}

// QueryCounter collects the statements of one request or test block. It is
// safe for concurrent use (search providers query in parallel).
type QueryCounter struct {
	mu         sync.Mutex
	statements []string
	shapes     []string
}

// NewQueryCounter returns an empty counter, for adapters that store it in a
// request themselves (under QueryCounterKey).
func NewQueryCounter() *QueryCounter { return &QueryCounter{} }

// WithQueryCounter returns ctx carrying a new counter.
func WithQueryCounter(ctx context.Context) (context.Context, *QueryCounter) {
	counter := NewQueryCounter()
	return context.WithValue(ctx, queryCounterKey{}, counter), counter
}

// QueryCounterKey is the context key of the counter, for adapters that store
// request values themselves (Goravel's http.Context.WithValue).
func QueryCounterKey() any { return queryCounterKey{} }

// QueryCounterFrom returns the counter in ctx, if any.
func QueryCounterFrom(ctx context.Context) (*QueryCounter, bool) {
	if ctx == nil {
		return nil, false
	}
	counter, ok := ctx.Value(queryCounterKey{}).(*QueryCounter)
	return counter, ok && counter != nil
}

// Record adds one statement: its SQL with arguments and its shape (the SQL
// before the arguments are bound), which identifies statements run in a loop.
func (c *QueryCounter) Record(statement, shape string) {
	c.mu.Lock()
	c.statements = append(c.statements, statement)
	c.shapes = append(c.shapes, shape)
	c.mu.Unlock()
}

// QueryReport summarises a counter.
type QueryReport struct {
	// Statements is the number of statements run.
	Statements int `json:"statements"`
	// Duplicates counts statements identical to an earlier one (same SQL and
	// arguments): work the request had already done.
	Duplicates int `json:"duplicates"`
	// Repeated counts statements whose shape ran before with other
	// arguments: the signature of a query inside a loop (N+1).
	Repeated int `json:"repeated"`
	// Top lists the most frequent shapes (at most 10, at least 2 runs).
	Top []QueryShape `json:"top,omitempty"`
}

// QueryShape is one statement shape and how often it ran.
type QueryShape struct {
	SQL   string `json:"sql"`
	Count int    `json:"count"`
}

// Report summarises the statements recorded so far.
func (c *QueryCounter) Report() QueryReport {
	c.mu.Lock()
	defer c.mu.Unlock()
	report := QueryReport{Statements: len(c.statements)}
	seen := make(map[string]int, len(c.statements))
	for _, s := range c.statements {
		if seen[s] > 0 {
			report.Duplicates++
		}
		seen[s]++
	}
	shapes := make(map[string]int, len(c.shapes))
	for _, s := range c.shapes {
		if shapes[s] > 0 {
			report.Repeated++
		}
		shapes[s]++
	}
	for sql, n := range shapes {
		if n > 1 {
			report.Top = append(report.Top, QueryShape{SQL: sql, Count: n})
		}
	}
	sort.Slice(report.Top, func(i, j int) bool {
		if report.Top[i].Count != report.Top[j].Count {
			return report.Top[i].Count > report.Top[j].Count
		}
		return report.Top[i].SQL < report.Top[j].SQL
	})
	if len(report.Top) > 10 {
		report.Top = report.Top[:10]
	}
	return report
}

// Statements returns a copy of the recorded statements, in order.
func (c *QueryCounter) Statements() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.statements...)
}

// instrumentQuery registers the recording callbacks once on the GORM
// instance behind query (all sessions of one connection share its callbacks).
func instrumentQuery(query orm.Query) {
	if !queryAuditOn.Load() || query == nil {
		return
	}
	holder, ok := query.(interface{ Instance() *gormio.DB })
	if !ok {
		return
	}
	instrumentGorm(holder.Instance())
}

// instrumentGorm registers the recording callbacks on db's callback
// registry, once.
func instrumentGorm(db *gormio.DB) {
	if db == nil || db.Config == nil {
		return
	}
	// Sessions copy *gorm.Config, but every copy shares one callback
	// registry: register on it once.
	callbacks := db.Callback()
	if _, done := instrumentedDB.LoadOrStore(callbacks, struct{}{}); done {
		return
	}
	record := func(tx *gormio.DB) {
		if tx.Statement == nil {
			return
		}
		counter, ok := QueryCounterFrom(tx.Statement.Context)
		if !ok {
			return
		}
		shape := tx.Statement.SQL.String()
		if shape == "" {
			return
		}
		counter.Record(tx.Dialector.Explain(shape, tx.Statement.Vars...), shape)
	}
	const name = "starter:query_audit"
	_ = callbacks.Create().After("gorm:create").Register(name, record)
	_ = callbacks.Query().After("gorm:query").Register(name, record)
	_ = callbacks.Update().After("gorm:update").Register(name, record)
	_ = callbacks.Delete().After("gorm:delete").Register(name, record)
	_ = callbacks.Row().After("gorm:row").Register(name, record)
	_ = callbacks.Raw().After("gorm:raw").Register(name, record)
}

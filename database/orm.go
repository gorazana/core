package database

import (
	"context"
	"sync"

	"github.com/goravel/framework/contracts/database/orm"

	"github.com/gorazana/core/requestcontext"
)

// connectionMu serializes Goravel v1.18's named-connection cache: every
// Orm.Connection call reads, and on first use of a name writes, one map
// shared by all ORM instances without a lock (framework database/orm/orm.go
// Connection; schema.Schema.Connection reaches the same map). It also
// guards the database.connections configuration subtree, which tenancy
// writes at runtime and the framework reads while building a connection
// (PA-03); see connections.go.
var connectionMu sync.Mutex

// LockConnections holds the named-connection cache lock until the returned
// function is called. Adapters that resolve connections through framework
// APIs which bypass SafeOrm (schema.Schema.Connection) take it around the
// call. Never call SafeOrm(...).Connection while holding it.
func LockConnections() (unlock func()) {
	connectionMu.Lock()
	return connectionMu.Unlock
}

// SafeOrm adapts Goravel's shared ORM for concurrent request work (RACE-01).
// The adapter is stateless: it never mutates the shared ORM instance.
//   - WithContext detaches the context first (requestcontext.Detach): a
//     request wrapper becomes an immutable snapshot and any other
//     cancellable context exposes only its captured Done channel, so
//     database/sql's watcher goroutines never call into Goravel's pooled
//     HTTP request wrapper; the framework then builds a fresh ORM value and
//     fresh query session for it.
//   - Connection resolves names under the connection cache lock.
//
// Everything else is the framework's ORM.
func SafeOrm(inner orm.Orm) orm.Orm {
	if inner == nil {
		return nil
	}
	if safe, ok := inner.(safeOrm); ok {
		return safe
	}
	return safeOrm{inner}
}

type safeOrm struct{ orm.Orm }

func (o safeOrm) WithContext(ctx context.Context) orm.Orm {
	return safeOrm{o.Orm.WithContext(requestcontext.Detach(ctx))}
}

func (o safeOrm) Connection(name string) orm.Orm {
	unlock := LockConnections()
	defer unlock()
	return SafeOrm(o.Orm.Connection(name))
}

// Query is the framework's query; with the query audit on (development
// only) its connection records each statement in the context's counter.
func (o safeOrm) Query() orm.Query {
	query := o.Orm.Query()
	instrumentQuery(query)
	return query
}

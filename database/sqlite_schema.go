package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"time"

	sqlitedriver "github.com/ncruces/go-sqlite3/driver"
)

// SQLite pool connections and schema changes (SQLITE-SCHEMA-01).
//
// A SQLite connection keeps its own copy of the schema and only checks it
// against the file when a statement first steps; preparing reuses the copy.
// When another connection of the pool changed the schema in the meantime
// (migrations, MigrateScoped while a store is installed, a module install),
// a statement such as "SELECT *" is prepared with the old column list,
// database/sql takes that list from the driver, and the first step
// re-prepares the statement with the new one: the native driver then fails
// the read with "sqlite3: bad parameter or other API misuse" (SQLITE_MISUSE,
// column count mismatch). A connection left idle across a schema change was
// enough: every pool that ever ran two statements at once keeps one, and a
// burst of concurrent reads takes it.
//
// freshSchemaConnector closes that gap where the pool hands a connection
// out: before an idle connection is reused, database/sql calls ResetSession,
// which runs one statement that reads the schema table. Its first step
// compares the schema cookie and, when another connection changed it,
// reloads the connection's schema, so the caller's statement is prepared
// against the current tables. A connection whose refresh fails is discarded
// (driver.ErrBadConn) and the pool opens a fresh one. New connections need
// no refresh.

// sqliteBusyTimeout bounds the native driver's busy wait (a minute by
// default, longer than the HTTP request budget) on every connection.
const sqliteBusyTimeout = 3 * time.Second

// refreshSchemaSQL touches the schema table, so its first step verifies the
// schema cookie; LIMIT 0 reads no row.
const refreshSchemaSQL = "SELECT 1 FROM sqlite_schema LIMIT 0"

// openSQLitePool opens the SQLite pool for dsn with a bounded busy wait on
// every connection and the schema refresh above.
func openSQLitePool(dsn string) (*sql.DB, error) {
	inner, err := (&sqlitedriver.SQLite{}).OpenConnector(dsn)
	if err != nil {
		return nil, err
	}
	return sql.OpenDB(freshSchemaConnector{inner}), nil
}

type freshSchemaConnector struct{ inner driver.Connector }

func (c freshSchemaConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c freshSchemaConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	native, ok := conn.(sqlitedriver.Conn)
	if !ok {
		return conn, nil // not the native driver: nothing to bound or refresh
	}
	if err := native.Raw().BusyTimeout(sqliteBusyTimeout); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return freshSchemaConn{native}, nil
}

// freshSchemaConn is the native connection with ResetSession; it forwards
// every interface database/sql and the GORM driver use, Raw included.
type freshSchemaConn struct{ sqlitedriver.Conn }

var (
	_ sqlitedriver.Conn        = freshSchemaConn{}
	_ driver.ExecerContext     = freshSchemaConn{}
	_ driver.NamedValueChecker = freshSchemaConn{}
	_ driver.SessionResetter   = freshSchemaConn{}
)

func (c freshSchemaConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if execer, ok := c.Conn.(driver.ExecerContext); ok {
		return execer.ExecContext(ctx, query, args)
	}
	return nil, driver.ErrSkip
}

func (c freshSchemaConn) CheckNamedValue(arg *driver.NamedValue) error {
	if checker, ok := c.Conn.(driver.NamedValueChecker); ok {
		return checker.CheckNamedValue(arg)
	}
	return driver.ErrSkip
}

// ResetSession reloads the connection's schema when another connection
// changed it since this one last ran a statement.
func (c freshSchemaConn) ResetSession(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	native := c.Raw()
	old := native.SetInterrupt(ctx)
	defer native.SetInterrupt(old)
	if err := native.Exec(refreshSchemaSQL); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return driver.ErrBadConn
	}
	return nil
}

package database

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"time"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	"github.com/goravel/framework/contracts/database/driver"
	postgresfacades "github.com/goravel/postgres/facades"
	goravelsqlite "github.com/goravel/sqlite"
	sqlitefacades "github.com/goravel/sqlite/facades"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgconn/ctxwatch"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
	sqlite3 "github.com/ncruces/go-sqlite3"
	sqlitedriver "github.com/ncruces/go-sqlite3/driver"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Driver wrappers (PERF-F2). Every connection profile's "via" callback uses
// Postgres(name) or Sqlite(name) instead of the Goravel driver facades
// (tests/architecture enforces it), so every connection the framework
// builds — default, landlord, shared and isolated tenant, transfer and
// disposable profiles — gets:
//   - PostgreSQL runtime parameters appended to its DSN when absent
//     (connect_timeout, idle_in_transaction_session_timeout and, when set,
//     client_connection_check_interval; see Runtime);
//   - the statement failure logger (statementlog.go);
//   - the connection-wait limit for web requests (acquire.go);
//   - for PostgreSQL, server-side cancellation of a statement whose
//     context ended (cancellingPostgres below).
//
// The hook is the GORM dialector's Initialize, which gorm.Open runs before
// it returns the instance and before Goravel caches it (driver.BuildGorm),
// so the logger and callbacks are in place before any other goroutine can
// use the connection. The wrapper forwards everything else, including
// savepoints and error translation, to the driver's own dialector.

// Postgres is the PostgreSQL driver for connection profile name.
func Postgres(name string) (driver.Driver, error) {
	inner, err := postgresfacades.Postgres(name)
	if err != nil {
		return nil, err
	}
	return Resilient(inner), nil
}

// Sqlite is the SQLite driver for connection profile name.
func Sqlite(name string) (driver.Driver, error) {
	inner, err := sqlitefacades.Sqlite(name)
	if err != nil {
		return nil, err
	}
	return Resilient(inner), nil
}

// Resilient wraps a Goravel database driver (see the package comment above).
func Resilient(inner driver.Driver) driver.Driver {
	if inner == nil {
		return nil
	}
	if wrapped, ok := inner.(resilientDriver); ok {
		return wrapped
	}
	return resilientDriver{Driver: inner}
}

type resilientDriver struct{ driver.Driver }

func (d resilientDriver) Pool() contractsdatabase.Pool {
	pool := d.Driver.Pool()
	runtime := CurrentRuntime()
	wrap := func(configs []contractsdatabase.Config) []contractsdatabase.Config {
		if configs == nil {
			return nil
		}
		out := make([]contractsdatabase.Config, len(configs))
		for i, config := range configs {
			config.Dialector = wrapDialector(config.Dialector, runtime)
			out[i] = config
		}
		return out
	}
	return contractsdatabase.Pool{Readers: wrap(pool.Readers), Writers: wrap(pool.Writers)}
}

// wrapDialector returns d wrapped once, with PostgreSQL runtime parameters
// added to a copy of its configuration.
func wrapDialector(d gorm.Dialector, runtime Runtime) gorm.Dialector {
	if d == nil {
		return nil
	}
	if _, wrapped := d.(*dialector); wrapped {
		return d
	}
	if pg, ok := d.(*gormpostgres.Dialector); ok && pg.Config != nil {
		config := *pg.Config
		config.DSN = WithRuntimeParams(config.DSN, runtime)
		d = &gormpostgres.Dialector{Config: &config}
	}
	return &dialector{Dialector: d, wait: runtime.ConnectionWait}
}

type dialector struct {
	gorm.Dialector
	wait time.Duration
}

func (d *dialector) Initialize(db *gorm.DB) error {
	inner := d.Dialector
	if pg, ok := inner.(*gormpostgres.Dialector); ok {
		cancelling, err := cancellingPostgres(pg)
		if err != nil {
			return err
		}
		inner = cancelling
	}
	// The native driver's default busy handler waits a minute, longer than
	// the HTTP request budget. Bound the wait on every physical connection,
	// not just the first one in the pool. Never replay a transaction.
	if sqlite, ok := inner.(*goravelsqlite.Dialector); ok && sqlite.Conn == nil {
		pool, err := sqlitedriver.Open(sqlite.DSN, func(conn *sqlite3.Conn) error {
			return conn.BusyTimeout(3 * time.Second)
		})
		if err != nil {
			return err
		}
		inner = goravelsqlite.OpenDB(pool)
	}
	if err := inner.Initialize(db); err != nil {
		return err
	}
	db.Config.Logger = newStatementLogger(db.Config.Logger)
	return registerAcquire(db, d.wait)
}

// Server-side cancellation (PERF-F2). pgx's default context handling only
// sets a deadline on the socket when a statement's context ends, so the
// client gives up while PostgreSQL keeps running the statement. Statements
// of a web request that ran into the 30 s request limit, or whose client
// went away, would keep their backend busy. cancellingPostgres opens the
// connection pool exactly as gorm's PostgreSQL dialector does (same pgx
// configuration, simple protocol and time zone handling) but with
// CancelRequestContextWatcherHandler: an ended context sends PostgreSQL a
// cancel request at once, and the socket deadline (cancelDeadlineDelay
// later) remains the fallback. Jobs without a deadline are unaffected.

// cancelDeadlineDelay is how long a cancelled statement may take to return
// before the connection is given up.
const cancelDeadlineDelay = 2 * time.Second

// cancelOnContextEnd is the pgconn.Config.BuildContextWatcherHandler.
func cancelOnContextEnd(conn *pgconn.PgConn) ctxwatch.Handler {
	return &pgconn.CancelRequestContextWatcherHandler{Conn: conn, DeadlineDelay: cancelDeadlineDelay}
}

var timeZoneMatcher = regexp.MustCompile("(time_zone|TimeZone|timezone)=(.*?)($|&| )")

// cancellingPostgres returns pg with its connection pool opened with
// server-side cancellation. A dialector that already has a pool or a
// driver name is returned unchanged. Opening the pool does not connect.
func cancellingPostgres(pg *gormpostgres.Dialector) (gorm.Dialector, error) {
	if pg.Config == nil || pg.Conn != nil || pg.DriverName != "" {
		return pg, nil
	}
	config, err := pgx.ParseConfig(pg.DSN)
	if err != nil {
		return nil, err
	}
	if pg.PreferSimpleProtocol {
		config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	}
	config.BuildContextWatcherHandler = cancelOnContextEnd
	var options []stdlib.OptionOpenDB
	if result := timeZoneMatcher.FindStringSubmatch(pg.DSN); len(result) > 2 {
		config.RuntimeParams["timezone"] = result[2]
		options = append(options, stdlib.OptionAfterConnect(func(_ context.Context, conn *pgx.Conn) error {
			loc, err := time.LoadLocation(result[2])
			if err != nil {
				return err
			}
			conn.TypeMap().RegisterType(&pgtype.Type{Name: "timestamp", OID: pgtype.TimestampOID, Codec: &pgtype.TimestampCodec{ScanLocation: loc}})
			return nil
		}))
	}
	copied := *pg.Config
	copied.Conn = stdlib.OpenDB(*config, options...)
	return &gormpostgres.Dialector{Config: &copied}, nil
}

// SavePoint and RollbackTo forward to the driver's dialector (gorm checks
// db.Dialector for them).
func (d *dialector) SavePoint(tx *gorm.DB, name string) error {
	if savePointer, ok := d.Dialector.(gorm.SavePointerDialectorInterface); ok {
		return savePointer.SavePoint(tx, name)
	}
	return gorm.ErrUnsupportedDriver
}

func (d *dialector) RollbackTo(tx *gorm.DB, name string) error {
	if savePointer, ok := d.Dialector.(gorm.SavePointerDialectorInterface); ok {
		return savePointer.RollbackTo(tx, name)
	}
	return gorm.ErrUnsupportedDriver
}

// Translate forwards gorm's error translation when the driver has one.
func (d *dialector) Translate(err error) error {
	if translator, ok := d.Dialector.(gorm.ErrorTranslator); ok {
		return translator.Translate(err)
	}
	return err
}

// WithRuntimeParams appends the PostgreSQL runtime parameters to dsn when
// it does not set them itself: connect_timeout (seconds),
// idle_in_transaction_session_timeout and client_connection_check_interval
// (milliseconds); 0 omits a parameter. It handles URL DSNs (Goravel builds
// postgres://user:password@host:port/db?...) and keyword DSNs ("host=...
// dbname=..."). Nothing already in dsn is re-encoded or changed, so
// passwords with special characters keep their bytes. An empty dsn stays
// empty.
func WithRuntimeParams(dsn string, runtime Runtime) string {
	if strings.TrimSpace(dsn) == "" {
		return dsn
	}
	params := []struct {
		key   string
		value int
	}{
		{"connect_timeout", runtime.ConnectTimeoutS},
		{"idle_in_transaction_session_timeout", runtime.IdleInTransactionMS},
		{"client_connection_check_interval", runtime.ClientCheckMS},
	}
	url := strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://")
	for _, param := range params {
		if param.value <= 0 || dsnHasKey(dsn, param.key, url) {
			continue
		}
		pair := param.key + "=" + strconv.Itoa(param.value)
		if !url {
			dsn += " " + pair
			continue
		}
		if strings.Contains(dsn[urlQueryStart(dsn):], "?") {
			dsn += "&" + pair
		} else {
			dsn += "?" + pair
		}
	}
	return dsn
}

// urlQueryStart is where a URL DSN's query can begin: after the last @ (the
// password may contain ? or &), or after the scheme without credentials.
func urlQueryStart(dsn string) int {
	if at := strings.LastIndex(dsn, "@"); at >= 0 {
		return at
	}
	return strings.Index(dsn, "://") + 3
}

func dsnHasKey(dsn, key string, url bool) bool {
	if url {
		start := urlQueryStart(dsn)
		q := strings.Index(dsn[start:], "?")
		if q < 0 {
			return false
		}
		for _, part := range strings.Split(dsn[start+q+1:], "&") {
			if name, _, _ := strings.Cut(part, "="); name == key {
				return true
			}
		}
		return false
	}
	return regexp.MustCompile(`(^|\s)` + regexp.QuoteMeta(key) + `\s*=`).MatchString(dsn)
}

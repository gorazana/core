package database

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// Landlord/default connection pool defaults (PERF-F1). Goravel applies
// database.pool to every connection it builds; the tenancy module narrows
// tenant connections other than the shared and default ones itself.
const (
	DefaultPoolMaxOpen  = 20
	DefaultPoolMaxIdle  = 5
	DefaultPoolIdleTime = 3600 // seconds
	// DefaultPoolMaxLifetime recycles every connection after 30 minutes
	// (PERF-F2 owner decision), so failovers and server-side settings
	// changes reach long-running processes.
	DefaultPoolMaxLifetime = 1800 // seconds
)

// PoolSetting parses one integer connection-pool setting as read from the
// environment (a string, or the default as an int). A value that does not
// parse, or is below min, gives def: a typo never means "unlimited" or "no
// idle connections". Shared by database.pool and tenancy.pool so DB_* and
// TENANT_DB_* settings handle invalid input the same way.
func PoolSetting(raw any, def, min int) int {
	if raw == nil {
		return def
	}
	value, err := strconv.Atoi(strings.TrimSpace(fmt.Sprint(raw)))
	if err != nil || value < min {
		return def
	}
	return value
}

// Runtime connection settings (PERF-F2), read once at boot from the
// environment by config/database.go and applied by the core/database driver
// wrappers to every connection they build (landlord, tenant, transfer and
// disposable profiles).
type Runtime struct {
	// ConnectionWait bounds how long a web request waits for a free pooled
	// connection before answering 503 (DB_CONN_WAIT_TIMEOUT, seconds, 1-5,
	// default 4). Jobs and console commands are never bounded.
	ConnectionWait time.Duration
	// ConnectTimeoutS is PostgreSQL connect_timeout in seconds
	// (DB_PG_CONNECT_TIMEOUT, default 5; 0 omits it).
	ConnectTimeoutS int
	// IdleInTransactionMS is PostgreSQL idle_in_transaction_session_timeout
	// in milliseconds (DB_PG_IDLE_IN_TRANSACTION_TIMEOUT, default 10000; 0
	// omits it; a server startup parameter, which any PgBouncer pool refuses
	// unless listed in ignore_startup_parameters: behind PgBouncer set 0 and
	// use ALTER ROLE ... SET instead).
	IdleInTransactionMS int
	// ClientCheckMS is PostgreSQL client_connection_check_interval in
	// milliseconds (DB_PG_CLIENT_CHECK_INTERVAL, default 0 = omitted;
	// PostgreSQL 14 or later only: an older server refuses the connection).
	ClientCheckMS int
}

// Runtime defaults.
const (
	DefaultConnectionWait      = 4 * time.Second
	DefaultPGConnectTimeout    = 5     // seconds
	DefaultPGIdleInTransaction = 10000 // milliseconds
)

// DefaultRuntime is the configuration used until SetRuntime runs.
func DefaultRuntime() Runtime {
	return Runtime{ConnectionWait: DefaultConnectionWait, ConnectTimeoutS: DefaultPGConnectTimeout, IdleInTransactionMS: DefaultPGIdleInTransaction}
}

// RuntimeFrom reads DB_CONN_WAIT_TIMEOUT, DB_PG_CONNECT_TIMEOUT,
// DB_PG_IDLE_IN_TRANSACTION_TIMEOUT and DB_PG_CLIENT_CHECK_INTERVAL through
// env (key, default). Invalid values give the defaults; a connection wait
// outside 1-5 seconds gives 4 seconds.
func RuntimeFrom(env func(key string, def any) any) Runtime {
	defaultWait := int(DefaultConnectionWait / time.Second)
	wait := PoolSetting(env("DB_CONN_WAIT_TIMEOUT", defaultWait), defaultWait, 1)
	if wait > 5 {
		wait = defaultWait
	}
	return Runtime{
		ConnectionWait:      time.Duration(wait) * time.Second,
		ConnectTimeoutS:     PoolSetting(env("DB_PG_CONNECT_TIMEOUT", DefaultPGConnectTimeout), DefaultPGConnectTimeout, 0),
		IdleInTransactionMS: PoolSetting(env("DB_PG_IDLE_IN_TRANSACTION_TIMEOUT", DefaultPGIdleInTransaction), DefaultPGIdleInTransaction, 0),
		ClientCheckMS:       PoolSetting(env("DB_PG_CLIENT_CHECK_INTERVAL", 0), 0, 0),
	}
}

var runtimeSettings atomic.Pointer[Runtime]

// SetRuntime installs the runtime settings (once, at boot).
func SetRuntime(r Runtime) { runtimeSettings.Store(&r) }

// CurrentRuntime returns the installed settings, or DefaultRuntime.
func CurrentRuntime() Runtime {
	if r := runtimeSettings.Load(); r != nil {
		return *r
	}
	return DefaultRuntime()
}

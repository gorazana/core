package database

import (
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	goravelsqlite "github.com/goravel/sqlite"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormpostgres "gorm.io/driver/postgres"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestWithRuntimeParamsOnGoravelURL(t *testing.T) {
	runtime := DefaultRuntime()
	// Goravel builds this URL without escaping the password.
	dsn := "postgres://app:p@ss?w&rd#1@db.internal:5432/app?sslmode=disable&timezone=UTC&search_path=public"
	got := WithRuntimeParams(dsn, runtime)
	want := dsn + "&connect_timeout=5&idle_in_transaction_session_timeout=10000"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	if !strings.HasPrefix(got, "postgres://app:p@ss?w&rd#1@") {
		t.Fatal("password bytes changed")
	}
	// Keys the profile sets itself are kept.
	own := "postgres://app:secret@db:5432/app?sslmode=disable&connect_timeout=30"
	if got := WithRuntimeParams(own, runtime); got != own+"&idle_in_transaction_session_timeout=10000" {
		t.Fatalf("own key replaced: %s", got)
	}
	if got := WithRuntimeParams("postgres://app@db/app", runtime); got != "postgres://app@db/app?connect_timeout=5&idle_in_transaction_session_timeout=10000" {
		t.Fatalf("no query: %s", got)
	}
	// 0 omits a parameter; the client check is opt-in.
	if got := WithRuntimeParams(own, Runtime{ClientCheckMS: 2000}); got != own+"&client_connection_check_interval=2000" {
		t.Fatalf("zero values: %s", got)
	}
	if WithRuntimeParams("", runtime) != "" {
		t.Fatal("empty DSN changed")
	}
}

func TestWithRuntimeParamsOnKeywordDSN(t *testing.T) {
	dsn := "host=db user=app password='a b' dbname=app idle_in_transaction_session_timeout=0"
	got := WithRuntimeParams(dsn, DefaultRuntime())
	if got != dsn+" connect_timeout=5" {
		t.Fatalf("keyword DSN: %s", got)
	}
	config, err := pgx.ParseConfig(got)
	if err != nil {
		t.Fatal(err)
	}
	if config.RuntimeParams["idle_in_transaction_session_timeout"] != "0" || config.ConnectTimeout != 5*time.Second {
		t.Fatalf("parsed: %v %v", config.RuntimeParams, config.ConnectTimeout)
	}
}

func TestPgxReadsTheAppendedParameters(t *testing.T) {
	got := WithRuntimeParams("postgres://app:secret@db:5432/app?sslmode=disable&timezone=UTC&search_path=public", DefaultRuntime())
	config, err := pgx.ParseConfig(got)
	if err != nil {
		t.Fatal(err)
	}
	if config.RuntimeParams["idle_in_transaction_session_timeout"] != "10000" || config.ConnectTimeout != 5*time.Second || config.Password != "secret" {
		t.Fatalf("parsed: %v %v", config.RuntimeParams, config.ConnectTimeout)
	}
}

func TestWrapDialectorCopiesPostgresConfig(t *testing.T) {
	inner := gormpostgres.New(gormpostgres.Config{DSN: "postgres://app@db/app", PreferSimpleProtocol: true})
	wrapped := wrapDialector(inner, DefaultRuntime())
	d, ok := wrapped.(*dialector)
	if !ok {
		t.Fatalf("not wrapped: %T", wrapped)
	}
	pg := d.Dialector.(*gormpostgres.Dialector)
	if !strings.Contains(pg.Config.DSN, "idle_in_transaction_session_timeout=10000") || !pg.Config.PreferSimpleProtocol {
		t.Fatalf("config: %+v", pg.Config)
	}
	if inner.(*gormpostgres.Dialector).Config.DSN != "postgres://app@db/app" {
		t.Fatal("the driver's own config was changed")
	}
	if wrapDialector(wrapped, DefaultRuntime()) != wrapped || wrapDialector(nil, DefaultRuntime()) != nil {
		t.Fatal("double wrap or nil")
	}
	if d.Name() != "postgres" {
		t.Fatal("Name not forwarded")
	}
}

// bare is a dialector with no optional interfaces; translating adds error
// translation.
type bare struct{ gorm.Dialector }

type translating struct{ gorm.Dialector }

var errTranslated = errors.New("translated")

func (translating) Translate(error) error { return errTranslated }

func TestWrappedDialectorForwardsOptionalInterfaces(t *testing.T) {
	plain := &dialector{Dialector: bare{}}
	if plain.Translate(errTranslated) != errTranslated || plain.SavePoint(nil, "x") != gorm.ErrUnsupportedDriver || plain.RollbackTo(nil, "x") != gorm.ErrUnsupportedDriver {
		t.Fatal("plain dialector")
	}
	if (&dialector{Dialector: translating{}}).Translate(errors.New("x")) != errTranslated {
		t.Fatal("Translate not forwarded")
	}
	// Goravel's SQLite dialector has savepoints: nested transactions work
	// through the wrapper.
	db := openWrapped(t, DefaultRuntime())
	if err := db.Exec("CREATE TABLE sp (id INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	err := db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Exec("INSERT INTO sp VALUES (1)").Error
		_ = tx.Transaction(func(inner *gorm.DB) error {
			_ = inner.Exec("INSERT INTO sp VALUES (2)").Error
			return errors.New("roll back to the savepoint")
		})
		return nil
	})
	var ids []int
	if err != nil || db.Raw("SELECT id FROM sp").Scan(&ids).Error != nil || len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("savepoint: %v %v", err, ids)
	}
}

// openWrapped opens an in-memory SQLite database through the wrapper, the
// way Goravel's BuildGorm does (gorm.Open with its own logger).
func openWrapped(t *testing.T, runtime Runtime) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(wrapDialector(goravelsqlite.Open("file::memory:"), runtime), &gorm.Config{Logger: gormlogger.Discard, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// Each in-memory connection is its own database: keep one.
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return db
}

// gorm.Open runs Dialector.Initialize before it returns the instance, which
// Goravel only then caches: the logger and callbacks are in place before any
// other goroutine sees the connection.
func TestInitializeInstallsLoggerAndCallbacks(t *testing.T) {
	db := openWrapped(t, DefaultRuntime())
	if _, ok := db.Config.Logger.(*statementLogger); !ok {
		t.Fatalf("logger = %T", db.Config.Logger)
	}
	for name, processor := range map[string]interface {
		Get(string) func(*gorm.DB)
	}{"create": db.Callback().Create(), "query": db.Callback().Query(), "update": db.Callback().Update(), "delete": db.Callback().Delete(), "raw": db.Callback().Raw()} {
		if processor.Get(acquireCallback) == nil || processor.Get(releaseCallback) == nil {
			t.Errorf("%s: acquire/release callbacks missing", name)
		}
	}
	if db.Callback().Row().Get(acquireCallback) != nil {
		t.Error("Row is documented as not bounded")
	}
	if db.Dialector.Name() != "sqlite" {
		t.Fatal("Name")
	}
}

// A PostgreSQL connection cancels a statement on the server when its
// context ends (a cancel request), instead of only abandoning the socket.
func TestPostgresPoolCancelsOnTheServer(t *testing.T) {
	pg := gormpostgres.New(gormpostgres.Config{DSN: "postgres://app@127.0.0.1:1/app?connect_timeout=1&timezone=UTC"}).(*gormpostgres.Dialector)
	cancelling, err := cancellingPostgres(pg)
	if err != nil {
		t.Fatal(err)
	}
	opened := cancelling.(*gormpostgres.Dialector)
	sqlDB, ok := opened.Conn.(*sql.DB)
	if !ok || pg.Conn != nil {
		t.Fatalf("pool = %T, original changed = %v", opened.Conn, pg.Conn != nil)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if opened.DSN != pg.DSN {
		t.Fatal("configuration not copied")
	}
	if _, ok := cancelOnContextEnd(&pgconn.PgConn{}).(*pgconn.CancelRequestContextWatcherHandler); !ok {
		t.Fatal("not a cancel-request handler")
	}
	// A dialector with its own pool is left alone.
	own := &gormpostgres.Dialector{Config: &gormpostgres.Config{Conn: sqlDB}}
	if same, _ := cancellingPostgres(own); same != gorm.Dialector(own) {
		t.Fatal("an explicit pool was replaced")
	}
	// gorm opens the wrapped dialector without connecting.
	db, err := gorm.Open(wrapDialector(pg, Runtime{}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	if pool, _ := db.DB(); pool == nil {
		t.Fatal("no pool")
	} else {
		_ = pool.Close()
	}
}

func TestSQLiteBusyWaitIsBoundedOnEveryConnection(t *testing.T) {
	db := openWrapped(t, DefaultRuntime())
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(2)
	first, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := pool.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	for _, conn := range []*sql.Conn{first, second} {
		var timeout int
		if err := conn.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 3000 {
			t.Fatalf("busy timeout = %d, err = %v", timeout, err)
		}
	}
}

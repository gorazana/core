package database

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	gormlogger "gorm.io/gorm/logger"
)

// fakeInner records what reaches Goravel's logger.
type fakeInner struct {
	mu     sync.Mutex
	traces int
	errors int
	warns  int
}

func (f *fakeInner) LogMode(gormlogger.LogLevel) gormlogger.Interface { return f }
func (f *fakeInner) Info(context.Context, string, ...any)             {}
func (f *fakeInner) Warn(context.Context, string, ...any) {
	f.mu.Lock()
	f.warns++
	f.mu.Unlock()
}
func (f *fakeInner) Error(context.Context, string, ...any) {
	f.mu.Lock()
	f.errors++
	f.mu.Unlock()
}
func (f *fakeInner) Trace(context.Context, time.Time, func() (string, int64), error) {
	f.mu.Lock()
	f.traces++
	f.mu.Unlock()
}

type fakeFailureLog struct {
	mu    sync.Mutex
	lines []string
}

func (f *fakeFailureLog) Warningf(_ context.Context, format string, args ...any) {
	f.mu.Lock()
	f.lines = append(f.lines, fmt.Sprintf(format, args...))
	f.mu.Unlock()
}

func newTestStatementLogger(t *testing.T, now *time.Time) (*statementLogger, *fakeInner, *fakeFailureLog) {
	t.Helper()
	inner, log := &fakeInner{}, &fakeFailureLog{}
	SetFailureLog(log)
	t.Cleanup(func() { SetFailureLog(nil) })
	return &statementLogger{inner: inner, limiter: NewLimiter(time.Minute, FailureLogKeys, func() time.Time { return *now })}, inner, log
}

func trace(l *statementLogger, ctx context.Context, sql string, err error) {
	l.Trace(ctx, time.Now(), func() (string, int64) { return sql, -1 }, err)
}

func TestStatementLoggerRateLimitsPerShape(t *testing.T) {
	now := time.Unix(0, 0)
	logger, inner, log := newTestStatementLogger(t, &now)
	outage := &pgconn.PgError{Code: "53300", Message: "too many connections"}
	for i := 0; i < 1000; i++ {
		trace(logger, context.Background(), fmt.Sprintf(`SELECT * FROM "users" WHERE "id" = %d AND "email" = 'u%d@example.test'`, i, i), outage)
	}
	if len(log.lines) != 1 {
		t.Fatalf("1000 failures of one shape gave %d lines", len(log.lines))
	}
	now = now.Add(time.Minute)
	trace(logger, context.Background(), `SELECT * FROM "users" WHERE "id" = 5 AND "email" = 'x'`, outage)
	if len(log.lines) != 2 || !strings.Contains(log.lines[1], "999 similar suppressed") {
		t.Fatalf("after the window: %q", log.lines)
	}
	for _, line := range log.lines {
		if strings.Contains(line, "example.test") || strings.Contains(line, "= 5") {
			t.Fatalf("arguments reached the log: %q", line)
		}
	}
	trace(logger, context.Background(), `SELECT * FROM "roles" WHERE "id" IN (1,2,3)`, outage)
	if len(log.lines) != 3 {
		t.Fatalf("a distinct shape was suppressed: %d lines", len(log.lines))
	}
	if inner.errors != 0 || inner.traces != 0 {
		t.Fatalf("failures reached Goravel's logger (Errorf with stack): errors=%d traces=%d", inner.errors, inner.traces)
	}
}

func TestStatementLoggerDropsAbortedAndLogsOncePerRequest(t *testing.T) {
	now := time.Unix(0, 0)
	logger, _, log := newTestStatementLogger(t, &now)
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	trace(logger, cancelled, "SELECT 1", context.Canceled)
	trace(logger, cancelled, "SELECT 2", &pgconn.PgError{Code: "57014"})
	if len(log.lines) != 0 {
		t.Fatalf("aborted statements logged: %q", log.lines)
	}
	request, _ := WithRequestFailures(context.Background())
	for i := 0; i < 5; i++ {
		trace(logger, request, fmt.Sprintf("SELECT * FROM t%c", 'a'+i), fmt.Errorf("dial: %w", syscall.ECONNREFUSED))
	}
	if len(log.lines) != 1 {
		t.Fatalf("one request with 5 failing shapes gave %d lines", len(log.lines))
	}
	if FailuresFrom(request).Err() != nil {
		t.Fatal("the statement logger marked the request")
	}
}

func TestStatementLoggerDelegatesSuccessSlowAndNotFound(t *testing.T) {
	now := time.Unix(0, 0)
	logger, inner, log := newTestStatementLogger(t, &now)
	trace(logger, context.Background(), "SELECT 1", nil)
	trace(logger, context.Background(), "SELECT 1", gormlogger.ErrRecordNotFound)
	if inner.traces != 2 || len(log.lines) != 0 {
		t.Fatalf("traces=%d lines=%d", inner.traces, len(log.lines))
	}
	if _, ok := logger.LogMode(gormlogger.Info).(*statementLogger); !ok {
		t.Fatal("LogMode dropped the wrapper")
	}
	if newStatementLogger(logger) != gormlogger.Interface(logger) {
		t.Fatal("wrapped twice")
	}
}

func TestStatementLoggerKeysAreBounded(t *testing.T) {
	now := time.Unix(0, 0)
	logger, _, _ := newTestStatementLogger(t, &now)
	for i := 0; i < 2000; i++ {
		trace(logger, context.Background(), fmt.Sprintf("SELECT * FROM table_%c%c%c", 'a'+i%26, 'a'+(i/26)%26, 'a'+(i/676)%26), syscall.ECONNRESET)
	}
	if n := logger.limiter.Len(); n > FailureLogKeys {
		t.Fatalf("limiter holds %d keys", n)
	}
}

func TestStatementShape(t *testing.T) {
	got := StatementShape(`SELECT * FROM "a"   WHERE "id" IN (1, 2, 3) AND "name" = 'O''Brien' AND tenant_1 = 7.5`)
	want := `SELECT * FROM "a" WHERE "id" IN (?) AND "name" = ? AND tenant_1 = ?`
	if got != want {
		t.Fatalf("shape = %q, want %q", got, want)
	}
	if len(StatementShape(strings.Repeat("x", 500))) != 200 {
		t.Fatal("shape not truncated")
	}
}

// A statement killed by its context's time limit (the request limit) is
// logged once, as a time-limit failure; a cancelled one is not.
func TestStatementLoggerLogsTimeLimitButNotCancellation(t *testing.T) {
	now := time.Unix(0, 0)
	logger, inner, log := newTestStatementLogger(t, &now)
	request, _ := WithRequestFailures(context.Background())
	expired, cancel := context.WithDeadline(request, time.Now().Add(-time.Second))
	defer cancel()
	trace(logger, expired, "SELECT pg_sleep(60)", &pgconn.PgError{Code: "57014"})
	trace(logger, expired, "SELECT 2", context.DeadlineExceeded)
	if len(log.lines) != 1 || !strings.Contains(log.lines[0], "exceeded its time limit") || !strings.Contains(log.lines[0], "pg_sleep") {
		t.Fatalf("expired deadline: %q", log.lines)
	}
	cancelled, stop := context.WithCancel(context.Background())
	stop()
	trace(logger, cancelled, "SELECT 3", context.Canceled)
	if len(log.lines) != 1 || inner.traces != 0 {
		t.Fatalf("cancellation logged: %q traces=%d", log.lines, inner.traces)
	}
}

// Ordinary SQL failures keep Goravel's error log and do not use the
// request's one failure line, so a later outage is still logged.
func TestStatementLoggerKeepsOrdinaryFailuresAtErrorLevel(t *testing.T) {
	now := time.Unix(0, 0)
	logger, inner, log := newTestStatementLogger(t, &now)
	request, _ := WithRequestFailures(context.Background())
	trace(logger, request, "INSERT INTO t VALUES (1)", &pgconn.PgError{Code: "23505"})
	if inner.traces != 0 || len(log.lines) != 0 {
		t.Fatalf("a duplicate key (handled by its caller) was logged: traces=%d lines=%q", inner.traces, log.lines)
	}
	trace(logger, request, "SELECT missing FROM t", &pgconn.PgError{Code: "42703"})
	trace(logger, request, "INSERT INTO t VALUES (2)", &pgconn.PgError{Code: "23503"})
	if inner.traces != 2 || len(log.lines) != 0 {
		t.Fatalf("ordinary failures: traces=%d lines=%q", inner.traces, log.lines)
	}
	trace(logger, request, "SELECT 1", &pgconn.PgError{Code: "53300"})
	if len(log.lines) != 1 {
		t.Fatalf("the outage after an ordinary failure was not logged: %q", log.lines)
	}
}

func TestIsUniqueViolation(t *testing.T) {
	db := openWrapped(t, Runtime{})
	if err := db.Exec("CREATE TABLE u (id INTEGER PRIMARY KEY, name TEXT UNIQUE)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO u (id, name) VALUES (1, 'a')").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO u (id, name) VALUES (1, 'b')").Error; !IsUniqueViolation(err) {
		t.Fatalf("primary key: %v", err)
	}
	if err := db.Exec("INSERT INTO u (id, name) VALUES (2, 'a')").Error; !IsUniqueViolation(err) {
		t.Fatalf("unique: %v", err)
	}
	if !IsUniqueViolation(&pgconn.PgError{Code: "23505"}) || IsUniqueViolation(&pgconn.PgError{Code: "23503"}) || IsUniqueViolation(nil) {
		t.Fatal("PostgreSQL codes misclassified")
	}
}

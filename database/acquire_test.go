package database

import (
	"context"
	"errors"
	"testing"
	"time"

	kernelerrs "github.com/gorazana/core/kernel/errs"

	"gorm.io/gorm"
)

type acquireRow struct {
	ID   int
	Name string
}

func (acquireRow) TableName() string { return "acquire_rows" }

// singleConnection opens an in-memory SQLite database with one pooled
// connection and the given wait.
func singleConnection(t *testing.T, wait time.Duration) *gorm.DB {
	t.Helper()
	db := openWrapped(t, Runtime{ConnectionWait: wait})
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	if err := db.Exec("CREATE TABLE acquire_rows (id INTEGER PRIMARY KEY, name TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	return db
}

// hold takes the only connection until the returned function is called.
func hold(t *testing.T, db *gorm.DB) func() {
	t.Helper()
	sqlDB, _ := db.DB()
	conn, err := sqlDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return func() { _ = conn.Close() }
}

// liveRequest is the base of a web request's context: cancellable, as
// net/http's request context always is.
func liveRequest(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return ctx
}

// Work that outlives its request (context.WithoutCancel keeps the request's
// values, RequestFailures included) is neither bounded nor held: the
// request's CloseHeld at request end must not close its connection.
func TestWorkOutlivingTheRequestIsNotBoundOrHeld(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	request, failures := WithRequestFailures(liveRequest(t))
	background := context.WithoutCancel(request)
	if FailuresFrom(background) != failures {
		t.Fatal("WithoutCancel should keep the request's values")
	}
	release := hold(t, db)
	go func() {
		time.Sleep(150 * time.Millisecond)
		release()
	}()
	started := time.Now()
	var rows []acquireRow
	if err := db.WithContext(background).Find(&rows).Error; err != nil {
		t.Fatalf("background query failed: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 100*time.Millisecond {
		t.Fatalf("background work was bounded by the request's wait (%v)", elapsed)
	}
	// Run inside a transaction-free statement while the request ends: the
	// request's CloseHeld must not reach it.
	done := make(chan error, 1)
	go func() {
		done <- db.WithContext(background).Exec("INSERT INTO acquire_rows (id, name) VALUES (1, 'kept')").Error
	}()
	failures.CloseHeld()
	if err := <-done; err != nil {
		t.Fatalf("background write after request end: %v", err)
	}
	held := 0
	failures.held.Range(func(any, any) bool { held++; return true })
	if held != 0 {
		t.Fatalf("background statements registered %d held connections on the request", held)
	}
}

func TestWebRequestWaitsForAConnectionAtMostTheLimit(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	release := hold(t, db)
	defer release()
	request, failures := WithRequestFailures(liveRequest(t))
	started := time.Now()
	var rows []acquireRow
	err := db.WithContext(request).Find(&rows).Error
	elapsed := time.Since(started)
	if kernelerrs.KindOf(err) != kernelerrs.Unavailable || !errors.Is(err, ErrConnectionWait) {
		t.Fatalf("err = %v, want unavailable connection wait", err)
	}
	if elapsed < 40*time.Millisecond || elapsed > time.Second {
		t.Fatalf("waited %v, want about 50ms", elapsed)
	}
	if failures.Err() != nil {
		t.Fatal("the wait marked the request itself (ErrorResponse/Gate decide that)")
	}
	// Writes and Exec are bounded too.
	if err := db.WithContext(request).Create(&acquireRow{ID: 1, Name: "a"}).Error; !errors.Is(err, ErrConnectionWait) {
		t.Fatalf("create: %v", err)
	}
	if err := db.WithContext(request).Exec("DELETE FROM acquire_rows").Error; !errors.Is(err, ErrConnectionWait) {
		t.Fatalf("exec: %v", err)
	}
}

func TestJobsAreNeverBoundedEvenWithADeadline(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	release := hold(t, db)
	job, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() {
		time.Sleep(200 * time.Millisecond)
		release()
	}()
	started := time.Now()
	var rows []acquireRow
	if err := db.WithContext(job).Find(&rows).Error; err != nil {
		t.Fatalf("job query failed: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 150*time.Millisecond {
		t.Fatalf("job returned after %v, before the connection was released", elapsed)
	}
}

func TestCancelledRequestIsNotUnavailable(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	release := hold(t, db)
	defer release()
	request, _ := WithRequestFailures(liveRequest(t))
	cancelled, cancel := context.WithCancel(request)
	cancel()
	var rows []acquireRow
	err := db.WithContext(cancelled).Find(&rows).Error
	if !errors.Is(err, context.Canceled) || kernelerrs.KindOf(err) == kernelerrs.Unavailable {
		t.Fatalf("err = %v, want a plain cancellation", err)
	}
}

func TestConnectionsAreReleasedAndLongStatementsNotCut(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	request, _ := WithRequestFailures(liveRequest(t))
	for i := 0; i < 100; i++ {
		if err := db.WithContext(request).Create(&acquireRow{ID: i + 1, Name: "x"}).Error; err != nil {
			t.Fatal(err)
		}
		var rows []acquireRow
		if err := db.WithContext(request).Where("id = ?", i+1).Find(&rows).Error; err != nil || len(rows) != 1 {
			t.Fatalf("find %d: %v %d", i, err, len(rows))
		}
		if err := db.WithContext(request).Model(&acquireRow{}).Where("id = ?", i+1).Update("name", "y").Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.WithContext(request).Where("id > ?", 50).Delete(&acquireRow{}).Error; err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	if inUse := sqlDB.Stats().InUse; inUse != 0 {
		t.Fatalf("%d connections still in use", inUse)
	}
	// A statement that obtained its connection runs past the wait limit.
	started := time.Now()
	var counts []int64
	err := db.WithContext(request).Raw("WITH RECURSIVE c(x) AS (SELECT 1 UNION ALL SELECT x + 1 FROM c WHERE x < 400000) SELECT count(*) FROM c").Find(&counts).Error
	if err != nil || len(counts) != 1 || counts[0] != 400000 {
		t.Fatalf("long statement: %v %v", err, counts)
	}
	if elapsed := time.Since(started); elapsed < 50*time.Millisecond {
		t.Logf("long statement took only %v; the wait limit was not exercised", elapsed)
	}
	if inUse := sqlDB.Stats().InUse; inUse != 0 {
		t.Fatalf("%d connections still in use after the long statement", inUse)
	}
}

func TestTransactionsKeepTheirConnection(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	request, _ := WithRequestFailures(liveRequest(t))
	err := db.WithContext(request).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&acquireRow{ID: 1, Name: "a"}).Error; err != nil {
			return err
		}
		var rows []acquireRow
		return tx.Find(&rows).Error
	})
	if err != nil {
		t.Fatalf("transaction with one pooled connection: %v", err)
	}
}

// A request waits for a connection once: after a wait ran out, or once the
// request is marked unavailable, later statements fail at once.
func TestARequestWaitsOnce(t *testing.T) {
	db := singleConnection(t, 100*time.Millisecond)
	release := hold(t, db)
	defer release()
	request, _ := WithRequestFailures(liveRequest(t))
	var rows []acquireRow
	if err := db.WithContext(request).Find(&rows).Error; !errors.Is(err, ErrConnectionWait) {
		t.Fatalf("first: %v", err)
	}
	started := time.Now()
	for i := 0; i < 5; i++ {
		if err := db.WithContext(request).Find(&rows).Error; !errors.Is(err, ErrConnectionWait) || kernelerrs.KindOf(err) != kernelerrs.Unavailable {
			t.Fatalf("later statement: %v", err)
		}
	}
	if elapsed := time.Since(started); elapsed > 50*time.Millisecond {
		t.Fatalf("five later statements waited %v, want none", elapsed)
	}

	marked, failures := WithRequestFailures(liveRequest(t))
	failures.Mark(errors.Join(kernelerrs.New(kernelerrs.Unavailable, "core.service.unavailable", "core.errors.unavailable"), errors.New("permission lookup")))
	started = time.Now()
	if err := db.WithContext(marked).Find(&rows).Error; kernelerrs.KindOf(err) != kernelerrs.Unavailable {
		t.Fatalf("marked request: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 50*time.Millisecond {
		t.Fatalf("a marked request waited %v", elapsed)
	}

	// A request marked for an ordinary error still waits (and here, with
	// the connection released, succeeds).
	release()
	other, otherFailures := WithRequestFailures(liveRequest(t))
	otherFailures.Mark(errors.New("column missing"))
	if err := db.WithContext(other).Find(&rows).Error; err != nil {
		t.Fatalf("ordinary mark: %v", err)
	}
}

// A callback that panics between acquire and release does not leak the
// connection: the request's end returns it (core/http.Correlation).
func TestPanickingStatementConnectionIsReturnedAtRequestEnd(t *testing.T) {
	db := singleConnection(t, 50*time.Millisecond)
	if err := db.Callback().Query().After("gorm:query").Register("test:panic", func(tx *gorm.DB) {
		if tx.Statement.Context.Value(panicKey{}) != nil {
			panic("scan failed")
		}
	}); err != nil {
		t.Fatal(err)
	}
	request, failures := WithRequestFailures(liveRequest(t))
	func() {
		defer func() { _ = recover() }()
		var rows []acquireRow
		db.WithContext(context.WithValue(request, panicKey{}, true)).Find(&rows)
	}()
	sqlDB, _ := db.DB()
	if inUse := sqlDB.Stats().InUse; inUse != 1 {
		t.Fatalf("in use after the panic = %d, want the held connection", inUse)
	}
	failures.CloseHeld()
	if inUse := sqlDB.Stats().InUse; inUse != 0 {
		t.Fatalf("%d connections still in use after the request ended", inUse)
	}
	next, _ := WithRequestFailures(liveRequest(t))
	var rows []acquireRow
	if err := db.WithContext(next).Find(&rows).Error; err != nil {
		t.Fatalf("next request: %v", err)
	}
}

type panicKey struct{}

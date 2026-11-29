package database

import (
	"context"
	"sync"
	"testing"

	"github.com/ncruces/go-sqlite3/gormlite"
	gormio "gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

func TestQueryCounterReport(t *testing.T) {
	ctx, counter := WithQueryCounter(context.Background())
	if got, ok := QueryCounterFrom(ctx); !ok || got != counter {
		t.Fatal("counter not in context")
	}
	if _, ok := QueryCounterFrom(context.Background()); ok {
		t.Fatal("counter found in a bare context")
	}
	shape := "SELECT * FROM users WHERE id = ?"
	counter.Record("SELECT * FROM users WHERE id = 1", shape)
	counter.Record("SELECT * FROM users WHERE id = 2", shape)
	counter.Record("SELECT * FROM users WHERE id = 1", shape)
	counter.Record("SELECT 1", "SELECT 1")
	report := counter.Report()
	if report.Statements != 4 || report.Duplicates != 1 || report.Repeated != 2 {
		t.Fatalf("report = %+v", report)
	}
	if len(report.Top) != 1 || report.Top[0].SQL != shape || report.Top[0].Count != 3 {
		t.Fatalf("top = %+v", report.Top)
	}
}

func TestQueryCounterIsSafeForConcurrentUse(t *testing.T) {
	_, counter := WithQueryCounter(context.Background())
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				counter.Record("SELECT 1", "SELECT 1")
			}
		}()
	}
	wg.Wait()
	if got := counter.Report().Statements; got != 800 {
		t.Fatalf("statements = %d", got)
	}
}

func TestQueryAuditIsOffByDefault(t *testing.T) {
	if QueryAuditEnabled() {
		t.Fatal("query audit enabled by default")
	}
}

func TestInstrumentRegistersOncePerConnection(t *testing.T) {
	db, err := gormio.Open(gormlite.Open(":memory:"), &gormio.Config{Logger: gormlogger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	// Sessions copy the configuration; both copies share one registry.
	first := db.Session(&gormio.Session{NewDB: true, Logger: gormlogger.Discard})
	second := db.Session(&gormio.Session{NewDB: true, Logger: gormlogger.Discard})
	if first.Config == second.Config {
		t.Fatal("test needs two configuration copies")
	}
	instrumentGorm(first)
	instrumentGorm(second)
	ctx, counter := WithQueryCounter(context.Background())
	var one int
	if err := second.WithContext(ctx).Raw("SELECT 1").Scan(&one).Error; err != nil {
		t.Fatal(err)
	}
	if got := counter.Report().Statements; got != 1 {
		t.Fatalf("statements = %d, want 1 (callbacks registered more than once?)", got)
	}
	// Without a counter in the context nothing is recorded or failed.
	if err := second.Raw("SELECT 1").Scan(&one).Error; err != nil {
		t.Fatal(err)
	}
}

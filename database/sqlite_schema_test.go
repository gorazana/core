package database

import (
	"database/sql"
	"path/filepath"
	"sync"
	"testing"

	goravelsqlite "github.com/goravel/sqlite"
	sqlitedriver "github.com/ncruces/go-sqlite3/driver"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

// openWrappedFile opens a file-backed SQLite pool through the wrapper, the
// way Goravel's BuildGorm does.
func openWrappedFile(t *testing.T) (*gorm.DB, *sql.DB) {
	t.Helper()
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "app.sqlite"))
	db, err := gorm.Open(wrapDialector(goravelsqlite.Open(dsn), DefaultRuntime()), &gorm.Config{Logger: gormlogger.Discard, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pool.Close() })
	return db, pool
}

// holdAll checks out n connections at once (so the pool has n distinct
// ones), runs fn on each concurrently and returns them to the pool.
func holdAll(t *testing.T, pool *sql.DB, n int, fn func(conn *sql.Conn) error) {
	t.Helper()
	var held, done sync.WaitGroup
	held.Add(n)
	errs := make(chan error, n)
	for range n {
		done.Add(1)
		go func() {
			defer done.Done()
			conn, err := pool.Conn(t.Context())
			held.Done()
			if err != nil {
				errs <- err
				return
			}
			defer conn.Close()
			held.Wait() // every goroutine holds its own connection
			if err := fn(conn); err != nil {
				errs <- err
			}
		}()
	}
	done.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

// SQLITE-SCHEMA-01: pooled connections that loaded the schema before
// another connection altered a table (a migration, MigrateScoped) must read
// the new columns. Before the fix, "SELECT *" on such a connection failed
// with "sqlite3: bad parameter or other API misuse" as soon as concurrent
// reads took the idle connections (defender recovery/quota, 16 concurrent
// FindByEmail after Boot).
func TestSQLiteConcurrentReadsAfterAnotherConnectionsSchemaChange(t *testing.T) {
	const n = 16
	db, pool := openWrappedFile(t)
	pool.SetMaxOpenConns(n)
	pool.SetMaxIdleConns(n)
	if err := db.Exec(`CREATE TABLE users(id INTEGER PRIMARY KEY, email TEXT NOT NULL)`).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO users(id, email) VALUES (1, 'a@example.test')`).Error; err != nil {
		t.Fatal(err)
	}
	// Cold pool: n connections, each with the schema loaded, left idle.
	holdAll(t, pool, n, func(conn *sql.Conn) error {
		var id int
		return conn.QueryRowContext(t.Context(), `SELECT id FROM users WHERE email = ?`, "a@example.test").Scan(&id)
	})
	// One connection changes the schema, as a migration does.
	if err := db.Exec(`ALTER TABLE users ADD COLUMN avatar_version TEXT NOT NULL DEFAULT ''`).Error; err != nil {
		t.Fatal(err)
	}
	// Concurrent reads take every idle connection.
	holdAll(t, pool, n, func(conn *sql.Conn) error {
		rows, err := conn.QueryContext(t.Context(), "SELECT * FROM `users` WHERE email = ? LIMIT 1", "a@example.test")
		if err != nil {
			return err
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			return err
		}
		if len(columns) != 3 {
			t.Errorf("columns = %v, want the added column", columns)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				return err
			}
		}
		return rows.Err()
	})
	// The same through GORM, as repositories read (cold pool after DDL).
	if err := db.Exec(`ALTER TABLE users ADD COLUMN status TEXT NOT NULL DEFAULT 'active'`).Error; err != nil {
		t.Fatal(err)
	}
	type user struct {
		ID            uint
		Email         string
		AvatarVersion string
		Status        string
	}
	var start, wg sync.WaitGroup
	start.Add(1)
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start.Wait()
			var users []user
			if err := db.WithContext(t.Context()).Table("users").Where("email = ?", "a@example.test").Limit(1).Find(&users).Error; err != nil {
				t.Error(err)
			} else if len(users) != 1 || users[0].Status != "active" {
				t.Errorf("users = %+v", users)
			}
		}()
	}
	start.Done()
	wg.Wait()
}

// A reused connection keeps the bounded busy wait and the driver's Raw
// access (savepoints, backups).
func TestSQLiteReusedConnectionKeepsDriverFeatures(t *testing.T) {
	_, pool := openWrappedFile(t)
	pool.SetMaxOpenConns(1)
	for range 2 {
		conn, err := pool.Conn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		var timeout int
		if err := conn.QueryRowContext(t.Context(), "PRAGMA busy_timeout").Scan(&timeout); err != nil || timeout != 3000 {
			t.Fatalf("busy timeout = %d, err = %v", timeout, err)
		}
		if err := conn.Raw(func(driverConn any) error {
			native, ok := driverConn.(sqlitedriver.Conn)
			if !ok || native.Raw() == nil {
				t.Fatalf("driver connection = %T", driverConn)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		_ = conn.Close()
	}
}

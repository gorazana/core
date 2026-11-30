package outbox_test

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/outbox"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func scoped(ctx context.Context, id uint) context.Context {
	return contracts.WithTenantScope(ctx, contracts.TenantScope{TenantID: id, Connection: "proof"})
}

func openStore(t *testing.T, path string) (*sql.DB, *outbox.SQLite) {
	t.Helper()
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	store, err := outbox.NewSQLite(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	return db, store
}

func change(id string) outbox.Change {
	return outbox.Change{ID: id, Module: "notes", Entity: "note", RecordID: "record-1", Operation: outbox.Upsert, Payload: []byte(`{"text":"offline"}`)}
}

func TestRecordAndOutboxCommitTogetherAndSurviveReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.sqlite")
	db, store := openStore(t, path)
	ctx := scoped(t.Context(), 7)
	if _, err := db.Exec("CREATE TABLE notes (id TEXT PRIMARY KEY, body TEXT NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO notes VALUES ('record-1','offline')"); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(ctx, tx, change("operation-1")); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, store = openStore(t, path)
	entries, err := store.Pending(ctx, 10)
	if err != nil || len(entries) != 1 || entries[0].Change.ID != "operation-1" || entries[0].Sequence <= 0 {
		t.Fatalf("durable pending change: %#v, %v", entries, err)
	}
	var body string
	if err := db.QueryRow("SELECT body FROM notes WHERE id='record-1'").Scan(&body); err != nil || body != "offline" {
		t.Fatalf("record was not durable: %q, %v", body, err)
	}
	// A duplicate outbox ID aborts the caller's second transaction. The
	// associated record update must not become an untracked committed edit.
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE notes SET body='lost tracking'"); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(ctx, tx, change("operation-1")); err == nil {
		t.Fatal("duplicate operation accepted")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow("SELECT body FROM notes WHERE id='record-1'").Scan(&body); err != nil || body != "offline" {
		t.Fatalf("failed transaction changed record: %q, %v", body, err)
	}
}

func TestOutboxReadsAndAcknowledgementsRequireTrustedTenantScope(t *testing.T) {
	db, store := openStore(t, filepath.Join(t.TempDir(), "tenants.sqlite"))
	for _, tenant := range []uint{7, 8} {
		ctx := scoped(t.Context(), tenant)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Append(ctx, tx, change("same-operation")); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.Pending(t.Context(), 10); !errors.Is(err, outbox.ErrTenantScope) {
		t.Fatalf("unscoped read: %v", err)
	}
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Acknowledge(t.Context(), tx, "same-operation"); !errors.Is(err, outbox.ErrTenantScope) {
		t.Fatalf("unscoped acknowledgement: %v", err)
	}
	if err := store.Acknowledge(scoped(t.Context(), 7), tx, "same-operation"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	first, err := store.Pending(scoped(t.Context(), 7), 10)
	if err != nil || len(first) != 0 {
		t.Fatalf("acknowledged tenant: %#v, %v", first, err)
	}
	other, err := store.Pending(scoped(t.Context(), 8), 10)
	if err != nil || len(other) != 1 {
		t.Fatalf("other tenant was changed: %#v, %v", other, err)
	}
}

func TestOutboxRejectsInvalidChangesBeforeWriting(t *testing.T) {
	db, store := openStore(t, filepath.Join(t.TempDir(), "validation.sqlite"))
	ctx := scoped(t.Context(), 7)
	for _, mutate := range []func(*outbox.Change){
		func(c *outbox.Change) { c.ID = "" },
		func(c *outbox.Change) { c.BaseRevision = -1 },
		func(c *outbox.Change) { c.Operation = "files" },
		func(c *outbox.Change) { c.Payload = []byte("invalid JSON") },
	} {
		item := change("invalid")
		mutate(&item)
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Append(ctx, tx, item); !errors.Is(err, outbox.ErrInvalidChange) {
			t.Fatalf("invalid change accepted: %v", err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	items, err := store.Pending(ctx, 10)
	if err != nil || len(items) != 0 {
		t.Fatalf("invalid changes persisted: %#v, %v", items, err)
	}
}

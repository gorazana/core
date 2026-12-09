package database

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	gormio "gorm.io/gorm"

	"github.com/gorazana/core/contracts/tenancy"
	"github.com/gorazana/core/kernel/errs"
)

// reapplyFixture is forgetFixture with three registered scoped migrations,
// in module order first, second, third, each appending its signature to the
// returned log when its Up runs.
func reapplyFixture(t *testing.T) (foundation.Application, *gormio.DB, *[]string) {
	t.Helper()
	var ran []string
	var migrations []ScopedMigration
	for _, signature := range []string{"20270101000000_first", "20270101000100_second", "20270101000200_third"} {
		migrations = append(migrations, ScopedMigration{Signature: signature, Up: func(context.Context, schema.Schema) error {
			ran = append(ran, signature)
			return nil
		}})
	}
	app, db, _ := scopedStoreFixture(t, migrations...)
	return app, db, &ran
}

// ADR-23 R61.7.3: a recorded signature in reapply runs again and keeps one
// row; the order is module order whatever the argument order.
func TestMigrateScopedReappliesRecordedSignaturesInModuleOrder(t *testing.T) {
	app, db, ran := reapplyFixture(t)
	store := tenancy.Store{Connection: "default"}
	if err := MigrateScoped(t.Context(), app, store); err != nil {
		t.Fatal(err)
	}
	*ran = nil
	if err := MigrateScoped(t.Context(), app, store, "20270101000200_third", "20270101000000_first"); err != nil {
		t.Fatalf("MigrateScoped(reapply) = %v", err)
	}
	if want := []string{"20270101000000_first", "20270101000200_third"}; !slices.Equal(*ran, want) {
		t.Fatalf("ran %v; want %v", *ran, want)
	}
	if got, want := recordedSignatures(t, db), []string{"20270101000000_first", "20270101000100_second", "20270101000200_third"}; !slices.Equal(got, want) {
		t.Fatalf("recorded = %v; want %v", got, want)
	}
}

// An unrecorded signature in reapply runs once and is recorded.
func TestMigrateScopedRecordsAnUnrecordedReappliedSignature(t *testing.T) {
	app, db, ran := reapplyFixture(t)
	store := tenancy.Store{Connection: "default"}
	if err := MigrateScoped(t.Context(), app, store); err != nil {
		t.Fatal(err)
	}
	if err := forgetRow(db, "20270101000100_second"); err != nil {
		t.Fatal(err)
	}
	*ran = nil
	if err := MigrateScoped(t.Context(), app, store, "20270101000100_second"); err != nil {
		t.Fatalf("MigrateScoped(reapply) = %v", err)
	}
	if want := []string{"20270101000100_second"}; !slices.Equal(*ran, want) {
		t.Fatalf("ran %v; want %v", *ran, want)
	}
	if got := recordedSignatures(t, db); len(got) != 3 {
		t.Fatalf("recorded = %v; want all three once", got)
	}
}

// An unknown signature in reapply fails before any Up runs or the store is
// opened.
func TestMigrateScopedRefusesAnUnknownReappliedSignature(t *testing.T) {
	app, db, ran := reapplyFixture(t)
	err := MigrateScoped(t.Context(), app, tenancy.Store{Connection: "default"}, "20270101000000_first", "20260101000000_removed")
	var failure *errs.Error
	if !errors.As(err, &failure) || failure.Kind != errs.Invalid || failure.Code != "core.database.scoped_migration_unknown" || failure.Params["signature"] != "20260101000000_removed" {
		t.Fatalf("MigrateScoped(unknown) = %v; want Invalid core.database.scoped_migration_unknown", err)
	}
	if len(*ran) != 0 {
		t.Fatalf("ran %v; want nothing", *ran)
	}
	var tables int64
	if err := db.Raw("SELECT COUNT(*) FROM sqlite_master WHERE name = ?", ScopedMigrationsTable).Scan(&tables).Error; err != nil || tables != 0 {
		t.Fatalf("the store was migrated: %d, %v", tables, err)
	}
}

// forgetRow deletes a registered signature's row directly, which
// ForgetScoped refuses, to stage an unrecorded registered signature.
func forgetRow(db *gormio.DB, signature string) error {
	return db.Exec("DELETE FROM "+ScopedMigrationsTable+" WHERE signature = ?", signature).Error
}

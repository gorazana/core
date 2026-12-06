package tenant_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/goravel/framework/contracts/database/schema"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/workspace/database/migrations/tenant"
)

// This records which supplied schema receives DDL. The unchanged callbacks
// own the column definitions; this fixture does not emulate a SQL driver.
type recordingSchema struct {
	schema.Schema
	tables  map[string]bool
	created []string
	fail    string
	cause   error
}

func (s *recordingSchema) HasTable(name string) bool {
	return s.tables[name]
}

func (s *recordingSchema) Create(name string, _ func(schema.Blueprint)) error {
	if name == s.fail {
		return s.cause
	}
	s.tables[name] = true
	s.created = append(s.created, name)
	return nil
}

func TestScopedWorkspaceMigrationsUseTheSuppliedSchemaAndCanRepeat(t *testing.T) {
	selected := &recordingSchema{tables: map[string]bool{}}
	migrations := []database.ScopedMigration{
		tenant.CreateTenantWorkspacePreferences(),
		tenant.CreateTenantWorkspaceSettings(),
	}
	for range 2 {
		for _, migration := range migrations {
			if err := migration.Up(t.Context(), selected); err != nil {
				t.Fatal(err)
			}
		}
	}
	want := []string{"member_workspace_pins", "member_workspace_visits", "member_workspace_settings"}
	if !reflect.DeepEqual(selected.created, want) {
		t.Fatalf("selected schema writes = %v, want %v once", selected.created, want)
	}
}

func TestScopedWorkspaceMigrationRetainsCauseAndResumesAfterPartialCreation(t *testing.T) {
	cause := errors.New("selected schema unavailable")
	selected := &recordingSchema{
		tables: map[string]bool{},
		fail:   "member_workspace_visits",
		cause:  cause,
	}
	migration := tenant.CreateTenantWorkspacePreferences()
	if err := migration.Up(t.Context(), selected); !errors.Is(err, cause) {
		t.Fatalf("migration cause = %v", err)
	}
	if !reflect.DeepEqual(selected.created, []string{"member_workspace_pins"}) {
		t.Fatalf("partial creation = %v", selected.created)
	}
	selected.fail = ""
	if err := migration.Up(t.Context(), selected); err != nil {
		t.Fatal(err)
	}
	want := []string{"member_workspace_pins", "member_workspace_visits"}
	if !reflect.DeepEqual(selected.created, want) {
		t.Fatalf("retry rewrote existing tables: %v", selected.created)
	}
}

func TestScopedWorkspaceDetachHonorsCancellationBeforeSchemaAccess(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	migration := tenant.DetachTenantWorkspaceAccounts()
	if err := migration.Up(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled detach = %v", err)
	}
}

package inspection

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/goravel/framework/facades"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

func TestSingleStoreSharedReadsConfiguredPrefixedHistory(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "configured.sqlite"), `
CREATE TABLE app_installation_rows (id INTEGER);
CREATE TABLE app_scoped_rows (id INTEGER);
CREATE TABLE app_migration_log (id INTEGER PRIMARY KEY, migration TEXT COLLATE NOCASE, batch INTEGER);
INSERT INTO app_migration_log (migration, batch) VALUES
 ('recorded_z', 1), ('recorded_a', 1), ('recorded_a', 2), ('unrequested', 2);
CREATE TABLE migration_log (migration TEXT);
INSERT INTO migration_log VALUES ('wrong_unprefixed');
CREATE TABLE app_migrations (migration TEXT);
INSERT INTO app_migrations VALUES ('wrong_default');
`)
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "unselected.sqlite"), `CREATE TABLE app_migration_log (migration TEXT); INSERT INTO app_migration_log VALUES ('wrong_connection');`)
	singleStoreTestConfiguration(t, "primary", map[string]any{
		"diagnostic_driver": "sqlite", "database": "configured.sqlite", "prefix": "app_",
		"via": func() { panic("inspection must not open the runtime driver") },
	})
	facades.Config().Add("database.migrations", map[string]any{"table": "migration_log"})
	t.Setenv("DB_DATABASE", "unselected.sqlite")
	request := module.TableRequest{
		Installation: []string{"installation_missing", "installation_rows"},
		Scoped:       []string{"scoped_rows", "scoped_missing", "installation_rows"},
		ScopedMigrations: []string{
			"recorded_z", "wrong_unprefixed", "wrong_default", "wrong_connection", "recorded_a", "RECORDED_A",
			"recorded_a' OR 1=1 --",
		},
	}
	before := singleStoreAcceptanceSnapshot(t, root)
	got, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), request)
	if err != nil {
		t.Fatalf("shared inspection failed: %v", err)
	}
	installation, scoped := singleStoreSharedObservations(t, got, "primary")
	if installation.Err != nil || scoped.Err != nil {
		t.Fatalf("configured shared store was not readable: %#v", got)
	}
	singleStoreAcceptanceNames(t, installation.Present, []string{"installation_rows"})
	singleStoreAcceptanceNames(t, installation.Missing, []string{"installation_missing"})
	if len(installation.Recorded) != 0 {
		t.Fatalf("installation observation acquired scoped signatures: %#v", installation)
	}
	singleStoreAcceptanceNames(t, scoped.Present, []string{"installation_rows", "scoped_rows"})
	singleStoreAcceptanceNames(t, scoped.Missing, []string{"scoped_missing"})
	if !reflect.DeepEqual(scoped.Recorded, []string{"recorded_a", "recorded_z"}) {
		t.Fatalf("history evidence is not the exact requested signatures in the selected prefixed history: %#v", scoped.Recorded)
	}
	singleStoreAcceptanceUnchanged(t, root, before)
}

func TestSingleStoreSharedScopedOnlyRequests(t *testing.T) {
	for _, test := range []struct {
		name    string
		request module.TableRequest
	}{
		{"tables", module.TableRequest{Scoped: []string{"sample_items", "missing_rows"}}},
		{"migrations", module.TableRequest{ScopedMigrations: []string{"recorded", "missing"}}},
		{"both", module.TableRequest{Scoped: []string{"sample_items", "missing_rows"}, ScopedMigrations: []string{"recorded", "missing"}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			conn := singleStoreTestDatabase(t, filepath.Join(root, "database.sqlite"))
			if err := conn.Exec(`CREATE TABLE migrations (id INTEGER PRIMARY KEY, migration TEXT, batch INTEGER); INSERT INTO migrations (migration, batch) VALUES ('recorded', 1), ('unrequested', 1);`); err != nil {
				t.Fatal(err)
			}
			singleStoreTestSQLiteConfiguration(t, "database.sqlite")
			got, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), test.request)
			if err != nil || len(got) != 1 {
				t.Fatalf("scoped-only request must produce only its shared observation: %#v, %v", got, err)
			}
			observation := got[0]
			singleStoreSharedIdentity(t, observation, "sqlite")
			if observation.Err != nil {
				t.Fatalf("shared store unavailable: %v", observation.Err)
			}
			if len(test.request.Scoped) > 0 {
				singleStoreAcceptanceNames(t, observation.Present, []string{"sample_items"})
				singleStoreAcceptanceNames(t, observation.Missing, []string{"missing_rows"})
			} else if len(observation.Present)+len(observation.Missing) != 0 {
				t.Fatalf("migration-only observation acquired table evidence: %#v", observation)
			}
			if len(test.request.ScopedMigrations) > 0 {
				singleStoreAcceptanceNames(t, observation.Recorded, []string{"recorded"})
			} else if len(observation.Recorded) != 0 {
				t.Fatalf("table-only observation acquired unrequested history: %#v", observation)
			}
		})
	}
}

func TestSingleStoreSharedAbsentHistoryMeansNoRecordedMigrations(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	singleStoreTestDatabase(t, filepath.Join(root, "database.sqlite"))
	singleStoreTestSQLiteConfiguration(t, "database.sqlite")
	before := singleStoreAcceptanceSnapshot(t, root)
	got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{
		Installation: []string{"sample_items"}, Scoped: []string{"sample_items", "missing_rows"}, ScopedMigrations: []string{"never_recorded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	installation, scoped := singleStoreSharedObservations(t, got, "sqlite")
	if installation.Err != nil || scoped.Err != nil || len(scoped.Recorded) != 0 {
		t.Fatalf("missing history table was not a completed, empty observation: %#v", got)
	}
	singleStoreAcceptanceNames(t, scoped.Present, []string{"sample_items"})
	singleStoreAcceptanceNames(t, scoped.Missing, []string{"missing_rows"})
	singleStoreAcceptanceUnchanged(t, root, before)
}

func TestSingleStoreSharedHistoryFailureInvalidatesBothObservations(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	conn := singleStoreTestDatabase(t, filepath.Join(root, "database.sqlite"))
	if err := conn.Exec(`CREATE TABLE migrations (wrong_column TEXT); INSERT INTO migrations VALUES ('synthetic-private-detail');`); err != nil {
		t.Fatal(err)
	}
	singleStoreTestSQLiteConfiguration(t, "database.sqlite")
	before := singleStoreAcceptanceSnapshot(t, root)
	got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{
		Installation: []string{"sample_items"}, Scoped: []string{"sample_items", "missing_rows"}, ScopedMigrations: []string{"recorded"},
	})
	if err != nil {
		t.Fatalf("unreadable history must remain a store error: %v", err)
	}
	installation, scoped := singleStoreSharedObservations(t, got, "sqlite")
	for _, observation := range []module.TableObservation{installation, scoped} {
		singleStoreAcceptanceUninspectable(t, observation)
		singleStoreAcceptanceRedacted(t, observation, "synthetic-private-detail", "wrong_column", root)
	}
	singleStoreAcceptanceUnchanged(t, root, before)
	// Table-only inspection does not depend on a history it was not asked to read.
	got, err = newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{Scoped: []string{"sample_items"}})
	if err != nil || len(got) != 1 || got[0].Err != nil || !slices.Equal(got[0].Present, []string{"sample_items"}) {
		t.Fatalf("unrequested malformed history blocked table observation: %#v, %v", got, err)
	}
}

func TestSingleStoreSharedUnreadableDatabaseHasNoAbsenceClaims(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		t.Run(map[bool]string{false: "missing", true: "corrupt"}[corrupt], func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			file := filepath.Join(root, "uncreated", "synthetic-private.sqlite")
			if corrupt {
				file = filepath.Join(root, "synthetic-private.sqlite")
				if err := os.WriteFile(file, []byte("synthetic-private-detail"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			singleStoreTestSQLiteConfiguration(t, file)
			before := singleStoreAcceptanceSnapshot(t, root)
			got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{
				Installation: []string{"installation_rows"}, Scoped: []string{"scoped_rows"}, ScopedMigrations: []string{"recorded"},
			})
			if err != nil {
				t.Fatal(err)
			}
			installation, scoped := singleStoreSharedObservations(t, got, "sqlite")
			for _, observation := range []module.TableObservation{installation, scoped} {
				singleStoreAcceptanceUninspectable(t, observation)
				singleStoreAcceptanceRedacted(t, observation, "synthetic-private", root)
			}
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func TestSingleStoreSharedCancellationInvalidatesBothObservations(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	conn := singleStoreTestDatabase(t, filepath.Join(root, "database.sqlite"))
	singleStoreTestSQLiteConfiguration(t, "database.sqlite")
	if err := conn.Exec("BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec("ROLLBACK")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	timer := time.AfterFunc(50*time.Millisecond, cancel)
	defer timer.Stop()
	got, err := newSingleStoreInspector(root).InspectTables(ctx, module.TableRequest{
		Installation: []string{"sample_items"}, Scoped: []string{"sample_items"}, ScopedMigrations: []string{"recorded"},
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation identity lost: %#v, %v", got, err)
	}
	installation, scoped := singleStoreSharedObservations(t, got, "sqlite")
	for _, observation := range []module.TableObservation{installation, scoped} {
		singleStoreAcceptanceUninspectable(t, observation)
		if observation.Err.Kind != errs.Timeout {
			t.Fatalf("canceled observation lacks a timeout kind: %#v", observation)
		}
	}
}

func TestSingleStoreSharedRejectsUnsupportedHistoryConfiguration(t *testing.T) {
	for _, test := range []struct {
		name, prefix string
		table        any
	}{
		{name: "empty", table: ""},
		{name: "wrong type", table: 7},
		{name: "NUL", table: "private\x00history"},
		{name: "qualified name", table: "main.migrations"},
		{name: "alias expression", table: "migrations as private_history"},
		{name: "backtick expression", table: "`migrations`"},
		{name: "quoted name", table: `"migrations"`},
		{name: "qualified prefix", prefix: "main.", table: "migrations"},
		{name: "prefix whitespace", prefix: "private\t", table: "migrations"},
	} {
		t.Run(test.name, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			singleStoreTestDatabase(t, filepath.Join(root, "database.sqlite"))
			singleStoreTestConfiguration(t, "primary", map[string]any{
				"diagnostic_driver": "sqlite", "database": "database.sqlite", "prefix": test.prefix,
			})
			facades.Config().Add("database.migrations", map[string]any{"table": test.table})
			before := singleStoreAcceptanceSnapshot(t, root)
			got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{
				Installation: []string{"sample_items"}, Scoped: []string{"sample_items"}, ScopedMigrations: []string{"recorded"},
			})
			if err != nil {
				t.Fatal(err)
			}
			installation, scoped := singleStoreSharedObservations(t, got, "primary")
			for _, observation := range []module.TableObservation{installation, scoped} {
				singleStoreAcceptanceUninspectable(t, observation)
				if observation.Err.Kind != errs.Invalid || observation.Err.Code != "core.module.inspection_config" {
					t.Fatalf("unsupported history acquired a guessed table identity: %#v", observation)
				}
				singleStoreAcceptanceRedacted(t, observation, "private", root)
			}
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func singleStoreSharedObservations(t *testing.T, got []module.TableObservation, connection string) (module.TableObservation, module.TableObservation) {
	t.Helper()
	if len(got) != 2 {
		t.Fatalf("observations = %#v; want installation and shared observations of one store", got)
	}
	installation, scoped := got[0], got[1]
	if installation.Scope != module.InstallationStore || installation.Connection != connection || installation.Placement != "installation" || installation.Tenant != 0 || installation.TenantStatus != "" {
		t.Fatalf("installation identity changed: %#v", installation)
	}
	singleStoreSharedIdentity(t, scoped, connection)
	return installation, scoped
}

func singleStoreSharedIdentity(t *testing.T, got module.TableObservation, connection string) {
	t.Helper()
	if got.Scope != module.ScopedStore || got.Connection != connection || got.Placement != "shared" || got.Tenant != 0 || got.TenantStatus != "" {
		t.Fatalf("shared default-store identity changed: %#v", got)
	}
}

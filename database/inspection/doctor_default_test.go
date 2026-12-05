package inspection

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	sqlite3 "github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func singleStoreTestEnvironment(t *testing.T) {
	t.Helper()
	for _, key := range []string{"DB_CONNECTION", "DB_DATABASE", "DB_HOST", "DB_PORT", "DB_USERNAME", "DB_PASSWORD", "DB_SCHEMA", "DB_SSLMODE", "PGSERVICE", "PGSERVICEFILE", "PGPASSFILE", "PGSSLCERT", "PGSSLKEY", "PGSSLROOTCERT", "PGTARGETSESSIONATTRS", "PGOPTIONS"} {
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

func singleStoreTestDatabase(t *testing.T, path string) *sqlite3.Conn {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	conn, err := sqlite3.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	if err := conn.Exec(`CREATE TABLE sample_items (id INTEGER PRIMARY KEY, value TEXT); INSERT INTO sample_items VALUES (1, 'keep'); CREATE VIEW sample_view AS SELECT id FROM sample_items;`); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestSingleStoreDefaultReadsConfiguredProfileWithoutChangingInputs(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	file := filepath.Join(root, "storage", "a database.sqlite")
	singleStoreTestDatabase(t, file)
	singleStoreTestSQLiteConfiguration(t, "storage/a database.sqlite")
	const env = "export DB_CONNECTION='sqlite'\nDB_DATABASE='storage/a database.sqlite'\nDB_PASSWORD='synthetic-password'\nUNRELATED=keep\n"
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte(env), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	request := module.TableRequest{Installation: []string{"sample_view", "missing_items", "sample_items"}}
	input := append([]string(nil), request.Installation...)
	result, err := newSingleStoreInspector(root).InspectTables(t.Context(), request)
	if err != nil || len(result) != 1 || result[0].Err != nil || result[0].Connection != "sqlite" || result[0].Scope != module.InstallationStore || result[0].Placement != "installation" || result[0].Tenant != 0 {
		t.Fatalf("inspection = %#v, %v", result, err)
	}
	if !reflect.DeepEqual(result[0].Present, []string{"sample_items", "sample_view"}) || !reflect.DeepEqual(result[0].Missing, []string{"missing_items"}) || len(result[0].Recorded) != 0 || !reflect.DeepEqual(request.Installation, input) {
		t.Fatalf("table evidence or input changed: %#v / %#v", result[0], request)
	}
	after, err := os.ReadFile(file)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatalf("read-only inspection changed database bytes: %v", err)
	}
	envAfter, err := os.ReadFile(filepath.Join(root, ".env"))
	if err != nil || string(envAfter) != env {
		t.Fatalf("inspection changed environment file: %v", err)
	}
	if _, present := os.LookupEnv("DB_PASSWORD"); present {
		t.Fatal("inspection loaded deployment settings into process environment")
	}
}

func TestSingleStoreDefaultKeepsConfiguredProfileDespiteEnvironment(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	singleStoreTestDatabase(t, filepath.Join(root, "storage", "database.sqlite"))
	singleStoreTestSQLiteConfiguration(t, "storage/database.sqlite")
	inspector := newSingleStoreInspector(root)
	request := module.TableRequest{Installation: []string{"sample_items"}}
	result, err := inspector.InspectTables(t.Context(), request)
	if err != nil || len(result) != 1 || result[0].Err != nil || !reflect.DeepEqual(result[0].Present, request.Installation) {
		t.Fatalf("configured profile = %#v, %v", result, err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("DB_CONNECTION=postgres\nDB_DATABASE=wrong\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DB_CONNECTION", "postgres")
	t.Setenv("DB_DATABASE", "private-unselected.sqlite")
	result, err = inspector.InspectTables(t.Context(), request)
	if err != nil || len(result) != 1 || result[0].Err != nil || !reflect.DeepEqual(result[0].Present, request.Installation) {
		t.Fatalf("deployment environment replaced the configured profile: %#v, %v", result, err)
	}
}

func TestSingleStoreDefaultCancelledSQLiteWaitIsIncomplete(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	conn := singleStoreTestDatabase(t, filepath.Join(root, "storage", "database.sqlite"))
	singleStoreTestSQLiteConfiguration(t, "storage/database.sqlite")
	if err := conn.Exec("BEGIN EXCLUSIVE"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec("ROLLBACK")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	timer := time.AfterFunc(50*time.Millisecond, cancel)
	defer timer.Stop()
	result, err := newSingleStoreInspector(root).InspectTables(ctx, module.TableRequest{Installation: []string{"sample_items"}})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation identity lost: %#v, %v", result, err)
	}
	if len(result) != 1 || result[0].Err == nil || len(result[0].Present)+len(result[0].Missing)+len(result[0].Recorded) != 0 {
		t.Fatalf("canceled store published incomplete table evidence: %#v", result)
	}
}

func TestSingleStoreDefaultMalformedConfigurationIsSanitized(t *testing.T) {
	for _, field := range []string{"port", "sslmode", "host", "schema"} {
		t.Run(field, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			profile := map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": "5432",
				"database": "synthetic-db", "username": "diagnostic", "password": "synthetic-password",
				"schema": "public", "sslmode": "disable",
			}
			profile[field] = "synthetic-password\x00invalid"
			singleStoreTestConfiguration(t, "postgres", profile)
			result, err := newSingleStoreInspector(t.TempDir()).InspectTables(t.Context(), module.TableRequest{Installation: []string{"sample_items"}})
			if err != nil || len(result) != 1 || result[0].Err == nil || result[0].Err.Kind != errs.Invalid || errors.Unwrap(result[0].Err) != nil || strings.Contains(result[0].Err.Error(), "synthetic") {
				t.Fatalf("unsafe configuration error: %#v, %v", result, err)
			}
		})
	}
}

func TestSingleStorePostgresConfigRequiresReadOnlySession(t *testing.T) {
	singleStoreTestEnvironment(t)
	settings := singleStoreSettings{driver: "postgres", host: "127.0.0.1", port: "5432", database: "a database", user: "diagnostic", password: "synthetic';password", schema: "custom schema", sslmode: "disable"}
	config, err := singleStorePostgresConfig(settings)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != settings.host || config.Port != 5432 || config.Database != settings.database || config.User != settings.user || config.Password != settings.password || config.TLSConfig != nil {
		t.Fatal("PostgreSQL configuration lost or reinterpreted explicit settings")
	}
	if config.RuntimeParams["default_transaction_read_only"] != "on" || config.RuntimeParams["statement_timeout"] != "5000" || config.ConnectTimeout != 5*time.Second {
		t.Fatalf("PostgreSQL inspection session is not read-only and bounded: %#v", config.RuntimeParams)
	}
}

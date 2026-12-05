package inspection

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/facades"
	frameworkfoundation "github.com/goravel/framework/foundation"
	sqliteconfig "github.com/goravel/sqlite/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/jackc/pgx/v5"
)

// Populate the actual pinned framework config used by generated root config
// initialization. No inspector-specific resolver or fake connection is installed.
func singleStoreTestConfiguration(t *testing.T, name any, profile any) {
	t.Helper()
	cfg := facades.Config()
	previous := cfg.Get("database")
	t.Cleanup(func() { cfg.Add("database", previous) })
	connections := map[string]any{}
	if key, ok := name.(string); ok {
		connections[key] = profile
	}
	cfg.Add("database", map[string]any{"default": name, "connections": connections})
}

func singleStoreTestSQLiteConfiguration(t *testing.T, path string) {
	t.Helper()
	singleStoreTestConfiguration(t, "sqlite", map[string]any{"diagnostic_driver": "sqlite", "database": path, "prefix": ""})
}

type singleStoreConfigTripwire struct{ foundation.Application }

func (singleStoreConfigTripwire) MakeConfig() config.Config {
	panic("diagnostic path read configuration before inspection was needed")
}

func TestSingleStoreConstructionAndEarlyReturnsDoNotReadConfiguration(t *testing.T) {
	singleStoreTestEnvironment(t)
	previous := frameworkfoundation.App
	frameworkfoundation.App = singleStoreConfigTripwire{Application: previous}
	t.Cleanup(func() { frameworkfoundation.App = previous })
	parent := t.TempDir()
	root := filepath.Join(parent, "absent-app")
	before := singleStoreAcceptanceSnapshot(t, parent)
	inspector := newSingleStoreInspector(root)
	if inspector == nil {
		t.Fatal("constructor returned no inspector")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got, err := inspector.InspectTables(ctx, module.TableRequest{Installation: []string{"rows"}}); !errors.Is(err, context.Canceled) || len(got) != 0 {
		t.Fatalf("cancellation did not precede configuration: %#v, %v", got, err)
	}
	if got, err := inspector.InspectTables(t.Context(), module.TableRequest{Installation: []string{""}}); !errs.Is(err, "core.module.inspection_request") || len(got) != 0 {
		t.Fatalf("invalid input did not precede configuration: %#v, %v", got, err)
	}
	if got, err := inspector.InspectTables(t.Context(), module.TableRequest{}); err != nil || len(got) != 0 {
		t.Fatalf("empty request needed configuration: %#v, %v", got, err)
	}
	if _, err := os.Stat(root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("passive diagnostic path created its root: %v", err)
	}
	singleStoreAcceptanceUnchanged(t, parent, before)
}

func TestSingleStoreConfiguredPostgresSettingsRemainAuthoritative(t *testing.T) {
	for _, port := range []any{"5543", 5543, uint16(5543), int64(5543)} {
		t.Run("port representation", func(t *testing.T) {
			singleStoreTestEnvironment(t)
			t.Setenv("DB_CONNECTION", "sqlite")
			t.Setenv("DB_DATABASE", "unselected.sqlite")
			singleStoreTestConfiguration(t, "primary", map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.2", "port": port,
				"database": "configured", "username": "diagnostic", "password": "synthetic-password",
				"schema": "diagnostic_data", "sslmode": "disable", "prefix": "app_",
			})
			settings, err := singleStoreConfiguration(t.TempDir())
			if err != nil || settings.connection != "primary" || settings.driver != "postgres" || settings.schema != "diagnostic_data" || settings.prefix != "app_" {
				t.Fatal("selected PostgreSQL metadata was not preserved")
			}
			parsed, parseErr := singleStorePostgresConfig(settings)
			if parseErr != nil || parsed.Host != "127.0.0.2" || parsed.Port != 5543 || parsed.Database != "configured" || parsed.User != "diagnostic" || parsed.Password != "synthetic-password" || parsed.TLSConfig != nil {
				t.Fatal("actual PostgreSQL startup config lost explicit profile settings")
			}
			if parsed.RuntimeParams["default_transaction_read_only"] != "on" || parsed.RuntimeParams["statement_timeout"] != "5000" {
				t.Fatal("configured profile lost the read-only diagnostic limits")
			}
		})
	}
	for _, test := range []struct {
		key   string
		value any
	}{
		{"port", nil}, {"port", 0}, {"port", -1}, {"port", 65536}, {"port", 5432.5}, {"port", "not-a-port"},
		{"schema", nil}, {"schema", ""}, {"schema", "public, private"}, {"schema", "$user"}, {"schema", `"MixedCase"`},
		{"host", "one.invalid,two.invalid"}, {"username", ""}, {"sslmode", nil}, {"sslmode", ""}, {"timezone", nil},
	} {
		t.Run("unsupported "+test.key, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			profile := map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": 5432,
				"database": "configured", "username": "diagnostic", "schema": "public", "sslmode": "disable",
			}
			profile[test.key] = test.value
			singleStoreTestConfiguration(t, "primary", profile)
			settings, err := singleStoreConfiguration(t.TempDir())
			if err == nil || err.Kind != errs.Invalid || settings.connection != "primary" || errors.Unwrap(err) != nil {
				t.Fatal("ambiguous PostgreSQL profile acquired a guessed store configuration")
			}
		})
	}
}

func TestSingleStoreDoesNotReinterpretFrameworkPortStrings(t *testing.T) {
	singleStoreTestEnvironment(t)
	singleStoreTestConfiguration(t, "primary", map[string]any{
		"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": "05432",
		"database": "configured", "username": "diagnostic", "schema": "public", "sslmode": "disable",
	})
	// The pinned framework uses a base-detecting integer cast, so this string
	// does not name decimal 5432. Inspection may reject it, never guess a port.
	actual := facades.Config().GetInt("database.connections.primary.port")
	settings, err := singleStoreConfiguration(t.TempDir())
	if err == nil && settings.port != strconv.Itoa(actual) {
		t.Fatalf("inspection port %s disagrees with the framework's selected port %d", settings.port, actual)
	}
	if err != nil && (err.Kind != errs.Invalid || settings.connection != "primary" || errors.Unwrap(err) != nil) {
		t.Fatal("unsupported numeric representation was not a safe configuration error")
	}
}

func TestSingleStoreRejectsDifferentPinnedPostgresURIInterpretations(t *testing.T) {
	// Each URI is the pinned driver's raw URI form, parsed without connecting.
	// The explicit profile must either keep that identity or be uninspectable.
	for _, test := range []struct{ name, key, value, runtimeURI string }{
		{"encoded database", "database", "warehouse%32", "postgres://diagnostic:secret@127.0.0.1:5432/warehouse%32?sslmode=disable&timezone=UTC&search_path=public"},
		{"encoded username", "username", "diagnostic%32", "postgres://diagnostic%32:secret@127.0.0.1:5432/warehouse?sslmode=disable&timezone=UTC&search_path=public"},
		{"encoded password", "password", "secret%32", "postgres://diagnostic:secret%32@127.0.0.1:5432/warehouse?sslmode=disable&timezone=UTC&search_path=public"},
		{"encoded host", "host", "127.0.0.1%32", "postgres://diagnostic:secret@127.0.0.1%32:5432/warehouse?sslmode=disable&timezone=UTC&search_path=public"},
		{"query redirects host", "timezone", "UTC&host=other.invalid", "postgres://diagnostic:secret@127.0.0.1:5432/warehouse?sslmode=disable&timezone=UTC&host=other.invalid&search_path=public"},
	} {
		t.Run(test.name, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			profile := map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": 5432,
				"database": "warehouse", "username": "diagnostic", "password": "secret",
				"schema": "public", "sslmode": "disable", "timezone": "UTC",
			}
			profile[test.key] = test.value
			singleStoreTestConfiguration(t, "primary", profile)
			actual, parseErr := pgx.ParseConfig(test.runtimeURI)
			settings, err := singleStoreConfiguration(t.TempDir())
			if err == nil {
				parsed, inspectorErr := singleStorePostgresConfig(settings)
				if inspectorErr != nil || parseErr != nil || parsed.Host != actual.Host || parsed.Port != actual.Port || parsed.Database != actual.Database || parsed.User != actual.User || parsed.Password != actual.Password {
					t.Fatal("inspection chose a different store or authentication identity from the pinned driver")
				}
			} else if err.Kind != errs.Invalid || errors.Unwrap(err) != nil || settings.connection != "primary" {
				t.Fatal("unsupported URI interpretation was not a sanitized profile error")
			}
		})
	}
	for _, timezone := range []string{"Etc/UTC", "UTC&host=other.invalid"} {
		t.Run("actual app timezone "+timezone, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			cfg := facades.Config()
			previous := cfg.Get("app")
			t.Cleanup(func() { cfg.Add("app", previous) })
			cfg.Add("app", map[string]any{"timezone": timezone})
			singleStoreTestConfiguration(t, "primary", map[string]any{
				"diagnostic_driver": "postgres", "host": "127.0.0.1", "port": 5432,
				"database": "warehouse", "username": "diagnostic", "password": "secret",
				"schema": "public", "sslmode": "disable",
			})
			settings, err := singleStoreConfiguration(t.TempDir())
			if timezone == "Etc/UTC" {
				if err != nil || settings.timezone != timezone {
					t.Fatal("the actual configured app timezone was not preserved")
				}
			} else if err == nil || err.Kind != errs.Invalid || errors.Unwrap(err) != nil {
				t.Fatal("inherited URI query redirection was not a sanitized profile error")
			}
		})
	}
}

func TestSingleStoreRejectsAmbiguousOrMalformedConfiguredProfiles(t *testing.T) {
	for _, test := range []struct {
		name    string
		profile any
	}{
		{"nil", nil},
		{"typed nil", map[string]any(nil)},
		{"empty", map[string]any{}},
		{"not a map", "private-profile-value"},
		{"missing driver", map[string]any{"database": "fallback.sqlite"}},
		{"unsupported driver", map[string]any{"diagnostic_driver": "mysql", "database": "fallback.sqlite"}},
		{"driver is not a string", map[string]any{"diagnostic_driver": 7, "database": "fallback.sqlite"}},
		{"missing database", map[string]any{"diagnostic_driver": "sqlite"}},
		{"empty database", map[string]any{"diagnostic_driver": "sqlite", "database": ""}},
		{"nil database", map[string]any{"diagnostic_driver": "sqlite", "database": nil}},
		{"memory database", map[string]any{"diagnostic_driver": "sqlite", "database": ":memory:"}},
		{"URI database", map[string]any{"diagnostic_driver": "sqlite", "database": "file:fallback.sqlite"}},
		{"wrong prefix type", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "prefix": true}},
		{"NUL prefix", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "prefix": "private\x00prefix"}},
		{"DSN overrides database", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "dsn": "private-other.sqlite"}},
		{"malformed DSN", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "dsn": nil}},
		{"read replica", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "read": []sqliteconfig.Config{{Database: "private-other.sqlite"}}}},
		{"write replica", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "write": []sqliteconfig.Config{{Database: "private-other.sqlite"}}}},
		{"empty writers", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "write": []sqliteconfig.Config{}}},
		{"nil readers", map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite", "read": nil}},
	} {
		t.Run(test.name, func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			singleStoreAcceptanceSQLite(t, filepath.Join(root, "fallback.sqlite"), `CREATE TABLE requested_rows (id INTEGER);`)
			t.Setenv("DB_CONNECTION", "sqlite")
			t.Setenv("DB_DATABASE", filepath.Join(root, "fallback.sqlite"))
			singleStoreTestConfiguration(t, "primary", test.profile)
			before := singleStoreAcceptanceSnapshot(t, root)
			got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{Installation: []string{"requested_rows"}})
			if err != nil {
				t.Fatal(err)
			}
			observation := singleStoreAcceptanceObservation(t, got, "primary")
			singleStoreAcceptanceUninspectable(t, observation)
			if observation.Err.Kind != errs.Invalid || errors.Unwrap(observation.Err) != nil {
				t.Fatal("malformed profile was not a sanitized configuration failure")
			}
			singleStoreAcceptanceRedacted(t, observation, "private", "fallback.sqlite", root)
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func TestSingleStoreRejectsMissingOrUnsafeConfiguredConnectionNames(t *testing.T) {
	for _, name := range []any{nil, "", 7, " primary", "primary.name", "postgres://private:password@example.invalid/store"} {
		t.Run("invalid name", func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			singleStoreAcceptanceSQLite(t, filepath.Join(root, "fallback.sqlite"), `CREATE TABLE requested_rows (id INTEGER);`)
			t.Setenv("DB_CONNECTION", "sqlite")
			t.Setenv("DB_DATABASE", filepath.Join(root, "fallback.sqlite"))
			singleStoreTestConfiguration(t, name, map[string]any{"diagnostic_driver": "sqlite", "database": "fallback.sqlite"})
			before := singleStoreAcceptanceSnapshot(t, root)
			got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{Installation: []string{"requested_rows"}})
			if err != nil {
				t.Fatal(err)
			}
			observation := singleStoreAcceptanceObservation(t, got, "<invalid>")
			singleStoreAcceptanceUninspectable(t, observation)
			singleStoreAcceptanceRedacted(t, observation, "private", "password", "example.invalid", root)
			singleStoreAcceptanceUnchanged(t, root, before)
		})
	}
}

func TestSingleStorePrefixIsLiteralAndObservationsStayLogical(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	const prefix = `tenant";_`
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "configured.sqlite"), `CREATE TABLE "tenant"";_kept" (id INTEGER); CREATE TABLE kept (id INTEGER);`)
	singleStoreTestConfiguration(t, "read_only-1", map[string]any{"diagnostic_driver": "sqlite", "database": "configured.sqlite", "prefix": prefix})
	request := module.TableRequest{Installation: []string{"kept", "absent", `kept'; DROP TABLE kept; --`}}
	before := singleStoreAcceptanceSnapshot(t, root)
	got, err := singleStoreAcceptanceInspect(t, newSingleStoreInspector(root), t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	observation := singleStoreAcceptanceObservation(t, got, "read_only-1")
	if observation.Err != nil {
		t.Fatal(observation.Err)
	}
	singleStoreAcceptanceNames(t, observation.Present, []string{"kept"})
	singleStoreAcceptanceNames(t, observation.Missing, []string{"absent", `kept'; DROP TABLE kept; --`})
	for _, name := range append(observation.Present, observation.Missing...) {
		if strings.HasPrefix(name, prefix) {
			t.Fatal("physical prefix leaked into logical table observations")
		}
	}
	singleStoreAcceptanceUnchanged(t, root, before)
}

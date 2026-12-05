package inspection

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/goravel/framework/facades"
	"github.com/gorazana/core/module"
)

func TestSingleStoreUsesActualDefaultConnection(t *testing.T) {
	singleStoreTestEnvironment(t)
	root := t.TempDir()
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "storage", "database.sqlite"), `CREATE TABLE unrelated_rows (id INTEGER);`)
	singleStoreAcceptanceSQLite(t, filepath.Join(root, "configured.sqlite"), `CREATE TABLE app_expected_rows (id INTEGER);`)
	inspector := newSingleStoreInspector(root)
	cfg := facades.Config()
	previous := cfg.Get("database")
	t.Cleanup(func() { cfg.Add("database", previous) })
	opened := 0
	cfg.Add("database", map[string]any{
		"default": "primary",
		"connections": map[string]any{
			"primary": map[string]any{
				"diagnostic_driver": "sqlite", "database": "configured.sqlite", "prefix": "app_",
				"via": func() { opened++; panic("runtime driver must not be called") },
			},
		},
	})
	before := singleStoreAcceptanceSnapshot(t, root)
	got, err := inspector.InspectTables(t.Context(), module.TableRequest{Installation: []string{"expected_rows", "missing_rows"}})
	if err != nil || len(got) != 1 || got[0].Err != nil || got[0].Connection != "primary" || !reflect.DeepEqual(got[0].Present, []string{"expected_rows"}) || !reflect.DeepEqual(got[0].Missing, []string{"missing_rows"}) {
		t.Fatalf("inspection did not use the actual configured default and its prefix: %#v, %v", got, err)
	}
	if opened != 0 {
		t.Fatal("inspection invoked the runtime connection opener")
	}
	singleStoreAcceptanceUnchanged(t, root, before)
}

func TestSingleStoreUnavailableProfileDoesNotInspectEnvironmentFallback(t *testing.T) {
	for _, profile := range []map[string]any{nil, {"diagnostic_driver": "unsupported", "database": "storage/database.sqlite"}} {
		t.Run("profile", func(t *testing.T) {
			singleStoreTestEnvironment(t)
			root := t.TempDir()
			singleStoreAcceptanceSQLite(t, filepath.Join(root, "storage", "database.sqlite"), `CREATE TABLE expected_rows (id INTEGER);`)
			cfg := facades.Config()
			previous := cfg.Get("database")
			t.Cleanup(func() { cfg.Add("database", previous) })
			cfg.Add("database", map[string]any{"default": "primary", "connections": map[string]any{"primary": profile}})
			got, err := newSingleStoreInspector(root).InspectTables(t.Context(), module.TableRequest{Installation: []string{"expected_rows"}})
			if err != nil || len(got) != 1 || got[0].Connection != "primary" || got[0].Err == nil || len(got[0].Present)+len(got[0].Missing)+len(got[0].Recorded) != 0 {
				t.Fatalf("unavailable configured store acquired fallback presence/absence evidence: %#v, %v", got, err)
			}
		})
	}
}

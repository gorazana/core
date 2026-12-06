package bootstrap

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/gorazana/core/facades"
	"github.com/gorazana/core/module"
	sqlite3 "github.com/ncruces/go-sqlite3"
)

const sharedRequest = `{"installation":["present_rows","missing_rows"],"scoped":["present_rows","scoped_missing"],"scopedMigrations":["recorded","missing"]}`

func configureSharedStore(t *testing.T) string {
	t.Helper()
	clearDatabaseEnvironment(t)
	root := t.TempDir()
	t.Chdir(root)
	connection, err := sqlite3.Open(filepath.Join(root, "observed.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	createErr := connection.Exec(`
CREATE TABLE app_present_rows (id INTEGER PRIMARY KEY);
CREATE TABLE app_history (id INTEGER PRIMARY KEY, migration TEXT, batch INTEGER);
INSERT INTO app_history (migration, batch) VALUES ('recorded', 1), ('unrequested', 1);
`)
	if err := errors.Join(createErr, connection.Close()); err != nil {
		t.Fatal(err)
	}
	configureSQLite(t, "observed.sqlite")
	facades.Config().Add("database.connections.sqlite.prefix", "app_")
	facades.Config().Add("database.migrations.table", "history")
	return root
}

func TestBootstrapNoOwnerReadsSharedStoreAndConfiguredHistoryWithoutBoot(t *testing.T) {
	root := configureSharedStore(t)
	before := snapshot(t, root)
	count := track(t)
	response := invoke(t, t.Context(), sharedRequest, []module.Module{passiveModule{count: count}, configuredModule{passiveModule{count: count}}}, true)
	if response.Error != "" || len(response.Observations) != 2 {
		t.Fatalf("default shared store was not inspected: %#v", response)
	}
	installation, shared := response.Observations[0], response.Observations[1]
	if installation.Scope != "installation" || installation.Connection != "sqlite" || installation.Placement != "installation" || installation.Error != "" || !reflect.DeepEqual(installation.Present, []string{"present_rows"}) || !reflect.DeepEqual(installation.Missing, []string{"missing_rows"}) || len(installation.Recorded) != 0 {
		t.Fatalf("installation evidence changed: %#v", installation)
	}
	if shared.Scope != "scoped" || shared.Connection != "sqlite" || shared.Placement != "shared" || shared.TenantID != 0 || shared.TenantStatus != "" || shared.Error != "" || !reflect.DeepEqual(shared.Present, []string{"present_rows"}) || !reflect.DeepEqual(shared.Missing, []string{"scoped_missing"}) || !reflect.DeepEqual(shared.Recorded, []string{"recorded"}) {
		t.Fatalf("shared evidence changed: %#v", shared)
	}
	if count.factory != 0 || count.inspect != 0 || !reflect.DeepEqual(snapshot(t, root), before) {
		t.Fatal("default shared inspection invoked a module factory or changed application files")
	}
}

func TestBootstrapInstalledOwnerFailuresNeverUseReadableSharedDefault(t *testing.T) {
	for _, factoryFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "inspection", true: "factory"}[factoryFailure], func(t *testing.T) {
			root := configureSharedStore(t)
			before := snapshot(t, root)
			count := track(t)
			installed := &owner{passiveModule: passiveModule{count: count}, construct: func() (module.StoreInspector, error) {
				if factoryFailure {
					return nil, errors.New(privateDetail)
				}
				return inspectFunc(func(context.Context, module.TableRequest) ([]module.TableObservation, error) {
					count.inspect++
					return nil, errors.New(privateDetail)
				}), nil
			}}
			response := invoke(t, t.Context(), sharedRequest, []module.Module{installed}, true)
			if response.Error == "" || len(response.Observations) != 0 || count.factory != 1 || (!factoryFailure && count.inspect != 1) {
				t.Fatalf("failed owner acquired fallback default-store evidence: %#v; %#v", response, count)
			}
			if !reflect.DeepEqual(snapshot(t, root), before) {
				t.Fatal("failed owner changed the unused default store")
			}
		})
	}
}

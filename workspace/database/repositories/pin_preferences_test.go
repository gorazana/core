package repositories

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"

	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	goravelgorm "github.com/goravel/framework/database/gorm"
	"github.com/goravel/framework/foundation"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/goravel/sqlite"
	gormio "gorm.io/gorm"

	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/workspace/domain"
)

// Exercise the public repository through Goravel's real query and transaction
// interfaces on preferencesDB's temporary SQLite file, without app boot.
type preferenceORM struct {
	contractsorm.Orm
	db  *gormio.DB
	ctx context.Context
}

func (o preferenceORM) WithContext(ctx context.Context) contractsorm.Orm {
	o.ctx = ctx
	return o
}
func (o preferenceORM) Connection(string) contractsorm.Orm { return o }
func (o preferenceORM) Config() contractsdatabase.Config {
	return contractsdatabase.Config{Driver: "sqlite"}
}
func (o preferenceORM) Query() contractsorm.Query { return preferenceQuery(o.ctx, o.db) }
func (o preferenceORM) Transaction(fn func(contractsorm.Query) error) error {
	return o.db.Transaction(func(tx *gormio.DB) error { return fn(preferenceQuery(o.ctx, tx)) })
}
func preferenceQuery(ctx context.Context, db *gormio.DB) contractsorm.Query {
	return goravelgorm.NewQuery(ctx, nil, contractsdatabase.Config{Driver: "sqlite"}, db, plainGrammar{sqlite.NewGrammar(nil, "")}, nil, nil, nil, nil)
}

func isolatedPinPreferences(t *testing.T) (*gormio.DB, *WorkspacePreferences) {
	t.Helper()
	db, _, _ := preferencesDB(t)
	original := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	app.EXPECT().MakeOrm().Return(preferenceORM{db: db, ctx: t.Context()}).Maybe()
	app.EXPECT().Make(tenancy.StoresBinding).Return(tenancyfake.NewStores(tenancy.Store{Connection: "shared"}), nil).Maybe()
	// The store's connection is registered, without a prefix (ADR-23 R60.7).
	cfg := mocksconfig.NewConfig(t)
	cfg.EXPECT().Get("database.connections.shared").Return(map[string]any{"driver": "sqlite"}).Maybe()
	cfg.EXPECT().GetString("database.connections.shared.prefix").Return("").Maybe()
	app.EXPECT().MakeConfig().Return(cfg).Maybe()
	return db, NewWorkspacePreferences()
}

func pinPreferenceContext(ctx context.Context, tenant bool) context.Context {
	if tenant {
		return kernelscope.WithTenant(ctx, kernelscope.TenantID(3))
	}
	return ctx
}

func requirePinSelection(t *testing.T, prefs *WorkspacePreferences, ctx context.Context, id uint, want []string) {
	t.Helper()
	got, err := prefs.Pins(ctx, id)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("pins = %v, want %v, error = %v", got, want, err)
	}
}

var pinPreferenceRealms = []struct {
	name   string
	tenant bool
}{{"landlord", false}, {"tenant", true}}

func TestPinPreferencesRetainDirectPinOrder(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			_, prefs := isolatedPinPreferences(t)
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			for _, key := range []string{"files", "audit", "files"} {
				if err := prefs.Pin(ctx, 42, key); err != nil {
					t.Fatal(err)
				}
			}
			want := []string{"files", "audit"}
			if realm.tenant {
				want = []string{"audit", "files"}
			}
			requirePinSelection(t, prefs, ctx, 42, want)
		})
	}
}

func TestPinPreferencesPreserveScopeAndMarkerOnDisplaySaveReset(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			_, prefs := isolatedPinPreferences(t)
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			neighbor := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(4))
			if err := prefs.Pin(neighbor, 42, "neighbor"); err != nil {
				t.Fatal(err)
			}
			if err := prefs.Pin(ctx, 99, "other-account"); err != nil {
				t.Fatal(err)
			}
			if err := prefs.UpdatePins(ctx, 42, func(keys []string, customized bool) ([]string, error) {
				if len(keys) != 0 || customized {
					t.Fatal("another scope's customization leaked")
				}
				return []string{"first", "third"}, nil
			}); err != nil {
				t.Fatal(err)
			}
			for _, key := range []string{"first", "third"} {
				if err := prefs.Unpin(ctx, 42, key); err != nil {
					t.Fatal(err)
				}
			}
			for _, display := range []domain.WorkspaceSettings{{Theme: "dark", Language: "fr"}, domain.DefaultWorkspaceSettings()} {
				if err := prefs.SaveSettings(ctx, 42, display); err != nil {
					t.Fatal(err)
				}
				settings, err := prefs.Settings(ctx, 42)
				if err != nil || !settings.PinsCustomized || settings.Theme != display.Normalize().Theme {
					t.Fatalf("display write lost customization: %+v, %v", settings, err)
				}
				requirePinSelection(t, prefs, ctx, 42, nil)
			}
			requirePinSelection(t, prefs, neighbor, 42, []string{"neighbor"})
			requirePinSelection(t, prefs, ctx, 99, []string{"other-account"})
			forged := domain.DefaultWorkspaceSettings()
			forged.PinsCustomized = true
			if err := prefs.SaveSettings(ctx, 55, forged); err != nil {
				t.Fatal(err)
			}
			settings, err := prefs.Settings(ctx, 55)
			if err != nil || settings.PinsCustomized {
				t.Fatalf("display input supplied the internal marker: %+v, %v", settings, err)
			}
		})
	}
}

func TestPinPreferencesRollBackCallbackAndLateStorageFailures(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			db, prefs := isolatedPinPreferences(t)
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			expected := errors.New("synthetic callback failure")
			if err := prefs.UpdatePins(ctx, 42, func([]string, bool) ([]string, error) { return nil, expected }); !errors.Is(err, expected) {
				t.Fatalf("callback error = %v", err)
			}
			settings, err := prefs.Settings(ctx, 42)
			if err != nil || settings.PinsCustomized {
				t.Fatal("callback failure committed a marker")
			}
			settingsTable := "workspace_settings"
			if realm.tenant {
				settingsTable = "member_workspace_settings"
			}
			var rows int64
			if err := db.Table(settingsTable).Where("user_id = ?", 42).Count(&rows).Error; err != nil || rows != 0 {
				t.Fatalf("callback failure left %d settings rows, error = %v", rows, err)
			}
			if err := prefs.Pin(ctx, 42, "legacy"); err != nil {
				t.Fatal(err)
			}
			table := "workspace_pins"
			if realm.tenant {
				table = "member_workspace_pins"
			}
			if err := db.Exec("CREATE TRIGGER fail_pin BEFORE INSERT ON " + table + " WHEN NEW.app_key = 'explode' BEGIN SELECT RAISE(ABORT, 'synthetic pin failure'); END").Error; err != nil {
				t.Fatal(err)
			}
			before, _ := prefs.Settings(ctx, 42)
			if err := prefs.UpdatePins(ctx, 42, func([]string, bool) ([]string, error) { return []string{"replacement", "explode"}, nil }); err == nil {
				t.Fatal("late pin failure was ignored")
			}
			requirePinSelection(t, prefs, ctx, 42, []string{"legacy"})
			after, err := prefs.Settings(ctx, 42)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("failed transaction changed settings: %+v -> %+v, %v", before, after, err)
			}
		})
	}
}

func TestPinPreferencesSerializeFirstCustomizationsWithDisplayReset(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			db, prefs := isolatedPinPreferences(t)
			raw, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			raw.SetMaxOpenConns(2)
			if err := db.Exec("PRAGMA journal_mode=WAL").Error; err != nil {
				t.Fatal(err)
			}
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			var workers sync.WaitGroup
			results := make(chan error, 2)
			for _, key := range []string{"first", "second"} {
				workers.Go(func() {
					err := prefs.UpdatePins(ctx, 42, func(keys []string, customized bool) ([]string, error) {
						if !customized && len(keys) == 0 {
							keys = []string{"first", "second", "third"}
						}
						return slices.DeleteFunc(keys, func(value string) bool { return value == key }), nil
					})
					if err == nil {
						err = prefs.SaveSettings(ctx, 42, domain.DefaultWorkspaceSettings())
					}
					results <- err
				})
			}
			workers.Wait()
			close(results)
			for err := range results {
				if err != nil {
					t.Fatal(err)
				}
			}
			requirePinSelection(t, prefs, ctx, 42, []string{"third"})
			settings, err := prefs.Settings(ctx, 42)
			if err != nil || !settings.PinsCustomized {
				t.Fatalf("concurrent reset lost the marker: %+v, %v", settings, err)
			}
		})
	}
}

func TestTablePageSizeRetainsAccountScopeAndOtherPreferences(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			_, prefs := isolatedPinPreferences(t)
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			neighbor := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(4))
			if err := prefs.SetTablePageSize(ctx, 42, "/directory", 50); err != nil {
				t.Fatal(err)
			}
			if err := prefs.SetTablePageSize(ctx, 42, "/files", 100); err != nil {
				t.Fatal(err)
			}
			if err := prefs.SetTablePageSize(ctx, 42, "/files", 1000); err == nil {
				t.Fatal("invalid size accepted")
			}
			if err := prefs.SaveSettings(ctx, 42, domain.WorkspaceSettings{Theme: "dark"}); err != nil {
				t.Fatal(err)
			}
			s, err := prefs.Settings(ctx, 42)
			if err != nil || s.Theme != "dark" || s.TablePageSizes["/directory"] != 50 || s.TablePageSizes["/files"] != 100 {
				t.Fatalf("settings=%+v err=%v", s, err)
			}
			for _, check := range []struct {
				ctx context.Context
				id  uint
			}{{ctx, 99}, {neighbor, 42}} {
				s, err := prefs.Settings(check.ctx, check.id)
				if err != nil || len(s.TablePageSizes) != 0 {
					t.Fatalf("preference crossed account/realm: %+v %v", s, err)
				}
			}
		})
	}
}

func TestTableColumnsRetainAccountScope(t *testing.T) {
	for _, realm := range pinPreferenceRealms {
		t.Run(realm.name, func(t *testing.T) {
			_, prefs := isolatedPinPreferences(t)
			ctx := pinPreferenceContext(t.Context(), realm.tenant)
			key := "/directory#people"
			if err := prefs.SetTableColumns(ctx, 42, key, []string{"birth_date"}); err != nil {
				t.Fatal(err)
			}
			if err := prefs.SaveSettings(ctx, 42, domain.WorkspaceSettings{Theme: "dark"}); err != nil {
				t.Fatal(err)
			}
			s, err := prefs.Settings(ctx, 42)
			if err != nil || s.Theme != "dark" || len(s.TableColumns[key]) != 1 || s.TableColumns[key][0] != "birth_date" {
				t.Fatalf("settings=%+v err=%v", s, err)
			}
			s, err = prefs.Settings(ctx, 99)
			if err != nil || len(s.TableColumns) != 0 {
				t.Fatalf("other account: %+v %v", s, err)
			}
		})
	}
}

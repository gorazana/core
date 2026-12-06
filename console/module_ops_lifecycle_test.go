package console

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/foundation"
	mockschema "github.com/goravel/framework/mocks/database/schema"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"gorm.io/gorm"
)

type lifecycleHook struct {
	module.Module
	events *[]string
	fail   error
}

func (m *lifecycleHook) Install(context.Context) error {
	*m.events = append(*m.events, m.Manifest().Key+":install")
	return m.fail
}
func (m *lifecycleHook) Upgrade(_ context.Context, from, to module.Version) error {
	*m.events = append(*m.events, m.Manifest().Key+":"+from.String()+"->"+to.String())
	return m.fail
}

func lifecycleDescriptor(key, version string) module.Module {
	pkg := "example.test/" + key
	if key == "core" {
		pkg = "github.com/gorazana/core"
	}
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":%q,"core":"^0.8","title":%q,"summary":"Lifecycle fixture"}`, key, pkg, version, key)))
}

type lifecycleChecker struct{}

func (lifecycleChecker) Allows(context.Context, uint, string) (bool, error) { return false, nil }

func lifecycleRegistry(t *testing.T, app contractsfoundation.Application, descriptors ...module.Module) {
	t.Helper()
	registry := module.NewRegistry(descriptors...)
	module.Bind(app, registry)
	for _, p := range registry.Providers(app.MakeConfig()) {
		p.Register(app)
	}
	for _, installed := range registry.Modules() {
		owner := installed.Manifest().Key
		security.Declarations.Add(registry.Registrar(owner),
			security.Permission{Name: owner + ".rows.view", Label: owner + ".rows.view", Available: security.InstallationOnly},
			security.Permission{Name: owner + ".tenant.view", Label: owner + ".tenant.view", Available: security.TenantOnly})
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
}

func lifecycleRows(t *testing.T, db *gorm.DB) map[string]string {
	t.Helper()
	var rows []struct{ Module, Version string }
	if err := db.Table("core_module_versions").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, row := range rows {
		out[row.Module] = row.Version
	}
	return out
}

func TestModulesApplyResumeAndVersionAuthority(t *testing.T) {
	app, db := purgeCommandApp(t, "testing")
	if err := db.Exec("CREATE TABLE core_module_versions (module VARCHAR(32) PRIMARY KEY, version VARCHAR(64) NOT NULL, applied_at TIMESTAMP NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	var events []string
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	app.Instance(contracts.PermissionCheckerBinding, lifecycleChecker{})
	core := lifecycleDescriptor("core", "0.8.0")
	first := &lifecycleHook{Module: lifecycleDescriptor("first", "1.0.0"), events: &events}
	broken := &lifecycleHook{Module: lifecycleDescriptor("broken", "1.1.0"), events: &events, fail: errs.New(errs.Unavailable, "core.test.failure", "")}
	last := &lifecycleHook{Module: lifecycleDescriptor("last", "2.0.0"), events: &events}
	lifecycleRegistry(t, app, first, core, broken, last)
	cmd := &ModulesApply{App: app}
	ctx := &demoCommandContext{ctx: t.Context(), options: map[string]string{"installed": "first,broken"}}
	if err := cmd.Handle(ctx); !errors.Is(err, broken.fail) {
		t.Fatalf("failure = %v", err)
	}
	if want := []string{"first:install", "broken:install"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	if want := map[string]string{"core": "0.8.0", "first": "1.0.0"}; !reflect.DeepEqual(lifecycleRows(t, db), want) {
		t.Fatalf("rows = %v, want %v", lifecycleRows(t, db), want)
	}
	for _, owner := range []string{"core", "first", "broken", "last"} {
		var count int64
		if err := db.Table("permissions").Where("name=? AND module=?", owner+".rows.view", owner).Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("catalogue %s: %d %v", owner, count, err)
		}
		if err := db.Table("permissions").Where("name=?", owner+".tenant.view").Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("tenant-only catalogue: %d %v", count, err)
		}
	}
	// purgeCommandApp supplies two unrelated grants in each table.
	for _, table := range []string{"permission_role", "permission_user"} {
		var count int64
		if err := db.Table(table).Count(&count).Error; err != nil || count != 2 {
			t.Fatalf("unexpected grants in %s: %d %v", table, count, err)
		}
	}
	if err := db.Exec("CREATE TRIGGER reject_repeat_catalogue BEFORE UPDATE ON permissions BEGIN SELECT RAISE(ABORT,'unexpected catalogue update'); END").Error; err != nil {
		t.Fatal(err)
	}

	broken.fail = nil
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"broken:install", "last:0.0.0->2.0.0"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("resume events = %v, want %v", events, want)
	}
	if want := map[string]string{"core": "0.8.0", "first": "1.0.0", "broken": "1.1.0", "last": "2.0.0"}; !reflect.DeepEqual(lifecycleRows(t, db), want) {
		t.Fatalf("rows = %v, want %v", lifecycleRows(t, db), want)
	}
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("rerun hooks: %v", events)
	}
	// A new source version is not the applied version; use the persisted old value.
	first.Module = lifecycleDescriptor("first", "1.2.0")
	lifecycleRegistry(t, app, core, first, broken, last)
	ctx.options = nil
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"first:1.0.0->1.2.0"}) {
		t.Fatalf("upgrade events: %v", events)
	}
	first.Module = lifecycleDescriptor("first", "1.1.0")
	last.Module = lifecycleDescriptor("last", "2.1.0")
	lifecycleRegistry(t, app, core, first, broken, last)
	events = nil
	var failure *errs.Error
	if err := cmd.Handle(ctx); !errors.As(err, &failure) || failure.Code != "core.module.downgrade" {
		t.Fatalf("downgrade = %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("downgrade hooks: %v", events)
	}
	if rows := lifecycleRows(t, db); rows["first"] != "1.2.0" || rows["last"] != "2.0.0" {
		t.Fatalf("downgrade rows: %v", rows)
	}
	last.Module = lifecycleDescriptor("last", "2.0.0")
	lifecycleRegistry(t, app, core, broken, last)
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if _, exists := lifecycleRows(t, db)["first"]; exists {
		t.Fatal("uninstalled applied row retained")
	}
	first.Module = lifecycleDescriptor("first", "1.2.0")
	lifecycleRegistry(t, app, core, first, broken, last)
	ctx.options = map[string]string{"installed": "first"}
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"first:install"}) {
		t.Fatalf("same-version readd: %v", events)
	}
	last.Module = lifecycleDescriptor("last", "2.1.0")
	lifecycleRegistry(t, app, core, first, broken, last)

	// Remove only the named rows. Re-add gets Install, not the old applied version.
	schema := mockschema.NewSchema(t)
	schema.EXPECT().HasTable("core_module_versions").Return(true)
	app.Instance(binding.Schema, schema)
	if err := (&ModuleRemove{App: app}).forgetApplied(t.Context(), []string{"first", "broken"}); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"core": "0.8.0", "last": "2.0.0"}; !reflect.DeepEqual(lifecycleRows(t, db), want) {
		t.Fatalf("removed rows: %v", lifecycleRows(t, db))
	}
	app.Instance(contracts.PermissionCheckerBinding, lifecycleChecker{})
	events = nil
	ctx.options = map[string]string{"installed": "first,broken"}
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"first:install", "broken:install", "last:2.0.0->2.1.0"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("re-add events: %v", events)
	}
}

func TestModulesApplyBareSkipsOnlyMissingChecker(t *testing.T) {
	app, db := purgeCommandApp(t, "testing")
	if err := db.Exec("CREATE TABLE core_module_versions (module VARCHAR(32) PRIMARY KEY, version VARCHAR(64) NOT NULL, applied_at TIMESTAMP NOT NULL)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("DROP TABLE permissions").Error; err != nil {
		t.Fatal(err)
	}
	lifecycleRegistry(t, app, lifecycleDescriptor("core", "0.8.0"))
	cmd := &ModulesApply{App: app}
	ctx := &demoCommandContext{ctx: t.Context()}
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(lifecycleRows(t, db), map[string]string{"core": "0.8.0"}) {
		t.Fatalf("bare records: %v", lifecycleRows(t, db))
	}
	failureBinding := foundation.NewBindingNotFoundError("other.store")
	app.Bind(contracts.PermissionCheckerBinding, func(contractsfoundation.Application) (any, error) { return nil, failureBinding })
	var events []string
	candidate := &lifecycleHook{Module: lifecycleDescriptor("newmodule", "1.0.0"), events: &events}
	lifecycleRegistry(t, app, lifecycleDescriptor("core", "0.8.0"), candidate)
	ctx.options = map[string]string{"installed": "newmodule"}
	if err := cmd.Handle(ctx); !errors.Is(err, failureBinding) {
		t.Fatalf("different binding error hidden: %v", err)
	}
	if len(events) != 0 {
		t.Fatalf("hook ran after catalogue failure: %v", events)
	}
	if !reflect.DeepEqual(lifecycleRows(t, db), map[string]string{"core": "0.8.0"}) {
		t.Fatalf("recorded failed hook: %v", lifecycleRows(t, db))
	}

}

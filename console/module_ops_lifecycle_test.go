package console

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	mockschema "github.com/goravel/framework/mocks/database/schema"
	"github.com/gorazana/core/database"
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

type lifecycleSeeder struct {
	events *[]string
	fail   error
}

func (*lifecycleSeeder) Signature() string { return "CorePermissionSeeder" }
func (s *lifecycleSeeder) Run() error {
	*s.events = append(*s.events, "seed")
	return s.fail
}

func lifecycleRegistry(t *testing.T, app foundation.Application, seeder *lifecycleSeeder, descriptors ...module.Module) {
	t.Helper()
	registry := module.NewRegistry(descriptors...)
	module.Bind(app, registry)
	for _, p := range registry.Providers(app.MakeConfig()) {
		p.Register(app)
	}
	database.Seeders.Add(registry.Registrar("core"), seeder)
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
	seed := &lifecycleSeeder{events: &events}
	core := lifecycleDescriptor("core", "0.8.0")
	first := &lifecycleHook{Module: lifecycleDescriptor("first", "1.0.0"), events: &events}
	broken := &lifecycleHook{Module: lifecycleDescriptor("broken", "1.1.0"), events: &events, fail: errs.New(errs.Unavailable, "core.test.failure", "")}
	last := &lifecycleHook{Module: lifecycleDescriptor("last", "2.0.0"), events: &events}
	lifecycleRegistry(t, app, seed, first, core, broken, last)
	cmd := &ModulesApply{App: app}
	ctx := &demoCommandContext{ctx: t.Context(), options: map[string]string{"installed": "first,broken"}}
	if err := cmd.Handle(ctx); !errors.Is(err, broken.fail) {
		t.Fatalf("failure = %v", err)
	}
	if want := []string{"seed", "first:install", "broken:install"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
	if want := map[string]string{"core": "0.8.0", "first": "1.0.0"}; !reflect.DeepEqual(lifecycleRows(t, db), want) {
		t.Fatalf("rows = %v, want %v", lifecycleRows(t, db), want)
	}
	broken.fail = nil
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"seed", "broken:install", "last:0.0.0->2.0.0"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("resume events = %v, want %v", events, want)
	}
	if want := map[string]string{"core": "0.8.0", "first": "1.0.0", "broken": "1.1.0", "last": "2.0.0"}; !reflect.DeepEqual(lifecycleRows(t, db), want) {
		t.Fatalf("rows = %v, want %v", lifecycleRows(t, db), want)
	}
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"seed"}) {
		t.Fatalf("rerun hooks: %v", events)
	}
	// A new source version is not the applied version; use the persisted old value.
	first.Module = lifecycleDescriptor("first", "1.2.0")
	lifecycleRegistry(t, app, seed, core, first, broken, last)
	ctx.options = nil
	events = nil
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"seed", "first:1.0.0->1.2.0"}) {
		t.Fatalf("upgrade events: %v", events)
	}
	first.Module = lifecycleDescriptor("first", "1.1.0")
	last.Module = lifecycleDescriptor("last", "2.1.0")
	lifecycleRegistry(t, app, seed, core, first, broken, last)
	events = nil
	var failure *errs.Error
	if err := cmd.Handle(ctx); !errors.As(err, &failure) || failure.Code != "core.module.downgrade" {
		t.Fatalf("downgrade = %v", err)
	}
	if !reflect.DeepEqual(events, []string{"seed"}) {
		t.Fatalf("downgrade hooks: %v", events)
	}
	if rows := lifecycleRows(t, db); rows["first"] != "1.2.0" || rows["last"] != "2.0.0" {
		t.Fatalf("downgrade rows: %v", rows)
	}
	// A selected seeder failure is never hidden, even when all rows exist.
	seed.fail = errors.New("permission catalogue unavailable")
	events = nil
	if err := cmd.Handle(ctx); !errors.Is(err, seed.fail) {
		t.Fatalf("seeder error = %v", err)
	}
	if !reflect.DeepEqual(events, []string{"seed"}) {
		t.Fatalf("seeder failure hooks: %v", events)
	}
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
	seed.fail = nil
	events = nil
	ctx.options = map[string]string{"installed": "first,broken"}
	if err := cmd.Handle(ctx); err != nil {
		t.Fatal(err)
	}
	if want := []string{"seed", "first:install", "broken:install", "last:2.0.0->2.1.0"}; !reflect.DeepEqual(events, want) {
		t.Fatalf("re-add events: %v", events)
	}
}

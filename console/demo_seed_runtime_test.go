package console

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

func TestDemoSeedRunsSelectedContributionsWithEnteredScopeAndSize(t *testing.T) {
	for _, tc := range []struct {
		name, selection, size string
		rows                  int
		want                  []string
	}{
		{"default_all", "", "", 5, []string{"files.z", "files.a", "directory.demo"}},
		{"selected_directory", "directory", "small", 5, []string{"directory.demo"}},
		{"duplicate_selection", " files,files ", "medium", 25, []string{"files.z", "files.a"}},
		{"installed_without_demo", "core", "small", 5, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, registry, ops, _ := demoApplication(t)
			ordinary := &demoOrdinarySeeder{}
			database.Seeders.Add(registry.Registrar("core"), ordinary)
			var calls []string
			for _, item := range []struct{ owner, name string }{{"directory", "directory.demo"}, {"files", "files.z"}, {"files", "files.a"}} {
				database.DemoSeeders.Add(registry.Registrar(item.owner), database.DemoSeeder{Name: item.name, Seed: func(ctx context.Context, rows int) error {
					if ctx != ops.entered || rows != tc.rows || ops.releases != 0 {
						t.Fatalf("demo lost entered context, size or held scope: context=%v rows=%d releases=%d", ctx == ops.entered, rows, ops.releases)
					}
					s := scope.From(ctx)
					if s.Tenant != 1 || s.Actor.ID != 7 || s.Correlation != "demo-request" {
						t.Fatalf("demo scope changed: %+v", s)
					}
					calls = append(calls, item.name)
					return nil
				}})
			}
			if err := registry.Finalize(); err != nil {
				t.Fatal(err)
			}
			ctx := demoContext(t, tc.selection, tc.size)
			if err := (&DemoSeed{App: app}).Handle(ctx); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(calls, tc.want) || ordinary.runs != 0 {
				t.Fatalf("demo selection = %v, ordinary runs=%d; want %v", calls, ordinary.runs, tc.want)
			}
			if ops.tenantCalls != 1 || ops.enterCalls != 1 || ops.releases != 1 {
				t.Fatalf("tenant scope lifecycle = %+v", ops)
			}
			if len(ctx.successes) != len(tc.want) {
				t.Fatalf("success output = %v", ctx.successes)
			}
			if len(tc.want) == 0 && !reflect.DeepEqual(ctx.infos, []string{"No selected installed module ships scoped demo data."}) {
				t.Fatalf("empty selection output = %v", ctx.infos)
			}
		})
	}
}

func TestDemoSeedRejectsInvalidInputsBeforeTenantEffects(t *testing.T) {
	for _, tc := range []struct{ name, env, host, selection, size, code string }{
		{"production", " PrOdUcTiOn ", "demo.example.test", "", "small", "core.demo.production"},
		{"size", "local", "demo.example.test", "", "large", "core.demo.invalid_size"},
		{"missing_domain", "local", "", "", "small", "core.demo.invalid_domain"},
		{"domain_path", "local", "demo.example.test/path", "", "small", "core.demo.invalid_domain"},
		{"domain_port", "local", "demo.example.test:443", "", "small", "core.demo.invalid_domain"},
		{"uninstalled_module", "local", "demo.example.test", "files,missing", "small", "core.demo.unknown_module"},
		{"empty_module", "local", "demo.example.test", "files,,directory", "small", "core.demo.unknown_module"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, registry, ops, directory := demoApplication(t)
			app.MakeConfig().Add("app", map[string]any{"env": tc.env})
			calls := 0
			demoFinalize(t, registry, func(context.Context, int) error { calls++; return nil })
			ctx := demoContext(t, tc.selection, tc.size)
			ctx.options["organisation"] = tc.host
			err := (&DemoSeed{App: app}).Handle(ctx)
			typed, ok := err.(*errs.Error)
			wantKind := errs.Invalid
			if tc.name == "production" {
				wantKind = errs.Forbidden
			}
			if !ok || typed.Code != tc.code || typed.Kind != wantKind {
				t.Fatalf("input result = %v, want %s with kind %v", err, tc.code, wantKind)
			}
			if tc.code == "core.demo.unknown_module" {
				wantModule := ""
				if tc.name == "uninstalled_module" {
					wantModule = "missing"
				}
				if !reflect.DeepEqual(typed.Params, map[string]string{"module": wantModule}) {
					t.Fatalf("unknown module attribution = %v", typed.Params)
				}
			}
			if calls != 0 || ops.tenantCalls != 0 || ops.enterCalls != 0 || ops.releases != 0 || directory.calls != 0 || len(ctx.successes) != 0 {
				t.Fatalf("rejected input performed tenant work: seed=%d operations=%+v directory=%d", calls, ops, directory.calls)
			}
		})
	}
}

func TestDemoSeedRefusesUnavailableRegistryBeforeDependencies(t *testing.T) {
	for _, name := range []string{"nil_app", "wrong_binding", "typed_nil", "unfinished", "failed", "late_write"} {
		t.Run(name, func(t *testing.T) {
			app, registry, ops, directory := demoApplication(t)
			command := &DemoSeed{App: app}
			want := "core.modules.unavailable"
			switch name {
			case "nil_app":
				command.App = nil
			case "wrong_binding":
				app.Instance("core.modules", "invalid")
				app.Fresh("core.modules")
			case "typed_nil":
				app.Instance("core.modules", (*module.Registry)(nil))
				app.Fresh("core.modules")
			case "unfinished":
				want = "core.modules.not_finalized"
			case "failed":
				database.DemoSeeders.Add(registry.Registrar("files"), database.DemoSeeder{Name: "files.invalid"})
				if err := registry.Finalize(); err == nil {
					t.Fatal("fixture unexpectedly finalized")
				}
				want = "core.database.demo_seeder_required"
			case "late_write":
				if err := registry.Finalize(); err != nil {
					t.Fatal(err)
				}
				database.DemoSeeders.Add(registry.Registrar("files"), database.DemoSeeder{Name: "files.late", Seed: func(context.Context, int) error { return nil }})
				want = "core.extension.finalized"
			}
			configCalls := 0
			app.Bind(binding.Config, func(foundation.Application) (any, error) {
				configCalls++
				return nil, errors.New("config must not be resolved")
			})
			app.Fresh(binding.Config)
			if err := command.Handle(nil); !errs.Is(err, want) {
				t.Fatalf("registry failure = %v; want %s", err, want)
			}
			if configCalls != 0 || ops.tenantCalls != 0 || ops.enterCalls != 0 || directory.calls != 0 {
				t.Fatal("unavailable registry reached command dependencies")
			}
		})
	}
}

func TestDemoSeedKeepsFailureCausesAndReleasesEnteredScope(t *testing.T) {
	for _, stage := range []string{"tenants", "directory", "enter", "seeder", "seeder_panic", "seeder_cancelled"} {
		t.Run(stage, func(t *testing.T) {
			app, registry, ops, directory := demoApplication(t)
			cause := errors.New("demo fixture cause")
			if stage == "seeder_cancelled" {
				cause = context.Canceled
			}
			calls, later := 0, 0
			switch stage {
			case "tenants":
				ops.listErr = cause
			case "directory":
				directory.err = cause
			case "enter":
				ops.enterErr = cause
			}
			database.DemoSeeders.Add(registry.Registrar("files"), database.DemoSeeder{Name: "files.first", Seed: func(context.Context, int) error {
				calls++
				if stage == "seeder_panic" {
					panic(cause)
				}
				return cause
			}}, database.DemoSeeder{Name: "files.later", Seed: func(context.Context, int) error { later++; return nil }})
			if err := registry.Finalize(); err != nil {
				t.Fatal(err)
			}
			err := (&DemoSeed{App: app}).Handle(demoContext(t, "files", "small"))
			if !errors.Is(err, cause) {
				t.Fatalf("%s failure cause lost: %v", stage, err)
			}
			typed, ok := err.(*errs.Error)
			wantKind := errs.Internal
			if stage == "seeder_cancelled" {
				wantKind = errs.Timeout
			}
			if !ok || typed.Kind != wantKind || strings.Contains(err.Error(), cause.Error()) {
				t.Fatalf("%s failure is untyped, misclassified or leaks private text: %v", stage, err)
			}
			if strings.HasPrefix(stage, "seeder") {
				if calls != 1 || ops.releases != 1 || typed.Code != "core.demo.seed_failed" || !reflect.DeepEqual(typed.Params, map[string]string{"owner": "files", "name": "files.first"}) {
					t.Fatalf("seeder failure lost attribution or cleanup: calls=%d release=%d err=%v params=%v", calls, ops.releases, err, typed.Params)
				}
			} else if calls != 0 || ops.releases != 0 {
				t.Fatalf("failed entry ran or released a demo scope: calls=%d release=%d", calls, ops.releases)
			}
			if later != 0 {
				t.Fatal("demo execution continued after a failure")
			}
		})
	}
}

func TestDemoSeedUsesOnlyItsOwningApplication(t *testing.T) {
	appA, registryA, _, _ := demoApplication(t)
	appB, registryB, opsB, directoryB := demoApplication(t)
	opsB.ids = []uint{9}
	directoryB.rows = map[uint]contracts.TenantSummary{9: {ID: 9, Status: "active", Domains: []string{"demo.example.test"}}}
	var tenants []scope.TenantID
	demoFinalize(t, registryA, func(ctx context.Context, _ int) error { tenants = append(tenants, scope.From(ctx).Tenant); return nil })
	demoFinalize(t, registryB, func(ctx context.Context, _ int) error { tenants = append(tenants, scope.From(ctx).Tenant); return nil })
	if err := (&DemoSeed{App: appA}).Handle(demoContext(t, "files", "small")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tenants, []scope.TenantID{1}) || opsB.tenantCalls != 0 {
		t.Fatalf("first application used another registry or tenant service: %v", tenants)
	}
	if err := (&DemoSeed{App: appB}).Handle(demoContext(t, "files", "small")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(tenants, []scope.TenantID{1, 9}) {
		t.Fatalf("application-local demo results = %v", tenants)
	}
}

func TestDemoSeedDependencyFailuresAreTypedAndClosed(t *testing.T) {
	for _, tc := range []struct {
		name, key string
		value     any
		factory   bool
		panic     bool
	}{
		{"config_type", binding.Config, "invalid", false, false},
		{"operations_type", contracts.TenantOperationsBinding, "invalid", false, false},
		{"operations_nil", contracts.TenantOperationsBinding, (*demoOperations)(nil), false, false},
		{"directory_nil", contracts.TenantDirectoryBinding, (*demoCommandDirectory)(nil), false, false},
		{"factory_error", contracts.TenantOperationsBinding, nil, true, false},
		{"factory_panic", contracts.TenantOperationsBinding, nil, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, registry, ops, _ := demoApplication(t)
			calls := 0
			demoFinalize(t, registry, func(context.Context, int) error { calls++; return nil })
			cause := errors.New("private service detail")
			if tc.factory {
				app.Bind(tc.key, func(foundation.Application) (any, error) {
					if tc.panic {
						panic(cause)
					}
					return nil, cause
				})
			} else {
				app.Instance(tc.key, tc.value)
			}
			app.Fresh(tc.key)
			err := (&DemoSeed{App: app}).Handle(demoContext(t, "files", "small"))
			if !errs.Is(err, "core.service.unavailable") || errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("dependency failure was not classified: %v", err)
			}
			if tc.factory && !errors.Is(err, cause) {
				t.Fatalf("dependency cause lost: %v", err)
			}
			if strings.Contains(err.Error(), cause.Error()) {
				t.Fatal("private dependency text leaked")
			}
			if calls != 0 || ops.tenantCalls != 0 || ops.enterCalls != 0 || ops.releases != 0 {
				t.Fatal("unavailable dependency performed tenant work")
			}
		})
	}
}

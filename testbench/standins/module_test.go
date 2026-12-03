package standins

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/goravel/framework/support"
	coreconsole "github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/http/pipeline"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
)

type standinConfig struct {
	config.Config
	environment string
}

func (c standinConfig) GetString(key string, _ ...string) string {
	switch key {
	case "app.env":
		return c.environment
	case "database.default":
		return "sqlite"
	default:
		panic("unexpected configuration read: " + key)
	}
}
func (standinConfig) UnmarshalKey(key string, _ any) error {
	if key != "core.capabilities" {
		panic("unexpected configuration selection: " + key)
	}
	return nil
}

type standinORM struct{ orm.Orm }
type standinSchema struct {
	schema.Schema
	connections []string
}

func (s *standinSchema) Connection(name string) schema.Schema {
	s.connections = append(s.connections, name)
	return s
}

func markedStandinBench(t *testing.T, cfg Config) string {
	t.Helper()
	root := t.TempDir()
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{MarkerName: []byte(MarkerValue), ConfigName: encoded} {
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(EnableEnv, "1")
	previous := support.RelativePath
	support.RelativePath = root
	t.Cleanup(func() { support.RelativePath = previous })
	return root
}

func standinConfiguredApplication(t *testing.T, environment string) *standinApplication {
	app := newStandinApplication()
	app.cfg = standinConfig{Config: frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env")), environment: environment}
	app.schema = &standinSchema{}
	app.Instance(binding.Config, app.cfg)
	app.Instance(binding.Orm, standinORM{})
	app.Instance(binding.Schema, app.schema)
	return app
}

func standinCoreModule() module.Module {
	return module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.8.0","core":"^0.8.0","title":"Isolated Core","summary":"Explicit Core for standin lifecycle tests"}`))
}

func TestStandinModuleDeclaresAndRegistersExactlyItsConfiguredCapabilities(t *testing.T) {
	for _, tc := range []struct {
		name     string
		bindings []string
		stages   int
		commands int
	}{
		{name: "empty"},
		{name: "identity", bindings: []string{contracts.CurrentIdentityBinding}},
		{name: "operations only", bindings: []string{contracts.TenantOperationsBinding}, stages: 1},
		{name: "database only", bindings: []string{contracts.TenantDatabaseProviderBinding}, stages: 1, commands: 1},
		{name: "all supported ports", bindings: []string{
			contracts.CurrentIdentityBinding, contracts.PermissionCheckerBinding,
			contracts.LandlordAccountsBinding, contracts.TenantAccountsBinding,
			contracts.TenantPermissionsBinding, contracts.WorkspaceActorsBinding,
			contracts.WorkspaceTenantsBinding, contracts.TenantDatabaseProviderBinding,
			contracts.TenantOperationsBinding,
		}, stages: 1, commands: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			markedStandinBench(t, Config{Bindings: tc.bindings, Permissions: []string{"invoices.items.view"}, TenantRoutes: []string{"/invoices"}})
			descriptor := Module()
			metadata := descriptor.Manifest()
			if metadata.Schema != 2 || metadata.Key != Key || metadata.Package != ImportPath || metadata.Version != "0.6.0" || metadata.Core != "^0.8.0" {
				t.Fatalf("standin identity changed: %+v", metadata)
			}
			if err := manifest.Validate(metadata); err != nil {
				t.Fatal(err)
			}
			if len(metadata.Requires) != 0 || len(metadata.Provides) != len(tc.bindings) {
				t.Fatalf("invented capability declarations: %+v", metadata)
			}
			for i, capability := range metadata.Provides {
				if capability.Capability != tc.bindings[i] || capability.Version != (manifest.APIVersion{Major: 1}) {
					t.Fatalf("published interface declaration[%d] = %+v", i, capability)
				}
			}
			providers := descriptor.Providers()
			if len(providers) != 1 {
				t.Fatalf("providers = %d", len(providers))
			}
			provider := providers[0].(*Provider)
			app := standinConfiguredApplication(t, "testing")
			registry := module.NewRegistry(standinCoreModule(), descriptor)
			module.Bind(app, registry)
			if got := registry.Providers(app.cfg); len(got) != 1 || got[0] != provider {
				t.Fatalf("selected providers = %v, %v", got, registry.Err())
			}
			provider.Register(app)
			provider.Boot(app)
			if err := registry.Finalize(); err != nil {
				t.Fatal(err)
			}
			if len(app.factories) != len(tc.bindings) {
				t.Fatalf("registered %d services for %d capabilities", len(app.factories), len(tc.bindings))
			}
			for _, name := range tc.bindings {
				value, err := app.Make(name)
				if err != nil {
					t.Fatal(err)
				}
				switch name {
				case contracts.TenantDatabaseProviderBinding, contracts.TenantOperationsBinding, contracts.WorkspaceTenantsBinding:
					if tenant, ok := value.(Tenant); !ok || tenant.Connection != "sqlite" {
						t.Fatalf("tenant binding %s = %#v", name, value)
					}
				default:
					if value != provider.identity {
						t.Fatalf("identity binding %s = %T", name, value)
					}
				}
			}
			stages := pipeline.Middleware.All(registry)
			if len(stages) != tc.stages || len(stages) == 1 && (stages[0].When != pipeline.BeforeSession || stages[0].Handler.Signature() != "testbench.fixed_organisation") {
				t.Fatalf("fixed scope middleware = %+v", stages)
			}
			commands := coreconsole.Commands.All(registry)
			if len(commands) != tc.commands || len(commands) == 1 && commands[0].Signature() != "testbench:migrate" {
				t.Fatalf("owned-store commands = %+v", commands)
			}
		})
	}
}

func TestStandinProviderRechecksOwnershipAndEnvironmentBeforeRegistration(t *testing.T) {
	for _, guard := range []string{"marker removed", "process disabled", "production"} {
		t.Run(guard, func(t *testing.T) {
			root := markedStandinBench(t, Config{Bindings: []string{contracts.CurrentIdentityBinding}})
			provider := Module().Providers()[0]
			app := standinConfiguredApplication(t, "testing")
			switch guard {
			case "marker removed":
				if err := os.Remove(filepath.Join(root, MarkerName)); err != nil {
					t.Fatal(err)
				}
			case "process disabled":
				t.Setenv(EnableEnv, "")
			case "production":
				app.cfg = standinConfig{environment: "production"}
			}
			defer func() {
				if recover() == nil {
					t.Error("unsafe standin registration accepted")
				}
				if len(app.factories) != 0 {
					t.Error("guard ran after services were registered")
				}
			}()
			provider.Register(app)
		})
	}
}

func TestStandinMigrateUsesApplicationPointOrderAndFixedScope(t *testing.T) {
	markedStandinBench(t, Config{Bindings: []string{contracts.TenantDatabaseProviderBinding}})
	descriptor := Module()
	app := standinConfiguredApplication(t, "testing")
	registry := module.NewRegistry(standinCoreModule(), descriptor, standinPermissionModule("invoices"))
	module.Bind(app, registry)
	if got := registry.Providers(app.cfg); len(got) != 1 {
		t.Fatalf("selected providers = %v, %v", got, registry.Err())
	}
	descriptor.Providers()[0].Register(app)
	var called []string
	sentinel := errors.New("migration failed")
	for _, name := range []string{"first", "second", "third"} {
		database.ScopedMigrations.Add(module.For(app, "invoices"), database.ScopedMigration{Signature: name, Up: func(ctx context.Context, received schema.Schema) error {
			if kernelscope.From(ctx).Tenant != kernelscope.TenantID(OrganisationID) || received != app.schema {
				t.Fatal("migration escaped the fixed standin store scope")
			}
			called = append(called, name)
			if name == "second" {
				return sentinel
			}
			return nil
		}})
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	previous := frameworkfoundation.App
	frameworkfoundation.App = app
	t.Cleanup(func() { frameworkfoundation.App = previous })
	err := Migrate(t.Context())
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "testbench migration second") {
		t.Fatalf("migration failure lost its identity: %v", err)
	}
	if !reflect.DeepEqual(called, []string{"first", "second"}) {
		t.Fatalf("migration order/stop = %v", called)
	}
	if got := app.schema.(*standinSchema).connections; !reflect.DeepEqual(got, []string{"sqlite"}) {
		t.Fatalf("migration connection = %v", got)
	}
}

package standins

import (
	"context"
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
	"github.com/gorazana/core/contracts/security"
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

func markedStandinBench(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, MarkerName), []byte(MarkerValue), 0600); err != nil {
		t.Fatal(err)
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
	return module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Isolated Core","summary":"Explicit Core for standin lifecycle tests"}`))
}

func TestStandinModuleDeclaresAndRegistersExactlyItsConfiguredCapabilities(t *testing.T) {
	for _, tc := range []struct {
		name     string
		bindings []string
		stages   int
		commands int
	}{
		{name: "empty"},
		{name: "identity", bindings: []string{security.IdentityBinding}},
		{name: "operations only", bindings: []string{contracts.TenantOperationsBinding}, stages: 1},
		{name: "database only", bindings: []string{contracts.TenantDatabaseProviderBinding}, stages: 1, commands: 1},
		{name: "all supported ports", bindings: []string{
			security.IdentityBinding, security.PermissionsBinding,
			security.CatalogueBinding, security.AccountsBinding,
			contracts.WorkspaceActorsBinding,
			contracts.WorkspaceTenantsBinding, contracts.TenantDatabaseProviderBinding,
			contracts.TenantOperationsBinding,
		}, stages: 1, commands: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			markedStandinBench(t)
			descriptor := Module(Config{Capabilities: tc.bindings, Packages: []string{"invoices"}, TenantPackages: []string{"invoices"}})
			metadata := descriptor.Manifest()
			if metadata.Schema != 2 || metadata.Key != Key || metadata.Package != ImportPath || metadata.Version != "0.7.0" || metadata.Core != "^0.9.0" {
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
				case security.IdentityBinding, contracts.WorkspaceActorsBinding:
					if value != provider.bench {
						t.Fatalf("identity binding %s = %T", name, value)
					}
				case security.PermissionsBinding:
					if _, ok := value.(security.Permissions); !ok {
						t.Fatalf("permissions binding = %T", value)
					}
				case security.CatalogueBinding:
					if _, ok := value.(security.Catalogue); !ok {
						t.Fatalf("catalogue binding = %T", value)
					}
				case security.AccountsBinding:
					if _, ok := value.(security.Accounts); !ok {
						t.Fatalf("accounts binding = %T", value)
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
			root := markedStandinBench(t)
			descriptor := Module(Config{Capabilities: []string{security.IdentityBinding}})
			app := standinConfiguredApplication(t, "testing")
			switch guard {
			case "marker removed":
				if err := os.Remove(filepath.Join(root, MarkerName)); err != nil {
					t.Fatal(err)
				}
			case "process disabled":
				t.Setenv(EnableEnv, "")
			case "production":
				app = standinConfiguredApplication(t, "production")
			}
			registry := module.NewRegistry(standinCoreModule(), descriptor)
			module.Bind(app, registry)
			providers := registry.Providers(app.cfg)
			for _, provider := range providers {
				provider.Register(app)
			}
			if len(providers) != 0 || registry.Err() == nil || registry.Finalize() == nil {
				t.Fatal("unsafe standin configuration accepted")
			}
			if len(app.factories) != 0 {
				t.Fatal("guard ran after services were registered")
			}
		})
	}
}

func TestStandinMigrateUsesApplicationPointOrderAndFixedScope(t *testing.T) {
	markedStandinBench(t)
	descriptor := Module(Config{Capabilities: []string{contracts.TenantDatabaseProviderBinding}})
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

func TestStandinMigrateDoesNotRunWithoutItsDatabaseCapability(t *testing.T) {
	for _, installed := range []bool{false, true} {
		name := "no stand-in"
		if installed {
			name = "operations-only stand-in"
		}
		t.Run(name, func(t *testing.T) {
			markedStandinBench(t)
			modules := []module.Module{standinCoreModule(), standinPermissionModule("invoices")}
			if installed {
				modules = append(modules, Module(Config{Capabilities: []string{contracts.TenantOperationsBinding}}))
			}
			app := standinConfiguredApplication(t, "testing")
			registry := module.NewRegistry(modules...)
			module.Bind(app, registry)
			for _, provider := range registry.Providers(app.cfg) {
				provider.Register(app)
			}
			database.ScopedMigrations.Add(module.For(app, "invoices"), database.ScopedMigration{Signature: "foreign_store", Up: func(context.Context, schema.Schema) error {
				t.Fatal("stand-in migrated a database it does not own")
				return nil
			}})
			if err := registry.Finalize(); err != nil {
				t.Fatal(err)
			}
			previous := frameworkfoundation.App
			frameworkfoundation.App = app
			t.Cleanup(func() { frameworkfoundation.App = previous })
			if err := Migrate(t.Context()); err != nil {
				t.Fatal(err)
			}
			if len(app.schema.(*standinSchema).connections) != 0 {
				t.Fatal("stand-in accessed a foreign migration connection")
			}
		})
	}
}

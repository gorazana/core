package standins

import (
	"os"
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/contracts/database/orm"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/support"
	coreconsole "github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/http/pipeline"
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
	}{
		{name: "empty"},
		{name: "identity", bindings: []string{security.IdentityBinding}},
		{name: "workspace tenants only", bindings: []string{contracts.WorkspaceTenantsBinding}},
		{name: "all supported ports", bindings: []string{
			security.IdentityBinding, security.PermissionsBinding,
			security.CatalogueBinding, security.AccountsBinding,
			contracts.WorkspaceActorsBinding, contracts.WorkspaceTenantsBinding,
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			markedStandinBench(t)
			descriptor := Module(Config{Capabilities: tc.bindings, Packages: []string{"invoices"}})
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
				case contracts.WorkspaceTenantsBinding:
					if _, ok := value.(WorkspaceTenants); !ok {
						t.Fatalf("workspace tenants binding = %#v", value)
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
			// Tenant scope and scoped migrations are core's (core.tenant,
			// migrate:scoped): the stand-ins contribute neither.
			if stages := pipeline.Middleware.All(registry); len(stages) != 0 {
				t.Fatalf("stand-in middleware = %+v", stages)
			}
			if commands := coreconsole.Commands.All(registry); len(commands) != 0 {
				t.Fatalf("stand-in commands = %+v", commands)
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

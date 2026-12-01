package providers

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	frameworkfoundation "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/brand"
	"github.com/gorazana/core/console"
	"github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	coremigrations "github.com/gorazana/core/database/migrations"
	corefilesystem "github.com/gorazana/core/filesystem"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/readsource"
	"github.com/gorazana/core/resources/lang"
	"github.com/gorazana/core/routes"
	"github.com/gorazana/core/workspace"
)

const modulesBinding = "core.modules"

// CoreProvider owns infrastructure and the launcher registry; it deliberately
// does not depend on identity, avoiding a cycle with modules contributing apps.
type CoreProvider struct{}

func (*CoreProvider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings:     []string{modulesBinding, contracts.WorkspaceRegistryBinding, contracts.ReadSourceRegistryBinding},
		Dependencies: []string{binding.Orm, binding.Route, binding.Schema, binding.Seeder},
	}
}
func (*CoreProvider) Register(app foundation.Application) {
	registry := mustModuleRegistry(app)
	// Failed SQL statements are logged as request-scoped warnings without
	// stack traces (PERF-F2, core/database statementlog.go).
	coredatabase.SetFailureLog(corehttp.StatementFailureLog())
	registry.Migrations("core", module.InfrastructureMigrations, &coremigrations.CreateSessionsTable{}, &coremigrations.EnableSQLiteWAL{})
	registry.CoreLandlordTables(module.CoreLandlordTableNames()...)
	registry.Routes("core", routes.Web)
	registry.Catalogues("core", "core", lang.Files)
	registry.AuditTypes("core",
		contracts.AuditEventType{Type: "core.workspace.settings_saved", Version: 1},
		contracts.AuditEventType{Type: "core.authorization.lookup_failed", Version: 1},
	)
	registry.Commands("core", &console.MakeModule{}, &console.StarterInit{}, &console.RoutesGenerate{}, &console.ModuleDescribe{}, &console.Dev{}, &console.DemoSeed{})
	registry.Commands("core", console.ModuleCatalogueCommands()...)
	registry.Commands("core", &console.ModulePurge{})
	registry.Commands("core", console.ModuleOpsCommands()...)
	// Read through core/settings with configuration fallbacks; the Settings
	// module lets operators and tenants change them.
	config := app.MakeConfig()
	registry.Settings("core",
		brand.TokenDefinition(),
		contracts.SettingDefinition{Key: brand.Setting, Type: contracts.SettingEnum, Options: brand.Names(), Default: brand.Default(),
			Scopes: []string{contracts.SettingPlatform, contracts.SettingTenant}, Update: "settings.branding.update"},
		contracts.SettingDefinition{Key: corehttp.TenantLabelSetting, Type: contracts.SettingString, Min: 1, Max: 40,
			Default: config.GetString("app.tenant_label", "Organisation"), Scopes: []string{contracts.SettingPlatform}},
		contracts.SettingDefinition{Key: corehttp.TenantLabelPluralSetting, Type: contracts.SettingString, Min: 1, Max: 40,
			Default: config.GetString("app.tenant_label_plural", "Organisations"), Scopes: []string{contracts.SettingPlatform}},
	)

	app.Singleton(contracts.ReadSourceRegistryBinding, func(foundation.Application) (any, error) { return readsource.New(), nil })
	app.Singleton(contracts.WorkspaceRegistryBinding, func(foundation.Application) (any, error) {
		// Empty by default: modules register their apps, and products reserve
		// planned ones with Registry.Reserve.
		return workspace.NewRegistryWithValidation(registry.ValidateWorkspaceApp), nil
	})
}

func mustModuleRegistry(app foundation.Application) *module.Registry {
	if app == nil {
		panic(fmt.Errorf("resolve %s: application is nil", modulesBinding))
	}
	value, err := app.Make(modulesBinding)
	if err != nil {
		var missing *frameworkfoundation.BindingNotFoundError
		if !errors.As(err, &missing) || missing == nil || missing.Key != modulesBinding || hasRegistryBinding(app.Bindings()) {
			panic(fmt.Errorf("resolve %s: %w", modulesBinding, err))
		}
		registry := module.New("core")
		// Only the actual unconfigured default application may adopt legacy
		// contributions. A distinct application must never inherit its state.
		if reflect.TypeOf(app).Comparable() && app == frameworkfoundation.App {
			registry = module.Current()
		}
		app.Instance(modulesBinding, registry)
		app.Fresh(modulesBinding)
		return registry
	}
	registry, ok := value.(*module.Registry)
	if !ok || registry == nil {
		panic(fmt.Errorf("invalid %s binding: expected *module.Registry, got %T", modulesBinding, value))
	}
	return registry
}

func hasRegistryBinding(bindings []any) bool {
	for _, binding := range bindings {
		if key, ok := binding.(string); ok && key == modulesBinding {
			return true
		}
	}
	return false
}

// Boot refuses to start without a usable default disk, before any module
// provider resolves the Storage facade.
func (*CoreProvider) Boot(app foundation.Application) { corefilesystem.RequireDefault(app) }

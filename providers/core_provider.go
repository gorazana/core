package providers

import (
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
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
	"github.com/gorazana/core/subjects"
	"github.com/gorazana/core/workspace"
)

// CoreProvider owns infrastructure and the launcher registry; it deliberately
// does not depend on identity, avoiding a cycle with modules contributing apps.
type CoreProvider struct {
	// SourceDirectories authorizes installed linked-package resource roots.
	SourceDirectories map[string]string
}

func (*CoreProvider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings:     []string{"core.modules", "core.subjects", contracts.WorkspaceRegistryBinding, contracts.ReadSourceRegistryBinding},
		Dependencies: []string{binding.Orm, binding.Route, binding.Schema, binding.Seeder},
	}
}
func (*CoreProvider) Register(app foundation.Application) {
	app.Bind("core.subjects", func(foundation.Application) (any, error) {
		registry, err := module.Of(app)
		if err != nil {
			return nil, err
		}
		return subjects.New(registry), nil
	})
	app.Fresh("core.subjects")
	// Failed SQL statements are logged as request-scoped warnings without
	// stack traces (PERF-F2, core/database statementlog.go).
	coredatabase.SetFailureLog(corehttp.StatementFailureLog())
	module.Migrations("core", module.InfrastructureMigrations, &coremigrations.CreateSessionsTable{}, &coremigrations.EnableSQLiteWAL{})
	module.Current().CoreLandlordTables(module.CoreLandlordTableNames()...)
	module.Routes("core", routes.Web)
	module.Catalogues("core", "core", lang.Files)
	module.AuditTypes("core",
		contracts.AuditEventType{Type: "core.workspace.settings_saved", Version: 1},
		contracts.AuditEventType{Type: "core.authorization.lookup_failed", Version: 1},
	)
	module.Commands("core", &console.MakeModule{}, &console.StarterInit{}, &console.RoutesGenerate{}, &console.ModuleDescribe{}, &console.Dev{}, &console.DemoSeed{})
	module.Commands("core", console.ModuleCatalogueCommands()...)
	module.Commands("core", &console.ModulePurge{})
	module.Commands("core", console.ModuleOpsCommands()...)
	// Read through core/settings with configuration fallbacks; the Settings
	// module lets operators and tenants change them.
	config := app.MakeConfig()
	module.Settings("core",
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
		return workspace.NewRegistryWithValidation(module.Current().ValidateWorkspaceApp), nil
	})
}

// Boot refuses to start without a usable default disk, before any module
// provider resolves the Storage facade.
func (*CoreProvider) Boot(app foundation.Application) { corefilesystem.RequireDefault(app) }

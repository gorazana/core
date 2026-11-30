// Package providers holds the workspace service provider, its routes and its
// Help articles.
package providers

import (
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/module"
	workspacemigrations "github.com/gorazana/core/workspace/database/migrations"
	"github.com/gorazana/core/workspace/database/repositories"
	"github.com/gorazana/core/workspace/usecases"
)

// WorkspaceProvider binds workspace preference storage and the workspace use
// case, and registers the workspace routes, migrations and Help articles. The
// launcher registry stays in CoreProvider; modules add their apps and insight
// sources to it from their own providers' Boot methods.
type WorkspaceProvider struct{}

func (*WorkspaceProvider) Relationship() binding.Relationship {
	return binding.Relationship{
		Bindings:     []string{contracts.WorkspaceServiceBinding, contracts.WorkspacePreferencesBinding},
		Dependencies: []string{binding.Orm, contracts.WorkspaceRegistryBinding},
	}
}

func (*WorkspaceProvider) Register(app foundation.Application) {
	registerHelp()
	module.Routes("core", Routes)
	module.UIRoutes("core", module.UIRoute{Key: "search.page", Name: "core.workspace.search.index", Optional: true})
	module.Migrations("core", module.WorkspaceMigrations, &workspacemigrations.CreateWorkspacePreferencesTables{}, &workspacemigrations.CreateWorkspaceSettingsTable{}, &workspacemigrations.DetachWorkspaceAccounts{})
	module.TenantMigrations("core", module.WorkspaceMigrations, module.CoreTenantMigrations()...)
	// module:purge removes pins and visits of a purged module's launcher apps.
	module.PurgeHandlers("core", contracts.ModulePurger{Key: "core.workspace_apps", Label: "launcher pins and visits",
		Landlord: repositories.PurgePlatformApps, Tenant: repositories.PurgeMemberApps})

	app.Singleton(contracts.WorkspacePreferencesBinding, func(foundation.Application) (any, error) { return repositories.NewWorkspacePreferences(), nil })
	app.Singleton(contracts.WorkspaceServiceBinding, func(app foundation.Application) (any, error) {
		registry, err := app.Make(contracts.WorkspaceRegistryBinding)
		if err != nil {
			return nil, err
		}
		preferences, err := app.Make(contracts.WorkspacePreferencesBinding)
		if err != nil {
			return nil, err
		}
		return usecases.NewWorkspace(registry.(contracts.WorkspaceRegistry), preferences.(contracts.WorkspacePreferences), nil), nil
	})
}

func (*WorkspaceProvider) Boot(foundation.Application) {}

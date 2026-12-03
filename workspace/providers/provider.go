// Package providers holds the workspace service provider, its routes and its
// Help articles.
package providers

import (
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
	workspacemigrations "github.com/gorazana/core/workspace/database/migrations"
	scopedmigrations "github.com/gorazana/core/workspace/database/migrations/tenant"
	"github.com/gorazana/core/workspace/database/repositories"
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
	// D2 retains the existing Help authorization/completion declaration until
	// its final representation is approved.
	registerHelp()
	registrar := module.For(app, "core")
	pipeline.Routes.Add(registrar, func(router route.Router) { mustWorkspaceRoutes(app, router) })
	coredatabase.Migrations.Add(registrar, &workspacemigrations.CreateWorkspacePreferencesTables{}, &workspacemigrations.CreateWorkspaceSettingsTable{}, &workspacemigrations.DetachWorkspaceAccounts{})
	coredatabase.ScopedMigrations.Add(registrar, scopedmigrations.CreateTenantWorkspacePreferences(), scopedmigrations.CreateTenantWorkspaceSettings(), scopedmigrations.DetachTenantWorkspaceAccounts())

	app.Singleton(contracts.WorkspacePreferencesBinding, func(foundation.Application) (any, error) { return repositories.NewWorkspacePreferences(), nil })
	app.Singleton(contracts.WorkspaceServiceBinding, func(app foundation.Application) (any, error) {
		return makeWorkspace(app)
	})
}

func (*WorkspaceProvider) Boot(foundation.Application) {}

// mustWorkspaceRoutes is reachable only through the core.routes boot callback.
// The registry captures its failure and rejects Finalize before serving.
func mustWorkspaceRoutes(app foundation.Application, router route.Router) {
	if err := Routes(app, router); err != nil {
		panic(err)
	}
}

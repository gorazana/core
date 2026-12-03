package providers

import (
	"errors"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	framework "github.com/goravel/framework/foundation"

	"github.com/gorazana/core/contracts"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/workspace/http/controllers"
	"github.com/gorazana/core/workspace/usecases"
)

// Routes registers the signed-in shell: home launcher, app directory,
// search, help, reserved workspaces and per-user pin/tenant preferences.
func Routes(app foundation.Application, router route.Router) (err error) {
	defer func() {
		if failure := recover(); failure != nil {
			cause, _ := failure.(error)
			err = workspaceUnavailable(cause)
		}
	}()
	registry, err := module.Of(app)
	if err != nil {
		return err
	}
	if err := registry.Err(); err != nil {
		return err
	}
	if nilWorkspaceValue(router) {
		return workspaceUnavailable(nil)
	}
	service, err := workspaceDependency[*usecases.Workspace](app, contracts.WorkspaceServiceBinding)
	if err != nil {
		return err
	}
	// Absence of Search keeps the core fallback. A registered Search service
	// whose resolution fails must fail boot instead of silently taking its URL.
	searchInstalled := false
	search, err := app.Make(contracts.SearchBinding)
	if err != nil {
		var missing *framework.BindingNotFoundError
		if !errors.As(err, &missing) || missing.Key != contracts.SearchBinding {
			return workspaceUnavailable(err)
		}
	} else {
		value, ok := search.(contracts.Searcher)
		if !ok || nilWorkspaceValue(value) {
			return workspaceUnavailable(nil)
		}
		searchInstalled = true
	}
	if !searchInstalled {
		ui.RouteKeys.Add(module.For(app, "core"), ui.RouteKey{Key: "search.page", Route: "core.workspace.search.index"})
		if err := registry.Err(); err != nil {
			return err
		}
	}
	registrar := module.For(app, "core")
	ui.RouteKeys.Add(registrar, ui.RouteKey{Key: "core.help.article", Route: "core.workspace.help.article"})
	// Help remains session-only for bearer admission; each article additionally
	// rechecks the target item's current RouteRule through the owning app.
	pipeline.RouteRules.Add(registrar, pipeline.RouteRule{Method: "GET", Path: "/api/help/articles/{key}"})
	if err := registry.Err(); err != nil {
		return err
	}
	controller := controllers.NewWorkspaceController(app, service)
	router.Middleware(corehttp.SecurityHeaders()).Group(func(router route.Router) {
		router.Get("/dashboard", controller.Home).Name("core.workspace.home")
		router.Get("/apps", controller.Apps).Name("core.workspace.apps.index")
		// A Search module, when installed, owns /search (records and apps).
		if !searchInstalled {
			router.Get("/search", controller.Search).Name("core.workspace.search.index")
		}
		router.Get("/help", controller.Help).Name("core.workspace.help.index")
		router.Get("/api/help/articles/{key}", controller.HelpArticle).Name("core.workspace.help.article")
		router.Get("/workspaces/{key}", controller.App).Name("core.workspace.app.show")
		router.Post("/workspace/pins", controller.Pin).Name("core.workspace.pins.store")
		router.Post("/workspace/tenant", controller.Tenant).Name("core.workspace.tenant.store")
		router.Post("/workspace/sidebar", controller.Sidebar).Name("core.workspace.sidebar.store")
		router.Get("/workspace/settings", controller.Settings).Name("core.workspace.settings.show")
		router.Post("/workspace/settings", controller.SaveSettings).Name("core.workspace.settings.update")
		router.Post("/workspace/arrange", controller.Arrange).Name("core.workspace.arrange.store")
		router.Post("/workspace/theme", controller.Theme).Name("core.workspace.theme.store")
		router.Post("/workspace/table-page-size", controller.TablePageSize).Name("core.workspace.table_page_size.store")
		router.Post("/workspace/table-columns", controller.TableColumns).Name("core.workspace.table_columns.store")
	})
	return nil
}

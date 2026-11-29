package providers

import (
	"github.com/goravel/framework/contracts/route"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/workspace/http/controllers"
)

// Routes registers the signed-in shell: home launcher, app directory,
// search, help, reserved workspaces and per-user pin/tenant preferences.
func Routes() {
	service, err := corehttp.WorkspaceService()
	if err != nil {
		panic(err)
	}
	controller := controllers.NewWorkspaceController(service)
	facades.Route().Middleware(corehttp.SecurityHeaders()).Group(func(router route.Router) {
		router.Get("/dashboard", controller.Home).Name("core.workspace.home")
		router.Get("/apps", controller.Apps).Name("core.workspace.apps.index")
		// A Search module, when installed, owns /search (records and apps).
		if _, err := facades.Resolve[contracts.Searcher](contracts.SearchBinding); err != nil {
			router.Get("/search", controller.Search).Name("core.workspace.search.index")
		}
		router.Get("/help", controller.Help).Name("core.workspace.help.index")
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
}

package providers

import (
	"embed"
	"io/fs"

	"github.com/goravel/framework/contracts/foundation"

	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

//go:embed help_articles/*/*.md
var helpArticles embed.FS

func registerHelp(app foundation.Application) {
	body, _ := fs.Sub(helpArticles, "help_articles/pins")
	registrar := module.For(app, "core")
	ui.Help.Add(registrar, ui.HelpItem{Key: "core.pins", Title: "core.help_pins_title", Body: body, Route: "core.pins"})
	ui.RouteKeys.Add(registrar, ui.RouteKey{Key: "core.pins", Route: "core.workspace.apps.index"})
	pipeline.RouteRules.Add(registrar, pipeline.RouteRule{Method: "GET", Path: "/apps", AnyActor: true})
}

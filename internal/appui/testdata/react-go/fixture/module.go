package describedmodule

import (
	"embed"
	"io/fs"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/ui"
)

const (
	Key            = "described_fixture"
	ViewPermission = Key + ".records.view"
	version        = "0.1.0"
)

//go:embed resources/lang/en.json
var resources embed.FS

//go:embed module.json
var manifestJSON []byte

// Module explicitly registers the fixture in the application's normal module list.
func Module() module.Module {
	return module.New(manifestJSON, provider{})
}

type provider struct{}

func (provider) Register(app foundation.Application) {
	registrar := module.For(app, Key)
	pipeline.Routes.Add(registrar, func(router route.Router) {
		router.Get(ListPath, list(app)).Name(string(listRouteName))
	})
	ui.RouteKeys.Add(registrar, ui.RouteKey{Key: string(listRouteName), Route: string(listRouteName)})
	ui.Pages.Add(registrar, descriptions())
	security.Declarations.Add(registrar, permissions()...)
	// embed.FS has no Sub method, and this fixed path is valid: fs.Sub cannot fail.
	languages, _ := fs.Sub(resources, "resources/lang")
	i18n.Catalogues.Add(registrar, i18n.Catalogue{Namespace: Key, Files: languages})
}

// Boot registers nothing: core defines the Gate ability of every declared
// permission, answered by the host's security.permissions.
func (provider) Boot(foundation.Application) {}

func permissions() []security.Permission {
	return []security.Permission{{Name: ViewPermission, Label: Key + ".permissions.records_view", Available: security.InstallationOnly}}
}

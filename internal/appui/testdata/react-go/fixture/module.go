package describedmodule

import (
	"context"
	"embed"
	"io/fs"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/facades"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/module"
)

const (
	Key            = "described_fixture"
	ViewPermission = Key + ".records.view"
	version        = "0.1.0"
	summary        = "Synthetic records list for testing a described React application."
)

//go:embed resources/lang/en.json
var resources embed.FS

type descriptor struct{ module.Definition }

var _ module.UIDescriptionProvider = descriptor{}

// Module explicitly registers the fixture in the application's normal module list.
func Module() module.Module {
	return descriptor{module.Definition{
		Key: Key,
		Catalogue: module.CatalogueMetadata{
			Area: "test", Version: version, Core: "^0.7.0", Starter: ">=0.3.0", DefaultGroup: "proofs",
			Summary: summary, Vocabulary: "neutral", UI: map[string][]string{"react": {}},
		},
		Services: []foundation.ServiceProvider{provider{}},
	}}
}

type provider struct{}

func (provider) Register(app foundation.Application) {
	module.Routes(Key, func() {
		app.MakeRoute().Get(ListPath, list).Name(string(listRouteName))
	})
	module.UIRoutes(Key, module.UIRoute{Key: string(listRouteName)})
	languages, err := fs.Sub(resources, "resources/lang")
	if err != nil {
		panic(err)
	}
	module.Catalogues(Key, Key, languages)
}

func (provider) Boot(app foundation.Application) {
	authz.RegisterPermissions(app.MakeGate(), []contracts.PermissionDefinition{
		{Name: ViewPermission, Module: Key, Description: "Read the synthetic fixture records."},
	}, corehttp.UserID, permissionChecker{}, app.MakeLog())
}

// The existing host identity and grants decide access to the fixture.
type permissionChecker struct{}

func (permissionChecker) Allows(ctx context.Context, userID uint, permission string) (bool, error) {
	host, err := facades.Resolve[contracts.PermissionChecker](contracts.PermissionCheckerBinding)
	if err != nil {
		return false, err
	}
	return host.Allows(ctx, userID, permission)
}

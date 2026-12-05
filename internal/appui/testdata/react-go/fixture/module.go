package describedmodule

import (
	"context"
	"embed"
	"io/fs"
	"reflect"

	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/authz"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/i18n"
	"github.com/gorazana/core/kernel/errs"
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

func (provider) Boot(app foundation.Application) {
	MustRegisterPermissions(app)
}

func permissions() []security.Permission {
	return []security.Permission{{Name: ViewPermission, Label: Key + ".permissions.records_view", Available: security.InstallationOnly}}
}

// MustRegisterPermissions refuses to boot the fixture without its real Gate ability.
func MustRegisterPermissions(app foundation.Application) {
	if err := authz.RegisterPermissions(app, app.MakeGate(), Key, permissions(), corehttp.UserID, permissionChecker{app: app}, app.MakeLog()); err != nil {
		panic(err)
	}
}

// The existing host identity and grants decide access to the fixture.
type permissionChecker struct{ app foundation.Application }

func (checker permissionChecker) Allows(ctx context.Context, userID uint, permission string) (bool, error) {
	value, err := checker.app.Make(contracts.PermissionCheckerBinding)
	if err != nil {
		return false, errs.Wrap(err, errs.Unavailable, Key+".permissions.unavailable")
	}
	host, ok := value.(contracts.PermissionChecker)
	if ok {
		resolved := reflect.ValueOf(host)
		switch resolved.Kind() {
		case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
			ok = !resolved.IsNil()
		}
	}
	if !ok {
		return false, errs.New(errs.Unavailable, Key+".permissions.unavailable", "core.errors.unavailable")
	}
	return host.Allows(ctx, userID, permission)
}

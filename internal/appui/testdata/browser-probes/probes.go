// Package browserprobes supplies explicit, synthetic modules to generated-app
// acceptance tests. Constructors are passive; the real bootstrap runs providers.
package browserprobes

import (
	"context"
	"errors"
	"fmt"
	nethttp "net/http"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/goravel/framework/contracts/schedule"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/database"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/module"
)

func descriptor(key, provides string, provider foundation.ServiceProvider) module.Module {
	return module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"title":"Browser probe","summary":"Generated application regression fixture","version":"1.0.0","core":"^0.8"%s}`, key, "example.test/uiapp/modules/"+key, provides)), provider)
}

func Scheduler() module.Module { return descriptor("runner_fixture", "", scheduledProvider{}) }

type scheduledProvider struct{}

func (scheduledProvider) Register(foundation.Application) {}
func (scheduledProvider) Boot(app foundation.Application) {
	app.MakeSchedule().Register([]schedule.Event{app.MakeSchedule().Call(func() {}).EveryMinute().Name("fixture.tick")})
}

func Documentation() module.Module { return descriptor("documentation", "", documentationProvider{}) }

type documentationProvider struct{}

func (documentationProvider) Register(app foundation.Application) {
	registrar := module.For(app, "documentation")
	pipeline.Routes.Add(registrar, func(router route.Router) {
		router.Get("/documentation/probe", func(ctx http.Context) http.Response {
			return ctx.Response().String(nethttp.StatusOK, "synthetic documentation route")
		}).Name("documentation.probe")
	})
	database.ScopedMigrations.Add(registrar, database.ScopedMigration{
		Signature: "documentation_probe", Up: func(context.Context, schema.Schema) error { return nil },
	})
}
func (documentationProvider) Boot(foundation.Application) {}

func PermissionKeeper() module.Module {
	return descriptor("access", fmt.Sprintf(`,"provides":[{"capability":%q,"version":"1.0"}]`, contracts.TenantPermissionsBinding), permissionProvider{})
}

type permissionProvider struct{}

func (permissionProvider) Relationship() binding.Relationship {
	return binding.Relationship{Bindings: []string{contracts.TenantPermissionsBinding}}
}
func (permissionProvider) Register(app foundation.Application) {
	app.Instance(contracts.TenantPermissionsBinding, permissionInstaller{})
}
func (permissionProvider) Boot(foundation.Application) {}

// The removal test resolves the surviving port without changing any grant.
// Failing every method prevents an accidental permission setup in this fixture.
type permissionInstaller struct{}

func (permissionInstaller) Install(context.Context, []security.Permission, bool) (int, error) {
	return 0, errors.New("permission fixture must not execute")
}
func (permissionInstaller) InstallRegistered(context.Context, bool) (int, error) {
	return 0, errors.New("permission fixture must not execute")
}
func (permissionInstaller) Prunable(context.Context, string) (contracts.PermissionPrune, error) {
	return contracts.PermissionPrune{}, errors.New("permission fixture must not execute")
}
func (permissionInstaller) Prune(context.Context, string) (contracts.PermissionPrune, error) {
	return contracts.PermissionPrune{}, errors.New("permission fixture must not execute")
}

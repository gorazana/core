package pipeline

import (
	"fmt"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"

	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

func TestHTTPReadersRejectLateRegistryWrites(t *testing.T) {
	for _, change := range []string{"rule contribution", "captured route callback"} {
		t.Run(change, func(t *testing.T) {
			first, r, register := runtimeRuleApp(t)
			second, _, _ := runtimeRuleApp(t)
			assertRuntimeRuleAvailable(t, first)
			assertRuntimeRuleAvailable(t, second)
			if change == "rule contribution" {
				RouteRules.Add(module.For(first, "alpha"), RouteRule{Method: "POST", Path: "/api/alpha/extra", AnyActor: true})
			} else {
				register(first.MakeRoute())
			}
			if !errs.Is(r.Err(), "core.extension.finalized") {
				t.Fatalf("fixture did not reject the late write: %v", r.Err())
			}
			for _, method := range []string{"GET", "HEAD"} {
				public, permission, anyActor, found, err := rulesFor(first)(method, "/api/alpha/:id")
				if public || permission != "" || anyActor || found || errs.KindOf(err) != errs.Unavailable {
					t.Errorf("unhealthy HTTP rule remained usable: %v %q %v %v %v", public, permission, anyActor, found, err)
				}
			}
			if routes, err := corehttp.ClientRoutes(first); routes != nil || errs.KindOf(err) != errs.Unavailable {
				t.Errorf("unhealthy registry published client routes: %#v, %v", routes, err)
			}
			assertRuntimeRuleAvailable(t, second)
		})
	}
}

func runtimeRuleApp(t *testing.T) (foundation.Application, *module.Registry, func(route.Router)) {
	t.Helper()
	app := fakes.App(t)
	core := module.New([]byte(fmt.Sprintf(`{"schema":2,"key":"core","package":%q,"version":%q,"core":%q,"title":"Core","summary":"Runtime fixture"}`, manifest.CorePackage, module.CoreVersion, "^"+module.CoreVersion)))
	owner := module.New([]byte(fmt.Sprintf(`{"schema":2,"key":"alpha","package":"example.test/alpha","version":"1.0.0","core":%q,"title":"Alpha","summary":"Runtime fixture"}`, "^"+module.CoreVersion)))
	r := module.NewRegistry(core, owner)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	router := &ruleRouter{}
	app.Instance(binding.Route, router)
	reg := module.For(app, "alpha")
	Routes.Add(reg, func(route.Router) {
		router.routes = append(router.routes, contracthttp.Info{Method: "GET|HEAD", Path: "/api/alpha/:id", Name: "alpha.records.show"})
	})
	RouteRules.Add(reg, RouteRule{Method: "GET", Path: "/api/alpha/{id}", Permission: "alpha.records.view"})
	ui.RouteKeys.Add(reg, ui.RouteKey{Key: "alpha.record", Route: "alpha.records.show"})
	callbacks := Routes.ByOwner(r, "alpha")
	if len(callbacks) != 1 {
		t.Fatalf("route callback count = %d", len(callbacks))
	}
	callbacks[0](router)
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	return app, r, callbacks[0]
}

func assertRuntimeRuleAvailable(t *testing.T, app foundation.Application) {
	t.Helper()
	for _, method := range []string{"GET", "HEAD"} {
		public, permission, anyActor, found, err := rulesFor(app)(method, "/api/alpha/:id")
		if err != nil || !found || public || anyActor || permission != "alpha.records.view" {
			t.Fatalf("healthy HTTP rule = %v %q %v %v %v", public, permission, anyActor, found, err)
		}
	}
	routes, err := corehttp.ClientRoutes(app)
	if err != nil || len(routes) != 1 || routes["alpha.record"].Name != "alpha.records.show" {
		t.Fatalf("healthy client routes = %#v, %v", routes, err)
	}
}

package http_test

import (
	"fmt"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

type metadataRouter struct {
	route.Route
	routes []contracthttp.Info
}

func (router *metadataRouter) GetRoutes() []contracthttp.Info { return router.routes }

func metadataApplication(t *testing.T) (foundation.Application, *module.Registry, *metadataRouter) {
	t.Helper()
	app := fakes.App(t)
	modules := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, owner := range []string{"access", "other"} {
		modules = append(modules, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.9.0","title":%q,"summary":%q}`, owner, "example.test/"+owner, owner+".title", owner+".summary"))))
	}
	r := module.NewRegistry(modules...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &metadataRouter{}
	app.Instance(binding.Route, router)
	return app, r, router
}

func metadataRoute(app foundation.Application, router *metadataRouter, owner, name, pattern string) {
	pipeline.Routes.Add(module.For(app, owner), func(route.Router) {
		router.routes = append(router.routes, contracthttp.Info{Name: name, Method: "GET|HEAD", Path: pattern})
	})
}
func finalizeMetadata(t *testing.T, r *module.Registry, router *metadataRouter) {
	t.Helper()
	for _, register := range pipeline.Routes.All(r) {
		register(router)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
}

func TestClientRoutesValidateExplicitKeysAndActualOwnership(t *testing.T) {
	for _, test := range []struct {
		name, key, route, owner string
		valid                   bool
	}{
		{"semantic key", "search.page", "access.members.show", "access", true},
		{"unqualified key", "search", "access.members.show", "access", false},
		{"invalid key", "Search.page", "access.members.show", "access", false},
		{"missing route", "search.page", "access.missing", "access", false},
		{"foreign route", "search.page", "access.members.show", "other", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			app, r, router := metadataApplication(t)
			metadataRoute(app, router, "access", "access.members.show", "/people/:member")
			ui.RouteKeys.Add(module.For(app, test.owner), ui.RouteKey{Key: test.key, Route: test.route})
			finalizeMetadata(t, r, router)
			got, err := corehttp.ClientRoutes(app)
			if !test.valid {
				if errs.KindOf(err) != errs.Invalid || got != nil {
					t.Fatalf("invalid UI exposure = %#v, %v", got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			named := got["search.page"]
			if len(got) != 1 || named.Owner != "access" || named.Method != "GET" || named.Path != "/people/{member}" || len(named.Params) != 1 || named.Params[0] != "member" {
				t.Fatalf("route projection = %#v", got)
			}
			named.Params[0] = "mutated"
			delete(got, "search.page")
			again, err := corehttp.ClientRoutes(app)
			if err != nil || again["search.page"].Params[0] != "member" {
				t.Fatalf("caller changed published route metadata: %#v, %v", again, err)
			}
		})
	}
}

func TestClientRoutesStayApplicationLocalAndRequireFinalization(t *testing.T) {
	first, r, router := metadataApplication(t)
	metadataRoute(first, router, "access", "access.members.index", "/people")
	ui.RouteKeys.Add(module.For(first, "access"), ui.RouteKey{Key: "search.page", Route: "access.members.index"})
	if _, err := corehttp.ClientRoutes(first); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unfinalized routes = %v", err)
	}
	finalizeMetadata(t, r, router)
	second, other, empty := metadataApplication(t)
	finalizeMetadata(t, other, empty)
	if routes, err := corehttp.ClientRoutes(second); err != nil || len(routes) != 0 {
		t.Fatalf("route exposure leaked across applications: %#v, %v", routes, err)
	}
	for _, app := range []foundation.Application{nil, first} {
		if app != nil {
			app.Instance("core.modules", "wrong")
			app.Fresh("core.modules")
		}
		if routes, err := corehttp.ClientRoutes(app); errs.KindOf(err) != errs.Unavailable || routes != nil {
			t.Fatalf("invalid registry routes = %#v, %v", routes, err)
		}
	}
}

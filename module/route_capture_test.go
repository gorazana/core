package module

import (
	"net/url"
	"slices"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
)

type finalRouteTable struct {
	route.Route
	infos []contractshttp.Info
}

func (r *finalRouteTable) GetRoutes() []contractshttp.Info { return slices.Clone(r.infos) }

type finalRule struct{ Method, Path string }

func finalRoutePoints() (*extension.Point[func(route.Router)], *extension.Point[finalRule]) {
	routes := extension.Define[func(route.Router)]("core.routes", extension.Options[func(route.Router)]{Keys: extension.Unkeyed})
	rules := extension.Define("core.route_rules", extension.Options[finalRule]{Keys: extension.SharedKeys, Key: func(rule finalRule) string { return rule.Method + " " + rule.Path }})
	return routes, rules
}

func TestRegistryFinalRoutesCaptureActualOwnerAndNamedParameters(t *testing.T) {
	r := finalRegistry(finalModule("alpha"))
	table := &finalRouteTable{}
	app := newFinalApp()
	app.router = table
	Bind(app, r)
	routes, rules := finalRoutePoints()
	calls := 0
	routes.Add(For(app, "alpha"), func(route.Router) {
		calls++
		table.infos = append(table.infos,
			contractshttp.Info{Method: "GET|HEAD", Path: "/api/items/{id}", Name: "alpha.items.show"},
			contractshttp.Info{Method: "POST", Path: "/outside-module-prefix", Name: ""},
		)
	})
	rules.Add(r.Registrar("alpha"), finalRule{Method: "GET", Path: "/api/items/{id}"})
	callbacks := routes.All(r)
	for _, callback := range callbacks {
		callback(table)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ method, path string }{{"HEAD", "/api/items/:id"}, {"GET", "/api/items/{id}"}, {"POST", "/outside-module-prefix"}} {
		if owner, err := r.RouteOwner(check.method, check.path); err != nil || owner != "alpha" {
			t.Fatalf("route owner %s %s = %q, %v", check.method, check.path, owner, err)
		}
	}
	if _, err := r.RouteOwner("DELETE", "/api/items/{id}"); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unknown ownership did not fail closed: %v", err)
	}
	named, err := r.NamedRoute("alpha.items.show")
	if err != nil || !slices.Equal(named.Params, []string{"id"}) {
		t.Fatalf("named route projection = %#v, %v", named, err)
	}
	if got, err := named.Build(Params{"id": "a b/c"}, url.Values{"tab": {"a&b"}}); err != nil || got != "/api/items/a%20b%2Fc?tab=a%26b" {
		t.Fatalf("URL = %q, %v", got, err)
	}
	named.Params[0] = "changed"
	second, _ := r.NamedRoute("alpha.items.show")
	if second.Params[0] != "id" {
		t.Fatal("named route lookup exposed parameters")
	}
	if _, err := second.Build(nil, nil); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("missing parameter = %v", err)
	}
	if _, err := second.Build(Params{"id": "1", "other": "2"}, nil); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("unknown parameter = %v", err)
	}
	if _, err := r.NamedRoute("alpha.unknown"); errs.KindOf(err) != errs.NotFound {
		t.Fatalf("unknown name = %v", err)
	}
	callbacks[0](table)
	if calls != 1 || !errs.Is(r.Err(), "core.extension.finalized") {
		t.Fatalf("runtime callback mutated router: calls=%d, %v", calls, r.Err())
	}
}

func TestRegistryFinalRoutesCollectOwnershipAndCoverageFailures(t *testing.T) {
	r := finalRegistry(finalModule("alpha"), finalModule("beta"))
	table := &finalRouteTable{}
	app := newFinalApp()
	app.router = table
	Bind(app, r)
	routes, rules := finalRoutePoints()
	routes.Add(r.Registrar("alpha"), func(route.Router) {
		table.infos = append(table.infos, contractshttp.Info{Method: "GET", Path: "/api/first", Name: "beta.foreign"})
	})
	routes.Add(r.Registrar("beta"), func(route.Router) {
		table.infos = append(table.infos, contractshttp.Info{Method: "POST", Path: "/api/second"})
	})
	rules.Add(r.Registrar("beta"), finalRule{Method: "GET", Path: "/api/first"})
	rules.Add(r.Registrar("alpha"), finalRule{Method: "GET", Path: "/api/absent"})
	for _, callback := range routes.All(r) {
		callback(table)
	}
	err := r.Finalize()
	for _, code := range []string{"core.routes.foreign_name", "core.routes.foreign_rule", "core.routes.unregistered_rule", "core.routes.missing_rule"} {
		if !errs.Is(err, code) {
			t.Errorf("missing independent route error %s: %v", code, err)
		}
	}
	if _, err := r.NamedRoutes(); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("invalid finalized metadata remained available: %v", err)
	}
}

func TestRegistryFinalRoutesRequireExecutionAndContainCallbackFailure(t *testing.T) {
	for _, execute := range []bool{false, true} {
		t.Run(map[bool]string{false: "not executed", true: "callback panic"}[execute], func(t *testing.T) {
			r := finalRegistry(finalModule("alpha"))
			app := newFinalApp()
			app.router = &finalRouteTable{}
			Bind(app, r)
			routes, _ := finalRoutePoints()
			routes.Add(r.Registrar("alpha"), func(route.Router) { panic("private callback detail") })
			if execute {
				routes.All(r)[0](app.router)
			}
			code := "core.routes.not_registered"
			if execute {
				code = "core.routes.registration_failed"
			}
			if err := r.Finalize(); !errs.Is(err, code) {
				t.Fatalf("missing %s: %v", code, err)
			}
		})
	}
}

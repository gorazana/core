package pipeline

import (
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contracthttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

type ruleRouter struct {
	route.Route
	routes []contracthttp.Info
}

func (r *ruleRouter) GetRoutes() []contracthttp.Info { return r.routes }

func TestRuleResolverUsesItsFinalizedApplicationAndHEADFallback(t *testing.T) {
	app := fakes.App(t)
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))
	r := module.NewRegistry(core, module.New([]byte(`{"schema":2,"key":"access","package":"example.test/access","version":"1.0.0","core":"^0.9.0","title":"access.title","summary":"access.summary"}`)))
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &ruleRouter{}
	app.Instance(binding.Route, router)
	reg := module.For(app, "access")
	Routes.Add(reg, func(route.Router) {
		router.routes = append(router.routes, contracthttp.Info{Method: "GET|HEAD", Path: "/api/access/:member"})
	})
	RouteRules.Add(reg, RouteRule{Method: "GET", Path: "/api/access/{member}", Permission: "access.members.view"})
	resolve := rulesFor(app)
	if _, _, _, _, err := resolve("GET", "/api/access/:member"); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unfinalized rule = %v", err)
	}
	for _, register := range Routes.All(r) {
		register(router)
	}
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "HEAD", "get"} {
		public, permission, anyActor, found, err := resolve(method, "/api/access/:member")
		if err != nil || !found || public || anyActor || permission != "access.members.view" {
			t.Fatalf("%s rule = %v %q %v %v %v", method, public, permission, anyActor, found, err)
		}
	}
	other := fakes.App(t)
	empty, _ := module.Of(other)
	if err := empty.Finalize(); err != nil {
		t.Fatal(err)
	}
	if _, _, _, found, err := rulesFor(other)("GET", "/api/access/:member"); err != nil || found {
		t.Fatalf("rule leaked into another application: found=%v, err=%v", found, err)
	}
	app.Instance("core.modules", "wrong")
	app.Fresh("core.modules")
	if _, _, _, found, err := resolve("HEAD", "/api/access/:member"); found || errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("invalid registry rule = found %v, %v", found, err)
	}
}

package pipeline_test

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

type validationRouter struct {
	route.Route
	routes []contracthttp.Info
}

func (r *validationRouter) GetRoutes() []contracthttp.Info { return r.routes }
func validationApplication(t *testing.T) (foundation.Application, *module.Registry, *validationRouter) {
	t.Helper()
	app := fakes.App(t)
	mods := []module.Module{module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))}
	for _, owner := range []string{"alpha", "beta"} {
		mods = append(mods, module.New([]byte(fmt.Sprintf(`{"schema":2,"key":%q,"package":%q,"version":"1.0.0","core":"^0.9.0","title":%q,"summary":%q}`, owner, "example.test/"+owner, owner+".title", owner+".summary"))))
	}
	r := module.NewRegistry(mods...)
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &validationRouter{}
	app.Instance(binding.Route, router)
	return app, r, router
}
func TestPipelineValidateRejectsCrossOwnerEndpointCoverage(t *testing.T) {
	for _, test := range []struct {
		name, firstOwner, secondOwner, first, second string
		firstKind, secondKind                        pipeline.PathKind
		route                                        bool
		valid                                        bool
	}{
		{"nested same treatment", "alpha", "alpha", "/alpha/assets", "/alpha/assets/fonts", pipeline.Static, pipeline.Static, false, true},
		{"segment boundary", "alpha", "beta", "/alpha/assets", "/alpha/assets-extra", pipeline.Static, pipeline.Static, false, true},
		{"cross owner prefix", "alpha", "beta", "/alpha/assets", "/alpha/assets/fonts", pipeline.Static, pipeline.Static, false, false},
		{"conflicting same owner treatment", "alpha", "alpha", "/alpha/assets", "/alpha/assets/hook", pipeline.Static, pipeline.Signed, false, false},
		{"probe in signed prefix", "alpha", "alpha", "/alpha/hooks", "/alpha/hooks/live", pipeline.Signed, pipeline.Probe, false, false},
		{"owned actual route", "alpha", "alpha", "/alpha/assets", "/alpha/assets/file", pipeline.Static, 0, true, true},
		{"foreign actual route", "alpha", "beta", "/alpha/assets", "/alpha/assets/file", pipeline.Static, 0, true, false},
		{"actual route segment boundary", "alpha", "beta", "/alpha/assets", "/alpha/assets-extra", pipeline.Static, 0, true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			app, r, router := validationApplication(t)
			pipeline.Paths.Add(module.For(app, test.firstOwner), pipeline.Path{Pattern: test.first, Kind: test.firstKind})
			if test.route {
				pipeline.Routes.Add(module.For(app, test.secondOwner), func(route.Router) {
					router.routes = append(router.routes, contracthttp.Info{Method: "GET|HEAD", Path: test.second})
				})
			} else {
				pipeline.Paths.Add(module.For(app, test.secondOwner), pipeline.Path{Pattern: test.second, Kind: test.secondKind})
			}
			for _, register := range pipeline.Routes.All(r) {
				register(router)
			}
			if err := r.Finalize(); err != nil {
				t.Fatal(err)
			}
			err := pipeline.Validate(app)
			if test.valid && err != nil {
				t.Fatalf("valid ownership rejected: %v", err)
			}
			if !test.valid && errs.KindOf(err) != errs.Invalid {
				t.Fatalf("invalid ownership accepted: %v", err)
			}
		})
	}
}

func TestPipelineAndClientRoutesValidateSeparatelyAtBoot(t *testing.T) {
	app, r, _ := validationApplication(t)
	if err := pipeline.Validate(app); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("unfinalized validation = %v", err)
	}
	ui.RouteKeys.Add(module.For(app, "alpha"), ui.RouteKey{Key: "search.page", Route: "alpha.missing"})
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.Validate(app); err != nil {
		t.Fatalf("endpoint validation depended on a client key: %v", err)
	}
	if _, err := corehttp.ClientRoutes(app); errs.KindOf(err) != errs.Invalid {
		t.Fatalf("missing UI route accepted at startup: %v", err)
	}
	if err := pipeline.Validate(nil); errs.KindOf(err) != errs.Unavailable {
		t.Fatalf("nil application validation = %v", err)
	}
}

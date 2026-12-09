package http

import (
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	framework "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

type loginRouter struct {
	route.Route
	infos []contractshttp.Info
}

func (r *loginRouter) GetRoutes() []contractshttp.Info { return r.infos }

func loginApplication(t *testing.T, path, method string, exposed, finalized bool) foundation.Application {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	installLoginFixture(t, app, path, method, exposed, finalized)
	return app
}

func installLoginFixture(t *testing.T, app foundation.Application, path, method string, exposed, finalized bool) {
	t.Helper()
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))
	r := module.NewRegistry(core, module.New([]byte(`{"schema":2,"key":"access","package":"example.test/access","version":"1.0.0","core":"^0.9.0","title":"access.title","summary":"access.summary"}`)))
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &loginRouter{}
	app.Instance(binding.Route, router)
	app.Fresh(binding.Route)
	registrar := module.For(app, "access")
	routes := extension.Define("core.routes", extension.Options[func(route.Router)]{Keys: extension.Unkeyed})
	routes.Add(registrar, func(route.Router) {
		router.infos = append(router.infos, contractshttp.Info{Name: "access.auth.login", Method: method, Path: path})
	})
	if exposed {
		ui.RouteKeys.Add(registrar, ui.RouteKey{Key: "auth.login", Route: "access.auth.login"})
	}
	for _, register := range routes.All(r) {
		register(router)
	}
	if finalized {
		if err := r.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSignInResponsesUseThePublishedRoute(t *testing.T) {
	for _, path := range []string{"/sign-in", "/account/enter"} {
		t.Run(path, func(t *testing.T) {
			app := publicApp(t, nil, publicIdentity{})
			installLoginFixture(t, app, path, "GET|HEAD", true, true)
			response := &publicResponse{}
			FallbackResponse(publicContext{request: publicRequest{method: "GET", path: "/", browser: true}, response: response})
			if response.status != 302 || response.location != path {
				t.Fatalf("public sign-in = %d %q", response.status, response.location)
			}
			response = &publicResponse{}
			WorkspaceFailure(publicContext{request: publicRequest{method: "POST", path: "/workspace/pins", browser: true}, response: response}, ErrUnauthenticated)
			if response.status != 303 || response.location != path {
				t.Fatalf("workspace sign-in = %d %q", response.status, response.location)
			}
			response = &publicResponse{}
			WorkspaceFailure(publicContext{request: publicRequest{method: "POST", path: "/workspace/pins"}, response: response}, ErrUnauthenticated)
			if response.status != 401 || response.location != "" {
				t.Fatalf("JSON unauthenticated response = %d %q", response.status, response.location)
			}
		})
	}
}

func TestSignInResponsesRejectUnusableRouteMetadata(t *testing.T) {
	captureWarnings(t)
	for _, test := range []struct {
		name, path, method string
		exposed, finalized bool
	}{
		{"missing key", "/sign-in", "GET|HEAD", false, true},
		{"wrong method", "/sign-in", "POST", true, true},
		{"required parameter", "/account/{account}/sign-in", "GET|HEAD", true, true},
		{"unfinalized registry", "/sign-in", "GET|HEAD", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			app := publicApp(t, nil, publicIdentity{})
			installLoginFixture(t, app, test.path, test.method, test.exposed, test.finalized)
			for _, fallback := range []bool{false, true} {
				response := &publicResponse{}
				ctx := publicContext{request: publicRequest{method: "GET", path: "/"}, response: response}
				if fallback {
					FallbackResponse(ctx)
				} else {
					WorkspaceFailure(ctx, ErrUnauthenticated)
				}
				if response.status != 503 || response.location != "" || response.headers["Retry-After"] != "5" || response.headers["Cache-Control"] != "no-store" {
					t.Fatalf("unusable route response = %#v", response)
				}
			}
		})
	}
}

func TestSignInMetadataDoesNotLeakBetweenApplications(t *testing.T) {
	first := loginApplication(t, "/first-sign-in", "GET|HEAD", true, true)
	second := loginApplication(t, "/second-sign-in", "GET|HEAD", true, true)
	previous := framework.App
	t.Cleanup(func() { framework.App = previous })
	for _, test := range []struct {
		app  foundation.Application
		path string
	}{{first, "/first-sign-in"}, {second, "/second-sign-in"}, {first, "/first-sign-in"}} {
		framework.App = test.app
		response := &publicResponse{}
		WorkspaceFailure(publicContext{request: publicRequest{method: "POST", path: "/workspace/pins", browser: true}, response: response}, ErrUnauthenticated)
		if response.status != 303 || response.location != test.path {
			t.Fatalf("selected app route = %d %q", response.status, response.location)
		}
	}
}

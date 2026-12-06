package controllers

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractshttp "github.com/goravel/framework/contracts/http"
	contractslog "github.com/goravel/framework/contracts/log"
	"github.com/goravel/framework/contracts/route"
	framework "github.com/goravel/framework/foundation"
	"github.com/gorazana/core/contracts/security"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
	"github.com/gorazana/core/ui"
)

type signInRouter struct {
	route.Route
	infos []contractshttp.Info
}

func (r *signInRouter) GetRoutes() []contractshttp.Info { return r.infos }

type signedOutIdentity struct{}

func (signedOutIdentity) Authenticate(context.Context, security.Request) (scope.Actor, error) {
	return scope.Actor{}, nil
}

type signInLog struct{ contractslog.Log }

func (l *signInLog) WithContext(context.Context) contractslog.Log { return l }
func (*signInLog) Warningf(string, ...any)                        {}

func signInApplication(t *testing.T, path, method string, exposed, finalized bool) {
	t.Helper()
	app := fakes.App(t)
	previous := framework.App
	framework.App = app
	t.Cleanup(func() { framework.App = previous })
	app.Instance(binding.Log, &signInLog{})
	app.Instance(security.IdentityBinding, signedOutIdentity{})
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"` + module.CoreVersion + `","core":"^` + module.CoreVersion + `","title":"Core","summary":"Core fixture"}`))
	r := module.NewRegistry(core, module.New([]byte(`{"schema":2,"key":"access","package":"example.test/access","version":"1.0.0","core":"^0.9.0","title":"access.title","summary":"access.summary"}`)))
	module.Bind(app, r)
	r.Providers(app.MakeConfig())
	if err := r.Err(); err != nil {
		t.Fatal(err)
	}
	router := &signInRouter{}
	app.Instance(binding.Route, router)
	registrar := module.For(app, "access")
	pipeline.Routes.Add(registrar, func(route.Router) {
		router.infos = append(router.infos, contractshttp.Info{Name: "access.auth.login", Method: method, Path: path})
	})
	if exposed {
		ui.RouteKeys.Add(registrar, ui.RouteKey{Key: "auth.login", Route: "access.auth.login"})
	}
	for _, register := range pipeline.Routes.All(r) {
		register(router)
	}
	if finalized {
		if err := r.Finalize(); err != nil {
			t.Fatal(err)
		}
	}
}

type signInRequest struct {
	contractshttp.ContextRequest
	browser bool
}

func (signInRequest) Method() string { return "POST" }
func (signInRequest) Path() string   { return "/workspace/pins" }
func (r signInRequest) Header(name string, _ ...string) string {
	if name == "Accept" {
		if r.browser {
			return "text/html"
		}
		return "application/json"
	}
	return ""
}
func (signInRequest) HasSession() bool { return false }

type signInContextBase = contractshttp.Context
type signInContext struct {
	signInContextBase
	base     context.Context
	request  signInRequest
	response *signInResponseRecorder
}

func (c signInContext) Request() contractshttp.ContextRequest   { return c.request }
func (c signInContext) Response() contractshttp.ContextResponse { return c.response }
func (c signInContext) Value(key any) any                       { return c.base.Value(key) }
func (c signInContext) Err() error                              { return c.base.Err() }

type signInResponseRecorder struct {
	contractshttp.ContextResponse
	status   int
	location string
	headers  map[string]string
	body     []byte
}
type signInReply struct{}

func (signInReply) Render() error { return nil }
func (signInReply) Abort() error  { return nil }
func (r *signInResponseRecorder) Header(key, value string) contractshttp.ContextResponse {
	if r.headers == nil {
		r.headers = map[string]string{}
	}
	r.headers[key] = value
	return r
}
func (r *signInResponseRecorder) Redirect(status int, location string) contractshttp.AbortableResponse {
	r.status, r.location = status, location
	return signInReply{}
}
func (r *signInResponseRecorder) Json(status int, body any) contractshttp.AbortableResponse {
	r.status = status
	r.body, _ = json.Marshal(body)
	return signInReply{}
}
func (r *signInResponseRecorder) Status(status int) contractshttp.ResponseStatus {
	r.status = status
	return signInStatus{response: r}
}

type signInStatus struct {
	contractshttp.ResponseStatus
	response *signInResponseRecorder
}

func (r signInStatus) String(format string, args ...any) contractshttp.AbortableResponse {
	r.response.body = []byte(fmt.Sprintf(format, args...))
	return signInReply{}
}

func signInRequestContext(t *testing.T, browser bool) (signInContext, *signInResponseRecorder) {
	t.Helper()
	base, _ := coredatabase.WithRequestFailures(t.Context())
	response := &signInResponseRecorder{}
	return signInContext{base: base, request: signInRequest{browser: browser}, response: response}, response
}

func TestWorkspaceMutationsUsePublishedSignInRoute(t *testing.T) {
	for _, test := range []struct {
		name   string
		handle func(*WorkspaceController, contractshttp.Context) contractshttp.Response
	}{
		{"pins", (*WorkspaceController).Pin},
		{"tenant", (*WorkspaceController).Tenant},
		{"settings", (*WorkspaceController).SaveSettings},
		{"theme", (*WorkspaceController).Theme},
		{"arrange", (*WorkspaceController).Arrange},
		{"home app", (*WorkspaceController).HomeApp},
	} {
		t.Run(test.name, func(t *testing.T) {
			signInApplication(t, "/account/enter", "GET|HEAD", true, true)
			for _, browser := range []bool{false, true} {
				ctx, response := signInRequestContext(t, browser)
				test.handle(&WorkspaceController{}, ctx)
				if browser {
					if response.status != 303 || response.location != "/account/enter" {
						t.Fatalf("browser sign-in = %#v", response)
					}
				} else if response.status != 401 || response.location != "" {
					t.Fatalf("JSON sign-in = %#v", response)
				}
			}
		})
	}
}

func TestWorkspaceMutationsRejectUnusableSignInRoute(t *testing.T) {
	for _, test := range []struct {
		name, path, method string
		exposed, finalized bool
	}{
		{"missing key", "/account/enter", "GET|HEAD", false, true},
		{"wrong method", "/account/enter", "POST", true, true},
		{"required parameter", "/account/{account}/enter", "GET|HEAD", true, true},
		{"unfinalized registry", "/account/enter", "GET|HEAD", true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			signInApplication(t, test.path, test.method, test.exposed, test.finalized)
			ctx, response := signInRequestContext(t, false)
			(&WorkspaceController{}).Pin(ctx)
			if response.status != 503 || response.location != "" || response.headers["Retry-After"] != "5" || response.headers["Cache-Control"] != "no-store" {
				t.Fatalf("unusable sign-in route = %#v", response)
			}
			if err := coredatabase.FailuresFrom(ctx).Err(); errs.KindOf(err) != errs.Unavailable {
				t.Fatalf("route failure was not typed unavailable: %v", err)
			}
		})
	}
}

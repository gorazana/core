package http

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
	nethttp "net/http"
	"strings"
	"testing"

	contractfoundation "github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation"

)

type publicRequest struct {
	contractshttp.ContextRequest
	method, path string
	browser      bool
}

func (r publicRequest) Method() string { return r.method }
func (r publicRequest) Path() string   { return r.path }
func (r publicRequest) Header(name string, defaults ...string) string {
	if name == "Accept" {
		if r.browser {
			return "text/html"
		}
		return "application/json"
	}
	return ""
}
func (r publicRequest) HasSession() bool { return false }

type publicContextBase = contractshttp.Context

type publicContext struct {
	publicContextBase
	request  publicRequest
	response *publicResponse
}

func (c publicContext) Request() contractshttp.ContextRequest   { return c.request }
func (c publicContext) Response() contractshttp.ContextResponse { return c.response }
func (c publicContext) Err() error                              { return nil }
func (c publicContext) Value(any) any                           { return nil }

type publicResponse struct {
	contractshttp.ContextResponse
	status                int
	contentType, location string
	body                  []byte
	headers               map[string]string
}

type publicReply struct{}

func (publicReply) Render() error { return nil }
func (publicReply) Abort() error  { return nil }

func (r *publicResponse) Data(status int, contentType string, body []byte) contractshttp.AbortableResponse {
	r.status, r.contentType, r.body = status, contentType, append([]byte(nil), body...)
	return publicReply{}
}
func (r *publicResponse) Redirect(status int, location string) contractshttp.AbortableResponse {
	r.status, r.location = status, location
	return publicReply{}
}
func (r *publicResponse) Json(status int, body any) contractshttp.AbortableResponse {
	data, _ := json.Marshal(body)
	return r.Data(status, "application/json", data)
}
func (r *publicResponse) Header(name, value string) contractshttp.ContextResponse {
	if r.headers == nil {
		r.headers = map[string]string{}
	}
	r.headers[name] = value
	return r
}
func (r *publicResponse) Status(status int) contractshttp.ResponseStatus {
	r.status = status
	return publicStatus{response: r}
}

type publicStatus struct {
	contractshttp.ResponseStatus
	response *publicResponse
}

func (r publicStatus) String(format string, args ...any) contractshttp.AbortableResponse {
	r.response.body = []byte(fmt.Sprintf(format, args...))
	return publicReply{}
}

type publicPagesFunc func(contractshttp.Context) (contractshttp.Response, bool)

func (f publicPagesFunc) Serve(ctx contractshttp.Context) (contractshttp.Response, bool) {
	return f(ctx)
}

func publicApp(t *testing.T, pages PublicPages, identity security.Identity) contractfoundation.Application {
	t.Helper()
	old := foundation.App
	app := loginApplication(t, "/sign-in", "GET|HEAD", true, true)
	foundation.App = app
	t.Cleanup(func() { foundation.App = old })
	if pages != nil {
		app.Instance(PublicPagesBinding, pages)
	}
	if identity != nil {
		app.Instance(security.IdentityBinding, identity)
	}
	return app
}

type publicIdentity struct{}

func (publicIdentity) Authenticate(context.Context, security.Request) (scope.Actor, error) {
	panic("the public fallback must not authenticate a request")
}

func TestBarePublicHomeSucceedsWithoutSignIn(t *testing.T) {
	for _, method := range []string{nethttp.MethodGet, nethttp.MethodHead} {
		t.Run(method, func(t *testing.T) {
			publicApp(t, nil, nil)
			response := &publicResponse{}
			FallbackResponse(publicContext{request: publicRequest{method: method, path: "/"}, response: response})
			if response.status != 200 || response.location != "" || response.contentType != "text/html; charset=utf-8" {
				t.Fatalf("bare home = status %d, redirect %q, content type %q", response.status, response.location, response.contentType)
			}
			if method == nethttp.MethodGet && (!strings.Contains(string(response.body), "<main>") || !strings.Contains(string(response.body), "application") || strings.Contains(string(response.body), "href=\"/login\"")) {
				t.Fatalf("bare home is not a useful standalone page: %s", response.body)
			}
			if method == nethttp.MethodHead && len(response.body) != 0 {
				t.Fatalf("HEAD returned a body: %s", response.body)
			}
		})
	}
}

func TestPublicHomeKeepsSignInWhenIdentityIsInstalled(t *testing.T) {
	publicApp(t, nil, publicIdentity{})
	for _, method := range []string{nethttp.MethodGet, nethttp.MethodHead} {
		response := &publicResponse{}
		FallbackResponse(publicContext{request: publicRequest{method: method, path: "/"}, response: response})
		if response.status != 302 || response.location != "/sign-in" {
			t.Fatalf("%s home = %d %q", method, response.status, response.location)
		}
	}
}

func TestPublicContentKeepsPriorityOverHome(t *testing.T) {
	publicApp(t, publicPagesFunc(func(ctx contractshttp.Context) (contractshttp.Response, bool) {
		return ctx.Response().Data(200, "text/html", []byte("CMS home")), true
	}), nil)
	response := &publicResponse{}
	FallbackResponse(publicContext{request: publicRequest{method: "GET", path: "/"}, response: response})
	if response.status != 200 || string(response.body) != "CMS home" {
		t.Fatalf("public content was replaced: %#v", response)
	}
}

func TestBarePublicFallbackDoesNotTurnUnknownRequestsIntoHome(t *testing.T) {
	publicApp(t, nil, nil)
	for _, request := range []publicRequest{{method: "GET", path: "/unknown"}, {method: "POST", path: "/"}} {
		response := &publicResponse{}
		FallbackResponse(publicContext{request: request, response: response})
		if response.status != 404 || response.location != "" {
			t.Fatalf("%s %s = %d %q", request.method, request.path, response.status, response.location)
		}
	}
}

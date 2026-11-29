package http

import (
	"context"
	"encoding/json"
	"errors"
	nethttp "net/http"
	"strings"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/foundation"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"

	"github.com/gorazana/core/contracts"
)

type publicRequest struct {
	contractshttp.ContextRequest
	method, path string
}

func (r publicRequest) Method() string { return r.method }
func (r publicRequest) Path() string   { return r.path }
func (r publicRequest) Header(name string, defaults ...string) string {
	if name == "Accept" {
		return "application/json"
	}
	return ""
}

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

type publicPagesFunc func(contractshttp.Context) (contractshttp.Response, bool)

func (f publicPagesFunc) Serve(ctx contractshttp.Context) (contractshttp.Response, bool) {
	return f(ctx)
}

func publicApp(t *testing.T, pages PublicPages, identity contracts.CurrentIdentity) {
	t.Helper()
	old := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = old })
	var pagesErr, identityErr error
	if pages == nil {
		pagesErr = errors.New("not installed")
	}
	if identity == nil {
		identityErr = errors.New("not installed")
	}
	app.EXPECT().Make(PublicPagesBinding).Return(pages, pagesErr).Maybe()
	app.EXPECT().Make(contracts.CurrentIdentityBinding).Return(identity, identityErr).Maybe()
}

type publicIdentity struct{}

func (publicIdentity) UserID(context.Context) (uint, error) {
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
		if response.status != 302 || response.location != "/login" {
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

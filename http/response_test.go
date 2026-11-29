package http

import (
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
)

type embeddedContext = contractshttp.Context

type testContext struct {
	embeddedContext
	request *testRequest
}

func (c testContext) Request() contractshttp.ContextRequest { return c.request }

type testRequest struct {
	contractshttp.ContextRequest
	path    string
	headers map[string]string
}

func (r *testRequest) Path() string { return r.path }
func (r *testRequest) Header(key string, defaults ...string) string {
	if val, ok := r.headers[key]; ok {
		return val
	}
	if len(defaults) > 0 {
		return defaults[0]
	}
	return ""
}

func TestWantsJSON(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		accept      string
		contentType string
		want        bool
	}{
		{name: "api path", path: "/api/me", want: true},
		{name: "api root", path: "/api", want: true},
		{name: "not an api prefix", path: "/apiculture", want: false},
		{name: "json accept", path: "/login", accept: "application/json", want: true},
		{name: "json accept with parameters", path: "/login", accept: "application/problem+json; charset=utf-8", want: true},
		{name: "json not accepted", path: "/login", accept: "application/json;q=0", want: false},
		{name: "json request body", path: "/login", contentType: "application/json; charset=utf-8", want: true},
		{name: "html browser", path: "/login", accept: "text/html,application/xhtml+xml", want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := wantsJSON(test.path, test.accept, test.contentType)
			if got != test.want {
				t.Fatalf("WantsJSON() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestWantsJSONWithInertia(t *testing.T) {
	// A request with X-Inertia: true and Content-Type: application/json on /admin/users
	// is NOT treated as an API JSON request because Inertia navigations/form visits
	// expect HTML/redirect responses rather than raw JSON API payloads.
	inertiaCtx := testContext{
		request: &testRequest{
			path: "/admin/users",
			headers: map[string]string{
				"X-Inertia":    "true",
				"Content-Type": "application/json",
				"Accept":       "text/html, application/xhtml+xml",
			},
		},
	}
	if WantsJSON(inertiaCtx) {
		t.Fatal("expected WantsJSON to be false for Inertia request on /admin/users with json content-type")
	}

	// Normal API calls on /api/* (without X-Inertia) are unaffected. Note: /api/* routes
	// are never visited by Inertia, which operates on standard web endpoints.
	apiCtx := testContext{
		request: &testRequest{
			path: "/api/me",
			headers: map[string]string{
				"Content-Type": "application/json",
				"Accept":       "application/json",
			},
		},
	}
	if !WantsJSON(apiCtx) {
		t.Fatal("expected WantsJSON to be true for /api/me")
	}
}

package authz

import (
	"context"
	"testing"

	contractsaccess "github.com/goravel/framework/contracts/auth/access"
	contractshttp "github.com/goravel/framework/contracts/http"
	corecontracts "github.com/gorazana/core/contracts"
)

type countingChecker struct {
	calls int
	err   error
}

func (c *countingChecker) Allows(_ context.Context, userID uint, permission string) (bool, error) {
	c.calls++
	return userID == 7 && permission == "access.users.view", c.err
}

// httpContext is an alias so the embedded field is not named Context, which
// would hide the interface's Context() method.
type httpContext = contractshttp.Context

// requestContext is the minimum of a Goravel HTTP context the Gate touches.
type requestContext struct {
	httpContext
	request requestMethod
	values  map[any]any
	err     error
}

type requestMethod struct {
	contractshttp.ContextRequest
	method string
}

func (r requestMethod) Method() string                          { return r.method }
func (c *requestContext) Request() contractshttp.ContextRequest { return c.request }
func (c *requestContext) Value(key any) any                     { return c.values[key] }
func (c *requestContext) WithValue(key, value any)              { c.values[key] = value }
func (c *requestContext) Err() error                            { return c.err }

func newRequest(method string) *requestContext {
	return &requestContext{request: requestMethod{method: method}, values: map[any]any{}}
}

// The Gate keeps no memo (PERF-F4): every check, for any method, reaches the
// checker, which owns the per-request permission set.
func TestGateDelegatesEveryCheckToTheChecker(t *testing.T) {
	previous := moduleEnabled
	moduleEnabled = func(context.Context, string) bool { return true }
	t.Cleanup(func() { moduleEnabled = previous })
	for _, method := range []string{"GET", "POST"} {
		checker := &countingChecker{}
		gate := &capturedGate{defined: map[string]func(context.Context, map[string]any) contractsaccess.Response{}}
		definitions := []corecontracts.PermissionDefinition{{Name: "access.users.view", Module: "access"}, {Name: "access.users.delete", Module: "access"}}
		RegisterPermissions(gate, definitions, func(context.Context) (uint, error) { return 7, nil }, checker, &countingLog{})
		request := newRequest(method)
		for i := 0; i < 3; i++ {
			if !gate.defined["access.users.view"](request, nil).Allowed() {
				t.Fatal("granted ability denied")
			}
			if gate.defined["access.users.delete"](request, nil).Allowed() {
				t.Fatal("missing grant allowed")
			}
		}
		if checker.calls != 6 {
			t.Fatalf("%s: checker calls = %d, want 6", method, checker.calls)
		}
		if len(request.values) != 0 {
			t.Fatalf("%s: the Gate wrote request values: %v", method, request.values)
		}
	}
}

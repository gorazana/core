package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	ginengine "github.com/gin-gonic/gin"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkfoundation "github.com/goravel/framework/foundation"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/tenancy"
	tenancyfake "github.com/gorazana/core/contracts/tenancy/fake"
	"github.com/gorazana/core/contracts/units"
	unitsfake "github.com/gorazana/core/contracts/units/fake"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

// countingTenants counts EnterHost, Enter and the releases around a fake.
type countingTenants struct {
	tenancy.Tenants
	enterHosts, enters, releases int
	enterHostErr                 error
}

func (c *countingTenants) EnterHost(ctx context.Context, req security.Request) (context.Context, func(), error) {
	c.enterHosts++
	if c.enterHostErr != nil {
		return nil, nil, c.enterHostErr
	}
	scoped, release, err := c.Tenants.EnterHost(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	return scoped, func() { c.releases++; release() }, nil
}

func (c *countingTenants) Enter(ctx context.Context, id scope.TenantID) (context.Context, func(), error) {
	c.enters++
	return c.Tenants.Enter(ctx, id)
}

// serve runs stages then handler on a gin engine and returns the response.
func serve(t *testing.T, host string, handler func(*ginengine.Context), stages ...contractshttp.Middleware) *httptest.ResponseRecorder {
	t.Helper()
	ginengine.SetMode(ginengine.TestMode)
	engine := ginengine.New()
	engine.Use(ginengine.CustomRecovery(func(c *ginengine.Context, _ any) { c.AbortWithStatus(http.StatusInternalServerError) }))
	for _, stage := range stages {
		engine.Use(func(c *ginengine.Context) { stage.Handle(goravelgin.NewContext(c)) })
	}
	engine.GET("/records", handler)
	request := httptest.NewRequest("GET", "/records", nil)
	request.Host = host
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	return response
}

func tenantApp(t *testing.T) (foundation.Application, *countingTenants) {
	t.Helper()
	app := fakes.App(t)
	inner := tenancyfake.NewTenants()
	inner.Installation("example.test")
	inner.Add(tenancy.Tenant{ID: 1, Name: "One", Active: true}, "one.example.test")
	inner.Add(tenancy.Tenant{ID: 2, Name: "Two", Active: true}, "two.example.test")
	counting := &countingTenants{Tenants: inner}
	app.Instance(tenancy.TenantsBinding, counting)
	return app, counting
}

func TestTenantStageLeavesInstallationRequestsUnscoped(t *testing.T) {
	app, tenants := tenantApp(t)
	var seen scope.TenantID = 99
	response := serve(t, "example.test", func(c *ginengine.Context) { seen = scope.From(c.Request.Context()).Tenant }, Tenant(app))
	if response.Code != 200 || seen != 0 || tenants.enterHosts != 1 || tenants.enters != 0 || tenants.releases != 1 {
		t.Fatalf("installation host: status %d, tenant %d, %d EnterHost, %d Enter, %d releases", response.Code, seen, tenants.enterHosts, tenants.enters, tenants.releases)
	}
}

func TestTenantStageHoldsTheTenantForTheWholeRequest(t *testing.T) {
	app, tenants := tenantApp(t)
	var seen scope.TenantID
	var releasedDuringHandler int
	response := serve(t, "one.example.test", func(c *ginengine.Context) {
		seen = scope.From(c.Request.Context()).Tenant
		releasedDuringHandler = tenants.releases
	}, Tenant(app))
	if response.Code != 200 || seen != 1 || tenants.enterHosts != 1 || tenants.enters != 0 || tenants.releases != 1 || releasedDuringHandler != 0 {
		t.Fatalf("tenant host: status %d, tenant %d, EnterHost %d, Enter %d, releases %d (%d during the handler)", response.Code, seen, tenants.enterHosts, tenants.enters, tenants.releases, releasedDuringHandler)
	}
}

func TestTenantStageReleasesWhenTheHandlerPanics(t *testing.T) {
	app, tenants := tenantApp(t)
	response := serve(t, "two.example.test", func(*ginengine.Context) { panic("handler failure") }, Tenant(app))
	if response.Code != 500 || tenants.enterHosts != 1 || tenants.enters != 0 || tenants.releases != 1 {
		t.Fatalf("panic: status %d, EnterHost %d, Enter %d, releases %d", response.Code, tenants.enterHosts, tenants.enters, tenants.releases)
	}
}

func TestTenantStageMapsRefusalsByKind(t *testing.T) {
	captureWarnings(t)
	for _, tc := range []struct {
		name       string
		err        error
		status     int
		retryAfter string
	}{
		{"invalid", kernelerrs.New(kernelerrs.Invalid, "tenancy.host.invalid", ""), 400, ""},
		{"not found", kernelerrs.New(kernelerrs.NotFound, "fixture.unknown_host", ""), 404, ""},
		{"forbidden", kernelerrs.New(kernelerrs.Forbidden, "fixture.suspended", ""), 403, ""},
		{"unavailable", kernelerrs.New(kernelerrs.Unavailable, "fixture.moving", ""), 503, "5"},
		{"host changing", kernelerrs.New(kernelerrs.Unavailable, "tenancy.host.changing", ""), 503, "5"},
		{"timeout", kernelerrs.New(kernelerrs.Timeout, "fixture.slow", ""), 503, "5"},
		{"other", kernelerrs.New(kernelerrs.Internal, "fixture.broken", ""), 503, "5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, tenants := tenantApp(t)
			tenants.enterHostErr = tc.err
			handled := false
			response := serve(t, "one.example.test", func(*ginengine.Context) { handled = true }, Tenant(app))
			if response.Code != tc.status || response.Header().Get("Retry-After") != tc.retryAfter || handled || tenants.releases != 0 || tenants.enters != 0 {
				t.Fatalf("status %d, Retry-After %q, handled %v, releases %d", response.Code, response.Header().Get("Retry-After"), handled, tenants.releases)
			}
		})
	}
}

func TestTenantStageRefusesAnInvalidHost(t *testing.T) {
	app, tenants := tenantApp(t)
	for _, host := range []string{"", "one.example.test:port", "bad host", "a@b", "x..y", strings.Repeat("a", 300)} {
		if response := serve(t, host, func(*ginengine.Context) {}, Tenant(app)); response.Code != 400 {
			t.Fatalf("host %q: status %d; want 400", host, response.Code)
		}
	}
	if tenants.enterHosts != 0 || tenants.enters != 0 {
		t.Fatal("an invalid host entered a tenant")
	}
}

func TestTenantStageWithoutTenancyIsAnInstallationRequest(t *testing.T) {
	app := &frameworkfoundation.Application{Container: frameworkfoundation.NewContainer()}
	var seen scope.TenantID = 99
	if response := serve(t, "", func(c *ginengine.Context) { seen = scope.From(c.Request.Context()).Tenant }, Tenant(app)); response.Code != 200 || seen != 0 {
		t.Fatalf("unbound tenancy: status %d, tenant %d", response.Code, seen)
	}
}

// A session of tenant B presented on tenant A's host is anonymous: the
// identity stage authenticates in the realm core.tenant entered.
func TestTenantBSessionOnTenantAHostIsAnonymous(t *testing.T) {
	app, _ := tenantApp(t)
	store := fakes.Security(app)
	user := store.Account(2, "Ada", "ada@example.test")
	token := sessionToken(store.SignIn(2, user.ID))
	provider := &headerSession{inner: securityfake.NewIdentity(store)}
	app.Instance(security.IdentityBinding, provider)
	stage := &identity{app: app, anonymous: func(contractshttp.Context) bool { return false }}
	var on1, on2 scope.Actor
	for host, actor := range map[string]*scope.Actor{"one.example.test": &on1, "two.example.test": &on2} {
		serve(t, host, func(c *ginengine.Context) { *actor = scope.From(c.Request.Context()).Actor }, Tenant(app), withHeader("X-Test-Session", token), stage)
	}
	if on1 != (scope.Actor{}) || on2.ID != user.ID {
		t.Fatalf("tenant A host actor %+v, tenant B host actor %+v", on1, on2)
	}
}

type headerStage struct{ name, value string }

func (headerStage) Signature() string { return "test.header" }
func (h headerStage) Handle(ctx contractshttp.Context) {
	ctx.Request().Origin().Header.Set(h.name, h.value)
	ctx.Request().Next()
}
func withHeader(name, value string) contractshttp.Middleware { return headerStage{name, value} }

type actorStage struct{ actor scope.Actor }

func (actorStage) Signature() string { return "test.actor" }
func (a actorStage) Handle(ctx contractshttp.Context) {
	ctx.WithContext(scope.WithActor(ctx.Context(), a.actor))
	ctx.Request().Next()
}

type sessionStage struct{ unit string }

func (sessionStage) Signature() string { return "test.unit_choice" }
func (s sessionStage) Handle(ctx contractshttp.Context) {
	ctx.Request().Origin().Header.Set("X-Unit", s.unit)
	ctx.Request().Next()
}

// headerUnits reads the working-unit choice from a header instead of a session.
type headerUnits struct{ *unitsfake.Directory }

func (h headerUnits) Resolve(_ context.Context, req security.Request) (string, error) {
	return req.Header("X-Unit"), nil
}

func TestUnitStage(t *testing.T) {
	logged := 0
	previous := logUnit
	logUnit = func(context.Context, error) { logged++ }
	t.Cleanup(func() { logUnit = previous })
	directory := unitsfake.NewDirectory()
	directory.Add(units.Unit{Ref: "u:a"}, units.Unit{Ref: "u:a1", Parent: "u:a"}, units.Unit{Ref: "u:b"})
	directory.Join(7, "u:a")
	user := scope.Actor{ID: 7, Kind: scope.User}
	run := func(app foundation.Application, actor scope.Actor, choice string) string {
		var unit string = "unset"
		serve(t, "example.test", func(c *ginengine.Context) { unit = scope.From(c.Request.Context()).Unit }, actorStage{actor}, sessionStage{choice}, Unit(app))
		return unit
	}
	bound := fakes.App(t)
	bound.Instance(units.DirectoryBinding, headerUnits{directory})
	if got := run(bound, user, "u:a1"); got != "u:a1" {
		t.Fatalf("unit within reach = %q", got)
	}
	if got := run(bound, user, "u:b"); got != "" {
		t.Fatalf("unit outside reach = %q; want dropped", got)
	}
	if got := run(bound, scope.Actor{}, "u:a1"); got != "" {
		t.Fatalf("anonymous unit = %q", got)
	}
	if got := run(fakes.App(t), user, "u:a1"); got != "" {
		t.Fatalf("unit without a directory = %q", got)
	}
	failing := fakes.App(t)
	failing.Instance(units.DirectoryBinding, "not a directory")
	if got := run(failing, user, "u:a1"); got != "" || logged != 1 {
		t.Fatalf("failing directory: unit %q, %d log lines", got, logged)
	}
}

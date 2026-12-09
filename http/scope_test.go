package http

import (
	"context"
	"net/http/httptest"
	"testing"

	ginengine "github.com/gin-gonic/gin"
	contractshttp "github.com/goravel/framework/contracts/http"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/authz/permissionset"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/requestmemo"
)

func scopeRequest(t *testing.T) contractshttp.Context {
	t.Helper()
	engine, _ := ginengine.CreateTestContext(httptest.NewRecorder())
	engine.Request = httptest.NewRequest("GET", "/records", nil)
	return goravelgin.NewContext(engine)
}

func TestRequestScopeSetsRegionalValuesAndKeepsTheResolvedScope(t *testing.T) {
	ctx := scopeRequest(t)
	initial := scope.Scope{Tenant: 42, Actor: scope.Actor{ID: 7, Kind: scope.User}, Correlation: "request-1234", Locale: "fr"}
	ctx.WithContext(scope.With(ctx.Context(), initial))
	middleware := &requestScope{regional: func(regionalContext context.Context) contracts.Regional {
		if got := scope.From(regionalContext); got.Actor != initial.Actor {
			t.Fatalf("regional values read before the identity stage: %+v", got)
		}
		return contracts.Regional{Locale: "fr", TimeZone: "Africa/Lome"}
	}}
	middleware.Handle(ctx)
	want := scope.Scope{Tenant: 42, Actor: scope.Actor{ID: 7, Kind: scope.User}, Correlation: "request-1234", Locale: "fr", TimeZone: "Africa/Lome"}
	if got := scope.From(ctx); got != want {
		t.Fatalf("scope = %+v, want %+v", got, want)
	}
	snapshot := ctx.Context()
	ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 99}))
	if got := scope.From(snapshot); got != want {
		t.Fatalf("request scope snapshot changed with the live request: %+v", got)
	}
}

func TestCorrelationInstallsKernelScopeBeforeAnyStatefulMiddleware(t *testing.T) {
	ctx := scopeRequest(t)
	ctx.Request().Origin().Header.Set(CorrelationHeader, "known-request-1234")
	Correlation().Handle(ctx)
	if got := scope.From(ctx); got.Correlation != "known-request-1234" || got.Actor != (scope.Actor{}) || got.Tenant != 0 {
		t.Fatalf("early request scope = %+v", got)
	}
	if got := scope.From(ctx).Correlation; got != "known-request-1234" {
		t.Fatalf("canonical correlation = %q", got)
	}
}

func TestRequestRegionalUsesExistingLocaleResolution(t *testing.T) {
	catalogueTestApp(t, nil, nil)
	ctx := catalogueTestRequest(t, "fr", "en")
	got := requestRegional(ctx)
	if got.Locale != "fr" || got.TimeZone != "UTC" {
		t.Fatalf("regional = %+v", got)
	}
}

func TestRequestRegionalPreservesInstalledResolver(t *testing.T) {
	catalogueTestApp(t, nil, catalogueInstalledResolver{})
	got := requestRegional(catalogueTestRequest(t, "fr", "en"))
	if got.Locale != "fr-CA" || got.TimeZone != "America/Toronto" {
		t.Fatalf("installed resolver lost precedence: %+v", got)
	}
}

func TestRequestScopeRequestContextKeepsCancellation(t *testing.T) {
	ctx := scopeRequest(t)
	parent, cancel := context.WithCancel(ctx.Context())
	defer cancel()
	ctx.WithContext(parent)
	ctx.WithContext(scope.WithActor(ctx.Context(), scope.Actor{ID: 7, Kind: scope.User}))
	middleware := &requestScope{regional: func(context.Context) contracts.Regional { return contracts.Regional{Locale: "en", TimeZone: "UTC"} }}
	middleware.Handle(ctx)
	detached := ctx.Context()
	cancel()
	if detached.Err() != context.Canceled || scope.From(detached).Actor.ID != 7 {
		t.Fatalf("request snapshot lost lifetime or scope: %v, %+v", detached.Err(), scope.From(detached))
	}
}

// Tenancy can select a different physical store for the same logical tenant.
// A parent-context replacement must replace the effective HTTP request caches;
// values stored on Goravel's pooled wrapper would shadow the new ones.
func TestCorrelationAllowsOperationCacheReplacement(t *testing.T) {
	ctx := scopeRequest(t)
	Correlation().Handle(ctx)
	beforeMemo, beforePermissions := requestmemo.From(ctx), permissionset.From(ctx)
	if beforeMemo == nil || beforePermissions == nil {
		t.Fatal("request caches were not installed")
	}
	replacement := requestmemo.With(permissionset.With(ctx.Context()))
	ctx.WithContext(replacement)
	if requestmemo.From(ctx) != requestmemo.From(replacement) || requestmemo.From(ctx) == beforeMemo {
		t.Fatal("HTTP values shadow the new operation memo")
	}
	if permissionset.From(ctx) != permissionset.From(replacement) || permissionset.From(ctx) == beforePermissions {
		t.Fatal("HTTP values shadow the new operation permission cache")
	}
	snapshot := ctx.Context()
	if requestmemo.From(snapshot) != requestmemo.From(ctx) || permissionset.From(snapshot) != permissionset.From(ctx) {
		t.Fatal("request snapshot lost the selected operation caches")
	}
}

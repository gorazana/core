package http

import (
	"context"
	"errors"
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

func TestRequestScopePreservesTrustedScopeAndRequestSnapshot(t *testing.T) {
	ctx := scopeRequest(t)
	initial := scope.Scope{Tenant: 42, Correlation: "request-1234", Locale: "fr"}
	ctx.WithContext(scope.With(ctx.Context(), initial))
	identityCalls := 0
	middleware := &requestScope{
		identity: func(identityContext context.Context) (uint, error) {
			identityCalls++
			if got := scope.From(identityContext); got.Tenant != 42 || got.Correlation != "request-1234" {
				t.Fatalf("identity did not receive resolved scope: %+v", got)
			}
			return 7, nil
		},
		regional: func(context.Context) contracts.Regional {
			return contracts.Regional{Locale: "fr", TimeZone: "Africa/Lome"}
		},
		anonymous: func(contractshttp.Context) bool { return false },
	}
	middleware.Handle(ctx)
	want := scope.Scope{Tenant: 42, Actor: scope.Actor{ID: 7, Kind: scope.User}, Correlation: "request-1234", Locale: "fr", TimeZone: "Africa/Lome"}
	if got := scope.From(ctx); got != want {
		t.Fatalf("scope = %+v, want %+v", got, want)
	}
	if scope.From(ctx).Correlation != want.Correlation || identityCalls != 1 {
		t.Fatalf("correlation or identity resolution changed: %q, %d", scope.From(ctx).Correlation, identityCalls)
	}
	snapshot := ctx.Context()
	ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 99}))
	if got := scope.From(snapshot); got != want {
		t.Fatalf("request scope snapshot changed with the live request: %+v", got)
	}
}

func TestRequestScopeAnonymousReadNeverResolvesIdentity(t *testing.T) {
	ctx := scopeRequest(t)
	middleware := &requestScope{
		identity:  func(context.Context) (uint, error) { t.Fatal("anonymous request resolved identity"); return 0, nil },
		regional:  func(context.Context) contracts.Regional { return contracts.Regional{Locale: "en", TimeZone: "UTC"} },
		anonymous: func(contractshttp.Context) bool { return true },
	}
	middleware.Handle(ctx)
	if got := scope.From(ctx); got.Actor != (scope.Actor{}) || got.Locale != "en" || got.TimeZone != "UTC" {
		t.Fatalf("anonymous scope = %+v", got)
	}
}

func TestRequestScopeCannotPromoteMissingOrFailedIdentity(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   uint
		err  error
	}{
		{"missing", 0, nil},
		{"failed", 7, errors.New("identity unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := scopeRequest(t)
			ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 99, Unit: "old.unit:1@99", Actor: scope.Actor{ID: 9, Kind: scope.System}}))
			middleware := &requestScope{
				identity:  func(context.Context) (uint, error) { return tc.id, tc.err },
				regional:  func(context.Context) contracts.Regional { return contracts.Regional{Locale: "en", TimeZone: "UTC"} },
				anonymous: func(contractshttp.Context) bool { return false },
			}
			middleware.Handle(ctx)
			if got := scope.From(ctx); got.Tenant != 99 || got.Unit != "old.unit:1@99" || got.Actor != (scope.Actor{}) {
				t.Fatalf("trusted tenant/unit changed or unvalidated actor survived: %+v", got)
			}
		})
	}
}

func TestRequestScopeMarksValidatedBearerAsService(t *testing.T) {
	ctx := scopeRequest(t)
	ctx.WithValue(bearerKey{}, "synthetic-credential-prefix")
	middleware := &requestScope{
		identity:  func(context.Context) (uint, error) { return 7, nil },
		regional:  func(context.Context) contracts.Regional { return contracts.Regional{Locale: "en", TimeZone: "UTC"} },
		anonymous: func(contractshttp.Context) bool { return false },
	}
	middleware.Handle(ctx)
	if got := scope.From(ctx).Actor; got.ID != 7 || got.Kind != scope.Service {
		t.Fatalf("bearer actor = %+v", got)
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
	middleware := &requestScope{
		identity:  func(context.Context) (uint, error) { return 7, nil },
		regional:  func(context.Context) contracts.Regional { return contracts.Regional{Locale: "en", TimeZone: "UTC"} },
		anonymous: func(contractshttp.Context) bool { return false },
	}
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

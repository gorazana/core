package http

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"

	ginengine "github.com/gin-gonic/gin"
	contractshttp "github.com/goravel/framework/contracts/http"
	goravelgin "github.com/goravel/gin"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/requestcontext"
)

func scopeRequest(t *testing.T) contractshttp.Context {
	t.Helper()
	engine, _ := ginengine.CreateTestContext(httptest.NewRecorder())
	engine.Request = httptest.NewRequest("GET", "/records", nil)
	return goravelgin.NewContext(engine)
}

func TestRequestScopeKeepsLegacyValuesAndDetachedSnapshot(t *testing.T) {
	ctx := scopeRequest(t)
	old := contracts.TenantScope{TenantID: 42, Connection: "isolated_42"}
	ctx.WithContext(contracts.WithLocale(contracts.WithTenantScope(ctx.Context(), old), "fr"))
	ctx.WithValue(correlationKey{}, "request-1234")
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
	if got, ok := contracts.TenantScopeFrom(ctx); !ok || got != old {
		t.Fatalf("legacy tenant scope changed: %+v, %v", got, ok)
	}
	if got, ok := contracts.LocaleFrom(ctx); !ok || got != "fr" {
		t.Fatalf("legacy locale changed: %q, %v", got, ok)
	}
	if CorrelationID(ctx) != want.Correlation || identityCalls != 1 {
		t.Fatalf("legacy correlation or identity resolution changed: %q, %d", CorrelationID(ctx), identityCalls)
	}
	snapshot := requestcontext.Detach(ctx)
	ctx.WithContext(scope.With(ctx.Context(), scope.Scope{Tenant: 99}))
	if got := scope.From(snapshot); got != want {
		t.Fatalf("detached scope changed with the live request: %+v", got)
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
			if got := scope.From(ctx); got.Tenant != 0 || got.Unit != "" || got.Actor != (scope.Actor{}) {
				t.Fatalf("unvalidated authority survived: %+v", got)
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
	if got := CorrelationID(ctx); got != "known-request-1234" {
		t.Fatalf("legacy correlation = %q", got)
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

func TestRequestScopeDetachedContextKeepsCancellation(t *testing.T) {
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
	detached := requestcontext.Detach(ctx)
	cancel()
	if detached.Err() != context.Canceled || scope.From(detached).Actor.ID != 7 {
		t.Fatalf("detached request lost lifetime or scope: %v, %+v", detached.Err(), scope.From(detached))
	}
}

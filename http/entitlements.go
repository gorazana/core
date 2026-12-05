package http

import (
	"context"
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/entitlement"
	"github.com/gorazana/core/module"
)

type moduleRoutes struct{ app foundation.Application }

// ModuleRoutes answers 404 for every route of a module that is disabled
// installation-wide or for the request's tenant. Routes are attributed to
// their module when core/module registers them; core routes always pass.
func ModuleRoutes(app foundation.Application) contractshttp.Middleware {
	return &moduleRoutes{app: app}
}

func (*moduleRoutes) Signature() string { return "core.module_routes" }

func (m *moduleRoutes) Handle(ctx contractshttp.Context) {
	enabled, err := moduleRouteEnabled(m.app, ctx, ctx.Request().Method(), ctx.Request().OriginPath())
	if err != nil {
		abort(ctx, UnavailableResponse(ctx), contractshttp.StatusServiceUnavailable)
		return
	}
	if !enabled {
		abort(ctx, NotFoundResponse(ctx), contractshttp.StatusNotFound)
		return
	}
	ctx.Request().Next()
}

// The router's empty OriginPath denotes an unmatched request (see
// IsAnonymousFallbackRead), not a registered route with unknown ownership.
// Still require a healthy finalized registry before allowing the native
// fallback; a nonempty pattern always requires actual captured ownership.
func moduleRouteEnabled(app foundation.Application, ctx context.Context, method, pattern string) (bool, error) {
	r, err := module.Of(app)
	if err != nil {
		return false, err
	}
	if pattern == "" {
		if _, err := r.NamedRoutes(); err != nil {
			return false, err
		}
		return true, nil
	}
	owner, err := r.RouteOwner(method, pattern)
	if err != nil {
		return false, err
	}
	return r.Enabled(ctx, owner), nil
}

type requireFeature struct {
	app     foundation.Application
	feature string
}

// RequireFeature refuses (403) a route whose feature is not entitled for the
// request's tenant (and user). It is checked in addition to the Gate, never
// instead. Without Licensing a feature has its catalogue default.
func RequireFeature(app foundation.Application, feature string) contractshttp.Middleware {
	return &requireFeature{app: app, feature: feature}
}

func (m *requireFeature) Signature() string { return "core.require_feature:" + m.feature }

func (m *requireFeature) Handle(ctx contractshttp.Context) {
	allowed, err := featureAllowed(m.app, ctx, m.feature)
	if err != nil || Unavailable(ctx) {
		abort(ctx, UnavailableResponse(ctx), contractshttp.StatusServiceUnavailable)
		return
	}
	if !allowed {
		abort(ctx, FailedResponse(ctx, contractshttp.StatusForbidden, Text(ctx, "core.error_feature", nil)), contractshttp.StatusForbidden)
		return
	}
	ctx.Request().Next()
}

func featureAllowed(app foundation.Application, ctx context.Context, key string) (allowed bool, err error) {
	defer func() {
		if recover() != nil {
			allowed, err = false, registryUnavailable(nil)
		}
	}()
	r, err := module.Of(app)
	if err != nil {
		return false, err
	}
	if err := r.Err(); err != nil {
		return false, registryUnavailable(err)
	}
	if _, err := r.NamedRoutes(); err != nil {
		return false, err
	}
	installed := false
	for _, binding := range app.Bindings() {
		if name, ok := binding.(string); ok && name == contracts.EntitlementsBinding {
			installed = true
			break
		}
	}
	if !installed {
		feature, known := entitlement.Features.Get(r, key)
		return known && feature.Default, nil
	}
	value, err := app.Make(contracts.EntitlementsBinding)
	if err != nil {
		return false, registryUnavailable(err)
	}
	service, ok := value.(contracts.Entitlements)
	if !ok || nilRuntimeValue(service) {
		return false, registryUnavailable(nil)
	}
	return service.Allows(ctx, key), nil
}

func abort(ctx contractshttp.Context, response contractshttp.Response, status int) {
	if err := response.Render(); err != nil {
		ctx.Request().Abort(contractshttp.StatusInternalServerError)
		return
	}
	ctx.Request().Abort(status)
}

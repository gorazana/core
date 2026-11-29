package http

import (
	contractshttp "github.com/goravel/framework/contracts/http"

	"github.com/gorazana/core/module"
)

type moduleRoutes struct{}

// ModuleRoutes answers 404 for every route of a module that is disabled
// installation-wide or for the request's tenant. Routes are attributed to
// their module when core/module registers them; core routes always pass.
func ModuleRoutes() contractshttp.Middleware { return &moduleRoutes{} }

func (*moduleRoutes) Signature() string { return "core.module_routes" }

func (*moduleRoutes) Handle(ctx contractshttp.Context) {
	if owner := module.RouteModule(ctx); owner != "" && !module.Enabled(ctx, owner) {
		abort(ctx, NotFoundResponse(ctx), contractshttp.StatusNotFound)
		return
	}
	ctx.Request().Next()
}

type requireFeature struct{ feature string }

// RequireFeature refuses (403) a route whose feature is not entitled for the
// request's tenant (and user). It is checked in addition to the Gate, never
// instead. Without Licensing a feature has its catalogue default.
func RequireFeature(feature string) contractshttp.Middleware {
	return &requireFeature{feature: feature}
}

func (m *requireFeature) Signature() string { return "core.require_feature:" + m.feature }

func (m *requireFeature) Handle(ctx contractshttp.Context) {
	if !module.Allows(ctx, m.feature) {
		abort(ctx, FailedResponse(ctx, contractshttp.StatusForbidden, Text(ctx, "core.error_feature", nil)), contractshttp.StatusForbidden)
		return
	}
	ctx.Request().Next()
}

func abort(ctx contractshttp.Context, response contractshttp.Response, status int) {
	if err := response.Render(); err != nil {
		ctx.Request().Abort(contractshttp.StatusInternalServerError)
		return
	}
	ctx.Request().Abort(status)
}

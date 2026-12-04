package controllers

import (
	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkfoundation "github.com/goravel/framework/foundation"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
)

func signInResponse(ctx contractshttp.Context) contractshttp.Response {
	if ctx.Err() != nil || corehttp.Unavailable(ctx) {
		return corehttp.UnavailableResponse(ctx)
	}
	location, err := loginLocation(frameworkfoundation.App)
	if err != nil {
		corehttp.ReportFailure(ctx, "Sign-in route", err)
		return corehttp.UnavailableResponse(ctx)
	}
	return corehttp.UnauthorizedResponse(ctx, corehttp.ResponseOptions{Redirect: location})
}

func loginLocation(app foundation.Application) (string, error) {
	routes, err := corehttp.ClientRoutes(app)
	if err != nil {
		return "", errs.Wrap(err, errs.Unavailable, "core.routes.auth_login_unavailable")
	}
	login, ok := routes["auth.login"]
	if !ok || login.Method != "GET" {
		return "", errs.New(errs.Unavailable, "core.routes.auth_login_unavailable", "core.errors.unavailable")
	}
	location, err := login.Build(nil, nil)
	if err != nil {
		return "", errs.Wrap(err, errs.Unavailable, "core.routes.auth_login_unavailable")
	}
	return location, nil
}

package controllers

import (
	"context"
	"errors"

	"github.com/goravel/framework/contracts/foundation"
	contractshttp "github.com/goravel/framework/contracts/http"
	frameworkfoundation "github.com/goravel/framework/foundation"
	corehttp "github.com/gorazana/core/http"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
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

// signedIn reports corehttp.ErrUnauthenticated for the anonymous actor the
// core.identity stage set, joined with an Unavailable error when identity
// could not be resolved. Store keys come from corehttp.PersonalAccount.
func signedIn(ctx context.Context) error {
	if corehttp.Unavailable(ctx) {
		return errors.Join(corehttp.ErrUnauthenticated, errs.New(errs.Unavailable, "core.service.unavailable", "core.errors.unavailable"))
	}
	actor := scope.From(ctx).Actor
	if actor.Kind == scope.Anonymous || actor.ID == 0 {
		return corehttp.ErrUnauthenticated
	}
	return nil
}

// personalStateUnavailable refuses a personal write for an actor that has no
// personal state, such as a support session (ADR-23 R59.9).
func personalStateUnavailable(ctx contractshttp.Context, back string) contractshttp.Response {
	corehttp.FlashStatus(ctx, corehttp.Text(ctx, "core.personal_state_unavailable", nil))
	if back == "" {
		return corehttp.ForbiddenResponse(ctx)
	}
	return corehttp.ForbiddenResponse(ctx, corehttp.ResponseOptions{Redirect: back})
}

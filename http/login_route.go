package http

import (
	"github.com/goravel/framework/contracts/foundation"
	"github.com/gorazana/core/kernel/errs"
)

// loginLocation reads the selected authentication provider's published route.
// Redirects cannot supply path parameters and must lead to a GET endpoint.
func loginLocation(app foundation.Application) (string, error) {
	routes, err := ClientRoutes(app)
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

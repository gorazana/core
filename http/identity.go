package http

import (
	"context"
	"errors"
	corecontracts "github.com/gorazana/core/contracts"
	coredatabase "github.com/gorazana/core/database"
	"github.com/gorazana/core/facades"
)

var ErrUnauthenticated = errors.New("authentication is required")

// UserID returns the validated identity of the request's realm. It resolves
// the CurrentIdentity port, so core needs no import of the module behind it.
// That adapter confirms the persisted account is active and the session still
// matches its credentials, memoised once per request.
func UserID(ctx context.Context) (uint, error) {
	return currentIdentity(ctx)
}

// LandlordUserID never accepts an identity from a tenant request.
func LandlordUserID(ctx context.Context) (uint, error) {
	if _, scoped := corecontracts.TenantScopeFrom(ctx); scoped {
		return 0, ErrUnauthenticated
	}
	return currentIdentity(ctx)
}

// currentIdentity returns ErrUnauthenticated for a request without a valid
// identity. When the store could not answer it returns ErrUnauthenticated
// joined with the cause (errors.Is matches corecontracts.ErrUnavailable
// too), marks the request and never signs anyone out: FailedResponse then
// answers 503 instead of redirecting to /login (PERF-F2). An already marked
// request is not resolved again.
func currentIdentity(ctx context.Context) (uint, error) {
	if ctx == nil {
		return 0, ErrUnauthenticated
	}
	if Unavailable(ctx) {
		return 0, errors.Join(ErrUnauthenticated, corecontracts.ErrUnavailable)
	}
	identity, ok := resolveIdentity()
	if !ok {
		return 0, ErrUnauthenticated
	}
	id, err := identity.UserID(ctx)
	if err != nil {
		if coredatabase.Aborted(ctx, err) || errors.Is(err, corecontracts.ErrUnavailable) {
			ReportFailure(ctx, "Identity", err)
			return 0, errors.Join(ErrUnauthenticated, err)
		}
		return 0, ErrUnauthenticated
	}
	if id == 0 {
		return 0, ErrUnauthenticated
	}
	return id, nil
}

// resolveIdentity resolves the CurrentIdentity port (a seam for tests).
var resolveIdentity = func() (corecontracts.CurrentIdentity, bool) {
	service, err := facades.App().Make(corecontracts.CurrentIdentityBinding)
	if err != nil {
		return nil, false
	}
	identity, ok := service.(corecontracts.CurrentIdentity)
	return identity, ok
}

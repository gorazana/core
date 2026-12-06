package http

import (
	"context"
	"errors"
	"testing"

	contractshttp "github.com/goravel/framework/contracts/http"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	coredatabase "github.com/gorazana/core/database"
	kernelerrs "github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testing/fakes"
)

// headerSession adapts the fake to a test request: X-Test-Session carries
// the fake session token.
type headerSession struct {
	inner security.Identity
	calls int
}

func (h *headerSession) Authenticate(ctx context.Context, req security.Request) (scope.Actor, error) {
	h.calls++
	return h.inner.Authenticate(ctx, &securityfake.Request{Values: map[string]string{securityfake.SessionKey: req.Header("X-Test-Session")}})
}

type identityCase struct {
	store    *securityfake.Store
	provider *headerSession
	stage    *identity
}

func newIdentityCase(t *testing.T, bound bool) identityCase {
	t.Helper()
	app := fakes.App(t, fakes.Open())
	c := identityCase{store: securityfake.NewStore()}
	c.provider = &headerSession{inner: securityfake.NewIdentity(c.store)}
	if bound {
		app.Instance(security.IdentityBinding, c.provider)
		app.Instance(security.PermissionsBinding, securityfake.NewPermissions(c.store))
	}
	c.stage = &identity{app: app, anonymous: func(contractshttp.Context) bool { return false }}
	return c
}

func (c identityCase) run(t *testing.T, tenant scope.TenantID, token string) (contractshttp.Context, *coredatabase.RequestFailures) {
	t.Helper()
	ctx := scopeRequest(t)
	request, failures := coredatabase.WithRequestFailures(ctx.Context())
	ctx.WithContext(scope.With(request, scope.Scope{Tenant: tenant, Actor: scope.Actor{ID: 99, Kind: scope.System}}))
	ctx.Request().Origin().Header.Set("X-Test-Session", token)
	c.stage.Handle(ctx)
	return ctx, failures
}

func sessionToken(req *securityfake.Request) string { return req.Values[securityfake.SessionKey] }

func TestIdentityStageSetsTheAuthenticatedActor(t *testing.T) {
	c := newIdentityCase(t, true)
	user := c.store.Account(1, "Ada", "ada@example.test")
	ctx, failures := c.run(t, 1, sessionToken(c.store.SignIn(1, user.ID)))
	if got := scope.From(ctx); got.Actor != user || got.Tenant != 1 || failures.Err() != nil {
		t.Fatalf("scope = %+v, marked %v", got, failures.Err())
	}
}

func TestIdentityStageNeverCarriesASessionAcrossTenants(t *testing.T) {
	c := newIdentityCase(t, true)
	user := c.store.Account(2, "Ada", "ada@example.test")
	ctx, failures := c.run(t, 1, sessionToken(c.store.SignIn(2, user.ID)))
	if got := scope.From(ctx).Actor; got != (scope.Actor{}) || failures.Err() != nil {
		t.Fatalf("tenant B session on tenant A = %+v, marked %v", got, failures.Err())
	}
}

func TestIdentityStageUnavailableMarksTheRequestWithoutSigningOut(t *testing.T) {
	captureWarnings(t)
	c := newIdentityCase(t, true)
	user := c.store.Account(1, "Ada", "ada@example.test")
	token := sessionToken(c.store.SignIn(1, user.ID))
	c.store.Fail(&pgconn.PgError{Code: "57P03"})
	ctx, failures := c.run(t, 1, token)
	if got := scope.From(ctx).Actor; got != (scope.Actor{}) || failures.Err() == nil || !Unavailable(ctx) {
		t.Fatalf("outage: actor %+v, marked %v", got, failures.Err())
	}
	if _, err := signedIn(ctx); !errors.Is(err, ErrUnauthenticated) || kernelerrs.KindOf(err) != kernelerrs.Unavailable {
		t.Fatalf("protected readers see %v, want unauthenticated and unavailable", err)
	}
}

func TestIdentityStageUnauthenticatedIsAnonymousAndUnmarked(t *testing.T) {
	c := newIdentityCase(t, true)
	ctx, failures := c.run(t, 1, "")
	if got := scope.From(ctx).Actor; got != (scope.Actor{}) || failures.Err() != nil {
		t.Fatalf("no session: %+v, marked %v", got, failures.Err())
	}
	if _, err := signedIn(ctx); !errors.Is(err, ErrUnauthenticated) || kernelerrs.KindOf(err) == kernelerrs.Unavailable {
		t.Fatalf("sign-out reads as %v", err)
	}
}

func TestIdentityStageMarksValidatedBearerAsService(t *testing.T) {
	c := newIdentityCase(t, true)
	user := c.store.Account(1, "Ada", "ada@example.test")
	ctx := scopeRequest(t)
	ctx.WithContext(scope.WithTenant(ctx.Context(), 1))
	ctx.WithValue(bearerKey{}, "synthetic-credential-prefix")
	ctx.Request().Origin().Header.Set("X-Test-Session", sessionToken(c.store.SignIn(1, user.ID)))
	c.stage.Handle(ctx)
	if got := scope.From(ctx).Actor; got.ID != user.ID || got.Kind != scope.Service {
		t.Fatalf("bearer actor = %+v", got)
	}
}

func TestIdentityStageOpenModeRunsAsSystem(t *testing.T) {
	c := newIdentityCase(t, false)
	ctx, _ := c.run(t, 0, "")
	if got := scope.From(ctx).Actor; got != (scope.Actor{Kind: scope.System}) || c.provider.calls != 0 {
		t.Fatalf("open mode actor = %+v", got)
	}
}

func TestIdentityStageAnonymousReadNeverAuthenticates(t *testing.T) {
	c := newIdentityCase(t, true)
	c.stage.anonymous = func(contractshttp.Context) bool { return true }
	ctx, _ := c.run(t, 1, "s1")
	if got := scope.From(ctx).Actor; got != (scope.Actor{}) || c.provider.calls != 0 {
		t.Fatalf("anonymous read: %+v after %d calls", got, c.provider.calls)
	}
}

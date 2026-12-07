package http

import (
	"context"
	"errors"
	"testing"

	"github.com/goravel/framework/contracts/foundation"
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

type fixedIdentity struct{ actor scope.Actor }

func (f fixedIdentity) Authenticate(context.Context, security.Request) (scope.Actor, error) {
	return f.actor, nil
}

func TestIdentityStageTreatsSystemFromAProviderAsAnonymous(t *testing.T) {
	logged := 0
	previous := logInvalidKind
	invalidKindLogged.Store(false)
	logInvalidKind = func(foundation.Application, scope.ActorKind) { logged++ }
	t.Cleanup(func() { logInvalidKind = previous; invalidKindLogged.Store(false) })
	for _, kind := range []scope.ActorKind{scope.System, scope.System, scope.ActorKind(42)} {
		c := newIdentityCase(t, true)
		c.stage.app.Instance(security.IdentityBinding, fixedIdentity{scope.Actor{Kind: kind, ID: 3}})
		ctx, failures := c.run(t, 1, "")
		if got := scope.From(ctx).Actor; got != (scope.Actor{}) || failures.Err() != nil {
			t.Fatalf("kind %d: actor %+v, marked %v", kind, got, failures.Err())
		}
		if _, err := signedIn(ctx); !errors.Is(err, ErrUnauthenticated) {
			t.Fatalf("kind %d reads as signed in: %v", kind, err)
		}
	}
	if logged != 1 {
		t.Fatalf("invalid_actor_kind logged %d times, want once per process", logged)
	}
}

func TestIdentityStageKeepsSupportAndServiceAndBearerOnlyRewritesUsers(t *testing.T) {
	for _, tc := range []struct {
		actor  scope.Actor
		bearer bool
		want   scope.Actor
	}{
		{scope.Actor{Kind: scope.Support, ID: 7}, false, scope.Actor{Kind: scope.Support, ID: 7}},
		{scope.Actor{Kind: scope.Support, ID: 7}, true, scope.Actor{Kind: scope.Support, ID: 7}},
		{scope.Actor{Kind: scope.Service, ID: 9}, false, scope.Actor{Kind: scope.Service, ID: 9}},
		{scope.Actor{Kind: scope.User, ID: 5}, true, scope.Actor{Kind: scope.Service, ID: 5}},
	} {
		c := newIdentityCase(t, true)
		c.stage.app.Instance(security.IdentityBinding, fixedIdentity{tc.actor})
		ctx := scopeRequest(t)
		ctx.WithContext(scope.WithTenant(ctx.Context(), 1))
		if tc.bearer {
			ctx.WithValue(bearerKey{}, "synthetic-credential-prefix")
		}
		c.stage.Handle(ctx)
		if got := scope.From(ctx).Actor; got != tc.want {
			t.Fatalf("%+v (bearer %v) = %+v; want %+v", tc.actor, tc.bearer, got, tc.want)
		}
	}
}

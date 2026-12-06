package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// Tenants used by every suite. Realm isolation is proved between them and the
// installation (tenant 0).
const (
	TenantA scope.TenantID = 1
	TenantB scope.TenantID = 2
)

// In returns ctx with tenant and actor in scope.
func In(ctx context.Context, tenant scope.TenantID, actor scope.Actor) context.Context {
	return scope.WithActor(scope.WithTenant(ctx, tenant), actor)
}

// IdentityFixture adapts an Identity provider to the suite. Each call of the
// suite's factory returns independent storage.
type IdentityFixture interface {
	Identity() security.Identity
	// SignIn creates an active account in tenant's realm and returns a
	// request carrying a valid session for it.
	SignIn(t *testing.T, tenant scope.TenantID) security.Request
	// Deactivate makes the account behind req inactive.
	Deactivate(t *testing.T, tenant scope.TenantID, req security.Request)
	// Fail makes the provider's store unable to answer.
	Fail(t *testing.T)
}

// Identity runs the Identity contract suite.
func Identity(t *testing.T, newFixture func(t *testing.T) IdentityFixture) {
	t.Helper()
	t.Run("no credentials are unauthenticated", func(t *testing.T) {
		f := newFixture(t)
		_, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), TenantA), emptyRequest{})
		wantKind(t, err, errs.Unauthenticated)
	})
	t.Run("a valid session is a signed-in user", func(t *testing.T) {
		f := newFixture(t)
		req := f.SignIn(t, TenantA)
		actor, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), TenantA), req)
		if err != nil || actor.Kind != scope.User || actor.ID == 0 {
			t.Fatalf("Authenticate = %+v, %v; want a user with an id", actor, err)
		}
	})
	t.Run("a session never crosses realms", func(t *testing.T) {
		f := newFixture(t)
		req := f.SignIn(t, TenantA)
		for _, other := range []scope.TenantID{TenantB, 0} {
			actor, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), other), req)
			if actor != (scope.Actor{}) {
				t.Fatalf("tenant %d accepted tenant %d's session as %+v", other, TenantA, actor)
			}
			wantKind(t, err, errs.Unauthenticated)
		}
		installation := f.SignIn(t, 0)
		_, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), TenantA), installation)
		wantKind(t, err, errs.Unauthenticated)
	})
	t.Run("an inactive account is unauthenticated", func(t *testing.T) {
		f := newFixture(t)
		req := f.SignIn(t, TenantA)
		f.Deactivate(t, TenantA, req)
		_, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), TenantA), req)
		wantKind(t, err, errs.Unauthenticated)
	})
	t.Run("a store failure is unavailable", func(t *testing.T) {
		f := newFixture(t)
		req := f.SignIn(t, TenantA)
		f.Fail(t)
		_, err := f.Identity().Authenticate(scope.WithTenant(t.Context(), TenantA), req)
		wantKind(t, err, errs.Unavailable)
	})
}

type emptyRequest struct{}

func (emptyRequest) Host() string          { return "" }
func (emptyRequest) Header(string) string  { return "" }
func (emptyRequest) Cookie(string) string  { return "" }
func (emptyRequest) Session(string) string { return "" }

func wantKind(t *testing.T, err error, kind errs.Kind) {
	t.Helper()
	var typed *errs.Error
	if err == nil || !errors.As(err, &typed) || errs.KindOf(err) != kind {
		t.Fatalf("error = %v (kind %v); want a *errs.Error of kind %v", err, errs.KindOf(err), kind)
	}
}

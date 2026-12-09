package fakeauth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/testdata/fakeauth"
)

func TestWorkspaceProfilesStayActiveAndRealmScoped(t *testing.T) {
	f := fakeauth.New()
	const email = "shared@fakeauth.test"
	f.PutLandlord(security.Account{ID: 1, Name: "Landlord", Email: email, Active: true})
	for _, tc := range []struct {
		tenant uint
		name   string
	}{{7, "First tenant"}, {8, "Second tenant"}} {
		owner, err := f.Accounts().Invite(scoped(tc.tenant), security.Invitation{Name: tc.name, Email: email, Owner: true})
		if err != nil {
			t.Fatal(err)
		}
		if err := f.Accept(scoped(tc.tenant), owner.Account); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		ctx  context.Context
		name string
	}{{context.Background(), "Landlord"}, {scoped(7), "First tenant"}, {scoped(8), "Second tenant"}} {
		actor, err := f.Find(tc.ctx, 1)
		if err != nil || actor == nil || actor.Name != tc.name || actor.Email != email || len(actor.Roles) != 0 {
			t.Fatalf("profile for %s: %+v %v", tc.name, actor, err)
		}
		actor.Name = "Changed outside fixture"
		actor, err = f.FindByEmail(tc.ctx, " SHARED@FAKEAUTH.TEST ")
		if err != nil || actor == nil || actor.Name != tc.name {
			t.Fatalf("email lookup or projection alias: %+v %v", actor, err)
		}
		if allowed, err := f.Allows(scope.WithActor(tc.ctx, scope.Actor{ID: 1, Kind: scope.User}), "example.items.view"); err != nil || allowed {
			t.Fatalf("profile implicitly granted ability: %t %v", allowed, err)
		}
	}
	if actor, err := f.Find(scoped(7), fakeauth.OperatorID); err != nil || actor != nil {
		t.Fatalf("landlord ID crossed into tenant: %+v %v", actor, err)
	}
	if actor, err := f.FindByEmail(scoped(7), fakeauth.OperatorEmail); err != nil || actor != nil {
		t.Fatalf("landlord email crossed into tenant: %+v %v", actor, err)
	}
	f.PutLandlord(security.Account{ID: 1, Name: "Inactive", Email: email})
	if actor, err := f.Find(context.Background(), 1); err != nil || actor != nil {
		t.Fatalf("inactive profile exposed: %+v %v", actor, err)
	}
	if actor, err := f.FindByEmail(context.Background(), email); err != nil || actor != nil {
		t.Fatalf("inactive email exposed: %+v %v", actor, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if actor, err := f.Find(ctx, 41); actor != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled profile: %+v %v", actor, err)
	}
	if actor, err := f.FindByEmail(ctx, fakeauth.OperatorEmail); actor != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled email: %+v %v", actor, err)
	}
}

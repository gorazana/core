package contracts

import (
	"context"
	"testing"
)

func TestHelpActorCheckContext(t *testing.T) {
	ctx := WithTenantScope(context.Background(), TenantScope{TenantID: 7, Connection: "synthetic"})
	a := NewHelpActor(3, 7, HelpTenantAdmin, []string{"access.users.create", "access.users.invite"}, []string{"access"})
	if err := a.CheckContext(ctx, "access", HelpTenantAdmin, "access.users.create", "access.users.invite"); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		ctx       context.Context
		owner     string
		audience  HelpAudience
		abilities []string
	}{
		{nil, "access", HelpTenantAdmin, nil}, {context.Background(), "access", HelpTenantAdmin, nil},
		{WithTenantScope(context.Background(), TenantScope{TenantID: 8, Connection: "synthetic"}), "access", HelpTenantAdmin, nil},
		{ctx, "disabled", HelpTenantAdmin, nil}, {ctx, "access", HelpMember, nil}, {ctx, "access", HelpTenantAdmin, []string{"access.roles.create"}},
	} {
		if err := a.CheckContext(test.ctx, test.owner, test.audience, test.abilities...); err == nil {
			t.Fatal("accepted invalid callback context", test)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := a.CheckContext(cancelled, "access", HelpTenantAdmin); err != context.Canceled {
		t.Fatal(err)
	}
	p := NewHelpActor(3, 0, HelpPlatformOperator, []string{"tenancy.tenants.update"}, []string{"tenancy"})
	if err := p.CheckContext(context.Background(), "tenancy", HelpPlatformOperator, "tenancy.tenants.update"); err != nil {
		t.Fatal(err)
	}
	if err := p.CheckContext(ctx, "tenancy", HelpPlatformOperator); err == nil {
		t.Fatal("platform accepted tenant context")
	}
}

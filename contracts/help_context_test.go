package contracts

import (
	"context"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"
)

func TestHelpActorCheckContext(t *testing.T) {
	ctx := kernelscope.WithTenant(context.Background(), kernelscope.TenantID(7))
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
		{kernelscope.WithTenant(context.Background(), kernelscope.TenantID(8)), "access", HelpTenantAdmin, nil},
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

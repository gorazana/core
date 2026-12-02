package http

import (
	"context"
	"reflect"
	"testing"

	kernelscope "github.com/gorazana/core/kernel/scope"

	"github.com/goravel/framework/foundation"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	"github.com/gorazana/core/contracts"
)

type workspaceTenantReader struct {
	contracts.WorkspaceTenants
	list  []contracts.WorkspaceTenant
	calls int
	ctx   context.Context
	actor uint
}

func (r *workspaceTenantReader) ForUser(ctx context.Context, actor uint) ([]contracts.WorkspaceTenant, error) {
	r.calls++
	r.ctx, r.actor = ctx, actor
	return r.list, nil
}

func TestWorkspaceTenantsSkipLandlordLookupAndPayload(t *testing.T) {
	original := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	directory := &workspaceTenantReader{list: make([]contracts.WorkspaceTenant, 2000)}
	app.EXPECT().Make(contracts.WorkspaceTenantsBinding).Return(directory, nil).Maybe()

	list, current := tenants(t.Context(), 42)
	if directory.calls != 0 || list != nil || current != nil {
		t.Fatalf("landlord lookup returned %d destinations after %d reads", len(list), directory.calls)
	}
	app.AssertNotCalled(t, "Make", contracts.WorkspaceTenantsBinding)
	view := BuildShellView(&WorkspaceShell{Realm: RealmPlatform, Tenants: list, Tenant: current})
	if len(view.Tenants) != 0 || view.Tenant != nil || view.CanSwitch {
		t.Fatalf("landlord tenant payload = %#v", view)
	}
}

func TestWorkspaceTenantsKeepTrustedScopeAndAuthorizedDestinations(t *testing.T) {
	original := foundation.App
	app := mocksfoundation.NewApplication(t)
	foundation.App = app
	t.Cleanup(func() { foundation.App = original })
	directory := &workspaceTenantReader{list: []contracts.WorkspaceTenant{
		{ID: 7, Name: "Current tenant", Current: true, Href: "https://current.example.test/dashboard"},
		{ID: 9, Name: "Authorized destination", Href: "https://destination.example.test/dashboard"},
	}}
	app.EXPECT().Make(contracts.WorkspaceTenantsBinding).Return(directory, nil).Once()
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(7))

	list, current := tenants(ctx, 42)
	if directory.calls != 1 || directory.ctx != ctx || directory.actor != 42 {
		t.Fatalf("tenant lookup lost its trusted context or actor: %#v", directory)
	}
	if !reflect.DeepEqual(list, directory.list) || current == nil || *current != directory.list[0] {
		t.Fatalf("authorized destinations = %#v, current = %#v", list, current)
	}
}

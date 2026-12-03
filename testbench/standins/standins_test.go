package standins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

func TestOnlyDeclaredPermissionsBelongToOneIdentity(t *testing.T) {
	f := NewIdentity([]string{"invoices.items.view"})
	for _, c := range []struct {
		id         uint
		permission string
		want       bool
	}{{UserID, "invoices.items.view", true}, {UserID, "invoices.items.edit", false}, {UserID + 1, "invoices.items.view", false}, {0, "invoices.items.view", false}} {
		got, err := f.Allows(t.Context(), c.id, c.permission)
		if err != nil || got != c.want {
			t.Fatalf("%+v: %v %v", c, got, err)
		}
	}
	if err := f.SeedLandlordPermissions(t.Context(), "invoices", []security.Permission{{Name: "invoices.items.edit"}}); err != nil {
		t.Fatal(err)
	}
	if allowed, _ := f.Allows(t.Context(), UserID, "invoices.items.edit"); allowed {
		t.Fatal("catalogue installation granted permission")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.UserID(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("identity ignored cancellation: %v", err)
	}
}
func TestTenantRequiresTheOneFixedScope(t *testing.T) {
	fixture := Tenant{Connection: "sqlite"}
	if _, _, err := fixture.EnterTenant(t.Context(), OrganisationID+1); !errors.Is(err, contracts.ErrTenantUnavailable) {
		t.Fatal(err)
	}
	ctx, release, err := fixture.EnterTenant(t.Context(), OrganisationID)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || uint(scope.Tenant) != OrganisationID {
		t.Fatal(scope)
	}
	for _, ctx := range []context.Context{t.Context(), kernelscope.WithTenant(t.Context(), kernelscope.TenantID(2)), kernelscope.WithTenant(t.Context(), 0)} {
		if _, err := fixture.TenantDatabase(ctx); err == nil {
			t.Fatal("foreign or unscoped database accepted")
		}
	}
	if _, err := (Tenant{}).TenantDatabase(ctx); err == nil {
		t.Fatal("unconfigured physical store accepted")
	}
}
func TestFixturesRequireExplicitBenchOwnershipAndProcess(t *testing.T) {
	app := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(app, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(ConfigName, `{"bindings":["security.current_identity"],"permissions":[]}`)
	t.Setenv(EnableEnv, "1")
	if _, err := load(app); err == nil {
		t.Fatal("fixture accepted unmarked app")
	}
	write(MarkerName, MarkerValue)
	t.Setenv(EnableEnv, "")
	if _, err := load(app); err == nil {
		t.Fatal("fixture activated outside bench command")
	}
	t.Setenv(EnableEnv, "1")
	if _, err := load(app); err != nil {
		t.Fatal(err)
	}
	write(ConfigName, `{"bindings":["database.sql"],"permissions":[]}`)
	if _, err := load(app); err == nil {
		t.Fatal("fixture claimed arbitrary binding")
	}
}
func TestTenantScopeOnlyOnOwnedRequestPaths(t *testing.T) {
	c := Config{TenantRoutes: []string{"/orders", "/api/orders"}}
	for path, want := range map[string]bool{"/orders": true, "/orders/123": true, "/api/orders": true, "/invoices": false, "/ordersummary": false, "/login": false, "/": false} {
		if got := c.scopedRequest(path); got != want {
			t.Fatalf("scope %q = %v", path, got)
		}
	}
	if !(Config{Bindings: []string{contracts.TenantDatabaseProviderBinding}}).OwnsDatabase() {
		t.Fatal("database-only fixture did not own migration")
	}
	if (Config{Bindings: []string{contracts.TenantOperationsBinding}}).OwnsDatabase() {
		t.Fatal("operations-only fixture claimed another provider's database")
	}
}

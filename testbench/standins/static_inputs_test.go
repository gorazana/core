package standins

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
)

func benchServices(t *testing.T, app *standinApplication) (security.Permissions, security.Catalogue) {
	t.Helper()
	permissions, err := app.Make(security.PermissionsBinding)
	if err != nil {
		t.Fatal(err)
	}
	catalogue, err := app.Make(security.CatalogueBinding)
	if err != nil {
		t.Fatal(err)
	}
	return permissions.(security.Permissions), catalogue.(security.Catalogue)
}

func benchActor(ctx context.Context, tenant kernelscope.TenantID, id uint) context.Context {
	return kernelscope.WithActor(kernelscope.WithTenant(ctx, tenant), kernelscope.Actor{ID: kernelscope.ActorID(id), Kind: kernelscope.User})
}

var benchSecurity = []string{security.IdentityBinding, security.PermissionsBinding, security.CatalogueBinding}

func TestConfiguredBenchGrantsOnlyFinalizedRealPackageDeclarations(t *testing.T) {
	markedStandinBench(t)
	descriptor := Module(Config{Capabilities: benchSecurity, Packages: []string{"invoices", "orders"}})
	app := standinConfiguredApplication(t, "testing")
	registry := module.NewRegistry(standinCoreModule(), descriptor, standinPermissionModule("invoices"), standinPermissionModule("orders"), standinPermissionModule("outside"))
	module.Bind(app, registry)
	for _, provider := range registry.Providers(app.cfg) {
		provider.Register(app)
	}
	if err := registry.Err(); err != nil {
		t.Fatal(err)
	}
	permissions, catalogue := benchServices(t, app)
	for _, declaration := range []struct {
		owner      string
		permission security.Permission
	}{
		{"invoices", security.Permission{Name: "invoices.items.view", Label: "View invoices"}},
		{"invoices", security.Permission{Name: "invoices.settings.manage", Label: "Installation settings", Available: security.InstallationOnly}},
		{"orders", security.Permission{Name: "orders.items.view", Label: "View orders", Available: security.Everywhere}},
		{"outside", security.Permission{Name: "outside.items.view", Label: "Outside package"}},
		{"core", security.Permission{Name: "core.settings.manage", Label: "Core permission"}},
		{Key, security.Permission{Name: Key + ".settings.manage", Label: "Stand-in permission"}},
	} {
		security.Declarations.Add(module.For(app, declaration.owner), declaration.permission)
	}
	if allowed, err := permissions.Allows(benchActor(t.Context(), 0, UserID), "invoices.items.view"); allowed || !errs.Is(err, "core.modules.not_finalized") {
		t.Fatalf("grant was read before Finalize: %t, %v", allowed, err)
	}
	security.Declarations.Add(module.For(app, "invoices"), security.Permission{Name: "invoices.items.export", Label: "Declared before Finalize"})
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	for _, tenant := range []kernelscope.TenantID{0, kernelscope.TenantID(OrganisationID)} {
		for name, want := range map[string]bool{
			"invoices.items.view": true, "invoices.items.export": true, "invoices.settings.manage": true, "orders.items.view": true,
			"outside.items.view": false, "core.settings.manage": false, Key + ".settings.manage": false,
		} {
			if allowed, err := permissions.Allows(benchActor(t.Context(), tenant, UserID), name); err != nil || allowed != want {
				t.Errorf("tenant %d: configured declaration %s = %t, %v; want %t", tenant, name, allowed, err, want)
			}
			if allowed, err := permissions.Allows(benchActor(t.Context(), tenant, UserID+1), name); err != nil || allowed {
				t.Errorf("grant escaped the one test user for %s: %t, %v", name, allowed, err)
			}
		}
	}
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	if _, err := catalogue.Sync(ctx, "invoices", []security.Permission{{Name: "invoices.items.view", Label: "View invoices"}, {Name: "invoices.items.seeded", Label: "Seeded"}}); err != nil {
		t.Fatal(err)
	}
	if allowed, err := permissions.Allows(benchActor(t.Context(), kernelscope.TenantID(OrganisationID), UserID), "invoices.items.seeded"); err != nil || allowed {
		t.Errorf("catalogue sync added a grant: %t, %v", allowed, err)
	}
	if pruned, err := catalogue.Prune(ctx, "invoices", nil, true); err != nil || pruned.Permissions != 2 {
		t.Fatalf("configured permission prune = %+v, %v", pruned, err)
	}
	if allowed, err := permissions.Allows(benchActor(t.Context(), kernelscope.TenantID(OrganisationID), UserID), "invoices.items.view"); err != nil || allowed {
		t.Fatalf("grant snapshot resurrected a pruned permission: %t, %v", allowed, err)
	}
	if allowed, err := permissions.Allows(benchActor(t.Context(), kernelscope.TenantID(OrganisationID), UserID), "orders.items.view"); err != nil || !allowed {
		t.Fatalf("pruning crossed a real package boundary: %t, %v", allowed, err)
	}
}

func TestConfiguredBenchPruneBeforeFirstPermissionCheckDoesNotRestoreGrant(t *testing.T) {
	markedStandinBench(t)
	descriptor := Module(Config{Capabilities: benchSecurity, Packages: []string{"invoices"}})
	app := standinConfiguredApplication(t, "testing")
	registry := module.NewRegistry(standinCoreModule(), descriptor, standinPermissionModule("invoices"))
	module.Bind(app, registry)
	for _, provider := range registry.Providers(app.cfg) {
		provider.Register(app)
	}
	security.Declarations.Add(module.For(app, "invoices"), security.Permission{Name: "invoices.items.view", Label: "View invoices"})
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	permissions, catalogue := benchServices(t, app)
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	if count, err := catalogue.Sync(ctx, "invoices", security.Declarations.ByOwner(registry, "invoices")); err != nil || count != 1 {
		t.Fatalf("installation = %d, %v", count, err)
	}
	if pruned, err := catalogue.Prune(ctx, "invoices", nil, true); err != nil || pruned.Permissions != 1 {
		t.Fatalf("prune before grant lookup = %+v, %v", pruned, err)
	}
	if allowed, err := permissions.Allows(benchActor(t.Context(), kernelscope.TenantID(OrganisationID), UserID), "invoices.items.view"); err != nil || allowed {
		t.Fatalf("first grant lookup restored a pruned permission: %t, %v", allowed, err)
	}
}

func TestBenchIdentitySignsInTheDeveloperAndHonoursCancellation(t *testing.T) {
	bench := NewBench(nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := bench.Authenticate(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("identity ignored cancellation: %v", err)
	}
}

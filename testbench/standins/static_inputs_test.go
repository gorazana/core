package standins

import (
	"context"
	"errors"
	"testing"

	frameworkhttp "github.com/goravel/framework/contracts/http"
	"github.com/goravel/framework/contracts/route"
	mockshttp "github.com/goravel/framework/mocks/http"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/http/pipeline"
	"github.com/gorazana/core/kernel/errs"
	kernelscope "github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/module"
	"github.com/stretchr/testify/mock"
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

type standinRoutes struct {
	route.Route
	routes []frameworkhttp.Info
}

func (r *standinRoutes) GetRoutes() []frameworkhttp.Info { return r.routes }

func TestTenantScopeOnlyOnOwnedRequestPaths(t *testing.T) {
	markedStandinBench(t)
	descriptor := Module(Config{Capabilities: []string{contracts.TenantDatabaseProviderBinding}, Packages: []string{"orders", "invoices"}, TenantPackages: []string{"orders"}})
	app := standinConfiguredApplication(t, "testing")
	router := &standinRoutes{}
	app.router = router
	registry := module.NewRegistry(standinCoreModule(), descriptor, standinPermissionModule("orders"), standinPermissionModule("invoices"))
	module.Bind(app, registry)
	for _, provider := range registry.Providers(app.cfg) {
		provider.Register(app)
	}
	for _, owner := range []string{"orders", "invoices"} {
		pipeline.Routes.Add(module.For(app, owner), func(route.Router) {
			paths := []string{"/orders", "/orders/{id}", "/api/orders"}
			if owner == "invoices" {
				paths = []string{"/invoices", "/orders/shared", "/ordersummary", "/login", "/"}
			}
			for _, path := range paths {
				router.routes = append(router.routes, frameworkhttp.Info{Method: "GET|HEAD", Path: path})
			}
		})
	}
	pipeline.RouteRules.Add(module.For(app, "orders"), pipeline.RouteRule{Method: "GET", Path: "/api/orders", Public: true})
	for _, register := range pipeline.Routes.All(registry) {
		register(router)
	}
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	middleware := pipeline.Middleware.All(registry)[0].Handler
	for _, tc := range []struct {
		method, pattern string
		initial, want   kernelscope.TenantID
	}{
		{"GET", "/orders", 0, 1}, {"GET", "/orders/{id}", 0, 1}, {"HEAD", "/orders/:id", 0, 1}, {"GET", "/api/orders", 0, 1},
		{"GET", "/invoices", 0, 0}, {"GET", "/orders/shared", 0, 0}, {"GET", "/ordersummary", 0, 0}, {"GET", "/login", 0, 0}, {"GET", "/", 0, 0},
		{"GET", "/orders/unregistered", 0, 0}, {"POST", "/orders", 0, 0}, {"GET", "/orders", 7, 7},
	} {
		t.Run(tc.method+" "+tc.pattern, func(t *testing.T) {
			current := kernelscope.With(t.Context(), kernelscope.Scope{Tenant: tc.initial, Locale: "fr", Actor: kernelscope.Actor{Kind: kernelscope.User, ID: 9}})
			ctx := mockshttp.NewContext(t)
			ctx.EXPECT().Value(mock.Anything).RunAndReturn(func(key any) any { return current.Value(key) }).Maybe()
			ctx.EXPECT().Context().RunAndReturn(func() context.Context { return current }).Maybe()
			ctx.EXPECT().WithContext(mock.Anything).Run(func(next context.Context) { current = next }).Maybe()
			request := mockshttp.NewContextRequest(t)
			ctx.EXPECT().Request().Return(request).Maybe()
			request.EXPECT().Method().Return(tc.method).Once()
			request.EXPECT().OriginPath().Return(tc.pattern).Once()
			request.EXPECT().Next().Once()
			middleware.Handle(ctx)
			got := kernelscope.From(current)
			if got.Tenant != tc.want || got.Locale != "fr" || got.Actor.ID != 9 {
				t.Fatalf("captured route ownership produced scope %+v; tenant want %d", got, tc.want)
			}
		})
	}
	if _, err := registry.RouteOwner("GET", "/orders/unregistered"); !errs.Is(err, "core.routes.unknown_owner") {
		t.Fatalf("unknown route did not retain core's fail-closed owner result: %v", err)
	}
}

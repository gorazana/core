package fakeauth_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/testdata/fakeauth"
)

func scoped(id uint) context.Context {
	return contracts.WithTenantScope(context.Background(), contracts.TenantScope{TenantID: id, Connection: "synthetic"})
}

func provision(t *testing.T, f *fakeauth.Fixture, ctx context.Context) uint {
	t.Helper()
	id, _, err := f.ProvisionOwner(ctx, contracts.TenantOwnerInput{Name: "Synthetic owner", Email: "owner@fakeauth.test", Password: "test-only-password"})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestLandlordDirectoryPreservesStatusAndOmitsDeletedAccounts(t *testing.T) {
	f := fakeauth.New()
	f.PutLandlord(contracts.LandlordAccount{ID: fakeauth.SecondID, Name: "Inactive", Email: fakeauth.SecondEmail, Status: "inactive"})
	f.PutLandlord(contracts.LandlordAccount{ID: 43, Name: "Unknown status", Email: "unknown@fakeauth.test"})
	accounts, err := f.LandlordAccountsByID(scoped(7), []uint{0, 41, 41, 42, 43, 999})
	if err != nil || len(accounts) != 3 || accounts[42].Status != "inactive" || accounts[43].Status != "" {
		t.Fatalf("directory: %+v %v", accounts, err)
	}
	accounts[41] = contracts.LandlordAccount{ID: 41, Status: "inactive"}
	if id, err := f.LandlordUserID(context.Background(), " OPERATOR@FAKEAUTH.TEST "); err != nil || id != 41 {
		t.Fatalf("landlord lookup or returned-map aliasing: %d %v", id, err)
	}
	for _, email := range []string{fakeauth.SecondEmail, "unknown@fakeauth.test", "missing@fakeauth.test"} {
		if _, err := f.LandlordUserID(context.Background(), email); !errors.Is(err, contracts.ErrLandlordAccountNotFound) {
			t.Fatalf("inactive/unknown lookup %q: %v", email, err)
		}
	}
	f.DeleteLandlord(41)
	accounts, err = f.LandlordAccountsByID(context.Background(), []uint{41})
	if err != nil || len(accounts) != 0 {
		t.Fatalf("deleted account retained: %+v %v", accounts, err)
	}
}

func TestIdentityAndGrantsStayInTheirIssuedRealm(t *testing.T) {
	f := fakeauth.New()
	landlord := f.WithIdentity(context.Background(), 41)
	if id, err := f.UserID(landlord); err != nil || id != 41 {
		t.Fatalf("landlord identity: %d %v", id, err)
	}
	if id, err := fakeauth.New().UserID(landlord); err != nil || id != 0 {
		t.Fatalf("foreign fixture claim accepted: %d %v", id, err)
	}
	if id, _ := f.UserID(contracts.WithTenantScope(landlord, contracts.TenantScope{TenantID: 7, Connection: "synthetic"})); id != 0 {
		t.Fatal("landlord claim crossed into tenant")
	}
	for _, ctx := range []context.Context{context.Background(), scoped(7), f.WithIdentity(context.Background(), 999)} {
		if id, err := f.UserID(ctx); err != nil || id != 0 {
			t.Fatalf("unissued/unknown identity: %d %v", id, err)
		}
	}
	id := provision(t, f, scoped(7))
	provision(t, f, scoped(8))
	tenantClaim := f.WithTenantIdentity(context.Background(), 7, id)
	if got, _ := f.UserID(tenantClaim); got != 0 {
		t.Fatal("tenant claim crossed into landlord")
	}
	tenantClaim = contracts.WithTenantScope(tenantClaim, contracts.TenantScope{TenantID: 7, Connection: "synthetic"})
	if got, err := f.UserID(tenantClaim); err != nil || got != id {
		t.Fatalf("tenant claim: %d %v", got, err)
	}
	if got, _ := f.UserID(contracts.WithTenantScope(tenantClaim, contracts.TenantScope{TenantID: 8, Connection: "synthetic"})); got != 0 {
		t.Fatal("tenant claim crossed between tenants")
	}
	if err := f.Grant(scoped(7), id, "example.items.view"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		ctx     context.Context
		allowed bool
	}{{scoped(7), true}, {scoped(8), false}, {context.Background(), false}} {
		if allowed, err := f.Allows(tc.ctx, id, "example.items.view"); err != nil || allowed != tc.allowed {
			t.Fatalf("realm grant: %t %v", allowed, err)
		}
	}
	if _, err := f.ResetOwnerPassword(scoped(7)); err != nil {
		t.Fatal(err)
	}
	if got, _ := f.UserID(tenantClaim); got != 0 {
		t.Fatal("reset retained old owner identity")
	}
	f.PutLandlord(contracts.LandlordAccount{ID: 41, Status: ""})
	if got, _ := f.UserID(f.WithIdentity(context.Background(), 41)); got != 0 {
		t.Fatal("empty status authenticated")
	}
	if allowed, _ := f.Allows(context.Background(), 41, "example.items.view"); allowed {
		t.Fatal("empty status authorized")
	}
}

func TestTenantOwnerLifecycleRequiresScope(t *testing.T) {
	f := fakeauth.New()
	if _, _, err := f.Owner(context.Background()); !errors.Is(err, fakeauth.ErrTenantScopeRequired) {
		t.Fatalf("missing scope: %v", err)
	}
	if _, err := f.ResetOwnerPassword(scoped(7)); !errors.Is(err, contracts.ErrTenantOwnerMissing) {
		t.Fatalf("missing owner: %v", err)
	}
	if _, _, err := f.ProvisionOwner(scoped(7), contracts.TenantOwnerInput{Name: "Invalid", Email: "not-an-email"}); !errors.Is(err, contracts.ErrInvalidTenantOwner) {
		t.Fatalf("invalid owner: %v", err)
	}
	id, password, err := f.ProvisionOwner(scoped(7), contracts.TenantOwnerInput{Name: "Owner", Email: "owner@fakeauth.test"})
	if err != nil || id != fakeauth.OwnerID || !strings.HasPrefix(password, "fakeauth-test-only-") {
		t.Fatalf("synthetic provision: %d %q %v", id, password, err)
	}
	owner, exists, err := f.Owner(scoped(7))
	if err != nil || !exists || owner.Status != "active" || !owner.PasswordChangeRequired {
		t.Fatalf("owner summary: %+v %t %v", owner, exists, err)
	}
	if _, _, err := f.ProvisionOwner(scoped(7), contracts.TenantOwnerInput{Name: "Other", Email: "other@fakeauth.test"}); !errors.Is(err, contracts.ErrTenantOwnerExists) {
		t.Fatalf("duplicate owner: %v", err)
	}
	if _, exists, err := f.Owner(scoped(8)); err != nil || exists {
		t.Fatalf("owner crossed tenant: %t %v", exists, err)
	}
}

func TestCataloguesDoNotImplicitlyAuthorizeAndPruneOnlyTheirRealm(t *testing.T) {
	f := fakeauth.New()
	ctx := context.Background()
	definitions := []contracts.PermissionDefinition{{Name: "example.items.view", Module: "example", Description: "View synthetic items"}}
	f.Registered = func() ([]contracts.PermissionDefinition, error) { return definitions, nil }
	if err := f.SeedLandlordPermissions(ctx, definitions); err != nil {
		t.Fatal(err)
	}
	if allowed, _ := f.Allows(ctx, 41, definitions[0].Name); allowed {
		t.Fatal("seeding granted landlord access")
	}
	if err := f.Grant(ctx, 41, definitions[0].Name); err != nil {
		t.Fatal(err)
	}
	for _, tenantID := range []uint{7, 8} {
		provision(t, f, scoped(tenantID))
		if added, err := f.InstallRegistered(scoped(tenantID), false); err != nil || added != 1 {
			t.Fatalf("install: %d %v", added, err)
		}
		if allowed, _ := f.Allows(scoped(tenantID), fakeauth.OwnerID, definitions[0].Name); allowed {
			t.Fatal("install without grant authorized owner")
		}
		if added, err := f.InstallRegistered(scoped(tenantID), true); err != nil || added != 0 {
			t.Fatalf("idempotent grant: %d %v", added, err)
		}
	}
	if _, err := f.Install(scoped(7), []contracts.PermissionDefinition{{Name: "tenancy.tenants.create", Module: "tenancy"}}, true); !errors.Is(err, contracts.ErrPermissionOutsideCatalogue) {
		t.Fatalf("outside catalogue: %v", err)
	}
	want := contracts.PermissionPrune{Permissions: 1, UserGrants: 1}
	if counts, err := f.Prunable(scoped(7), "example"); err != nil || counts != want {
		t.Fatalf("prunable: %+v %v", counts, err)
	}
	if counts, err := f.Prune(scoped(7), "example"); err != nil || counts != want {
		t.Fatalf("prune: %+v %v", counts, err)
	}
	if allowed, _ := f.Allows(scoped(7), fakeauth.OwnerID, definitions[0].Name); allowed {
		t.Fatal("prune kept tenant grant")
	}
	if allowed, _ := f.Allows(scoped(8), fakeauth.OwnerID, definitions[0].Name); !allowed {
		t.Fatal("prune crossed tenants")
	}
	if allowed, _ := f.Allows(ctx, 41, definitions[0].Name); !allowed {
		t.Fatal("tenant prune changed landlord grant")
	}
	if counts, err := f.PruneLandlordPermissions(scoped(8), "example"); err != nil || counts != want {
		t.Fatalf("landlord prune: %+v %v", counts, err)
	}
	if names, err := f.LandlordPermissionNames(ctx); err != nil || len(names) != 0 {
		t.Fatalf("landlord catalogue after prune: %+v %v", names, err)
	}
	if _, err := f.Prune(scoped(7), "tenancy"); err == nil {
		t.Fatal("protected catalogue accepted")
	}
}

func TestCanceledContextReturnsErrorWithoutPartialResults(t *testing.T) {
	f := fakeauth.New()
	ctx, cancel := context.WithCancel(f.WithIdentity(context.Background(), 41))
	cancel()
	if id, err := f.UserID(ctx); id != 0 || !errors.Is(err, context.Canceled) {
		t.Fatalf("identity: %d %v", id, err)
	}
	if allowed, err := f.Allows(ctx, 41, "example.items.view"); allowed || !errors.Is(err, context.Canceled) {
		t.Fatalf("permission: %t %v", allowed, err)
	}
	if accounts, err := f.LandlordAccountsByID(ctx, []uint{41}); accounts != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("directory: %+v %v", accounts, err)
	}
	if _, _, err := f.ProvisionOwner(contracts.WithTenantScope(ctx, contracts.TenantScope{TenantID: 7, Connection: "synthetic"}), contracts.TenantOwnerInput{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("provision: %v", err)
	}
}

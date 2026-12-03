package fakeauth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/testdata/fakeauth"
)

func TestLandlordCatalogueRejectsWholeInvalidOwnerBatch(t *testing.T) {
	for _, invalid := range []security.Permission{
		{Name: "another.items.view", Label: "Foreign owner", Available: security.InstallationOnly},
		{Name: "example..view", Label: "Malformed name", Available: security.InstallationOnly},
		{Name: "example.items.update", Label: " ", Available: security.InstallationOnly},
	} {
		t.Run(invalid.Name, func(t *testing.T) {
			fixture := fakeauth.New()
			valid := security.Permission{Name: "example.items.view", Label: "View items", Available: security.InstallationOnly}
			if err := fixture.SeedLandlordPermissions(t.Context(), "example", []security.Permission{valid, invalid}); err == nil {
				t.Fatal("invalid catalogue batch was accepted")
			}
			if names, err := fixture.LandlordPermissionNames(t.Context()); err != nil || len(names) != 0 {
				t.Fatalf("invalid batch partially changed catalogue: %v, %v", names, err)
			}
		})
	}
}

func TestTenantCatalogueRejectsWholeBatchAndPrunesExactOwner(t *testing.T) {
	fixture := fakeauth.New()
	definitions := []security.Permission{
		{Name: "example.items.view", Label: "View items"},
		{Name: "examplex.items.view", Label: "View other items"},
	}
	fixture.Registered = func() ([]security.Permission, error) { return definitions, nil }
	ctx := scoped(7)
	owner := provision(t, fixture, ctx)
	outside := security.Permission{Name: "foreign.items.view", Label: "Outside catalogue"}
	if added, err := fixture.Install(ctx, []security.Permission{definitions[0], outside}, true); added != 0 || !errors.Is(err, contracts.ErrPermissionOutsideCatalogue) {
		t.Fatalf("mixed catalogue batch = %d, %v", added, err)
	}
	if counts, err := fixture.Prunable(ctx, "example"); err != nil || counts != (contracts.PermissionPrune{}) {
		t.Fatalf("mixed batch partially persisted: %+v, %v", counts, err)
	}
	if allowed, err := fixture.Allows(ctx, owner, definitions[0].Name); err != nil || allowed {
		t.Fatalf("mixed batch partially granted: %t, %v", allowed, err)
	}
	if added, err := fixture.InstallRegistered(ctx, true); err != nil || added != 2 {
		t.Fatalf("registered catalogue = %d, %v", added, err)
	}
	if counts, err := fixture.Prune(ctx, "example"); err != nil || counts.Permissions != 1 || counts.UserGrants != 1 {
		t.Fatalf("exact owner prune = %+v, %v", counts, err)
	}
	if allowed, err := fixture.Allows(ctx, owner, definitions[1].Name); err != nil || !allowed {
		t.Fatalf("owner-prefix collision lost another owner's grant: %t, %v", allowed, err)
	}
	if allowed, err := fixture.Allows(context.Background(), fakeauth.OperatorID, definitions[1].Name); err != nil || allowed {
		t.Fatalf("tenant grant crossed into installation: %t, %v", allowed, err)
	}
}

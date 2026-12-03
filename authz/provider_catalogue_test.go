package authz

import (
	"context"
	"errors"
	"testing"

	"github.com/goravel/framework/foundation"
	foundationmocks "github.com/goravel/framework/mocks/foundation"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
)

type independentCatalogue struct {
	owner       string
	definitions []security.Permission
	failure     error
	pruned      bool
}

func (c *independentCatalogue) Allows(context.Context, uint, string) (bool, error) { return false, nil }
func (c *independentCatalogue) SeedLandlordPermissions(_ context.Context, owner string, d []security.Permission) error {
	c.owner = owner
	c.definitions = append(c.definitions, d...)
	return c.failure
}
func (c *independentCatalogue) LandlordPermissionNames(context.Context) (map[string]bool, error) {
	return map[string]bool{"records.entries.view": true}, c.failure
}
func (c *independentCatalogue) PrunableLandlordPermissions(context.Context, string) (contracts.PermissionPrune, error) {
	return contracts.PermissionPrune{Permissions: 1}, c.failure
}
func (c *independentCatalogue) PruneLandlordPermissions(context.Context, string) (contracts.PermissionPrune, error) {
	c.pruned = true
	return contracts.PermissionPrune{Permissions: 1}, c.failure
}

func TestIndependentPermissionCatalogueDoesNotUseIdentityTables(t *testing.T) {
	app := foundationmocks.NewApplication(t)
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	provider := &independentCatalogue{}
	app.EXPECT().Make(contracts.PermissionCheckerBinding).Return(provider, nil)
	definition := security.Permission{Name: "records.entries.view", Label: "View records"}
	if err := SeedPermissions("records", []security.Permission{definition}); err != nil {
		t.Fatal(err)
	}
	if len(provider.definitions) != 1 || provider.owner != "records" || provider.definitions[0] != definition {
		t.Fatal("definitions did not reach provider")
	}
	if names, err := LandlordPermissionNames(context.Background()); err != nil || !names[definition.Name] {
		t.Fatalf("names=%v, error=%v", names, err)
	}
	if count, err := PrunablePermissions(context.Background(), "records"); err != nil || count.Permissions != 1 {
		t.Fatalf("count=%v, error=%v", count, err)
	}
	if _, err := PrunePermissions(context.Background(), "records"); err != nil || !provider.pruned {
		t.Fatalf("prune error=%v", err)
	}
	provider.failure = errors.New("identity store unavailable")
	if err := SeedPermissions("records", []security.Permission{definition}); !errors.Is(err, provider.failure) {
		t.Fatalf("provider error replaced: %v", err)
	}
}

func TestPermissionCatalogueResolutionFailureDoesNotFallBackToSQL(t *testing.T) {
	app := foundationmocks.NewApplication(t)
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	failure := errors.New("identity provider unavailable")
	app.EXPECT().Make(contracts.PermissionCheckerBinding).Return(nil, failure)
	definition := security.Permission{Name: "records.entries.view", Label: "View records"}
	if err := SeedPermissions("records", []security.Permission{definition}); !errors.Is(err, failure) {
		t.Fatalf("seed error=%v", err)
	}
	if _, err := LandlordPermissionNames(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("names error=%v", err)
	}
	if _, err := PrunablePermissions(context.Background(), "records"); !errors.Is(err, failure) {
		t.Fatalf("count error=%v", err)
	}
	if _, err := PrunePermissions(context.Background(), "records"); !errors.Is(err, failure) {
		t.Fatalf("prune error=%v", err)
	}
}

func TestPermissionCatalogueMissingDependencyDoesNotFallBackToSQL(t *testing.T) {
	app := foundationmocks.NewApplication(t)
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	failure := foundation.NewBindingNotFoundError("otherauth.store")
	app.EXPECT().Make(contracts.PermissionCheckerBinding).Return(nil, failure)
	if _, err := LandlordPermissionNames(t.Context()); !errors.Is(err, failure) {
		t.Fatalf("missing dependency error = %v", err)
	}
	if _, err := PrunePermissions(t.Context(), "records"); !errors.Is(err, failure) {
		t.Fatalf("missing dependency error = %v", err)
	}
}

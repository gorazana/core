package authz

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	contractsdatabase "github.com/goravel/framework/contracts/database"
	contractsorm "github.com/goravel/framework/contracts/database/orm"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	goravelgorm "github.com/goravel/framework/database/gorm"
	goravelorm "github.com/goravel/framework/database/orm"
	"github.com/goravel/framework/foundation"
	foundationmocks "github.com/goravel/framework/mocks/foundation"
	"github.com/goravel/sqlite"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/testing/fakes"
	_ "github.com/ncruces/go-sqlite3/embed"
	gormio "gorm.io/gorm"
	"gorm.io/gorm/logger"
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
	if count, err := PrunablePermissions(context.Background(), app, "records"); err != nil || count.Permissions != 1 {
		t.Fatalf("count=%v, error=%v", count, err)
	}
	if _, err := PrunePermissions(context.Background(), app, "records"); err != nil || !provider.pruned {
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
	if _, err := PrunablePermissions(context.Background(), app, "records"); !errors.Is(err, failure) {
		t.Fatalf("count error=%v", err)
	}
	if _, err := PrunePermissions(context.Background(), app, "records"); !errors.Is(err, failure) {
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
	if _, err := PrunePermissions(t.Context(), app, "records"); !errors.Is(err, failure) {
		t.Fatalf("missing dependency error = %v", err)
	}
}

// Two fakes.App containers own two actual SQLite files and real Goravel ORM
// instances. Neither the provider nor the fallback path needs a booted facade.
func permissionPruneStore(t *testing.T) (contractsfoundation.Application, *gormio.DB) {
	t.Helper()
	app := fakes.App(t)
	db, err := gormio.Open(sqlite.Open(filepath.ToSlash(filepath.Join(t.TempDir(), "prune.sqlite"))), &gormio.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = raw.Close() })
	raw.SetMaxOpenConns(1)
	for _, sql := range []string{
		"CREATE TABLE permissions (id INTEGER PRIMARY KEY, name TEXT UNIQUE, module TEXT, description TEXT, created_at DATETIME, updated_at DATETIME)",
		"CREATE TABLE permission_role (permission_id INTEGER, role_id INTEGER)",
		"CREATE TABLE permission_user (permission_id INTEGER, user_id INTEGER)",
		"INSERT INTO permissions (id, name, module) VALUES (1, 'notes.rows.view', 'notes'), (2, 'other.rows.view', 'other')",
		"INSERT INTO permission_role VALUES (1, 3), (1, 4), (2, 3)",
		"INSERT INTO permission_user VALUES (1, 8), (2, 8)",
	} {
		if err := db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	cfg := contractsdatabase.Config{Driver: "sqlite", Connection: "sqlite"}
	query := goravelgorm.NewQuery(t.Context(), app.MakeConfig(), cfg, db, sqlite.NewGrammar(nil, ""), nil, nil, nil, nil)
	app.Instance(binding.Orm, goravelorm.NewOrm(t.Context(), app.MakeConfig(), "sqlite", cfg, query, map[string]contractsorm.Query{"sqlite": query}, nil, nil, app.Fresh, nil))
	return app, db
}

type delegatedPruneCatalogue struct {
	independentCatalogue
	store           contractsfoundation.Application
	counts, deletes int
}

func (c *delegatedPruneCatalogue) PrunableLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	c.counts++
	return PrunablePermissions(ctx, c.store, owner)
}
func (c *delegatedPruneCatalogue) PruneLandlordPermissions(ctx context.Context, owner string) (contracts.PermissionPrune, error) {
	c.deletes++
	return PrunePermissions(ctx, c.store, owner)
}

func assertPruneStore(t *testing.T, db *gormio.DB, notes bool) {
	t.Helper()
	want := []int64{1, 1, 1}
	if notes {
		want = []int64{2, 3, 2}
	}
	for i, table := range []string{"permissions", "permission_role", "permission_user"} {
		var got int64
		if err := db.Table(table).Count(&got).Error; err != nil || got != want[i] {
			t.Fatalf("%s count = %d, want %d: %v", table, got, want[i], err)
		}
		var other int64
		q := db.Table(table)
		if table == "permissions" {
			q = q.Where("module = ?", "other")
		} else {
			q = q.Where("permission_id = ?", 2)
		}
		if err := q.Count(&other).Error; err != nil || other != 1 {
			t.Fatalf("%s unrelated owner's rows = %d: %v", table, other, err)
		}
	}
}

func TestPermissionPruneUsesOnlyPassedApplication(t *testing.T) {
	for _, delegated := range []bool{false, true} {
		name := "direct"
		if delegated {
			name = "one application owns its catalogue"
		}
		t.Run(name, func(t *testing.T) {
			first, firstDB := permissionPruneStore(t)
			second, secondDB := permissionPruneStore(t)
			previous := foundation.App
			foundation.App = second
			t.Cleanup(func() { foundation.App = previous })
			var provider *delegatedPruneCatalogue
			if delegated {
				// The independent provider owns the first application's real
				// store. Its backing container has no catalogue, avoiding
				// recursion while exercising the actual storage implementation.
				backing := fakes.App(t)
				backing.Instance(binding.Orm, first.MakeOrm())
				provider = &delegatedPruneCatalogue{store: backing}
				first.Instance(contracts.PermissionCheckerBinding, provider)
			}
			expected := contracts.PermissionPrune{Permissions: 1, RoleGrants: 2, UserGrants: 1}
			for _, app := range []contractsfoundation.Application{first, second} {
				got, err := PrunablePermissions(t.Context(), app, "notes")
				if err != nil || got != expected {
					t.Fatalf("count = %+v, want %+v: %v", got, expected, err)
				}
			}
			assertPruneStore(t, firstDB, true)
			assertPruneStore(t, secondDB, true)
			got, err := PrunePermissions(t.Context(), first, "notes")
			if err != nil || got != expected {
				t.Fatalf("prune = %+v, want %+v: %v", got, expected, err)
			}
			assertPruneStore(t, firstDB, false)
			assertPruneStore(t, secondDB, true)
			if provider != nil && (provider.counts != 1 || provider.deletes != 1) {
				t.Fatalf("wrong catalogue delegation: counts=%d, deletes=%d", provider.counts, provider.deletes)
			}
			got, err = PrunablePermissions(t.Context(), first, "notes")
			if err != nil || got != (contracts.PermissionPrune{}) {
				t.Fatalf("pruned permissions still visible: %+v, %v", got, err)
			}
			got, err = PrunePermissions(t.Context(), second, "notes")
			if err != nil || got != expected {
				t.Fatalf("second app's direct prune = %+v, %v", got, err)
			}
			assertPruneStore(t, secondDB, false)
		})
	}
}

func TestPermissionPruneNilApplicationFailsBeforeQuery(t *testing.T) {
	app, db := permissionPruneStore(t)
	previous := foundation.App
	foundation.App = app
	t.Cleanup(func() { foundation.App = previous })
	for _, fn := range []func(context.Context, contractsfoundation.Application, string) (contracts.PermissionPrune, error){PrunablePermissions, PrunePermissions} {
		result, err := fn(t.Context(), nil, "notes")
		if result != (contracts.PermissionPrune{}) || !errs.Is(err, "core.authz.invalid_permission_registration") || errs.KindOf(err) != errs.Invalid {
			t.Fatalf("nil app: %+v, %v", result, err)
		}
		if _, err := fn(t.Context(), nil, "invalid/module"); err == nil || errs.Is(err, "core.authz.invalid_permission_registration") {
			t.Fatalf("module validation must stay first: %v", err)
		}
	}
	assertPruneStore(t, db, true)
}

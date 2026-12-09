package contracttest

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/scope"
)

// CatalogueFixture adapts a Catalogue provider to the suite.
type CatalogueFixture interface {
	Catalogue() security.Catalogue
	// Grant gives one grant naming permission in tenant (role or direct).
	Grant(t *testing.T, tenant scope.TenantID, permission string)
	// Names returns tenant's catalogue: permission name to label.
	Names(t *testing.T, tenant scope.TenantID) map[string]string
	// Grants counts the grants naming permission in tenant.
	Grants(t *testing.T, tenant scope.TenantID, permission string) int64
	// Foreign stores name in tenant's catalogue as owned by owner, as data
	// written before the name rule could leave it.
	Foreign(t *testing.T, tenant scope.TenantID, name, owner string)
	// Writes counts the provider's storage changes so far.
	Writes(t *testing.T) int
	// Declare makes names declared by an installed module of the provider's
	// application (ADR-23 R63.2). The suite calls it first on a fresh
	// fixture, before any other method.
	Declare(t *testing.T, names ...string)
}

const (
	suiteModule = "contracttest"
	otherModule = "othertest"
)

func declared(labels ...string) []security.Permission {
	out := []security.Permission{{Name: View, Label: "contracttest.view", Available: security.Everywhere}, {Name: Edit, Label: "contracttest.edit", Available: security.Everywhere}}
	for i, label := range labels {
		out[i].Label = label
	}
	return out
}

// Catalogue runs the Catalogue contract suite.
func Catalogue(t *testing.T, newFixture func(t *testing.T) CatalogueFixture) {
	t.Helper()
	t.Run("sync is idempotent", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		if added, err := f.Catalogue().Sync(ctx, suiteModule, declared()); added != 2 || err != nil {
			t.Fatalf("first Sync = %d, %v", added, err)
		}
		if added, err := f.Catalogue().Sync(ctx, suiteModule, declared()); added != 0 || err != nil {
			t.Fatalf("second Sync = %d, %v", added, err)
		}
	})
	t.Run("relabel keeps grants", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		mustSync(t, f, ctx, declared())
		f.Grant(t, TenantA, View)
		if added, err := f.Catalogue().Sync(ctx, suiteModule, declared("contracttest.view_renamed")); added != 0 || err != nil {
			t.Fatalf("relabel Sync = %d, %v", added, err)
		}
		if got := f.Names(t, TenantA)[View]; got != "contracttest.view_renamed" {
			t.Fatalf("label = %q", got)
		}
		if got := f.Grants(t, TenantA, View); got != 1 {
			t.Fatalf("relabel changed grants: %d", got)
		}
	})
	t.Run("a foreign owner conflicts", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		f.Foreign(t, TenantA, View, otherModule)
		before := f.Writes(t)
		_, err := f.Catalogue().Sync(ctx, suiteModule, declared())
		wantKind(t, err, errs.Conflict)
		if f.Writes(t) != before || len(f.Names(t, TenantA)) != 1 {
			t.Fatalf("a conflicting Sync wrote: %v", f.Names(t, TenantA))
		}
	})
	t.Run("an invalid name writes nothing", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		before := f.Writes(t)
		for _, bad := range []string{"othertest.records.view", "contracttest.records", "Contracttest.records.view"} {
			_, err := f.Catalogue().Sync(ctx, suiteModule, append(declared(), security.Permission{Name: bad, Label: "contracttest.bad"}))
			wantKind(t, err, errs.Invalid)
		}
		if f.Writes(t) != before || len(f.Names(t, TenantA)) != 0 {
			t.Fatalf("a refused Sync wrote: %v", f.Names(t, TenantA))
		}
	})
	t.Run("prune counts what it later removes", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		mustSync(t, f, ctx, declared())
		f.Grant(t, TenantA, View)
		f.Grant(t, TenantA, View)
		f.Grant(t, TenantA, Edit)
		before := f.Writes(t)
		plan, err := f.Catalogue().Prune(ctx, suiteModule, nil, false)
		if err != nil || f.Writes(t) != before || len(f.Names(t, TenantA)) != 2 {
			t.Fatalf("Prune(apply=false) = %+v, %v and wrote", plan, err)
		}
		done, err := f.Catalogue().Prune(ctx, suiteModule, nil, true)
		if err != nil || done != plan || done != (security.Pruned{Permissions: 2, Grants: 3}) {
			t.Fatalf("Prune = %+v, %v; plan %+v", done, err, plan)
		}
		if len(f.Names(t, TenantA)) != 0 || f.Grants(t, TenantA, View) != 0 {
			t.Fatal("Prune left permissions or grants")
		}
	})
	t.Run("prune keeps kept names and their grants", func(t *testing.T) {
		f := newFixture(t)
		ctx := scope.WithTenant(t.Context(), TenantA)
		mustSync(t, f, ctx, declared())
		f.Grant(t, TenantA, View)
		f.Grant(t, TenantA, Edit)
		done, err := f.Catalogue().Prune(ctx, suiteModule, []string{View}, true)
		if err != nil || done != (security.Pruned{Permissions: 1, Grants: 1}) {
			t.Fatalf("Prune = %+v, %v", done, err)
		}
		if names := f.Names(t, TenantA); len(names) != 1 || names[View] == "" || f.Grants(t, TenantA, View) != 1 {
			t.Fatalf("kept permission or grant removed: %v", names)
		}
	})
	t.Run("prune never removes a declared permission", func(t *testing.T) {
		f := newFixture(t)
		f.Declare(t, View)
		for _, tenant := range []scope.TenantID{0, TenantA} {
			ctx := scope.WithTenant(t.Context(), tenant)
			mustSync(t, f, ctx, declared())
			f.Grant(t, tenant, View)
			f.Grant(t, tenant, Edit)
			before := f.Writes(t)
			for _, apply := range []bool{false, true} {
				_, err := f.Catalogue().Prune(ctx, suiteModule, nil, apply)
				wantKind(t, err, errs.Conflict)
				var e *errs.Error
				if !errors.As(err, &e) || !slices.ContainsFunc(e.Fields, func(field errs.Field) bool { return field.Path == "permission" && field.Message == View }) {
					t.Fatalf("realm %d: Prune(apply=%v) = %v; want the field permission naming %s", tenant, apply, err, View)
				}
			}
			if f.Writes(t) != before || len(f.Names(t, tenant)) != 2 || f.Grants(t, tenant, View) != 1 || f.Grants(t, tenant, Edit) != 1 {
				t.Fatalf("realm %d: a refused Prune wrote: %v", tenant, f.Names(t, tenant))
			}
			done, err := f.Catalogue().Prune(ctx, suiteModule, []string{View}, true)
			if err != nil || done != (security.Pruned{Permissions: 1, Grants: 1}) {
				t.Fatalf("realm %d: Prune keeping the declared name = %+v, %v", tenant, done, err)
			}
			if names := f.Names(t, tenant); len(names) != 1 || names[View] == "" || f.Grants(t, tenant, View) != 1 {
				t.Fatalf("realm %d: the declared permission or its grant went: %v", tenant, names)
			}
		}
	})
	t.Run("a permission outside the realm in scope is invalid", func(t *testing.T) {
		f := newFixture(t)
		tenantOnly := security.Permission{Name: View, Label: "contracttest.view", Available: security.TenantOnly}
		installationOnly := security.Permission{Name: Edit, Label: "contracttest.edit", Available: security.InstallationOnly}
		for _, tc := range []struct {
			tenant   scope.TenantID
			declared []security.Permission
		}{{0, []security.Permission{installationOnly, tenantOnly}}, {TenantA, []security.Permission{tenantOnly, installationOnly}}} {
			ctx := scope.WithTenant(t.Context(), tc.tenant)
			before := f.Writes(t)
			_, err := f.Catalogue().Sync(ctx, suiteModule, tc.declared)
			wantKind(t, err, errs.Invalid)
			if f.Writes(t) != before || len(f.Names(t, tc.tenant)) != 0 {
				t.Fatalf("realm %d: a refused Sync wrote: %v", tc.tenant, f.Names(t, tc.tenant))
			}
			if plan, err := f.Catalogue().Prune(ctx, suiteModule, nil, false); err != nil || plan != (security.Pruned{}) {
				t.Fatalf("realm %d: Prune(apply=false) = %+v, %v; want nothing new", tc.tenant, plan, err)
			}
		}
	})
	t.Run("installation and tenant catalogues are separate", func(t *testing.T) {
		f := newFixture(t)
		mustSync(t, f, scope.WithTenant(t.Context(), 0), declared()[:1])
		mustSync(t, f, scope.WithTenant(t.Context(), TenantA), declared()[1:])
		installation, tenant := f.Names(t, 0), f.Names(t, TenantA)
		if !maps.Equal(installation, map[string]string{View: "contracttest.view"}) || !maps.Equal(tenant, map[string]string{Edit: "contracttest.edit"}) {
			t.Fatalf("catalogues mixed: installation %v, tenant %v", installation, tenant)
		}
		if _, err := f.Catalogue().Prune(scope.WithTenant(t.Context(), TenantA), suiteModule, nil, true); err != nil {
			t.Fatal(err)
		}
		if len(f.Names(t, 0)) != 1 {
			t.Fatal("a tenant prune reached the installation catalogue")
		}
	})
}

func mustSync(t *testing.T, f CatalogueFixture, ctx context.Context, declared []security.Permission) {
	t.Helper()
	if _, err := f.Catalogue().Sync(ctx, suiteModule, declared); err != nil {
		t.Fatal(err)
	}
}

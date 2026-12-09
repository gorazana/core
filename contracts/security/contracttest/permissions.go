package contracttest

import (
	"context"
	"slices"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/scope"
	"github.com/gorazana/core/kernel/subject"
)

// Permission names the suites grant and declare. The fixture makes them
// grantable in any realm (for example by syncing them to its catalogue).
const (
	View = "contracttest.records.view"
	Edit = "contracttest.records.edit"
)

// Units is a fixture's unit tree: DeptA lies below OrgA, OrgB is separate, and
// BelowA lists OrgA and every unit below it.
type Units struct {
	OrgA, DeptA, OrgB string
	BelowA            []string
}

// PermissionsFixture adapts a Permissions provider to the suite.
type PermissionsFixture interface {
	Permissions() security.Permissions
	// Account creates an account in tenant's realm and returns its actor.
	Account(t *testing.T, tenant scope.TenantID) scope.Actor
	// Grant gives actor permission on the whole tenant.
	Grant(t *testing.T, tenant scope.TenantID, actor scope.Actor, permission string)
	// Record returns a record of tenant (in unit when unit grants are reported).
	Record(t *testing.T, tenant scope.TenantID, unit string) subject.Ref
	// UnitGrants reports whether the provider grants on units. With false the
	// unit cases are not part of the run and the unit methods are not called.
	UnitGrants() bool
	// GrantUnit gives actor permission in unit and every unit below it.
	GrantUnit(t *testing.T, tenant scope.TenantID, actor scope.Actor, permission, unit string)
	// Units returns the unit tree of the fixture.
	Units(t *testing.T) Units
	// Deactivate makes actor's account inactive; its grants stay stored.
	Deactivate(t *testing.T, tenant scope.TenantID, actor scope.Actor)
}

// holdsNothing checks that ctx's actor holds none of names by any method.
func holdsNothing(t *testing.T, f PermissionsFixture, ctx context.Context, names ...string) {
	t.Helper()
	each, err := f.Permissions().AllowsEach(ctx, names)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range names {
		if ok, err := f.Permissions().Allows(ctx, p); ok || err != nil {
			t.Fatalf("Allows(%s) = %v, %v; want false", p, ok, err)
		}
		if each[p] {
			t.Fatalf("AllowsEach[%s] = true; want false", p)
		}
		units, all, err := f.Permissions().Where(ctx, p)
		if len(units) != 0 || all || err != nil {
			t.Fatalf("Where(%s) = %v, %v, %v; want empty, false", p, units, all, err)
		}
	}
}

// consistent checks Allows(ctx, p) == AllowsEach(ctx, [p])[p] == Where's all.
func consistent(t *testing.T, f PermissionsFixture, ctx context.Context, p string) bool {
	t.Helper()
	one, err := f.Permissions().Allows(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	each, err := f.Permissions().AllowsEach(ctx, []string{p})
	if err != nil {
		t.Fatal(err)
	}
	_, all, err := f.Permissions().Where(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	if one != each[p] || one != all {
		t.Fatalf("%s: Allows %v, AllowsEach %v, Where all %v disagree", p, one, each[p], all)
	}
	return one
}

// Permissions runs the Permissions contract suite.
func Permissions(t *testing.T, newFixture func(t *testing.T) PermissionsFixture) {
	t.Helper()
	t.Run("deny by default", func(t *testing.T) {
		f := newFixture(t)
		ctx := In(t.Context(), TenantA, f.Account(t, TenantA))
		if ok, err := f.Permissions().Allows(ctx, View); ok || err != nil {
			t.Fatalf("Allows without a grant = %v, %v", ok, err)
		}
		units, all, err := f.Permissions().Where(ctx, View)
		if len(units) != 0 || all || err != nil {
			t.Fatalf("Where without a grant = %v, %v, %v", units, all, err)
		}
	})
	t.Run("a grant stays in its tenant", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Account(t, TenantA)
		f.Grant(t, TenantA, actor, View)
		if ok, err := f.Permissions().Allows(In(t.Context(), TenantA, actor), View); !ok || err != nil {
			t.Fatalf("granted Allows = %v, %v", ok, err)
		}
		if ok, err := f.Permissions().Allows(In(t.Context(), TenantB, actor), View); ok || err != nil {
			t.Fatalf("tenant B saw tenant A's grant: %v, %v", ok, err)
		}
	})
	t.Run("AllowsEach equals Allows", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Account(t, TenantA)
		f.Grant(t, TenantA, actor, View)
		ctx := In(t.Context(), TenantA, actor)
		names := []string{View, Edit, "contracttest.records.missing"}
		each, err := f.Permissions().AllowsEach(ctx, names)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range names {
			one, err := f.Permissions().Allows(ctx, name)
			if err != nil || one != each[name] {
				t.Fatalf("%s: Allows = %v, %v; AllowsEach = %v", name, one, err, each[name])
			}
		}
	})
	t.Run("a record of another tenant is denied without an error", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Account(t, TenantA)
		f.Grant(t, TenantA, actor, View)
		ctx := In(t.Context(), TenantA, actor)
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantA, "")); !ok || err != nil {
			t.Fatalf("own record = %v, %v", ok, err)
		}
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantB, "")); ok || err != nil {
			t.Fatalf("foreign record = %v, %v", ok, err)
		}
	})
	t.Run("an anonymous actor is denied without an error", func(t *testing.T) {
		f := newFixture(t)
		f.Grant(t, TenantA, f.Account(t, TenantA), View)
		ctx := In(t.Context(), TenantA, scope.Actor{})
		if ok, err := f.Permissions().Allows(ctx, View); ok || err != nil {
			t.Fatalf("anonymous Allows = %v, %v", ok, err)
		}
	})
	t.Run("Allows, AllowsEach and Where agree for every actor", func(t *testing.T) {
		f := newFixture(t)
		granted, bare := f.Account(t, TenantA), f.Account(t, TenantA)
		f.Grant(t, TenantA, granted, View)
		for _, actor := range []scope.Actor{granted, bare, {}} {
			for _, p := range []string{View, Edit} {
				consistent(t, f, In(t.Context(), TenantA, actor), p)
			}
		}
	})
	t.Run("an inactive account holds nothing", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Account(t, TenantA)
		f.Grant(t, TenantA, actor, View)
		f.Deactivate(t, TenantA, actor)
		holdsNothing(t, f, In(t.Context(), TenantA, actor), View)
	})
	t.Run("System is not an account", func(t *testing.T) {
		f := newFixture(t)
		for _, tenant := range []scope.TenantID{TenantA, 0} {
			f.Grant(t, tenant, f.Account(t, tenant), View)
			holdsNothing(t, f, In(t.Context(), tenant, scope.Actor{Kind: scope.System}), View, Edit)
		}
	})
	t.Run("a whole-tenant grant is everywhere", func(t *testing.T) {
		f := newFixture(t)
		actor := f.Account(t, TenantA)
		f.Grant(t, TenantA, actor, View)
		units, all, err := f.Permissions().Where(In(t.Context(), TenantA, actor), View)
		if units != nil || !all || err != nil {
			t.Fatalf("Where = %v, %v, %v; want nil, true", units, all, err)
		}
	})
	if !newFixture(t).UnitGrants() {
		return
	}
	t.Run("a unit grant is not a whole-tenant grant", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Units(t)
		actor := f.Account(t, TenantA)
		f.GrantUnit(t, TenantA, actor, View, tree.OrgA)
		ctx := In(t.Context(), TenantA, actor)
		if consistent(t, f, ctx, View) {
			t.Fatal("a unit grant answered a whole-tenant question")
		}
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantA, tree.DeptA)); !ok || err != nil {
			t.Fatalf("record in the unit = %v, %v", ok, err)
		}
	})
	t.Run("a unit grant covers the units below it", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Units(t)
		actor := f.Account(t, TenantA)
		f.GrantUnit(t, TenantA, actor, View, tree.OrgA)
		ctx := In(t.Context(), TenantA, actor)
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantA, tree.DeptA)); !ok || err != nil {
			t.Fatalf("record below the granted unit = %v, %v", ok, err)
		}
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantA, tree.OrgB)); ok || err != nil {
			t.Fatalf("record outside the granted unit = %v, %v", ok, err)
		}
		units, all, err := f.Permissions().Where(ctx, View)
		want := slices.Sorted(slices.Values(tree.BelowA))
		if all || err != nil || !slices.Equal(slices.Sorted(slices.Values(units)), want) {
			t.Fatalf("Where = %v, %v, %v; want %v", units, all, err, want)
		}
	})
	t.Run("an inactive account holds no unit grant", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Units(t)
		actor := f.Account(t, TenantA)
		f.GrantUnit(t, TenantA, actor, View, tree.OrgA)
		f.Deactivate(t, TenantA, actor)
		ctx := In(t.Context(), TenantA, actor)
		holdsNothing(t, f, ctx, View)
		if ok, err := f.Permissions().Allows(ctx, View, f.Record(t, TenantA, tree.DeptA)); ok || err != nil {
			t.Fatalf("inactive record in the granted unit = %v, %v", ok, err)
		}
	})
}

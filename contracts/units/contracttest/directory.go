// Package contracttest holds the behavioural suite every units.Directory
// provider and the fake pass.
//
// Layer: testing
package contracttest

import (
	"context"
	"slices"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/contracts/units"
	"github.com/gorazana/core/kernel/scope"
)

// Tree is the ADR-20 R10 fixture: one tenant holding two organisations, a
// department in each, and a team whose members come from both organisations
// and which covers DeptA and DeptB.
type Tree struct {
	OrgA, OrgB, DeptA, DeptB, Team string
}

// All lists the tree's units.
func (tr Tree) All() []string { return []string{tr.OrgA, tr.OrgB, tr.DeptA, tr.DeptB, tr.Team} }

// DirectoryFixture adapts a Directory provider to the suite.
type DirectoryFixture interface {
	Directory() units.Directory
	// Tree builds the fixture structure in the tenant of Context.
	Tree(t *testing.T) Tree
	// Context carries the fixture's tenant and actor.
	Context(t *testing.T, actor scope.ActorID) context.Context
	// Member makes a new actor a member of DeptA and of the team.
	Member(t *testing.T, tree Tree) scope.ActorID
	// Choose returns a request whose session selects unit as the working unit.
	Choose(t *testing.T, unit string) security.Request
}

// Directory runs the suite against a fresh fixture per case.
func Directory(t *testing.T, newFixture func(t *testing.T) DirectoryFixture) {
	t.Helper()
	t.Run("Within agrees with Covered for every pair", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Tree(t)
		ctx := f.Context(t, 0)
		for _, g := range tree.All() {
			covered, err := f.Directory().Covered(ctx, g)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(covered, g) {
				t.Fatalf("Covered(%s) = %v; want the unit itself", g, covered)
			}
			for _, u := range tree.All() {
				within, err := f.Directory().Within(ctx, g, u)
				if err != nil {
					t.Fatal(err)
				}
				if within != slices.Contains(covered, u) {
					t.Fatalf("Within(%s, %s) = %v but Covered(%s) = %v", g, u, within, g, covered)
				}
			}
		}
		for _, pair := range [][2]string{{tree.OrgA, tree.DeptA}, {tree.OrgB, tree.DeptB}, {tree.Team, tree.DeptA}, {tree.Team, tree.DeptB}} {
			if ok, err := f.Directory().Within(ctx, pair[0], pair[1]); !ok || err != nil {
				t.Fatalf("Within(%s, %s) = %v, %v; want true", pair[0], pair[1], ok, err)
			}
		}
		for _, pair := range [][2]string{{tree.OrgA, tree.DeptB}, {tree.DeptA, tree.OrgA}, {tree.OrgA, tree.OrgB}} {
			if ok, err := f.Directory().Within(ctx, pair[0], pair[1]); ok || err != nil {
				t.Fatalf("Within(%s, %s) = %v, %v; want false", pair[0], pair[1], ok, err)
			}
		}
	})
	t.Run("a team spanning organisations has no parent", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Tree(t)
		found, err := f.Directory().Find(f.Context(t, 0), tree.All()...)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != len(tree.All()) {
			t.Fatalf("Find = %v; want every unit of the tree", found)
		}
		if found[tree.Team].Parent != "" || found[tree.DeptA].Parent != tree.OrgA || found[tree.DeptB].Parent != tree.OrgB {
			t.Fatalf("parents = %+v", found)
		}
	})
	t.Run("MemberOf includes teams", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Tree(t)
		actor := f.Member(t, tree)
		member, err := f.Directory().MemberOf(f.Context(t, actor), actor)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(member, tree.DeptA) || !slices.Contains(member, tree.Team) {
			t.Fatalf("MemberOf = %v; want %s and %s", member, tree.DeptA, tree.Team)
		}
	})
	t.Run("Resolve stays within the actor's reach", func(t *testing.T) {
		f := newFixture(t)
		tree := f.Tree(t)
		actor := f.Member(t, tree)
		ctx := f.Context(t, actor)
		member, err := f.Directory().MemberOf(ctx, actor)
		if err != nil {
			t.Fatal(err)
		}
		for _, chosen := range append(tree.All(), "", "unknown.unit:1") {
			got, err := f.Directory().Resolve(ctx, f.Choose(t, chosen))
			if err != nil {
				t.Fatal(err)
			}
			if got == "" {
				continue
			}
			reached := false
			for _, m := range member {
				if ok, err := f.Directory().Within(ctx, m, got); err == nil && ok {
					reached = true
				}
			}
			if !reached {
				t.Fatalf("Resolve(%q) = %q, outside the actor's units %v", chosen, got, member)
			}
		}
	})
}

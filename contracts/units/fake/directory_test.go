package fake_test

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts/security"
	securityfake "github.com/gorazana/core/contracts/security/fake"
	"github.com/gorazana/core/contracts/units"
	"github.com/gorazana/core/contracts/units/contracttest"
	"github.com/gorazana/core/contracts/units/fake"
	"github.com/gorazana/core/kernel/scope"
)

type fixture struct {
	directory *fake.Directory
	next      scope.ActorID
}

func (f *fixture) Directory() units.Directory { return f.directory }
func (f *fixture) Tree(*testing.T) contracttest.Tree {
	tree := contracttest.Tree{OrgA: "directory.unit:1@7", OrgB: "directory.unit:2@7", DeptA: "directory.unit:3@7", DeptB: "directory.unit:4@7", Across: "directory.unit:5@7"}
	f.directory.Add(
		units.Unit{Ref: tree.OrgA, Kind: "a", Label: "A"},
		units.Unit{Ref: tree.OrgB, Kind: "a", Label: "B"},
		units.Unit{Ref: tree.DeptA, Kind: "b", Label: "A1", Parent: tree.OrgA},
		units.Unit{Ref: tree.DeptB, Kind: "b", Label: "B1", Parent: tree.OrgB},
		units.Unit{Ref: tree.Across, Kind: "c", Label: "Across"},
	)
	f.directory.Cover(tree.Across, tree.DeptA, tree.DeptB)
	return tree
}
func (f *fixture) Context(t *testing.T, actor scope.ActorID) context.Context {
	return scope.With(t.Context(), scope.Scope{Tenant: 7, Actor: scope.Actor{ID: actor, Kind: scope.User}})
}
func (f *fixture) Member(_ *testing.T, tree contracttest.Tree) scope.ActorID {
	f.next++
	f.directory.Join(f.next, tree.DeptA, tree.Across)
	return f.next
}
func (f *fixture) Choose(_ *testing.T, unit string) security.Request {
	return &securityfake.Request{Values: map[string]string{fake.SessionKey: unit}}
}

func TestDirectoryFakePassesTheSuite(t *testing.T) {
	contracttest.Directory(t, func(*testing.T) contracttest.DirectoryFixture {
		return &fixture{directory: fake.NewDirectory()}
	})
}

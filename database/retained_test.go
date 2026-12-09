package database_test

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/extension"
	"github.com/gorazana/core/module"
)

func TestRetainedDataKeepsCoreContributionsInTheirDeclaredOrder(t *testing.T) {
	point := database.RetainedData.Descriptor()
	if point.Keys != extension.Unkeyed || point.Key != nil {
		t.Fatal("retained data must remain unkeyed")
	}
	registry := module.NewRegistry()
	want := []database.Retained{
		{Module: "removed", Installation: []string{"parent", "child"}, Scoped: []string{"scoped_parent", "scoped_child"}, ScopedMigrations: []string{"create_parent", "create_child"}},
		{Module: "removed", Scoped: []string{"earlier_table"}, Purged: true},
	}
	database.RetainedData.Add(registry.Registrar("core"), want...)
	if err := registry.Finalize(); err != nil {
		t.Fatal(err)
	}
	if got := database.RetainedData.All(registry); !reflect.DeepEqual(got, want) {
		t.Fatalf("retained declarations were reordered or collapsed: %#v", got)
	}
}

func TestRetainedDataRejectsOtherContributingOwners(t *testing.T) {
	alpha := module.New([]byte(`{"schema":2,"key":"alpha","package":"example.test/alpha","version":"0.9.0","core":"^0.9.0","title":"Alpha","summary":"Retained point fixture"}`))
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Retained point fixture"}`))
	registry := module.NewRegistry(core, alpha)
	legitimate := database.Retained{Module: "removed", Scoped: []string{"removed_rows"}}
	database.RetainedData.Add(registry.Registrar("core"), legitimate)
	database.RetainedData.Add(registry.Registrar("alpha"), database.Retained{Module: "another", Scoped: []string{"another_rows"}})
	err := registry.Finalize()
	if !errs.Is(err, "core.storage.retained_owner") || !errs.Is(err, "core.extension.invalid_item") || errs.KindOf(err) != errs.Invalid {
		t.Fatalf("foreign owner was not rejected at point validation: %v", err)
	}
	if got := database.RetainedData.All(registry); !reflect.DeepEqual(got, []database.Retained{legitimate}) {
		t.Fatalf("foreign contribution entered retained data: %#v", got)
	}
}

package providers

import (
	"reflect"
	"testing"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/module"
)

func TestCoreModuleClonesInputsAndPreservesProviderIdentity(t *testing.T) {
	in := Inputs{
		Sources:      map[string]string{"core": "read-core"},
		Publications: map[string]string{"core": "write-core"},
		Retained:     []database.Retained{{Module: "removed", Installation: []string{"installation"}, Scoped: []string{"parent", "child"}, ScopedMigrations: []string{"first", "second"}, Purged: true}},
	}
	descriptor := Module(in)
	providers := descriptor.Providers()
	if len(providers) != 4 {
		t.Fatalf("Core's provider composition changed: %#v", providers)
	}
	if _, ok := providers[2].(*SingleStoresProvider); !ok {
		t.Fatalf("Core's tenancy.stores default changed: %T", providers[2])
	}
	if _, ok := providers[3].(*SingleTenantsProvider); !ok {
		t.Fatalf("Core's tenancy.tenants default changed: %T", providers[3])
	}
	core, ok := providers[0].(*CoreProvider)
	if !ok {
		t.Fatalf("Core provider identity changed: %T", providers[0])
	}
	workspace := providers[1]
	in.Sources["core"] = "changed"
	in.Publications["core"] = "changed"
	in.Retained[0].Module = "changed"
	in.Retained[0].Installation[0] = "changed"
	in.Retained[0].Scoped[0] = "changed"
	in.Retained[0].ScopedMigrations[0] = "changed"
	in.Retained[0].Purged = false
	if core.SourceDirectories["core"] != "read-core" || core.PublicationDirectories["core"] != "write-core" {
		t.Fatal("caller changed Core's read or publication authority")
	}
	want := []database.Retained{{Module: "removed", Installation: []string{"installation"}, Scoped: []string{"parent", "child"}, ScopedMigrations: []string{"first", "second"}, Purged: true}}
	if !reflect.DeepEqual(core.retained, want) {
		t.Fatalf("caller changed Core's retained declarations: %#v", core.retained)
	}
	providers[0] = nil
	if again := descriptor.Providers(); len(again) != 4 || again[0] != core || again[1] != workspace {
		t.Fatal("Module did not retain its provider instances or exposed its slice")
	}
	if _, ok := descriptor.(module.Purger); !ok {
		t.Fatal("input composition erased Core's workspace purge lifecycle")
	}
}

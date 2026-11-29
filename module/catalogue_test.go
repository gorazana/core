package module

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
)

func TestCatalogueSnapshotRetainsOwnersPhasesAndOptionalProviders(t *testing.T) {
	r := New("core", "alpha", "beta")
	r.SetDescriptors([]Module{
		Definition{Key: "alpha", Catalogue: CatalogueMetadata{Summary: "Alpha", Env: []EnvironmentVariable{{Name: "ALPHA_FLAG", Default: json.RawMessage("false")}}, LandlordTables: []string{"alpha_records"}},
			Services: []foundation.ServiceProvider{
				provider{relations: binding.Relationship{Bindings: []string{"alpha.service"}, Dependencies: []string{"orm"}}},
				optionalProvider{provider: provider{relations: binding.Relationship{Dependencies: []string{"beta.service"}}}, requires: []string{"beta.service"}},
			}},
		Definition{Key: "beta"},
	})
	r.Migrations("beta", FeatureMigrations, migration("beta_create"))
	r.Migrations("alpha", FeatureMigrations, migration("alpha_late"))
	r.Migrations("alpha", IdentityMigrations, migration("alpha_early"))
	r.TenantMigrations("alpha", FeatureMigrations, corecontracts.TenantMigration{
		Signature: "alpha_early", // Different migration realms can share a signature.
		Tables:    []corecontracts.TenantTableDefinition{{Name: "alpha_items", Columns: []string{"tenant_id", "id"}, PrimaryKey: []string{"tenant_id", "id"}}},
		Up:        func(context.Context, schema.Schema) error { panic("snapshot must never migrate") },
	})
	r.Seeders("alpha", DemoSeeds, seed("AlphaDemoSeeder"))
	r.Seeders("alpha", CatalogueSeeds, seed("AlphaPermissions"))
	r.Catalogues("alpha", "alpha", fstest.MapFS{"en.json": {Data: []byte(`{"app_name":"Alpha","app_description":"Alpha description"}`)}})
	r.ObservePermissions([]corecontracts.PermissionDefinition{{Name: "alpha.records.view", Module: "alpha", Description: "Read records"}})
	r.ObservePermissions([]corecontracts.PermissionDefinition{{Name: "alpha.records.view", Module: "alpha", Description: "Read records"}})
	r.ObservePermissions([]corecontracts.PermissionDefinition{{Name: "standalone.records.view", Module: "standalone", Description: "A standalone Gate"}})
	got, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Key != "core" || got[1].Key != "alpha" || got[2].Key != "beta" {
		t.Fatalf("snapshot owner order: %+v", got)
	}
	a := got[1]
	if len(a.Migrations) != 2 || a.Migrations[0].Signature != "alpha_early" || a.Migrations[0].Phase != IdentityMigrations || a.Migrations[1].Signature != "alpha_late" {
		t.Fatalf("migration phase order: %+v", a.Migrations)
	}
	if len(a.TenantMigrations) != 1 || a.TenantMigrations[0].Signature != "alpha_early" || len(got[2].Migrations) != 1 {
		t.Fatal("migration realms or owners were mixed")
	}
	if len(a.Seeders) != 2 || a.Seeders[0].Phase != CatalogueSeeds || a.Seeders[1].Phase != DemoSeeds {
		t.Fatalf("seeder phases lost: %+v", a.Seeders)
	}
	if len(a.Providers) != 2 || a.Providers[0].Optional || !a.Providers[1].Optional || !reflect.DeepEqual(a.Providers[1].OptionalBindings, []string{"beta.service"}) {
		t.Fatalf("provider classes: %+v", a.Providers)
	}
	if len(a.Catalogues) != 1 || a.Catalogues[0].Title != "Alpha" || a.Catalogues[0].Description != "Alpha description" || len(a.Permissions) != 1 {
		t.Fatalf("observed metadata: %+v", a)
	}
	// Nothing returned can mutate the live registry or a later export.
	got[1].Metadata.Env[0].Default[0] = 'x'
	got[1].Metadata.LandlordTables[0] = "changed"
	got[1].Providers[0].Bindings[0] = "changed"
	got[1].Providers[1].OptionalBindings[0] = "changed"
	got[1].TenantMigrations[0].Tables[0].Columns[0] = "changed"
	got[1].TenantMigrations[0].Tables[0].PrimaryKey[0] = "changed"
	got[1].Permissions[0].Name = "changed"
	next, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if string(next[1].Metadata.Env[0].Default) != "false" || next[1].Metadata.LandlordTables[0] != "alpha_records" || next[1].Providers[0].Bindings[0] != "alpha.service" || next[1].Providers[1].OptionalBindings[0] != "beta.service" || next[1].TenantMigrations[0].Tables[0].Columns[0] != "tenant_id" || next[1].TenantMigrations[0].Tables[0].PrimaryKey[0] != "tenant_id" || next[1].Permissions[0].Name != "alpha.records.view" {
		t.Fatal("snapshot mutation reached the registry")
	}
}

func TestDefinitionMetadataAndDescriptorInputAreDefensive(t *testing.T) {
	d := Definition{Key: "alpha", Catalogue: CatalogueMetadata{Env: []EnvironmentVariable{{Name: "ALPHA_NAME", Default: json.RawMessage(`"original"`)}}, SoftBindings: []string{"beta.service"}}}
	copy := d.Metadata()
	copy.Env[0].Default[1] = 'x'
	copy.SoftBindings[0] = "changed"
	if string(d.Catalogue.Env[0].Default) != `"original"` || d.Catalogue.SoftBindings[0] != "beta.service" {
		t.Fatal("Definition.Metadata returned shared slices")
	}
	r := New("alpha")
	r.SetDescriptors([]Module{d})
	d.Catalogue.Env[0].Name = "CHANGED"
	snapshot, err := r.Snapshot()
	if err != nil || snapshot[0].Metadata.Env[0].Name != "ALPHA_NAME" {
		t.Fatalf("descriptor input changed snapshot: %+v, %v", snapshot, err)
	}
}

func TestCatalogueSnapshotIncludesUnnamedRoutesAndDifferentMethods(t *testing.T) {
	r := New("core", "alpha", "beta")
	table := &routeTable{}
	r.recordRoutes(table, "alpha", func() {
		table.infos = append(table.infos,
			info("GET|HEAD", "/alpha/shared", "alpha.index"),
			info("POST", "/alpha/shared", "alpha.create"),
			info("GET|HEAD", "/alpha/unnamed", ""))
	})
	r.recordRoutes(table, "beta", func() { table.infos = append(table.infos, info("POST", "/beta", "beta.create")) })
	got, err := r.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	if len(got[1].Routes) != 3 || len(got[2].Routes) != 1 || got[2].Routes[0].Method != "POST" {
		t.Fatalf("method/path ownership was lost: %+v", got)
	}
	methods, unnamed := map[string]bool{}, false
	for _, route := range got[1].Routes {
		if route.Path == "/alpha/shared" {
			methods[route.Method] = true
		}
		if route.Path == "/alpha/unnamed" && route.Name == "" {
			unnamed = true
		}
	}
	if !methods["GET|HEAD"] || !methods["POST"] || !unnamed {
		t.Fatalf("route evidence was lost: %+v", got[1].Routes)
	}
}

func TestCatalogueSnapshotRejectsInvalidDeclarations(t *testing.T) {
	for name, configure := range map[string]func(*Registry){
		"unknown descriptor":   func(r *Registry) { r.SetDescriptors([]Module{Definition{Key: "unknown"}}) },
		"duplicate descriptor": func(r *Registry) { r.SetDescriptors([]Module{Definition{Key: "alpha"}, Definition{Key: "alpha"}}) },
		"invalid catalogue": func(r *Registry) {
			r.Catalogues("alpha", "alpha", fstest.MapFS{"en.json": {Data: []byte(`{"app_name":7}`)}})
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := New("alpha")
			configure(r)
			if _, err := r.Snapshot(); err == nil {
				t.Fatal("invalid metadata was accepted")
			}
		})
	}
	r := New("alpha")
	r.Catalogues("alpha", "alpha", fstest.MapFS{})
	if _, err := r.Snapshot(); err == nil || !strings.Contains(err.Error(), "alpha") {
		t.Fatalf("missing English catalogue not attributed to its owner: %v", err)
	}
}

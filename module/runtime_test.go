package module

import (
	"context"
	"testing"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"github.com/goravel/framework/contracts/foundation"
	corecontracts "github.com/gorazana/core/contracts"
)

type command struct {
	console.Command
	name string
}

func (c command) Signature() string { return c.name }

type schemaSink struct {
	schema.Schema
	items []schema.Migration
}

func (s *schemaSink) Register(v []schema.Migration) { s.items = append(s.items, v...) }

type seedSink struct {
	seeder.Facade
	items []seeder.Seeder
}

func (s *seedSink) Register(v []seeder.Seeder) { s.items = append(s.items, v...) }

type runtimeApp struct {
	foundation.Application
	m        schemaSink
	seeds    seedSink
	commands []console.Command
}

func (a *runtimeApp) MakeSchema() schema.Schema    { return &a.m }
func (a *runtimeApp) MakeSeeder() seeder.Facade    { return &a.seeds }
func (a *runtimeApp) Commands(c []console.Command) { a.commands = append(a.commands, c...) }
func TestRuntimeBeforeRoutesAndFinalization(t *testing.T) {
	r := New("core", "a", "b")
	app := &runtimeApp{}
	r.Migrations("core", InfrastructureMigrations, migration("jobs"))
	r.Seeders("a", CatalogueSeeds, seed("permissions"))
	r.Commands("b", command{name: "second:run"})
	r.Commands("a", command{name: "work:run"})
	if !r.HasCommand("work:run") || !r.HasCommand("second:run") || r.HasCommand("jobs:work") {
		t.Fatal("HasCommand does not report the registered signatures")
	}
	called := false
	r.Routes("a", func() {
		called = true
		if len(app.commands) != 2 || app.commands[0].Signature() != "work:run" {
			t.Error("runtime late or unordered")
		}
	})
	if err := r.Finalize(app); err == nil {
		t.Fatal("early finalization accepted")
	}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("route contributions lost")
	}
	if len(app.m.items) != 0 {
		t.Fatal("migrations flushed before callback")
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	if len(app.m.items) != 1 || len(app.seeds.items) != 1 {
		t.Fatal("finalization missing")
	}
	if err := r.Finalize(app); err == nil {
		t.Fatal("duplicate finalize accepted")
	}
	if err := r.RegisterRoutes(app); err == nil {
		t.Fatal("duplicate runtime accepted")
	}
	// PERF-F6: after Finalize the registry is frozen and read concurrently;
	// a late registration panics instead of adding a shared error.
	func() {
		defer func() {
			if recover() == nil {
				t.Fatal("late registration accepted")
			}
		}()
		r.Routes("a", func() {})
	}()
	if err := r.Validate(); err != nil {
		t.Fatalf("a refused late registration changed the frozen registry: %v", err)
	}
}
func TestDuplicateRuntimeAndNilRegistrations(t *testing.T) {
	for _, setup := range []func(*Registry){
		func(r *Registry) { r.Commands("a", command{name: "same"}, command{name: "same"}) },
		func(r *Registry) { r.Routes("a", nil) },
		func(r *Registry) { r.Migrations("a", MigrationPhase(999), migration("bad")) },
	} {
		r := New("a")
		setup(r)
		if err := r.Validate(); err == nil {
			t.Fatal("invalid registration accepted")
		}
	}
}

type provider struct {
	foundation.ServiceProvider
	relations binding.Relationship
}

func (p provider) Relationship() binding.Relationship { return p.relations }
func TestProviderDependenciesAreRequired(t *testing.T) {
	p := provider{relations: binding.Relationship{Bindings: []string{"feature"}, Dependencies: []string{"identity"}}}
	if err := ValidateProviders([]foundation.ServiceProvider{p}); err == nil {
		t.Fatal("missing binding ignored")
	}
	if err := ValidateProviders([]foundation.ServiceProvider{p}, "identity"); err != nil {
		t.Fatal(err)
	}
}
func TestTenantSnapshotsAreDefensive(t *testing.T) {
	r := New("a")
	r.TenantMigrations("a", IdentityMigrations, corecontracts.TenantMigration{Signature: "identity", Up: func(_ context.Context, _ schema.Schema) error { return nil }, Tables: []corecontracts.TenantTableDefinition{{Name: "a_members", Columns: []string{"tenant_id", "id"}, PrimaryKey: []string{"tenant_id", "id"}}}})
	first, err := r.TenantMigrationList()
	if err != nil {
		t.Fatal(err)
	}
	first[0].Tables[0].Columns[0] = "bad"
	next, err := r.TenantMigrationList()
	if err != nil {
		t.Fatal(err)
	}
	if next[0].Tables[0].Columns[0] != "tenant_id" {
		t.Fatal("snapshot mutated registry")
	}
}

type fixtureModule struct{ r *Registry }

func (f fixtureModule) Name() string { return "fixture" }
func (f fixtureModule) Providers() []foundation.ServiceProvider {
	return []foundation.ServiceProvider{fixtureProvider{r: f.r}}
}

type fixtureProvider struct{ r *Registry }

func (f fixtureProvider) Register(foundation.Application) {}
func (f fixtureProvider) Boot(foundation.Application) {
	f.r.Migrations("fixture", FeatureMigrations, migration("fixture.table"))
	f.r.Seeders("fixture", CatalogueSeeds, seed("fixture.permissions"))
	f.r.Commands("fixture", command{name: "fixture:run"})
	f.r.Routes("fixture", func() {})
}
func TestRemovingDescriptorRemovesAllContributions(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		r := New("core", "fixture")
		modules := []Module{}
		if enabled {
			modules = append(modules, fixtureModule{r: r})
		}
		for _, m := range modules {
			for _, p := range m.Providers() {
				p.Register(nil)
				p.Boot(nil)
			}
		}
		app := &runtimeApp{}
		if err := r.RegisterRoutes(app); err != nil {
			t.Fatal(err)
		}
		if err := r.Finalize(app); err != nil {
			t.Fatal(err)
		}
		want := 0
		if enabled {
			want = 1
		}
		if len(app.commands) != want || len(app.m.items) != want || len(app.seeds.items) != want || len(r.routes) != want {
			t.Fatal("descriptor removal left registrations")
		}
	}
}

type optionalProvider struct {
	provider
	requires []string
}

func (p optionalProvider) EnabledWithBindings() []string { return p.requires }
func TestOptionalIntegrationDoesNotMakeCapabilityMandatory(t *testing.T) {
	integration := optionalProvider{provider: provider{relations: binding.Relationship{Bindings: []string{"integration"}, Dependencies: []string{"documents"}}}, requires: []string{"documents"}}
	without := EnabledProviders([]foundation.ServiceProvider{integration})
	if len(without) != 0 {
		t.Fatal("optional integration retained without capability")
	}
	with := EnabledProviders([]foundation.ServiceProvider{integration, provider{relations: binding.Relationship{Bindings: []string{"documents"}}}})
	if len(with) != 2 {
		t.Fatal("available integration removed")
	}
	if err := ValidateProviders(with); err != nil {
		t.Fatal(err)
	}
}

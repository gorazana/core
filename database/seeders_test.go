package database_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/goravel/framework/contracts/database/seeder"

	"github.com/gorazana/core/database"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
)

type ordinarySeeder struct {
	name string
	runs int
}

func (s *ordinarySeeder) Signature() string { return s.name }
func (s *ordinarySeeder) Run() error        { s.runs++; return nil }

func seederRegistry() *module.Registry {
	core := module.New([]byte(`{"schema":2,"key":"core","package":"github.com/gorazana/core","version":"0.9.0","core":"^0.9.0","title":"Core","summary":"Seeder fixture"}`))
	files := module.New([]byte(`{"schema":2,"key":"files","package":"example.test/files","version":"1.0.0","core":"^0.9.0","title":"Files","summary":"Seeder fixture"}`))
	directory := module.New([]byte(`{"schema":2,"key":"directory","package":"example.test/directory","version":"1.0.0","core":"^0.9.0","title":"Directory","summary":"Seeder fixture"}`))
	return module.NewRegistry(core, files, directory)
}

func TestSeedersKeepGoravelValuesSeparateFromDemoData(t *testing.T) {
	r := seederRegistry()
	ordinary := &ordinarySeeder{name: "ordinary"}
	demoRuns := 0
	database.Seeders.Add(r.Registrar("core"), ordinary)
	database.DemoSeeders.Add(r.Registrar("files"), database.DemoSeeder{Name: "files.demo", Seed: func(context.Context, int) error { demoRuns++; return nil }})
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	got := database.Seeders.All(r)
	if !reflect.DeepEqual(got, []seeder.Seeder{ordinary}) {
		t.Fatalf("ordinary seed inventory = %#v", got)
	}
	if err := got[0].Run(); err != nil {
		t.Fatal(err)
	}
	if ordinary.runs != 1 || demoRuns != 0 {
		t.Fatalf("ordinary runner invoked demo data: ordinary=%d demo=%d", ordinary.runs, demoRuns)
	}
	demos := database.DemoSeeders.ByOwner(r, "files")
	if len(demos) != 1 || demos[0].Name != "files.demo" {
		t.Fatalf("explicit demo inventory = %#v", demos)
	}
	if err := demos[0].Seed(t.Context(), 5); err != nil {
		t.Fatal(err)
	}
	if ordinary.runs != 1 || demoRuns != 1 {
		t.Fatalf("demo runner invoked ordinary seed: ordinary=%d demo=%d", ordinary.runs, demoRuns)
	}
}

func TestDemoSeedersPreserveOwnerAndRegistrationOrder(t *testing.T) {
	r := seederRegistry()
	seed := func(context.Context, int) error { return nil }
	database.DemoSeeders.Add(r.Registrar("directory"), database.DemoSeeder{Name: "directory.demo", Seed: seed})
	database.DemoSeeders.Add(r.Registrar("files"), database.DemoSeeder{Name: "files.z", Seed: seed}, database.DemoSeeder{Name: "files.a", Seed: seed})
	if err := r.Finalize(); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range database.DemoSeeders.All(r) {
		names = append(names, item.Name)
	}
	if !reflect.DeepEqual(names, []string{"files.z", "files.a", "directory.demo"}) {
		t.Fatalf("demo contribution order = %v", names)
	}
	owned := database.DemoSeeders.ByOwner(r, "files")
	if len(owned) != 2 || owned[0].Name != "files.z" || owned[1].Name != "files.a" {
		t.Fatalf("owner inventory = %#v", owned)
	}
}

func TestDemoSeedersRejectInvalidContributionsDuringBoot(t *testing.T) {
	for _, tc := range []struct {
		name string
		item database.DemoSeeder
		code string
	}{
		{"missing_callback", database.DemoSeeder{Name: "files.demo"}, "core.database.demo_seeder_required"},
		{"foreign_owner", database.DemoSeeder{Name: "directory.demo", Seed: func(context.Context, int) error { return nil }}, "core.extension.foreign_key"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := seederRegistry()
			database.DemoSeeders.Add(r.Registrar("files"), tc.item)
			if err := r.Finalize(); !errs.Is(err, tc.code) {
				t.Fatalf("invalid demo contribution was accepted: %v", err)
			}
			if got := database.DemoSeeders.All(r); len(got) != 0 {
				t.Fatalf("invalid demo contribution entered runtime inventory: %#v", got)
			}
		})
	}
}

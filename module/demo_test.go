package module

import (
	"context"
	"testing"
)

type demoFixture string

func (s demoFixture) Signature() string                   { return string(s) }
func (s demoFixture) Run() error                          { panic("ordinary seed path") }
func (s demoFixture) SeedDemo(context.Context, int) error { return nil }
func TestDemoTasksOnlyExplicitInstalledContributions(t *testing.T) {
	r := New("core", "files", "directory")
	r.Seeders("files", DemoSeeds, demoFixture("files.demo"))
	r.Seeders("directory", DemoSeeds, demoFixture("directory.demo"))
	r.Seeders("core", EntrySeeds, demoFixture("ordinary"))
	tasks, err := r.DemoTasks("directory")
	if err != nil || len(tasks) != 1 || tasks[0].Owner != "directory" {
		t.Fatalf("tasks %v, %v", tasks, err)
	}
	if _, err = r.DemoTasks("files,missing"); err == nil {
		t.Fatal("uninstalled module accepted")
	}
	tasks, err = r.DemoTasks("")
	if err != nil || len(tasks) != 2 {
		t.Fatalf("tasks %v, %v", tasks, err)
	}
}

func TestDemoSeedersNeverRegisteredWithDefaultRunner(t *testing.T) {
	r := New("core", "files")
	r.Seeders("core", EntrySeeds, seed("ordinary"))
	r.Seeders("files", DemoSeeds, demoFixture("files.demo"))
	ordinary, err := r.SeederList()
	if err != nil || len(ordinary) != 1 || ordinary[0].Signature() != "ordinary" {
		t.Fatalf("ordinary seeds %v, %v", ordinary, err)
	}
	app := &runtimeApp{}
	if err := r.RegisterRoutes(app); err != nil {
		t.Fatal(err)
	}
	if err := r.Finalize(app); err != nil {
		t.Fatal(err)
	}
	if len(app.seeds.items) != 1 || app.seeds.items[0].Signature() != "ordinary" {
		t.Fatalf("default runner got %v", app.seeds.items)
	}
	tasks, err := r.DemoTasks("files")
	if err != nil || len(tasks) != 1 || tasks[0].Signature != "files.demo" {
		t.Fatalf("explicit demo selection %v, %v", tasks, err)
	}
}

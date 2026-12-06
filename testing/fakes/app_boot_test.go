package fakes_test

import (
	"path/filepath"
	"testing"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/config"

	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/kernel/subject"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func TestAppProvidesIndependentConfiguration(t *testing.T) {
	first, second := fakes.App(t), fakes.App(t)
	value, err := first.Make(binding.Config)
	if err != nil {
		t.Fatalf("test application has no configuration: %v", err)
	}
	cfg, ok := value.(config.Config)
	if !ok || cfg == nil {
		t.Fatalf("test application configuration is %T", value)
	}
	cfg.Add("fixture.owner", "first")
	if first.MakeConfig().GetString("fixture.owner") != "first" || second.MakeConfig().Get("fixture.owner") != nil {
		t.Fatal("configuration is not owned by its test application")
	}
}

func TestAppFinishesRegistryBootBeforeReturning(t *testing.T) {
	app := fakes.App(t)
	registry, err := module.Of(app)
	if err != nil || registry.Err() != nil {
		t.Fatalf("test application registry is unavailable: %v", err)
	}
	// A completed selection is cached; a first call after Finalize would be an
	// error. The empty test composition needs no invented module descriptor.
	cfg := frameworkconfig.NewApplication(filepath.Join(t.TempDir(), "missing.env"))
	if got := registry.Providers(cfg); len(got) != 0 || registry.Err() != nil {
		t.Fatalf("provider selection was not completed before finalization: %v", registry.Err())
	}
	subject.Types.Add(module.For(app, "core"), subject.Type{Kind: "core.late"})
	if !errs.Is(registry.Err(), "core.extension.finalized") || len(subject.Types.All(registry)) != 0 {
		t.Fatal("test application returned an open registry")
	}
}

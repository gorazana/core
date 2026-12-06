package providers

import (
	"errors"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/testing/fakes"
)

func TestWorkspaceRegistrationsUseTheOwningApplication(t *testing.T) {
	first, second := fakes.App(t), fakes.App(t)
	alpha := module.New([]byte(`{"schema":2,"key":"alpha","package":"example.test/alpha","version":"0.1.0","core":"^0.9.0","title":"Alpha","summary":"Workspace fixture"}`))
	module.Bind(first, module.NewRegistry(Module(Inputs{}), alpha))
	registry, err := newWorkspaceRegistry(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"alpha", "alpha-tools", "alpha-tools-more"} {
		if err := registry.Register(workspaceApp(key)); err != nil {
			t.Fatalf("installed owner %s: %v", key, err)
		}
	}
	for _, key := range []string{"alphabeta", "beta", "old-alpha"} {
		err := registry.Register(workspaceApp(key))
		var typed *errs.Error
		if !errors.As(err, &typed) || typed.Code != "core.workspace.invalid_owner" {
			t.Fatalf("unowned %s: %v", key, err)
		}
	}
	other, err := newWorkspaceRegistry(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Register(workspaceApp("alpha")); err == nil {
		t.Fatal("another application's installed module authorized this app")
	}
	planned := workspaceApp("planned")
	planned.Placeholder = true
	if err := other.Register(planned); err != nil {
		t.Fatalf("product placeholder: %v", err)
	}
}

func TestTenancyWorkspaceKeyRequiresTheInstalledOwner(t *testing.T) {
	app := fakes.App(t)
	tenancy := module.New([]byte(`{"schema":2,"key":"tenancy","package":"github.com/gorazana/tenancy","version":"0.4.0","core":"^0.9.0","title":"Tenancy","summary":"Workspace fixture"}`))
	module.Bind(app, module.NewRegistry(Module(Inputs{}), tenancy))
	registry, err := newWorkspaceRegistry(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(workspaceApp("tenant-profile")); !errs.Is(err, "core.workspace.invalid_owner") {
		t.Fatalf("foreign workspace key accepted: %v", err)
	}
	if err := registry.Register(workspaceApp("tenancy-profile")); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceRegistrationsFailClosedAndPreserveWholeBatchValidation(t *testing.T) {
	if _, err := newWorkspaceRegistry(nil); err == nil {
		t.Fatal("missing application accepted")
	}
	app := fakes.App(t)
	registry, err := newWorkspaceRegistry(app)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(workspaceApp("core-tools"), workspaceApp("missing")); err == nil {
		t.Fatal("partially owned batch accepted")
	}
	if _, ok := registry.App("core-tools"); ok {
		t.Fatal("failed batch changed the workspace registry")
	}
	app.Instance("core.modules", "unavailable")
	app.Fresh("core.modules")
	err = registry.Register(workspaceApp("core-tools"))
	var typed *errs.Error
	if !errors.As(err, &typed) || typed.Code != "core.modules.unavailable" {
		t.Fatalf("registration reused a stale registry: %v", err)
	}
}

func workspaceApp(key string) contracts.WorkspaceApp {
	return contracts.WorkspaceApp{Key: key, Name: key, Icon: "app", Ability: "core.home.view"}
}

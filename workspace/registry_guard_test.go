package workspace_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/gorazana/core/contracts"
	. "github.com/gorazana/core/workspace"
)

func TestRegistryRejectsDuplicateAppKeysAtomically(t *testing.T) {
	for _, test := range []struct {
		name     string
		register func(*Registry, ...contracts.WorkspaceApp) error
	}{
		{"register", (*Registry).Register},
		{"reserve", (*Registry).Reserve},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			existing := contracts.WorkspaceApp{Key: "notes", Name: "Notes", Icon: "edit", Ability: "notes.items.view"}
			if err := registry.Register(existing); err != nil {
				t.Fatal(err)
			}
			before := registry.Apps()
			first := contracts.WorkspaceApp{Key: "planning", Name: "Planning", Icon: "calendar", Ability: "planning.items.view"}
			duplicate := first
			duplicate.Name = "Another planning app"
			if err := test.register(registry, first, duplicate); err == nil {
				t.Error("accepted duplicate app keys in one batch")
			}
			if after := registry.Apps(); !reflect.DeepEqual(after, before) {
				t.Fatalf("duplicate batch changed the registry: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestRegistryRejectsReplacingLiveAppAtomically(t *testing.T) {
	for _, test := range []struct {
		name        string
		register    func(*Registry, ...contracts.WorkspaceApp) error
		placeholder bool
	}{
		{"second live app", (*Registry).Register, false},
		{"registered placeholder", (*Registry).Register, true},
		{"reserved placeholder", (*Registry).Reserve, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			existing := contracts.WorkspaceApp{Key: "notes", Name: "Notes", Icon: "edit", Ability: "notes.items.view", Href: "/notes"}
			if err := registry.Register(existing); err != nil {
				t.Fatal(err)
			}
			planning := contracts.WorkspaceApp{Key: "planning", Name: "Planning", Icon: "calendar", Ability: "planning.items.view"}
			if err := registry.Reserve(planning); err != nil {
				t.Fatal(err)
			}
			before := registry.Apps()
			planning.Href = "/planning"
			newApp := contracts.WorkspaceApp{Key: "logistics", Name: "Logistics", Icon: "dashboard", Ability: "logistics.items.view"}
			replacement := existing
			replacement.Name = "Replacement notes"
			replacement.Placeholder = test.placeholder
			if err := test.register(registry, planning, newApp, replacement); err == nil {
				t.Error("accepted replacement of an implemented app")
			}
			if after := registry.Apps(); !reflect.DeepEqual(after, before) {
				t.Fatalf("rejected replacement changed the registry: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestRegistryRejectsInvalidBatchAtomically(t *testing.T) {
	for _, test := range []struct {
		name     string
		register func(*Registry, ...contracts.WorkspaceApp) error
	}{
		{"register", (*Registry).Register},
		{"reserve", (*Registry).Reserve},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry := NewRegistry()
			before := registry.Apps()
			valid := contracts.WorkspaceApp{Key: "planning", Name: "Planning", Icon: "calendar", Ability: "planning.items.view"}
			invalid := contracts.WorkspaceApp{Key: "unsafe", Name: "Unsafe", Icon: "../secret", Ability: "unsafe.items.view"}
			if err := test.register(registry, valid, invalid); err == nil {
				t.Error("accepted a batch containing an invalid app")
			}
			if after := registry.Apps(); !reflect.DeepEqual(after, before) {
				t.Fatalf("invalid batch changed the registry: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestRegistryRejectsValidationFailureAtomically(t *testing.T) {
	rejected := errors.New("launcher is not declared")
	registry := NewRegistryWithValidation(func(app contracts.WorkspaceApp) error {
		if app.Name == "unapproved.app_name" {
			return rejected
		}
		return nil
	})
	planning := contracts.WorkspaceApp{Key: "planning", Name: "planning.app_name", Icon: "calendar", Ability: "planning.items.view", Href: "/planning"}
	if err := registry.Reserve(planning); err != nil {
		t.Fatal(err)
	}
	before := registry.Apps()
	unapproved := contracts.WorkspaceApp{Key: "logistics", Name: "unapproved.app_name", Icon: "dashboard", Ability: "logistics.items.view"}
	if err := registry.Register(planning, unapproved); !errors.Is(err, rejected) {
		t.Fatalf("validation error = %v, want %v", err, rejected)
	}
	if after := registry.Apps(); !reflect.DeepEqual(after, before) {
		t.Fatalf("failed validation changed the registry: before=%#v after=%#v", before, after)
	}
	if err := registry.Register(planning); err != nil {
		t.Fatalf("approved app could not replace its placeholder: %v", err)
	}
	if app, ok := registry.App("planning"); !ok || app.Placeholder || app.URL() != "/planning" {
		t.Fatalf("approved app did not replace its placeholder: %#v", app)
	}
}

func TestRegistryValidationAllowsReservedApps(t *testing.T) {
	for _, test := range []struct {
		name     string
		register func(*Registry, ...contracts.WorkspaceApp) error
	}{
		{"register", (*Registry).Register},
		{"reserve", (*Registry).Reserve},
	} {
		t.Run(test.name, func(t *testing.T) {
			rejected := errors.New("no implemented launcher is declared")
			registry := NewRegistryWithValidation(func(contracts.WorkspaceApp) error { return rejected })
			planned := contracts.WorkspaceApp{Key: "planning", Name: "Planning", Icon: "calendar", Ability: PlaceholderAbility, Placeholder: true}
			if err := test.register(registry, planned); err != nil {
				t.Fatalf("planned app requires an implemented launcher declaration: %v", err)
			}
			if app, ok := registry.App("planning"); !ok || !app.Placeholder || app.URL() != "/workspaces/planning" {
				t.Fatalf("planned app was not reserved: %#v", app)
			}
			before := registry.Apps()
			planned.Placeholder = false
			if err := registry.Register(planned); !errors.Is(err, rejected) {
				t.Fatalf("unapproved live app validation error = %v, want %v", err, rejected)
			}
			if after := registry.Apps(); !reflect.DeepEqual(after, before) {
				t.Fatalf("failed promotion changed the registry: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestRegistryValidationPreservesStructuralChecks(t *testing.T) {
	registry := NewRegistryWithValidation(func(contracts.WorkspaceApp) error { return nil })
	unsafe := contracts.WorkspaceApp{Key: "notes", Name: "notes.app_name", Icon: "edit", Ability: "notes.items.view", Href: "https://example.test"}
	if err := registry.Register(unsafe); err == nil {
		t.Fatal("additional validation bypassed the local-path requirement")
	}
	if apps := registry.Apps(); len(apps) != 0 {
		t.Fatalf("unsafe app was retained: %#v", apps)
	}
}

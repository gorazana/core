package usecases_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/domain"
	"github.com/gorazana/core/workspace/usecases"
)

type customizablePreferences struct {
	*preferences
	updates int
}

func (p *customizablePreferences) UpdatePins(ctx context.Context, id uint, update func([]string, bool) ([]string, error)) error {
	p.updates++
	settings, err := p.Settings(ctx, id)
	if err != nil {
		return err
	}
	keys, err := update(slices.Clone(p.pins[id]), settings.PinsCustomized)
	if err != nil {
		return err
	}
	settings.PinsCustomized = true
	p.pins[id] = slices.Clone(keys)
	return p.SaveSettings(ctx, id, settings)
}

func defaultPinRegistry(t *testing.T) *workspace.Registry {
	t.Helper()
	registry := workspace.NewRegistry()
	for _, app := range []contracts.WorkspaceApp{
		{Key: "primary", Name: "Primary", Primary: true, Order: 1},
		{Key: "preview", Name: "Preview", Placeholder: true, Order: 5},
		{Key: "first", Name: "First", Order: 10},
		{Key: "child", Name: "Child", Within: "first", Order: 15},
		{Key: "second", Name: "Second", Order: 20},
		{Key: "third", Name: "Third", Order: 30},
		{Key: "fourth", Name: "Fourth", Order: 40},
		{Key: "blocked", Name: "Blocked", Ability: "fixture.secret.view", Order: 50},
	} {
		if app.Ability == "" {
			app.Ability = "fixture.apps.view"
		}
		app.Icon, app.Href = "apps", "/fixture/"+app.Key
		if err := registry.Register(app); err != nil {
			t.Fatal(err)
		}
	}
	return registry
}

func pinKeys(shell usecases.Shell) []string {
	keys := make([]string, len(shell.Pinned))
	for index, app := range shell.Pinned {
		keys[index] = app.Key
	}
	return keys
}

func TestDefaultPinsAreAuthorizedSharedAndReadOnly(t *testing.T) {
	prefs := &customizablePreferences{preferences: newPreferences()}
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	shell, err := ws.Shell(t.Context(), 42, allow("fixture.apps.view"))
	if err != nil || !reflect.DeepEqual(pinKeys(shell), []string{"first", "second", "third"}) {
		t.Fatalf("default pins = %v, error = %v", pinKeys(shell), err)
	}
	for _, key := range []string{"first", "second", "third"} {
		if !shell.IsPinned(key) {
			t.Fatalf("All apps disagrees about default pin %s", key)
		}
	}
	for _, key := range []string{"primary", "preview", "child", "blocked", "fourth"} {
		if shell.IsPinned(key) {
			t.Fatalf("unexpected default pin %s", key)
		}
	}
	if prefs.updates != 0 || len(prefs.pins[42]) != 0 || len(prefs.settings) != 0 {
		t.Fatal("shell read persisted defaults")
	}
}

func TestDefaultPinsCustomizeThenRetainExplicitEmptyThroughDisplaySaveAndReset(t *testing.T) {
	prefs := &customizablePreferences{preferences: newPreferences()}
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	allowed := allow("fixture.apps.view")
	if err := ws.Unpin(t.Context(), 42, "second", allowed); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prefs.pins[42], []string{"first", "third"}) || !prefs.settings[42].PinsCustomized {
		t.Fatalf("first customization lost remaining defaults: %v, %+v", prefs.pins[42], prefs.settings[42])
	}
	if err := ws.Pin(t.Context(), 42, "fourth", allowed); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"first", "third", "fourth"} {
		if err := ws.Unpin(t.Context(), 42, key, allowed); err != nil {
			t.Fatal(err)
		}
	}
	for _, reset := range []bool{false, true} {
		if err := ws.SaveSettings(t.Context(), 42, domain.DefaultWorkspaceSettings(), reset); err != nil {
			t.Fatal(err)
		}
		shell, err := ws.Shell(t.Context(), 42, allowed)
		if err != nil || len(shell.Pinned) != 0 || !prefs.settings[42].PinsCustomized {
			t.Fatalf("display save/reset restored defaults: %v, %v, %+v", pinKeys(shell), err, prefs.settings[42])
		}
	}
}

func TestDefaultPinsKeepLegacyOrderAndHiddenSavedKeys(t *testing.T) {
	prefs := &customizablePreferences{preferences: newPreferences()}
	prefs.pins[42] = []string{"second", "blocked", "first"}
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	shell, err := ws.Shell(t.Context(), 42, allow("fixture.apps.view"))
	if err != nil || !reflect.DeepEqual(pinKeys(shell), []string{"second", "first"}) {
		t.Fatalf("legacy selection reordered or defaulted: %v, %v", pinKeys(shell), err)
	}
	if err := ws.Unpin(t.Context(), 42, "second", allow("fixture.apps.view")); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prefs.pins[42], []string{"blocked", "first"}) {
		t.Fatalf("hidden legacy pin or order lost: %v", prefs.pins[42])
	}
}

func TestDefaultPinsRejectUnauthorizedPinAndRollBackLimitFailure(t *testing.T) {
	prefs := &customizablePreferences{preferences: newPreferences()}
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	if err := ws.Pin(t.Context(), 42, "blocked", allow("fixture.apps.view")); !errors.Is(err, usecases.ErrWorkspaceAppUnavailable) || prefs.updates != 0 {
		t.Fatalf("unauthorized pin reached storage: %v", err)
	}
	prefs.pins[42] = make([]string, usecases.PinLimit)
	for index := range prefs.pins[42] {
		prefs.pins[42][index] = "legacy-" + strconv.Itoa(index)
	}
	before := slices.Clone(prefs.pins[42])
	if err := ws.Pin(t.Context(), 42, "fourth", allow("fixture.apps.view")); !errors.Is(err, usecases.ErrPinLimit) {
		t.Fatalf("pin limit error = %v", err)
	}
	if !reflect.DeepEqual(prefs.pins[42], before) || prefs.settings[42].PinsCustomized {
		t.Fatal("failed pin changed the selection or marker")
	}
}

func TestDefaultPinsKeepLegacyPreferenceImplementationsUsable(t *testing.T) {
	prefs := newPreferences()
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	if err := ws.Pin(t.Context(), 42, "first", allow("fixture.apps.view")); err != nil {
		t.Fatal(err)
	}
	if err := ws.Unpin(t.Context(), 42, "first"); err != nil {
		t.Fatal(err)
	}
	shell, err := ws.Shell(t.Context(), 42, allow("fixture.apps.view"))
	if err != nil || len(shell.Pinned) != 0 {
		t.Fatalf("legacy provider selection = %v, error = %v", pinKeys(shell), err)
	}
}

func TestDefaultPinsDirectUnpinKeepsStoredPinsAndMarksExplicitEmpty(t *testing.T) {
	prefs := &customizablePreferences{preferences: newPreferences()}
	prefs.pins[42] = []string{"second", "first"}
	ws := usecases.NewWorkspace(defaultPinRegistry(t), prefs, nil)
	if err := ws.Unpin(t.Context(), 42, "second"); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(prefs.pins[42], []string{"first"}) || !prefs.settings[42].PinsCustomized {
		t.Fatal("direct unpin lost the stored selection or marker")
	}
	if err := ws.Unpin(t.Context(), 42, "first"); err != nil {
		t.Fatal(err)
	}
	shell, err := ws.Shell(t.Context(), 42, allow("fixture.apps.view"))
	if err != nil || len(shell.Pinned) != 0 || !prefs.settings[42].PinsCustomized {
		t.Fatalf("direct unpin restored defaults: %v, %v", pinKeys(shell), err)
	}
}

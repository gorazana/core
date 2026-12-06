package settings_test

import (
	"testing"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/extension"
)

type definitionRegistrar struct {
	point extension.Descriptor
	items []any
}

func (*definitionRegistrar) Owner() string { return "sample" }
func (r *definitionRegistrar) Contribute(point extension.Descriptor, items []any) {
	r.point = point
	r.items = append(r.items, items...)
}

func TestDefinitionsUseOwnedKeysAndRetainTheirConfiguration(t *testing.T) {
	t.Parallel()
	r := new(definitionRegistrar)
	settings.Definitions.Add(r, settings.Definition{
		Key: "sample.display", Type: settings.TypeEnum, Default: "light",
		Options: []string{"light", "dark"}, Levels: []string{"user"},
		Personal: true, Edit: "sample.display.edit",
	})
	if r.point.Err != nil || r.point.Name != "core.settings" || r.point.Keys != extension.OwnerKeys || !r.point.SameDefinition(settings.Definitions.Descriptor()) || len(r.items) != 1 {
		t.Fatalf("unexpected settings declaration: %#v, %#v", r.point, r.items)
	}
	if r.point.Key(r.items[0]) != "sample.display" {
		t.Fatal("settings registration did not retain its owned key")
	}
	definition := r.items[0].(settings.Definition)
	if definition.Type != settings.TypeEnum || definition.Default != "light" || !definition.Personal || definition.Edit != "sample.display.edit" || len(definition.Options) != 2 || definition.Levels[0] != "user" {
		t.Fatalf("registration changed the definition: %#v", definition)
	}
}

func TestDefinitionTypesRejectZeroAndUnknownTypesAtRegistration(t *testing.T) {
	t.Parallel()
	descriptor := settings.Definitions.Descriptor()
	if descriptor.Validate == nil {
		t.Fatal("type validation must be available to the registry before boot")
	}
	for _, kind := range []settings.Type{settings.TypeString, settings.TypeInt, settings.TypeBool, settings.TypeDuration, settings.TypeEnum, settings.TypeJSON} {
		if kind == 0 {
			t.Fatal("a supported settings type has the invalid zero value")
		}
		if err := descriptor.Validate("sample", settings.Definition{Key: "sample.value", Type: kind}); err != nil {
			t.Errorf("valid type %d: %v", kind, err)
		}
	}
	for _, kind := range []settings.Type{0, 255} {
		if err := descriptor.Validate("sample", settings.Definition{Key: "sample.value", Type: kind}); err == nil {
			t.Errorf("invalid type %d was accepted", kind)
		}
	}
}

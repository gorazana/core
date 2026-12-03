package module

import (
	"slices"
	"testing"

	"github.com/gorazana/core/contracts/security"
	"github.com/gorazana/core/kernel/errs"
)

func TestRegistryRejectsInvalidPermissionAvailabilityWithoutChangingValidDeclarations(t *testing.T) {
	r := NewRegistry(finalModule("alpha"))
	valid := []security.Permission{
		{Name: "alpha.records.view", Label: "Tenant view"},
		{Name: "alpha.records.manage", Label: "Installation manage", Available: security.InstallationOnly},
		{Name: "alpha.records.export", Label: "Shared export", Available: security.Everywhere},
	}
	declared := slices.Clone(valid)
	declared = append(declared,
		security.Permission{Name: "alpha.records.invalid", Label: "Invalid", Available: security.Availability(3)},
		security.Permission{Name: "alpha.records.invalid_high", Label: "Invalid high", Available: security.Availability(255)},
		security.Permission{Name: "alpha.records.export", Label: "Duplicate name", Available: security.TenantOnly},
	)
	before := slices.Clone(declared)
	security.Declarations.Add(r.Registrar("alpha"), declared...)
	err := r.Finalize()
	for _, code := range []string{"core.permissions.invalid_availability", "core.extension.invalid_item", "core.extension.duplicate_key"} {
		if !errs.Is(err, code) {
			t.Errorf("finalization did not report %s: %v", code, err)
		}
	}
	if !slices.Equal(declared, before) {
		t.Fatal("permission validation mutated its input")
	}
	for range 3 {
		if got := r.Finalize(); got == nil || got.Error() != err.Error() {
			t.Fatalf("repeated validation changed diagnostics: %v", got)
		}
		if got := security.Declarations.All(r); !slices.Equal(got, valid) {
			t.Fatalf("invalid or duplicate declarations changed the catalogue: %#v", got)
		}
	}
}

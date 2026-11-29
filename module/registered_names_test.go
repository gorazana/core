package module

import (
	"slices"
	"testing"
	"testing/fstest"

	corecontracts "github.com/gorazana/core/contracts"
)

func TestRegisteredNamesCoverEveryNamespace(t *testing.T) {
	r := New("core", "ledger", "journal")
	r.Settings("ledger", corecontracts.SettingDefinition{Key: "ledger.close.day", Type: corecontracts.SettingString, Scopes: []string{corecontracts.SettingPlatform}})
	r.TenantPermissions("ledger", corecontracts.PermissionDefinition{Name: "ledger.entries.view", Module: "ledger", Description: "View entries"})
	r.ObservePermissions([]corecontracts.PermissionDefinition{{Name: "ledger.platform_entries.view", Module: "ledger"}, {Name: "journal.pages.view", Module: "journal"}})
	r.AuditTypes("ledger", corecontracts.AuditEventType{Type: "ledger.entry.created", Version: 1})
	r.Catalogues("ledger", "ledger", fstest.MapFS{"en.json": {Data: []byte("{}")}})
	names, err := r.RegisteredNames("ledger")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"ledger", "ledger.close.day", "ledger.entries.view", "ledger.entry.created", "ledger.platform_entries.view"}
	if !slices.Equal(names, want) {
		t.Fatalf("registered names = %v, want %v", names, want)
	}
	if other, _ := r.RegisteredNames("journal"); !slices.Equal(other, []string{"journal.pages.view"}) {
		t.Fatalf("journal names = %v", other)
	}
}

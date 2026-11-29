package module

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	corecontracts "github.com/gorazana/core/contracts"
)

func countNothing(context.Context, corecontracts.ModulePurge, bool) (int64, error) { return 0, nil }

func TestPurgeHandlersKeepTheirOwnerAndOrder(t *testing.T) {
	r := New("core", "settings", "files")
	r.PurgeHandlers("files", corecontracts.ModulePurger{Key: "files.stored", Label: "stored files", Files: true, Tenant: countNothing})
	r.PurgeHandlers("settings", corecontracts.ModulePurger{Key: "settings.values", Label: "setting values", Landlord: countNothing, Tenant: countNothing})
	handlers, err := r.PurgeHandlerList()
	if err != nil {
		t.Fatal(err)
	}
	if len(handlers) != 2 || handlers[0].Owner != "settings" || handlers[0].Key != "settings.values" || handlers[1].Owner != "files" || !handlers[1].Files {
		t.Fatalf("handlers = %+v", handlers)
	}
}

func TestPurgeHandlersAreValidated(t *testing.T) {
	cases := map[string]struct {
		owner  string
		purger corecontracts.ModulePurger
		want   string
	}{
		"another module's namespace": {"settings", corecontracts.ModulePurger{Key: "files.stored", Label: "x", Tenant: countNothing}, "must use its owner namespace"},
		"no label":                   {"settings", corecontracts.ModulePurger{Key: "settings.values", Tenant: countNothing}, "invalid purge handler"},
		"no work":                    {"settings", corecontracts.ModulePurger{Key: "settings.values", Label: "x"}, "invalid purge handler"},
		"not a dotted key":           {"settings", corecontracts.ModulePurger{Key: "settings", Label: "x", Tenant: countNothing}, "purge handler"},
		"unknown owner":              {"ghost", corecontracts.ModulePurger{Key: "ghost.rows", Label: "x", Tenant: countNothing}, "unknown module owner"},
	}
	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			r := New("core", "settings", "files")
			r.PurgeHandlers(test.owner, test.purger)
			if _, err := r.PurgeHandlerList(); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error = %v, want %q", err, test.want)
			}
		})
	}
	r := New("core", "settings")
	valid := corecontracts.ModulePurger{Key: "settings.values", Label: "setting values", Tenant: countNothing}
	r.PurgeHandlers("settings", valid)
	r.PurgeHandlers("settings", valid)
	if _, err := r.PurgeHandlerList(); err == nil || !strings.Contains(err.Error(), "duplicate purge handler") {
		t.Fatalf("a purge handler was registered twice: %v", err)
	}
}

// An installed module's exact registry names let purge handlers recognise a
// name outside the "<key>." namespace (a reviewed legacy name).
func TestOwnedNamesListsOnlyTheOwnersRegistrations(t *testing.T) {
	r := New("core", "ledger", "journal")
	handle := func(context.Context, corecontracts.JobRun) error { return nil }
	r.Settings("ledger", corecontracts.SettingDefinition{Key: "ledger.close.day", Type: corecontracts.SettingString, Scopes: []string{corecontracts.SettingPlatform}})
	r.Settings("journal", corecontracts.SettingDefinition{Key: "journal.pages.size", Type: corecontracts.SettingString, Scopes: []string{corecontracts.SettingPlatform}})
	r.JobTypes("ledger", corecontracts.JobDefinition{Type: "ledger.close.run", Version: 1, Handle: handle, MaxAttempts: 1, Timeout: time.Minute})
	r.ScheduledTasks("ledger", corecontracts.ScheduledTask{Key: "ledger.close.nightly", Job: "ledger.close.run", Cron: "0 1 * * *", Scope: corecontracts.SchedulePlatform})
	r.NotificationTypes("ledger", corecontracts.NotificationType{Key: "ledger.closed", Category: corecontracts.NoticeService, Title: "ledger.closed_title"})
	names, err := r.OwnedNames("ledger")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"ledger.close.day", "ledger.close.nightly", "ledger.close.run", "ledger.closed"}; !slices.Equal(names, want) {
		t.Fatalf("owned names = %v, want %v", names, want)
	}
	if other, _ := r.OwnedNames("ghost"); len(other) != 0 {
		t.Fatalf("an unknown owner owns %v", other)
	}
}

func TestKernelAndBaseMembership(t *testing.T) {
	for _, key := range []string{"access", "tenancy"} {
		if !Kernel(key) || !Base(key) {
			t.Errorf("%s is a kernel module", key)
		}
	}
	for _, key := range []string{"localisation", "settings", "jobs", "notifications", "files", "audit"} {
		if Kernel(key) || !Base(key) {
			t.Errorf("%s is a base module outside the kernel", key)
		}
	}
	for _, key := range []string{"health", "backup", "numbering", "", "core"} {
		if Kernel(key) || Base(key) {
			t.Errorf("%s is neither kernel nor base", key)
		}
	}
}

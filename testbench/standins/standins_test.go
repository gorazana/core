package standins

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

func TestOnlyDeclaredPermissionsBelongToOneIdentity(t *testing.T) {
	f := NewIdentity([]string{"invoices.items.view"})
	for _, c := range []struct {
		id         uint
		permission string
		want       bool
	}{{UserID, "invoices.items.view", true}, {UserID, "invoices.items.edit", false}, {UserID + 1, "invoices.items.view", false}, {0, "invoices.items.view", false}} {
		got, err := f.Allows(t.Context(), c.id, c.permission)
		if err != nil || got != c.want {
			t.Fatalf("%+v: %v %v", c, got, err)
		}
	}
	if err := f.SeedLandlordPermissions(t.Context(), "invoices", []security.Permission{{Name: "invoices.items.edit"}}); err != nil {
		t.Fatal(err)
	}
	if allowed, _ := f.Allows(t.Context(), UserID, "invoices.items.edit"); allowed {
		t.Fatal("catalogue installation granted permission")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := f.UserID(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("identity ignored cancellation: %v", err)
	}
}
func TestTenantRequiresTheOneFixedScope(t *testing.T) {
	fixture := Tenant{Connection: "sqlite"}
	if _, _, err := fixture.EnterTenant(t.Context(), OrganisationID+1); !errors.Is(err, contracts.ErrTenantUnavailable) {
		t.Fatal(err)
	}
	ctx, release, err := fixture.EnterTenant(t.Context(), OrganisationID)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	scope := kernelscope.From(ctx)
	ok := scope.Tenant != 0
	if !ok || uint(scope.Tenant) != OrganisationID {
		t.Fatal(scope)
	}
	for _, ctx := range []context.Context{t.Context(), kernelscope.WithTenant(t.Context(), kernelscope.TenantID(2)), kernelscope.WithTenant(t.Context(), 0)} {
		if _, err := fixture.TenantDatabase(ctx); err == nil {
			t.Fatal("foreign or unscoped database accepted")
		}
	}
	if _, err := (Tenant{}).TenantDatabase(ctx); err == nil {
		t.Fatal("unconfigured physical store accepted")
	}
}
func TestFixturesRequireExplicitBenchOwnershipAndProcess(t *testing.T) {
	app := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(app, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	previous := support.RelativePath
	support.RelativePath = app
	t.Cleanup(func() { support.RelativePath = previous })
	provider := Module(Config{Capabilities: []string{contracts.CurrentIdentityBinding}}).Providers()[0].(*Provider)
	cfg := standinConfig{environment: "testing"}
	t.Setenv(EnableEnv, "1")
	if err := provider.Configure(cfg); err == nil {
		t.Fatal("fixture accepted unmarked app")
	}
	write(MarkerName, MarkerValue)
	t.Setenv(EnableEnv, "")
	if err := provider.Configure(cfg); err == nil {
		t.Fatal("fixture activated outside bench command")
	}
	t.Setenv(EnableEnv, "1")
	if err := provider.Configure(cfg); err != nil {
		t.Fatal(err)
	}
	provider = Module(Config{Capabilities: []string{"database.sql"}}).Providers()[0].(*Provider)
	if err := provider.Configure(cfg); err == nil {
		t.Fatal("fixture claimed arbitrary binding")
	}
}
func TestTenantMigrationsRequireTheOwnedDatabaseCapability(t *testing.T) {
	if !(Config{Capabilities: []string{contracts.TenantDatabaseProviderBinding}}).OwnsDatabase() {
		t.Fatal("database-only fixture did not own migration")
	}
	if (Config{Capabilities: []string{contracts.TenantOperationsBinding}}).OwnsDatabase() {
		t.Fatal("operations-only fixture claimed another provider's database")
	}
}

func TestStandinModuleConstructionNeedsNoEnvironmentOrFiles(t *testing.T) {
	previous := support.RelativePath
	support.RelativePath = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { support.RelativePath = previous })
	t.Setenv(EnableEnv, "")
	c := Config{Capabilities: []string{contracts.CurrentIdentityBinding}, Packages: []string{"invoices"}, TenantPackages: []string{"invoices"}}
	descriptor := Module(c)
	if descriptor.Manifest().Key != Key || len(descriptor.Providers()) != 1 {
		t.Fatal("passive construction failed without a bench")
	}
	provider := descriptor.Providers()[0].(*Provider)
	if err := provider.Configure(standinConfig{environment: "testing"}); err == nil {
		t.Fatal("unmarked environment passed Configure")
	}
	if _, err := os.Lstat(support.RelativePath); !os.IsNotExist(err) {
		t.Fatalf("construction created bench files: %v", err)
	}
	c.Capabilities[0], c.Packages[0], c.TenantPackages[0] = "changed", "changed", "changed"
	if provider.config.Capabilities[0] != contracts.CurrentIdentityBinding || provider.config.Packages[0] != "invoices" || provider.config.TenantPackages[0] != "invoices" {
		t.Fatal("descriptor retained mutable caller inputs")
	}
}

func TestStandinConfigRejectsInvalidCapabilitiesAndPackageKeys(t *testing.T) {
	markedStandinBench(t)
	for name, c := range map[string]Config{
		"unsupported capability":  {Capabilities: []string{"database.sql"}},
		"repeated capability":     {Capabilities: []string{contracts.CurrentIdentityBinding, contracts.CurrentIdentityBinding}},
		"invalid package":         {Packages: []string{"Bad.Key"}},
		"core package":            {Packages: []string{"core"}},
		"fixture package":         {Packages: []string{Key}},
		"invalid tenant package":  {Packages: []string{"invoices"}, TenantPackages: []string{"Bad.Key"}},
		"tenant outside packages": {Packages: []string{"invoices"}, TenantPackages: []string{"orders"}},
	} {
		t.Run(name, func(t *testing.T) {
			provider := Module(c).Providers()[0].(*Provider)
			if err := provider.Configure(standinConfig{environment: "testing"}); err == nil {
				t.Fatal("invalid static inputs passed Configure")
			}
		})
	}
}

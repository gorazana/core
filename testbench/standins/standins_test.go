package standins

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/goravel/framework/support"
	"github.com/gorazana/core/contracts/security"
	kernelscope "github.com/gorazana/core/kernel/scope"
)

func TestWorkspaceTenantsListsTheOneBenchTenant(t *testing.T) {
	ctx := kernelscope.WithTenant(t.Context(), kernelscope.TenantID(OrganisationID))
	listed, err := (WorkspaceTenants{}).ForUser(ctx, UserID)
	if err != nil || len(listed) != 1 || listed[0].ID != OrganisationID || !listed[0].Current {
		t.Fatalf("ForUser = %+v, %v", listed, err)
	}
	if other, err := (WorkspaceTenants{}).ForUser(ctx, UserID+1); err != nil || len(other) != 0 {
		t.Fatalf("another account lists %+v, %v", other, err)
	}
	if err := (WorkspaceTenants{}).Select(ctx, UserID, OrganisationID+1); err == nil {
		t.Fatal("selected a tenant the bench does not have")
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
	provider := Module(Config{Capabilities: []string{security.IdentityBinding}}).Providers()[0].(*Provider)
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
func TestStandinModuleConstructionNeedsNoEnvironmentOrFiles(t *testing.T) {
	previous := support.RelativePath
	support.RelativePath = filepath.Join(t.TempDir(), "absent")
	t.Cleanup(func() { support.RelativePath = previous })
	t.Setenv(EnableEnv, "")
	c := Config{Capabilities: []string{security.IdentityBinding}, Packages: []string{"invoices"}}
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
	c.Capabilities[0], c.Packages[0] = "changed", "changed"
	if provider.config.Capabilities[0] != security.IdentityBinding || provider.config.Packages[0] != "invoices" {
		t.Fatal("descriptor retained mutable caller inputs")
	}
}

func TestStandinConfigRejectsInvalidCapabilitiesAndPackageKeys(t *testing.T) {
	markedStandinBench(t)
	for name, c := range map[string]Config{
		"unsupported capability": {Capabilities: []string{"database.sql"}},
		"repeated capability":    {Capabilities: []string{security.IdentityBinding, security.IdentityBinding}},
		"invalid package":        {Packages: []string{"Bad.Key"}},
		"core package":           {Packages: []string{"core"}},
		"fixture package":        {Packages: []string{Key}},
	} {
		t.Run(name, func(t *testing.T) {
			provider := Module(c).Providers()[0].(*Provider)
			if err := provider.Configure(standinConfig{environment: "testing"}); err == nil {
				t.Fatal("invalid static inputs passed Configure")
			}
		})
	}
}

package testbench

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/contracts/security"
)

func TestAddRestoresSelectionBeforeAndAfterCompositionChange(t *testing.T) {
	for _, failure := range []string{"go mod edit", "go mod tidy", "go build"} {
		t.Run(failure, func(t *testing.T) {
			app := fixtureBench(t)
			consumer := benchSourceFixture(t, "billing", nil, requiredCapabilities("security.current_identity"))
			benchInstallFixture(t, app, consumer, "finance")
			if err := addPackages(app, []string{consumer}, benchExecutor(t, nil)); err != nil {
				t.Fatal(err)
			}
			generatedStandinConfig(t, app)
			composition := get(t, app, "bootstrap/modules.go")
			gm := get(t, app, "go.mod")
			real := benchSourceFixture(t, "identityprovider", providedCapabilities("security.current_identity"), nil)
			err := addPackages(app, []string{real}, benchExecutor(t, func(c *exec.Cmd) error {
				cmd := strings.Join(c.Args, " ")
				if strings.HasPrefix(cmd, "go mod edit") {
					put(t, app, "go.mod", get(t, app, "go.mod")+"\n// altered by failed operation\n")
					put(t, app, "go.sum", "fresh")
				}
				if strings.HasPrefix(cmd, failure) {
					if failure != "go mod edit" && get(t, app, "bootstrap/modules.go") == composition {
						t.Fatal("failure occurred before proposed composition")
					}
					return errors.New("injected verification error")
				}
				return nil
			}))
			if err == nil {
				t.Fatal("injected failure was swallowed")
			}
			if get(t, app, "bootstrap/modules.go") != composition || get(t, app, "go.mod") != gm {
				t.Fatal("failed add changed the existing selection and its static fixture inputs")
			}
			for _, p := range []string{"go.sum", "modules/identityprovider"} {
				if _, err := os.Lstat(filepath.Join(app, p)); !os.IsNotExist(err) {
					t.Fatalf("%s survived rollback: %v", p, err)
				}
			}
			if _, err := os.Readlink(filepath.Join(app, "modules/finance/billing")); err != nil {
				t.Fatal(err)
			}
			if get(t, real, "module.go") == "" {
				t.Fatal("external checkout lost")
			}
		})
	}
}

func TestRuntimeContractsAndTenantRouteOwnership(t *testing.T) {
	app := fixtureBench(t)
	appModule, err := modulePath(app)
	if err != nil {
		t.Fatal(err)
	}
	linkedLock, err := readBenchLinkedLock(app, appModule)
	if err != nil {
		t.Fatal(err)
	}
	plain := benchSourceFixture(t, "invoices", nil, requiredCapabilities(security.IdentityBinding))
	tenant := benchSourceFixture(t, "orders", nil, requiredCapabilities(contracts.TenantDatabaseProviderBinding))
	_, ordered, err := selectPackages(app, []string{plain, tenant}, linkedLock.lock)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fixtureConfig(ordered)
	if !slices.Equal(cfg.TenantPackages, []string{"orders"}) || !slices.Equal(cfg.Packages, []string{"invoices", "orders"}) || !slices.Equal(cfg.Capabilities, []string{security.IdentityBinding, contracts.TenantDatabaseProviderBinding}) {
		t.Fatalf("bad mixed selection: %+v", cfg)
	}
	real := benchSourceFixture(t, "zauth", providedCapabilities(security.IdentityBinding), nil)
	_, ordered, err = selectPackages(app, []string{plain, tenant, real}, linkedLock.lock)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, p := range ordered {
		keys = append(keys, p.Key)
	}
	// Explicit source order stays under the application's authority; the
	// registry orders providers from the complete capability declarations.
	if !slices.Equal(keys, []string{"testbench", "invoices", "orders", "zauth"}) || slices.Contains(fixtureConfig(ordered).Capabilities, security.IdentityBinding) {
		t.Fatalf("provider replacement changed explicit selection: %v", keys)
	}
}

func TestFixtureWriteDoesNotMutateExternalHardlink(t *testing.T) {
	app := fixtureBench(t)
	outside := t.TempDir()
	put(t, outside, "original", bare)
	composition := filepath.Join(app, "bootstrap/modules.go")
	if err := os.Remove(composition); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(outside, "original"), composition); err != nil {
		t.Skip(err)
	}
	consumer := benchSourceFixture(t, "invoices", nil, requiredCapabilities(security.IdentityBinding))
	if err := addPackages(app, []string{consumer}, benchExecutor(t, nil)); err != nil {
		t.Fatal(err)
	}
	generatedStandinConfig(t, app)
	if get(t, outside, "original") != bare {
		t.Fatal("fixture publication changed external inode")
	}
}

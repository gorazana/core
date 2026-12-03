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
	"github.com/gorazana/core/testbench/standins"
)

func TestAddRestoresSelectionBeforeAndAfterCompositionChange(t *testing.T) {
	for _, failure := range []string{"go mod edit", "go mod tidy", "go build"} {
		t.Run(failure, func(t *testing.T) {
			app := fixtureBench(t)
			consumer := dependencyFixture(t, "billing", "finance")
			put(t, consumer, "module.json", `{"key":"billing","defaultGroup":"finance","requires":{"bindings":["security.current_identity"]}}`)
			if err := addPackages(app, []string{consumer}, func(*exec.Cmd) error { return nil }); err != nil {
				t.Fatal(err)
			}
			config := get(t, app, standins.ConfigName)
			composition := get(t, app, "bootstrap/modules.go")
			gm := get(t, app, "go.mod")
			real := dependencyFixture(t, "identityprovider", "identity")
			put(t, real, "module.json", `{"key":"identityprovider","defaultGroup":"identity","provides":{"bindings":["security.current_identity"]}}`)
			err := addPackages(app, []string{real}, func(c *exec.Cmd) error {
				cmd := strings.Join(c.Args, " ")
				if strings.HasPrefix(cmd, "go mod edit") {
					put(t, app, "go.mod", "altered")
					put(t, app, "go.sum", "fresh")
				}
				if strings.HasPrefix(cmd, failure) {
					if failure != "go mod edit" && get(t, app, "bootstrap/modules.go") == composition {
						t.Fatal("failure occurred before proposed composition")
					}
					return errors.New("injected verification error")
				}
				return nil
			})
			if err == nil {
				t.Fatal("injected failure was swallowed")
			}
			if get(t, app, "bootstrap/modules.go") != composition || get(t, app, standins.ConfigName) != config || get(t, app, "go.mod") != gm {
				t.Fatal("failed add changed the existing selection")
			}
			for _, p := range []string{"go.sum", "modules/identity"} {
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
	plain := dependencyFixture(t, "invoices", "finance")
	tenant := dependencyFixture(t, "orders", "sales")
	put(t, plain, "module.json", `{"key":"invoices","defaultGroup":"finance","runtimeRequires":["security.current_identity"],"routes":{"web":["/invoices"]}}`)
	put(t, tenant, "module.json", `{"key":"orders","defaultGroup":"sales","runtimeRequires":["tenancy.database"],"routes":{"web":["/orders"],"api":["/api/orders"]}}`)
	_, ordered, err := selectPackages(app, []string{plain, tenant}, linkedLock.lock)
	if err != nil {
		t.Fatal(err)
	}
	cfg := fixtureConfig(ordered)
	if !slices.Equal(cfg.TenantRoutes, []string{"/api/orders", "/orders"}) || !slices.Equal(cfg.Bindings, []string{contracts.CurrentIdentityBinding, contracts.TenantDatabaseProviderBinding}) {
		t.Fatalf("bad mixed selection: %+v", cfg)
	}
	real := dependencyFixture(t, "zauth", "identity")
	put(t, real, "module.json", `{"key":"zauth","defaultGroup":"identity","provides":{"bindings":["security.current_identity"]}}`)
	_, ordered, err = selectPackages(app, []string{plain, tenant, real}, linkedLock.lock)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{}
	for _, p := range ordered {
		keys = append(keys, p.Key)
	}
	if slices.Index(keys, "zauth") > slices.Index(keys, "invoices") || slices.Contains(fixtureConfig(ordered).Bindings, contracts.CurrentIdentityBinding) {
		t.Fatalf("provider order/selection: %v", keys)
	}
}
func TestFixtureWriteDoesNotMutateExternalHardlink(t *testing.T) {
	app := fixtureBench(t)
	outside := t.TempDir()
	put(t, outside, "original", "unchanged")
	if err := os.Link(filepath.Join(outside, "original"), filepath.Join(app, standins.ConfigName)); err != nil {
		t.Skip(err)
	}
	cfg := localPackage{fixture: true}
	cfg.Provides.Bindings = []string{contracts.CurrentIdentityBinding}
	if _, err := publishFixtures(app, []localPackage{cfg}); err != nil {
		t.Fatal(err)
	}
	if get(t, outside, "original") != "unchanged" {
		t.Fatal("fixture publication changed external inode")
	}
}

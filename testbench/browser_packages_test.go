package testbench

import (
	"strings"
	"testing"

	"github.com/gorazana/core/internal/browserpackages"
	"github.com/gorazana/core/module/manifest"
)

const benchBrowserSeed = `package browsertest

import (
	"testing"

	"github.com/goravel/framework/contracts/foundation"
)

func Configure(b foundation.ApplicationBuilder) foundation.ApplicationBuilder { return b }
func Seed(t *testing.T, app foundation.Application)                         {}
`

// ADR-23 R59.6: testbench add writes the browser package list for its linked
// checkouts: every one that ships testing/browsertest, in composition order,
// the security.identity provider last.
func TestAddPackagesListsLinkedBrowserSeedsWithTheIdentityProviderLast(t *testing.T) {
	app := benchApplicationFixture(t, "example.com/bench")
	put(t, app, browserpackages.Server, "package browser_test\n")
	put(t, app, browserpackages.Path, "package browser_test\n")
	identity := benchSourceFixture(t, "identity", []manifest.Capability{{Capability: browserpackages.IdentityCapability, Version: manifest.APIVersion{Major: 1}}}, nil)
	tenants := benchSourceFixture(t, "tenants", nil, nil)
	notes := benchSourceFixture(t, "notes", nil, nil)
	put(t, identity, "testing/browsertest/browsertest.go", benchBrowserSeed)
	put(t, tenants, "testing/browsertest/browsertest.go", benchBrowserSeed)
	if err := addPackages(app, []string{identity, tenants, notes}, benchExecutor(t, nil)); err != nil {
		t.Fatal(err)
	}
	list := get(t, app, browserpackages.Path)
	tenantsAt, identityAt := strings.Index(list, `Key: "tenants"`), strings.Index(list, `Key: "identity"`)
	if tenantsAt < 0 || identityAt < tenantsAt || strings.Contains(list, `Key: "notes"`) ||
		!strings.Contains(list, `"example.com/identity/testing/browsertest"`) || !strings.Contains(list, `"example.com/tenants/testing/browsertest"`) {
		t.Fatalf("linked browser packages not listed, identity last:\n%s", list)
	}
}

package catalogue

import (
	"github.com/gorazana/core/module"
	"testing"
)

func TestNeutralSecurityContractsAllowReplaceableProviders(t *testing.T) {
	for _, key := range []string{"access", "fakeauth"} {
		provider, consumer := checkManifestFixture(t, key), checkManifestFixture(t, "tenancy")
		provider.Provides.Bindings = []string{"security.landlord_accounts"}
		consumer.Requires.Modules = []string{}
		consumer.Requires.Bindings = []string{"security.landlord_accounts"}
		requireNoManifestDiagnostics(t, CheckManifests([]Manifest{provider, consumer}, manifestCheckOptions()))
		requireManifestDiagnostic(t, CheckManifests([]Manifest{consumer}, manifestCheckOptions()), "manifest.dependency", "tenancy", "security.landlord_accounts")
		other := checkManifestFixture(t, "otherauth")
		other.Provides.Bindings = []string{"security.landlord_accounts"}
		requireManifestDiagnostic(t, CheckManifests([]Manifest{provider, other, consumer}, manifestCheckOptions()), "manifest.collision", "otherauth", "security.landlord_accounts")
	}
}

func TestExportSecurityRequirementsDoesNotNameInstalledProvider(t *testing.T) {
	provider, consumer := exportFixture("fakeauth"), exportFixture("tenancy")
	provider.Providers = []module.ProviderSnapshot{{Bindings: []string{"security.landlord_accounts"}}}
	consumer.Providers = []module.ProviderSnapshot{{Dependencies: []string{"security.landlord_accounts"}}}
	got, err := BuildManifests([]module.ModuleSnapshot{provider, consumer}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got[1].Requires.Modules) != 0 || len(got[1].Requires.Bindings) != 1 {
		t.Fatalf("portable manifest tied to selected provider: %+v", got[1].Requires)
	}
}

func TestSecurityNamespaceDoesNotGrantUnknownContracts(t *testing.T) {
	provider := checkManifestFixture(t, "fakeauth")
	provider.Provides.Bindings = []string{"security.unreviewed"}
	requireManifestDiagnostic(t, CheckManifests([]Manifest{provider}, manifestCheckOptions()), "manifest.namespace", "fakeauth", "security.unreviewed")
}

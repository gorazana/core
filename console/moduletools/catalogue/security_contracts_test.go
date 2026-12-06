package catalogue

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestNeutralSecurityContractsAllowReplaceableProviders(t *testing.T) {
	for _, key := range []string{"access", "fakeauth"} {
		provider := capabilityManifest(t, key, `"provides":[{"capability":"security.landlord_accounts","version":"1.0"}]`)
		consumer := capabilityManifest(t, "tenancy", `"requires":[{"capability":"security.landlord_accounts","range":"^1"}]`)
		if got := checkDeclared(t, []manifest.Manifest{provider, consumer}, ManifestCheckOptions{}); len(got) != 0 {
			t.Fatalf("replaceable provider rejected: %#v", got)
		}
		declaredCheckDiagnostic(t, checkDeclared(t, []manifest.Manifest{consumer}, ManifestCheckOptions{}), "core.capability.missing", "tenancy", "security.landlord_accounts")
		other := capabilityManifest(t, "otherauth", `"provides":[{"capability":"security.landlord_accounts","version":"1.0"}]`)
		got := checkDeclared(t, []manifest.Manifest{provider, other, consumer}, ManifestCheckOptions{})
		declaredCheckDiagnostic(t, got, "core.capability.ambiguous", "", "security.landlord_accounts", "config/core.go")
		if diagnosticError(got) != nil {
			t.Fatalf("replaceable providers became a static fatal error: %#v", got)
		}
	}
}

func TestExportSecurityRequirementsDoesNotNameInstalledProvider(t *testing.T) {
	consumer := capabilityManifest(t, "tenancy", `"requires":[{"capability":"security.landlord_accounts","range":"^1"}]`)
	raw, err := json.Marshal([]manifest.Manifest{consumer})
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeDescriptions(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got[0].Requires) != 1 || got[0].Requires[0].Capability != "security.landlord_accounts" || got[0].Requires[0].Range != "^1" {
		t.Fatalf("portable capability requirement changed: %#v", got)
	}
}

func TestSecurityCapabilitiesDoNotDependOnAStaticProviderAllowlist(t *testing.T) {
	provider := capabilityManifest(t, "fakeauth", `"provides":[{"capability":"security.additional_identity","version":"1.0"}]`)
	if got := checkDeclared(t, []manifest.Manifest{provider}, ManifestCheckOptions{}); len(got) != 0 {
		t.Fatalf("interface owner was confused with provider ownership: %#v", got)
	}
}

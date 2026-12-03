package catalogue

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestDeclaredChecksAcceptOptionalAbsenceAndConsumerOwnedCapabilities(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"provides":[{"capability":"consumer.reader","version":"1.2"}],"requires":[{"capability":"uninstalled.reader","range":"^1","optional":true}],"storage":{"installation":["alpha_state"],"scoped":["alpha_items"]}`)
	options := ManifestCheckOptions{NPMPackages: []string{"alpha", "@alphabeta/client", "@scope/alpha"}}
	for _, input := range [][]manifest.Manifest{nil, {alpha}} {
		if diagnostics := CheckManifests(input, options); diagnostics == nil || len(diagnostics) != 0 {
			t.Fatalf("valid declarations or optional absence rejected: %#v", diagnostics)
		}
	}
}

func TestDeclaredChecksRejectInvalidTypedDeclarations(t *testing.T) {
	for name, change := range map[string]func(*manifest.Manifest){
		"schema one":                    func(m *manifest.Manifest) { m.Schema = 1 },
		"missing package":               func(m *manifest.Manifest) { m.Package = "" },
		"negative API major":            func(m *manifest.Manifest) { m.Provides[0].Version.Major = -1 },
		"negative API minor":            func(m *manifest.Manifest) { m.Provides[0].Version.Minor = -1 },
		"invalid requirement range":     func(m *manifest.Manifest) { m.Requires[0].Range = "*" },
		"duplicate provided capability": func(m *manifest.Manifest) { m.Provides = append(m.Provides, m.Provides[0]) },
		"duplicate required capability": func(m *manifest.Manifest) { m.Requires = append(m.Requires, m.Requires[0]) },
		"invalid licence path":          func(m *manifest.Manifest) { m.Licences = []string{"../LICENSE"} },
	} {
		t.Run(name, func(t *testing.T) {
			m := declaredCheckFixture(t, "alpha", `"provides":[{"capability":"alpha.reader","version":"1.0"}],"requires":[{"capability":"beta.reader","range":"^1"}]`)
			change(&m)
			diagnostics := CheckManifests([]manifest.Manifest{m}, ManifestCheckOptions{})
			declaredCheckDiagnostic(t, diagnostics, "manifest.invalid", "alpha")
			if len(diagnostics) != 1 {
				t.Fatalf("invalid declarations supplied claims or requirements: %#v", diagnostics)
			}
		})
	}
}

func TestDeclaredChecksReportEveryDuplicateProviderAndExactConfigChoice(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"provides":[{"capability":"shared.reader","version":"1.0"}]`)
	beta := declaredCheckFixture(t, "beta", `"provides":[{"capability":"shared.reader","version":"2.0"}]`)
	gamma := declaredCheckFixture(t, "gamma", `"provides":[{"capability":"shared.reader","version":"3.0"}]`)
	got := CheckManifests([]manifest.Manifest{gamma, beta, alpha}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "manifest.ambiguous", "", "alpha, beta, gamma", "config/core.go", "core.capabilities", `"shared.reader": "alpha",`, `"shared.reader": "beta",`, `"shared.reader": "gamma",`)
	if len(got) != 1 {
		t.Fatalf("duplicate capabilities must be reported once, without choosing a provider: %#v", got)
	}
}

func TestDeclaredChecksAvailabilityNeverInventsCoreOrFrameworkProviders(t *testing.T) {
	for _, name := range []string{"core.modules", "workspace.registry", "goravel.config", "security.current_identity", "other.reader"} {
		t.Run(name, func(t *testing.T) {
			consumer := declaredCheckFixture(t, "consumer", `"requires":[{"capability":"`+name+`","range":"^1"}]`)
			declaredCheckDiagnostic(t, CheckManifests([]manifest.Manifest{consumer}, ManifestCheckOptions{}), "manifest.dependency", "consumer", name, "requires[0]")
			consumer.Requires[0].Optional = true
			if got := CheckManifests([]manifest.Manifest{consumer}, ManifestCheckOptions{}); len(got) != 0 {
				t.Fatalf("absent optional capability became a prerequisite: %#v", got)
			}
		})
	}
}

func TestDeclaredChecksPresentRangesRemainExplicitlyPending(t *testing.T) {
	// These are the valid/invalid compatibility cases that the shared predicate
	// must eventually evaluate. A declaration-only check cannot label either
	// outcome passing while that predicate remains inaccessible to tooling.
	for _, test := range []struct {
		version   manifest.APIVersion
		rangeText string
	}{
		{manifest.APIVersion{Major: 1, Minor: 2}, "^1"},
		{manifest.APIVersion{Major: 2}, "^1"},
		{manifest.APIVersion{Major: 1, Minor: 2}, ">=1.1 <2"},
		{manifest.APIVersion{Major: 1}, ">=1.1 <2"},
		{manifest.APIVersion{Major: 1, Minor: 2}, "~1.2"},
		{manifest.APIVersion{Major: 1, Minor: 3}, "~1.2"},
		{manifest.APIVersion{Minor: 5}, "^0.1"},
		{manifest.APIVersion{Major: 1}, "^0.1"},
		{manifest.APIVersion{Major: 2}, "^1 || ^2"},
		{manifest.APIVersion{Major: 3}, "^1 || ^2"},
	} {
		for _, optional := range []bool{false, true} {
			t.Run(test.rangeText+"/"+stringVersion(test.version)+"/"+map[bool]string{true: "optional", false: "required"}[optional], func(t *testing.T) {
				provider := declaredCheckFixture(t, "provider", `"provides":[{"capability":"shared.reader","version":"1.0"}]`)
				provider.Provides[0].Version = test.version
				consumer := declaredCheckFixture(t, "consumer", `"requires":[{"capability":"shared.reader","range":"`+test.rangeText+`"}]`)
				consumer.Requires[0].Optional = optional
				got := CheckManifests([]manifest.Manifest{provider, consumer}, ManifestCheckOptions{})
				declaredCheckDiagnostic(t, got, "manifest.range_unchecked", "consumer", "requires[0]", "shared.reader", test.rangeText, "provider "+stringVersion(test.version))
				if len(got) != 1 {
					t.Fatalf("range must remain exactly one explicit pending check: %#v", got)
				}
			})
		}
	}
}

func TestDeclaredChecksSelfRequirementsAndAmbiguousRangesAreNotSilentlyPassed(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"provides":[{"capability":"shared.reader","version":"1.0"}],"requires":[{"capability":"shared.reader","range":"^1"}]`)
	declaredCheckDiagnostic(t, CheckManifests([]manifest.Manifest{alpha}, ManifestCheckOptions{}), "manifest.range_unchecked", "alpha", "alpha 1.0")
	beta := declaredCheckFixture(t, "beta", `"provides":[{"capability":"shared.reader","version":"2.0"}]`)
	got := CheckManifests([]manifest.Manifest{alpha, beta}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "manifest.range_unchecked", "alpha", "alpha 1.0, beta 2.0")
	declaredCheckDiagnostic(t, got, "manifest.ambiguous", "", "config/core.go")
}

func TestDeclaredChecksPreserveStorageEnvironmentAndNPMScopeCollisionControls(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"storage":{"scoped":["alpha_items"]},"env":[{"name":"SHARED_MODE","default":false}]`)
	beta := declaredCheckFixture(t, "beta", `"storage":{"installation":["alpha_items"]},"env":[{"name":"SHARED_MODE","default":0}]`)
	got := CheckManifests([]manifest.Manifest{alpha, beta}, ManifestCheckOptions{NPMPackages: []string{"@alpha/client", "@beta", "@alphabet/client"}})
	declaredCheckDiagnostic(t, got, "manifest.collision", "beta", "table", "alpha_items", "storage.scoped", "storage.installation")
	declaredCheckDiagnostic(t, got, "manifest.namespace", "beta", "alpha_items")
	declaredCheckDiagnostic(t, got, "manifest.collision", "beta", "SHARED_MODE", "environment name")
	declaredCheckDiagnostic(t, got, "manifest.npm_scope", "alpha", "@alpha")
	declaredCheckDiagnostic(t, got, "manifest.npm_scope", "beta", "@beta")
	alpha.Storage.Installation = []string{"alpha_items"}
	declaredCheckDiagnostic(t, CheckManifests([]manifest.Manifest{alpha}, ManifestCheckOptions{}), "manifest.collision", "alpha", "alpha_items")
}

func TestDeclaredChecksConflictsNameCapabilitiesAndDuplicateKeysSupplyNothing(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"conflicts":[{"capability":"shared.reader"}]`)
	beta := declaredCheckFixture(t, "beta", `"provides":[{"capability":"shared.reader","version":"1.0"}]`)
	declaredCheckDiagnostic(t, CheckManifests([]manifest.Manifest{alpha, beta}, ManifestCheckOptions{}), "manifest.conflict", "alpha", "conflicts[0]", "shared.reader", "beta")
	alpha = declaredCheckFixture(t, "alpha", `"requires":[{"capability":"shared.reader","range":"^1"}]`)
	got := CheckManifests([]manifest.Manifest{alpha, beta, beta}, ManifestCheckOptions{})
	declaredCheckDiagnostic(t, got, "manifest.duplicate", "beta", "2 manifests")
	declaredCheckDiagnostic(t, got, "manifest.dependency", "alpha", "shared.reader")
	if len(got) != 2 {
		t.Fatalf("ambiguous module identity supplied a claim: %#v", got)
	}
}

func TestDeclaredChecksDiagnosticsAndInputsAreStable(t *testing.T) {
	alpha := declaredCheckFixture(t, "alpha", `"provides":[{"capability":"shared.reader","version":"1.0"}],"requires":[{"capability":"missing.reader","range":"^1"}],"env":[{"name":"ALPHA_MODE","default":false}],"ui":{"special":{"react":["Index"]}}`)
	beta := declaredCheckFixture(t, "beta", `"provides":[{"capability":"shared.reader","version":"2.0"}],"requires":[{"capability":"shared.reader","range":"^1"}]`)
	input := []manifest.Manifest{beta, alpha}
	options := ManifestCheckOptions{NPMPackages: []string{"@alpha/client", "@alpha/client"}}
	before, _ := json.Marshal([]any{input, options})
	first := CheckManifests(input, options)
	if len(first) != 4 {
		t.Fatalf("independent problems were lost or repeated: %#v", first)
	}
	if second := CheckManifests([]manifest.Manifest{alpha, beta}, options); !reflect.DeepEqual(first, second) {
		t.Fatalf("input order changed diagnostics:\n%#v\n%#v", first, second)
	}
	if !slices.IsSortedFunc(first, compareInventoryDiagnostics) {
		t.Fatalf("unsorted diagnostics: %#v", first)
	}
	after, _ := json.Marshal([]any{input, options})
	if string(before) != string(after) {
		t.Fatal("checker mutated caller-owned declaration or option storage")
	}
}

func declaredCheckFixture(t *testing.T, key, fields string) manifest.Manifest {
	t.Helper()
	if fields != "" {
		fields = "," + fields
	}
	m, err := manifest.Decode(strings.NewReader(`{"schema":2,"key":"` + key + `","package":"example.test/` + key + `","version":"1.0.0","core":"^0.8","title":"` + key + `","summary":"Package declaration"` + fields + `}`))
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func declaredCheckDiagnostic(t *testing.T, diagnostics []Diagnostic, code, owner string, details ...string) {
	t.Helper()
	for _, d := range diagnostics {
		if d.Code != code || d.Module != owner {
			continue
		}
		matches := d.Path == "module.json"
		for _, detail := range details {
			matches = matches && strings.Contains(d.Message, detail)
		}
		if matches {
			return
		}
	}
	t.Fatalf("missing located %s for %q (%q): %#v", code, owner, details, diagnostics)
}

func stringVersion(version manifest.APIVersion) string {
	raw, _ := json.Marshal(version)
	return strings.Trim(string(raw), `"`)
}

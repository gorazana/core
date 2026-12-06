package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/console/moduletools/catalogue"
	"github.com/gorazana/core/kernel/errs"
	"github.com/gorazana/core/module"
	"github.com/gorazana/core/module/manifest"
	"github.com/gorazana/core/testbench/standins"
	"golang.org/x/mod/modfile"
)

func TestStandalonePackageManifestDescribesItsDependenciesAndData(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--storage", "tenant", "--org", "example", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	declaration, err := manifest.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("generated package cannot be installed by the manifest reader: %v", err)
	}
	var dependencies []string
	for _, requirement := range declaration.Requires {
		dependencies = append(dependencies, requirement.Capability)
	}
	want := []string{"security.identity", "security.permissions", "tenancy.database", "tenancy.operations", "workspace.actors", "workspace.registry"}
	slices.Sort(dependencies)
	if !reflect.DeepEqual(dependencies, want) {
		t.Fatalf("runtime capability dependencies: %v", dependencies)
	}
	if declaration.Title != "Inventory" || declaration.Summary == "" || declaration.Key != "inventory" || declaration.Package != "github.com/example/inventory" || declaration.Core != "^"+module.CoreVersion {
		t.Fatalf("incomplete package metadata: %#v", declaration)
	}
	if !declaration.UI.Pages || !reflect.DeepEqual(declaration.Storage.Scoped, []string{"inventory_items"}) {
		t.Fatalf("page and tenant storage ownership missing: %#v", declaration)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for _, observed := range []string{"routes", "migrations", "tables", "data", "configRoot", "catalogue"} {
		if _, exists := fields[observed]; exists {
			t.Fatalf("runtime/derived field %q was written into the declaration", observed)
		}
	}
}

func TestGeneratedPackageAcceptsEitherSecurityProvider(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "inventory")
	if err := newPackage([]string{"inventory", "--storage", "tenant", "--dir", dir}); err != nil {
		t.Fatal(err)
	}
	read := func(path string) manifest.Manifest {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		m, err := manifest.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	generated := read(filepath.Join(dir, "module.json"))
	tenancy := read("../../internal/apppackages/testdata/manifests/tenancy.json")
	core, err := catalogue.ReadCoreManifest("../..")
	if err != nil {
		t.Fatal(err)
	}
	// Fakeauth is the actual nested Core test fixture. The old schema-1
	// apppackages fakeauth.json stays a historical negative control.
	const fakeauthRoot = "../../testing/fixtures/fakeauth"
	raw, err := os.ReadFile(filepath.Join(fakeauthRoot, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	fixtureModule, err := modfile.Parse("fakeauth/go.mod", raw, nil)
	if err != nil || fixtureModule.Module == nil {
		t.Fatalf("read actual fixture identity: %v", err)
	}
	fakeauth := read(filepath.Join(fakeauthRoot, "module.json"))
	if fakeauth.Package != fixtureModule.Module.Mod.Path {
		t.Fatalf("fixture descriptor identity differs from its actual go.mod: %s", fakeauth.Package)
	}
	// The R29 captures predate the security ports (ADR-23 R39): the
	// providers' v0.9.0 shape renames their security capabilities.
	defender := securityPorts(read("../../internal/apppackages/testdata/manifests/security-provider-r29.json"))
	tenancy = securityPorts(tenancy)
	tenantConfig := standins.Config{
		Capabilities:   []string{"tenancy.database", "tenancy.operations"},
		Packages:       []string{generated.Key},
		TenantPackages: []string{generated.Key},
	}
	if err := tenantConfig.Validate(); err != nil {
		t.Fatal(err)
	}
	tenantStore := standins.Module(tenantConfig).Manifest()
	// R30 orders required capabilities only. The real pair keeps its optional
	// integration declarations and is accepted alongside independent providers.
	for _, tc := range []struct {
		name     string
		tenant   manifest.Manifest
		security manifest.Manifest
	}{
		{"Defender with tenant stand-ins", tenantStore, defender},
		{"Fakeauth with tenant stand-ins", tenantStore, fakeauth},
		{"Fakeauth with published Tenancy", tenancy, fakeauth},
		{"published Defender and Tenancy", tenancy, defender},
	} {
		t.Run(tc.name, func(t *testing.T) {
			selection := []manifest.Manifest{core, generated, tc.tenant, tc.security}
			if err := module.CheckManifests(selection, nil); err != nil {
				t.Fatalf("generated package with %s: %v", tc.security.Key, err)
			}
		})
	}
	t.Run("required back-edge remains a cycle", func(t *testing.T) {
		// Keep the original captured fixture as the ruled negative control.
		required := securityPorts(read("../../internal/apppackages/testdata/manifests/defender.json"))
		changed := false
		for i := range required.Requires {
			if required.Requires[i].Capability == "tenancy.database" && required.Requires[i].Optional {
				required.Requires[i].Optional, changed = false, true
			}
		}
		if !changed {
			t.Fatal("published optional integration edge is missing")
		}
		err := module.CheckManifests([]manifest.Manifest{core, generated, tenancy, required}, nil)
		if !errs.Is(err, "core.module.dependency_cycle") || !strings.Contains(err.Error(), "cycle among access, tenancy") {
			t.Fatalf("required dependency cycle was not rejected: %v", err)
		}
	})
}

// securityPorts renames a captured manifest's security capabilities to the
// four ports, as the companions' v0.9.0 releases do.
func securityPorts(m manifest.Manifest) manifest.Manifest {
	renamed := map[string]string{"security.current_identity": "security.identity", "security.permission_checker": "security.permissions",
		"security.tenant_permissions": "security.catalogue", "security.tenant_accounts": "security.accounts", "security.landlord_accounts": "security.accounts"}
	seen := map[string]bool{}
	provides := []manifest.Capability{}
	for _, capability := range m.Provides {
		if name, ok := renamed[capability.Capability]; ok {
			capability.Capability = name
		}
		if !seen[capability.Capability] {
			seen[capability.Capability] = true
			provides = append(provides, capability)
		}
	}
	seen = map[string]bool{}
	requires := []manifest.Requirement{}
	for _, requirement := range m.Requires {
		if name, ok := renamed[requirement.Capability]; ok {
			requirement.Capability = name
		}
		if !seen[requirement.Capability] {
			seen[requirement.Capability] = true
			requires = append(requires, requirement)
		}
	}
	m.Provides, m.Requires, m.Core = provides, requires, "^"+module.CoreVersion
	return m
}

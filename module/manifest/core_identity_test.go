package manifest_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gorazana/core/module/manifest"
)

func TestCoreDescriptorDecodesAndValidates(t *testing.T) {
	// Exact providers/module.json from core PR #75 at
	// 68d6f8647d92ee31e7cc7acc008ecda651eb8869; see testdata/README.md.
	raw, err := os.ReadFile("testdata/core.module.json")
	if err != nil {
		t.Fatal(err)
	}
	m := decode(t, string(raw))
	if m.Key != "core" || m.Package != manifest.CorePackage {
		t.Fatalf("fixture is not Core's descriptor: %#v", m)
	}
	if err := manifest.Validate(m); err != nil {
		t.Fatalf("Core's decoded descriptor did not validate: %v", err)
	}
	assertSchemaAndDecode(t, compileSchema(t), string(raw), true)
}

func TestManifestCoreIdentity(t *testing.T) {
	if manifest.CorePackage != "github.com/gorazana/core" {
		t.Fatalf("CorePackage = %q", manifest.CorePackage)
	}
	schema := compileSchema(t)
	base := decode(t, sampleManifest)
	for _, tc := range []struct {
		key, pkg string
		valid    bool
	}{
		{"core", manifest.CorePackage, true},
		{"sample", "example.test/sample", true},
		{"core", "example.test/core", false},
		{"core", "github.com/gorazana/Core", false},
		{"core", manifest.CorePackage + "/", false},
		{"core", manifest.CorePackage + "/nested", false},
		{"core", "", false},
		{"sample", manifest.CorePackage, false},
		{"a", manifest.CorePackage, false},
		{"", manifest.CorePackage, false},
		{"Core", manifest.CorePackage, false},
		{"core\n", manifest.CorePackage, false},
	} {
		t.Run(tc.key+"/"+tc.pkg, func(t *testing.T) {
			m := base
			m.Key, m.Package = tc.key, tc.pkg
			before := m
			err := manifest.Validate(m)
			if (err == nil) != tc.valid {
				t.Fatalf("Validate: want valid=%t, got %v", tc.valid, err)
			}
			if !reflect.DeepEqual(m, before) {
				t.Fatal("identity validation mutated the manifest")
			}
			raw, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			assertSchemaAndDecode(t, schema, string(raw), tc.valid)
		})
	}
	if err := manifest.CheckKey("core"); err == nil {
		t.Fatal("the descriptor exception escaped Validate into CheckKey")
	}
}

func TestManifestReservedKeysUseTheSamePolicy(t *testing.T) {
	schema := compileSchema(t)
	base := decode(t, sampleManifest)
	rules := manifest.NameRules()
	names := make([]string, 0, len(rules.Reserved)+len(rules.KeyOnlyReserved))
	for name := range rules.Reserved {
		names = append(names, name)
	}
	for name := range rules.KeyOnlyReserved {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		for _, pkg := range []string{"example.test/sample", manifest.CorePackage} {
			t.Run(name+"/"+pkg, func(t *testing.T) {
				m := base
				m.Key, m.Package = name, pkg
				valid := name == "core" && pkg == manifest.CorePackage
				if err := manifest.Validate(m); (err == nil) != valid {
					t.Fatalf("Validate: want valid=%t, got %v", valid, err)
				}
				raw, err := json.Marshal(m)
				if err != nil {
					t.Fatal(err)
				}
				assertSchemaAndDecode(t, schema, string(raw), valid)
			})
		}
	}
}

func TestManifestIdentityErrorsRemainOrderedAndIndependent(t *testing.T) {
	m := decode(t, sampleManifest)
	m.Key, m.Package, m.Version = "config", manifest.CorePackage, "invalid"
	first := manifest.Validate(m)
	if first == nil {
		t.Fatal("invalid identity and version accepted")
	}
	keyIndex := strings.Index(first.Error(), "manifest.key")
	versionIndex := strings.Index(first.Error(), "manifest.version")
	if keyIndex < 0 || versionIndex <= keyIndex {
		t.Fatalf("independent errors are missing or unordered: %v", first)
	}
	for range 3 {
		if err := manifest.Validate(m); err == nil || err.Error() != first.Error() {
			t.Fatalf("identity validation is not deterministic: %v then %v", first, err)
		}
	}
}

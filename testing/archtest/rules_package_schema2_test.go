package archtest

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const packageSchema2Base = `{"schema":2,"key":"sample","package":"example.com/sample","version":"0.1.0","core":"^0.8.0","title":"Sample","summary":"A sample module."`

func packageSchema2(fields string) string {
	return packageSchema2Base + fields + `}`
}

func TestPackageManifestStrictSchema2(t *testing.T) {
	valid := packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"}],"requires":[{"capability":"security.permissions","range":"^1"}]`)
	for _, tt := range []struct{ name, raw string }{
		{"schema 1", strings.Replace(valid, `"schema":2`, `"schema":1`, 1)},
		{"missing schema", strings.Replace(valid, `"schema":2,`, ``, 1)},
		{"missing package", strings.Replace(valid, `"package":"example.com/sample",`, ``, 1)},
		{"missing version", strings.Replace(valid, `"version":"0.1.0",`, ``, 1)},
		{"unknown field", packageSchema2(`,"unknown":false`)},
		{"old permissions", packageSchema2(`,"permissions":[]`)},
		{"old settings", packageSchema2(`,"settings":[]`)},
		{"old registries", packageSchema2(`,"registries":{}`)},
		{"old tables", packageSchema2(`,"tables":{"tenant":[]}`)},
		{"old provided bindings", packageSchema2(`,"provides":{"bindings":["sample.store"]}`)},
		{"old required bindings", packageSchema2(`,"requires":{"bindings":["security.permissions"]}`)},
		{"null capabilities", packageSchema2(`,"provides":null`)},
		{"null requirements", packageSchema2(`,"requires":null`)},
		{"null storage", packageSchema2(`,"storage":null`)},
		{"duplicate key", packageSchema2(`,"key":"other"`)},
		{"escaped duplicate key", packageSchema2(`,"\u006bey":"other"`)},
		{"case alias", strings.Replace(valid, `"key":`, `"Key":`, 1)},
		{"nested case alias", strings.Replace(valid, `"capability":`, `"Capability":`, 1)},
		{"duplicate capability", packageSchema2(`,"provides":[{"capability":"sample.store","version":"1.0"},{"capability":"sample.store","version":"2.0"}]`)},
		{"duplicate requirement", packageSchema2(`,"requires":[{"capability":"security.permissions","range":"^1"},{"capability":"security.permissions","range":"^2"}]`)},
		{"missing API version", packageSchema2(`,"provides":[{"capability":"sample.store"}]`)},
		{"patch API version", strings.Replace(valid, `"version":"1.0"`, `"version":"1.0.0"`, 1)},
		{"missing range", packageSchema2(`,"requires":[{"capability":"security.permissions"}]`)},
		{"invalid range", strings.Replace(valid, `"range":"^1"`, `"range":"later"`, 1)},
		{"optional has wrong type", packageSchema2(`,"requires":[{"capability":"security.permissions","range":"^1","optional":"true"}]`)},
		{"duplicate scoped table", packageSchema2(`,"storage":{"scoped":["sample_items","sample_items"]}`)},
		{"trailing JSON", valid + `{}`},
		{"trailing garbage", valid + `x`},
		{"invalid UTF8", strings.Replace(valid, "Sample", string([]byte{0xff}), 1)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{"module.json": tt.raw})
			before, err := os.ReadFile(filepath.Join(a.root, "module.json"))
			if err != nil {
				t.Fatal(err)
			}
			m := a.packageManifest()
			if len(a.findings) != 1 || a.findings[0].Rule != "P-4" || a.findings[0].Path != "module.json" || a.findings[0].Symbol != "manifest" {
				t.Fatalf("invalid metadata needs one located P-4 diagnostic: %+v", a.findings)
			}
			if m.Key != "" || len(m.provided)+len(m.required)+len(m.scoped) != 0 {
				t.Fatalf("invalid metadata leaked partial evidence: %#v", m)
			}
			after, err := os.ReadFile(filepath.Join(a.root, "module.json"))
			if err != nil || string(after) != string(before) {
				t.Fatalf("checking manifest changed its bytes: %v", err)
			}
		})
	}
}

func TestPackageManifestFinalEvidence(t *testing.T) {
	for _, tt := range []struct {
		name, fields               string
		provided, required, scoped packageNames
	}{
		{"omitted declarations", "", packageNames{}, packageNames{}, packageNames{}},
		{"empty declarations", `,"provides":[],"requires":[],"storage":{"scoped":[],"installation":[]}`, packageNames{}, packageNames{}, packageNames{}},
		{"published interfaces", `,"provides":[{"capability":"security.permissions","version":"1.0"}],"requires":[{"capability":"security.identity","range":"^1"},{"capability":"audit.writer","range":"^1","optional":true}],"storage":{"scoped":["sample_items"],"installation":["sample_settings"]}`, packageNames{"security.permissions": true}, packageNames{"security.identity": true}, packageNames{"sample_items": true}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{"module.json": packageSchema2(tt.fields)})
			m := a.packageManifest()
			if len(a.findings) != 0 || m.Key != "sample" || !reflect.DeepEqual(m.provided, tt.provided) || !reflect.DeepEqual(m.required, tt.required) || !reflect.DeepEqual(m.scoped, tt.scoped) {
				t.Fatalf("schema-2 evidence = %#v; findings=%+v", m, a.findings)
			}
		})
	}
}

func TestPackageManifestFinalStorageOwnership(t *testing.T) {
	for _, placement := range []string{"scoped", "installation"} {
		for _, name := range []string{"sample_items", "foreign_items", "sample_"} {
			t.Run(placement+"/"+name, func(t *testing.T) {
				a := packageRulesFixture(t, map[string]string{"module.json": packageSchema2(`,"storage":{"` + placement + `":["` + name + `"]}`)})
				a.packageManifest()
				if got := packageHasRule(a, "P-3"); got != (name != "sample_items") || packageHasRule(a, "P-4") {
					t.Fatalf("storage ownership findings=%+v", a.findings)
				}
			})
		}
	}
}

package archtest

import (
	"strings"
	"testing"
)

func TestRuledPortTestingContextsUseTheEmbeddedPolicy(t *testing.T) {
	for _, name := range []string{"fake", "contracttest"} {
		t.Run(name, func(t *testing.T) {
			dir := "contracts/tenancy/" + name
			a := parseFixture(t, map[string]string{
				dir + "/support.go": "package " + name + "\nimport (_ \"testing\"; _ \"github.com/gorazana/core/contracts/tenancy\")\n",
				dir + "/doc.go":     "// Package " + name + " checks the port.\n// Layer: testing\npackage " + name + "\n",
			}, true)
			if err := a.readPolicy(); err != nil {
				t.Fatal(err)
			}
			if got := a.layer(a.modulePath + "/" + dir); got != -3 {
				t.Fatalf("port test support layer = %d; want testing", got)
			}
			a.checkLayers()
			a.checkFolders()
			for _, rule := range []string{"A-1", "A-3", "A-7", "F-5"} {
				assertABFRule(t, a, rule, false)
			}
		})
	}
}

func TestRuledPortTestingContextsDoNotAdmitProductionImports(t *testing.T) {
	for _, consumer := range []string{"contracts/tenancy", "module", "http"} {
		for _, helper := range []string{"fake", "contracttest"} {
			t.Run(consumer+"/"+helper, func(t *testing.T) {
				a := parseFixture(t, map[string]string{
					consumer + "/value.go": "package consumer\nimport _ \"github.com/gorazana/core/contracts/tenancy/" + helper + "\"\n",
				}, true)
				if err := a.readPolicy(); err != nil {
					t.Fatal(err)
				}
				a.checkLayers()
				assertABFRule(t, a, "A-7", true)
			})
		}
	}
	for _, dir := range []string{"contracts/tenancy", "contracts/tenancy/fakeish", "contracts/tenancy/contracttests"} {
		t.Run(dir+"/still_a_port", func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				dir + "/value.go": "package port\nimport (_ \"testing\"; _ \"github.com/goravel/framework/contracts/foundation\")\n",
			}, true)
			if err := a.readPolicy(); err != nil {
				t.Fatal(err)
			}
			if got := a.layer(a.modulePath + "/" + dir); got != 1 {
				t.Fatalf("port layer = %d; want L1", got)
			}
			a.checkLayers()
			assertABFRule(t, a, "A-3", true)
			assertABFRule(t, a, "A-7", true)
		})
	}
}

func TestRuledPortTestingContextsRemainInCycleGraph(t *testing.T) {
	files := map[string]string{
		"contracts/tenancy/fake/value.go": "package fake\nimport _ \"github.com/gorazana/core/module\"\n",
		"module/value_test.go":            "package module_test\nimport _ \"github.com/gorazana/core/contracts/tenancy/fake\"\n",
	}
	check := func(t *testing.T, want string) {
		t.Helper()
		a := parseFixture(t, files, true)
		if err := a.readPolicy(); err != nil {
			t.Fatal(err)
		}
		a.checkLayers()
		pairs := map[string]bool{}
		for _, item := range a.activeFindings() {
			if item.Rule == "A-5" {
				pairs[item.Detail] = true
			}
		}
		if want == "" {
			if len(pairs) != 0 {
				t.Fatalf("directional support edges must not be findings: %v", pairs)
			}
		} else if len(pairs) != 1 || !pairs[want] {
			t.Fatalf("support or external-test ownership disappeared from the cycle graph: %v", pairs)
		}
	}
	t.Run("directional support edges", func(t *testing.T) {
		check(t, "")
	})
	t.Run("support return edge still closes forbidden cycle", func(t *testing.T) {
		files["contracts/tenancy/value_test.go"] = "package tenancy_test\nimport _ \"github.com/gorazana/core/module\"\n"
		check(t, "top-level import participates in cycle: contracts -> module")
	})
}

func TestRuledPortTestingContextsRequireAccurateLayerDocumentation(t *testing.T) {
	for _, name := range []string{"fake", "contracttest"} {
		t.Run(name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{
				"contracts/tenancy/" + name + "/doc.go": "// Package " + name + " checks the port.\n// Layer: L1\npackage " + name + "\n",
			}, true)
			if err := a.readPolicy(); err != nil {
				t.Fatal(err)
			}
			a.checkFolders()
			assertABFRule(t, a, "F-5", true)
		})
	}
}

func TestRuledPortTestingContextsDoNotPublishFixtureErrors(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"kernel/errs/error.go":                    "package errs\ntype Kind int\nconst Unavailable Kind = 1\nfunc Wrap(cause error, kind Kind, code string) error { return cause }\n",
		"contracts/tenancy/purge.go":              "package tenancy\nimport \"github.com/gorazana/core/kernel/errs\"\nfunc check() error { return errs.Wrap(nil, errs.Unavailable, \"core.store.unavailable\") }\n",
		"contracts/tenancy/fake/value.go":         "package fake\nimport \"github.com/gorazana/core/kernel/errs\"\nfunc check() error { return errs.Wrap(nil, errs.Unavailable, \"sample.fake.unavailable\") }\n",
		"contracts/tenancy/contracttest/value.go": "package contracttest\nimport \"github.com/gorazana/core/kernel/errs\"\nfunc check() error { return errs.Wrap(nil, errs.Unavailable, \"sample.suite.unavailable\") }\n",
	}, true)
	if err := a.readPolicy(); err != nil {
		t.Fatal(err)
	}
	errors := surfaceInventory(a)["errors.txt"]
	if !strings.Contains(errors, "core.store.unavailable\n") || strings.Contains(errors, "sample.") {
		t.Fatalf("protocol errors must include the production port and exclude its test support: %q", errors)
	}
}

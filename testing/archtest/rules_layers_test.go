package archtest

import "testing"

func assertABFRule(t *testing.T, a *audit, rule string, want bool) {
	t.Helper()
	for _, item := range a.findings {
		if item.Rule == rule {
			if !want {
				t.Fatalf("unexpected %s: %+v", rule, item)
			}
			return
		}
	}
	if want {
		t.Fatalf("missing %s; findings: %+v", rule, a.findings)
	}
}

func TestLayerRulesRejectForbiddenImports(t *testing.T) {
	cases := []struct{ rule, path, bad, good string }{
		{"A-1", "database/query.go", "github.com/gorazana/core/http", "github.com/gorazana/core/kernel/scope"},
		{"A-2", "kernel/scope/scope.go", "github.com/google/uuid", "golang.org/x/text/language"},
		{"A-3", "contracts/security/identity.go", "github.com/goravel/framework/contracts/http", "github.com/gorazana/core/kernel/scope"},
		{"A-4", "module/manifest/manifest.go", "golang.org/x/text/language", "encoding/json"},
		{"A-6", "internal/build/build.go", "github.com/gorazana/core/http", "github.com/gorazana/core/module/manifest"},
		{"A-7", "http/client.go", "testing", "context"},
		{"A-8", "ui/types.go", "github.com/gorazana/core/contracts/security", "github.com/gorazana/core/kernel/scope"},
	}
	for _, tc := range cases {
		t.Run(tc.rule, func(t *testing.T) {
			for _, example := range []struct {
				name, imp string
				want      bool
			}{{"bad", tc.bad, true}, {"good", tc.good, false}} {
				t.Run(example.name, func(t *testing.T) {
					a := parseFixture(t, map[string]string{tc.path: "package sample\nimport _ \"" + example.imp + "\"\n"}, true)
					a.checkLayers()
					assertABFRule(t, a, tc.rule, example.want)
				})
			}
		})
	}
}

func TestLayerRuleCyclesIncludeExternalTests(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"database/query.go":      "package database\n",
		"database/query_test.go": "package database_test\nimport _ \"github.com/gorazana/core/http\"\n",
		"http/client.go":         "package http\nimport _ \"github.com/gorazana/core/database\"\n",
	}, true)
	a.checkLayers()
	assertABFRule(t, a, "A-5", true)
	b := parseFixture(t, map[string]string{
		"database/query.go": "package database\n",
		"http/client.go":    "package http\nimport _ \"github.com/gorazana/core/database\"\n",
	}, true)
	b.checkLayers()
	assertABFRule(t, b, "A-5", false)
}

func TestLayerCycleUsesForTestOwnership(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"database/query.go":      "package database\n",
		"database/query_test.go": "package database_test\nimport _ \"github.com/gorazana/core/http\"\n",
		"http/client.go":         "package http\nimport _ \"github.com/gorazana/core/database\"\n",
	}, true)
	// Set real go/packages metadata explicitly so a simplified fixture loader
	// cannot disguise the external test package as the package it tests.
	for _, f := range a.files {
		if f.path == "database/query_test.go" {
			f.pkg.PkgPath = "github.com/gorazana/core/database_test"
			f.pkg.ID = "github.com/gorazana/core/database_test [github.com/gorazana/core/database.test]"
			f.pkg.ForTest = "github.com/gorazana/core/database"
		}
	}
	a.checkLayers()
	assertABFRule(t, a, "A-5", true)
	for _, item := range a.findings {
		if item.Rule == "A-5" && item.Path == "database/query_test.go" {
			if item.Detail != "top-level import participates in cycle: database -> http" {
				t.Fatalf("external test edge has incorrect ownership: %+v", item)
			}
			return
		}
	}
	t.Fatal("missing external test cycle edge")
}

func TestLayerRulesProtectBothToolingDirections(t *testing.T) {
	a := parseFixture(t, map[string]string{"http/client.go": "package http\nimport _ \"github.com/gorazana/core/internal/build\"\n"}, true)
	a.checkLayers()
	assertABFRule(t, a, "A-6", true)
}

func TestLayerRulesRequireExplicitSameLayerPeers(t *testing.T) {
	a := parseFixture(t, map[string]string{"jobs/job.go": "package jobs\nimport _ \"github.com/gorazana/core/database\"\n"}, true)
	a.checkLayers()
	assertABFRule(t, a, "A-1", true)
	a.findings = nil
	a.layers.Peers["jobs"] = []string{"database"}
	a.checkLayers()
	assertABFRule(t, a, "A-1", false)
}

func TestLayerRulesPermitTestContexts(t *testing.T) {
	a := parseFixture(t, map[string]string{
		"testing/bench/client.go": "package bench\nimport _ \"testing\"\n",
		"http/client_test.go":     "package http_test\nimport _ \"testing\"\n",
	}, true)
	a.checkLayers()
	assertABFRule(t, a, "A-7", false)
}

func TestLayerRulesRecognizeNestedForbiddenTestingImports(t *testing.T) {
	for _, imp := range []string{"github.com/gorazana/core/testing/bench", "example.com/ports/fake", "example.com/ports/contracttest", "github.com/gorazana/core/http/featuretest"} {
		a := parseFixture(t, map[string]string{"http/client.go": "package http\nimport _ \"" + imp + "\"\n"}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-7", true)
	}
}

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

func TestR31CycleAttribution(t *testing.T) {
	t.Run("same-layer test needs an exact peer", func(t *testing.T) {
		a := parseFixture(t, map[string]string{
			"console/routes_test.go": "package console_test\nimport _ \"github.com/gorazana/core/http/pipeline\"\n",
			"http/pipeline/route.go": "package pipeline\nimport _ \"github.com/gorazana/core/console\"\n",
		}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-5", true)
		assertABFRule(t, a, "A-1", true)
		a.findings = nil
		a.layers.Peers["console"] = []string{"http/pipeline"}
		a.checkLayers()
		assertABFRule(t, a, "A-5", false)
		assertABFRule(t, a, "A-1", true)
	})
	t.Run("unclassified package remains visible", func(t *testing.T) {
		a := parseFixture(t, map[string]string{
			"unclassified/value.go": "package unclassified\nimport _ \"github.com/gorazana/core/database\"\n",
			"database/value.go":     "package database\nimport _ \"github.com/gorazana/core/unclassified\"\n",
		}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-5", true)
	})
	t.Run("downward occurrence is not blamed for production upward edge", func(t *testing.T) {
		a := parseFixture(t, map[string]string{
			"database/query.go":   "package database\nimport _ \"github.com/gorazana/core/http\"\n",
			"http/client.go":      "package http\nimport _ \"github.com/gorazana/core/database\"\n",
			"http/client_test.go": "package http_test\nimport _ \"github.com/gorazana/core/database\"\n",
		}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-1", true)
		assertABFRule(t, a, "A-5", false)
	})
	t.Run("test-support directions do not hide production imports", func(t *testing.T) {
		a := parseFixture(t, map[string]string{
			"http/client_test.go":     "package http_test\nimport _ \"github.com/gorazana/core/testing/bench\"\n",
			"testing/bench/client.go": "package bench\nimport _ \"github.com/gorazana/core/http\"\n",
		}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-5", false)
		assertABFRule(t, a, "A-7", false)
		b := parseFixture(t, map[string]string{
			"http/client.go":          "package http\nimport _ \"github.com/gorazana/core/testing/bench\"\n",
			"testing/bench/client.go": "package bench\nimport _ \"github.com/gorazana/core/http\"\n",
		}, true)
		b.checkLayers()
		assertABFRule(t, b, "A-7", true)
	})
	t.Run("tooling direction and runtime boundary", func(t *testing.T) {
		a := parseFixture(t, map[string]string{
			"internal/build/build.go": "package build\nimport _ \"github.com/gorazana/core/module\"\n",
			"module/value.go":         "package module\nimport _ \"github.com/gorazana/core/internal/build\"\n",
		}, true)
		a.checkLayers()
		assertABFRule(t, a, "A-6", true)
		assertABFRule(t, a, "A-5", false)
	})
}

func TestPortPeersAreApprovedOnlyByLayers(t *testing.T) {
	files := map[string]string{"contracts/tenancy/tenants.go": "package tenancy\nimport _ \"github.com/gorazana/core/contracts/security\"\n"}
	a := parseFixture(t, files, true)
	a.layers.Peers = map[string][]string{}
	a.checkLayers()
	assertABFRule(t, a, "A-1", true)
	assertABFRule(t, a, "A-3", true)
	a.findings = nil
	a.layers.Peers["contracts/tenancy"] = []string{"contracts/security"}
	a.checkLayers()
	assertABFRule(t, a, "A-1", false)
	assertABFRule(t, a, "A-3", false)
}

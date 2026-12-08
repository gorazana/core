package archtest

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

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

// corePolicy reads core's own layers.yaml and allow.yaml.
func corePolicy(t *testing.T) (*audit, string) {
	t.Helper()
	root, err := moduleRoot("")
	if err != nil {
		t.Fatal(err)
	}
	a := &audit{root: root, modulePath: "github.com/gorazana/core", core: true}
	if err := a.readPolicy(); err != nil {
		t.Fatal(err)
	}
	return a, root
}

// ADR-23 R60.3: the L1 peers are exactly the two ruled pairs, and no other
// pair is accepted even when layers.yaml lists it.
func TestL1PeersAreTheRuledPairs(t *testing.T) {
	a, _ := corePolicy(t)
	got := map[string][]string{}
	for source, destinations := range a.layers.Peers {
		if a.layer(source) == 1 && len(destinations) > 0 {
			got[source] = slices.Sorted(slices.Values(destinations))
		}
	}
	if !reflect.DeepEqual(got, ruledL1Peers) {
		t.Fatalf("layers.yaml L1 peers = %v; ADR-23 R60.3 rules exactly %v", got, ruledL1Peers)
	}
	for _, destinations := range ruledL1Peers {
		for _, destination := range destinations {
			if _, isSource := ruledL1Peers[destination]; isSource {
				t.Fatalf("ruled L1 peer %s imports another L1 peer; an imported peer imports only L0", destination)
			}
		}
	}
	t.Run("an unruled pair listed in layers.yaml", func(t *testing.T) {
		f := parseFixture(t, map[string]string{"contracts/units/directory.go": "package units\nimport _ \"github.com/gorazana/core/contracts/tenancy\"\n"}, true)
		f.layers.Peers["contracts/units"] = []string{"contracts/security", "contracts/tenancy"}
		f.checkLayers()
		assertABFRule(t, f, "A-3", true)
	})
	t.Run("the imported peer imports another L1 package", func(t *testing.T) {
		f := parseFixture(t, map[string]string{"contracts/security/request.go": "package security\nimport _ \"github.com/gorazana/core/contracts/units\"\n"}, true)
		f.layers.Peers["contracts/units"] = []string{"contracts/security"}
		f.checkLayers()
		assertABFRule(t, f, "A-3", true)
	})
}

// ADR-23 R60.5: database's two L3 peers stay leaves above L0.
func TestDatabasePeersImportNothingElseAboveL0(t *testing.T) {
	a, root := corePolicy(t)
	if got := a.layers.Peers["database"]; !reflect.DeepEqual(got, []string{"requestcontext", "requestmemo"}) {
		t.Fatalf("layers.yaml database peers = %v; want [requestcontext requestmemo]", got)
	}
	allowed := map[string]func(string) bool{
		"requestcontext": func(name string) bool { return name == "github.com/goravel/framework/contracts/http" },
		"requestmemo":    func(name string) bool { return abfPrefix(name, "github.com/gorazana/core/kernel") },
	}
	for pkg, ok := range allowed {
		files, err := filepath.Glob(filepath.Join(root, pkg, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: no files (%v)", pkg, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			tree, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range tree.Imports {
				name, _ := strconv.Unquote(imp.Path.Value)
				if !abfStandardImport(name) && !ok(name) {
					t.Errorf("%s imports %s; ADR-23 R60.5 allows only the standard library and its listed dependency", filepath.Base(file), name)
				}
			}
		}
	}
	// A production import is A-1; R31.5 attributes the cycle of a classified
	// production import to A-1 alone, so the test import shows A-5.
	t.Run("requestmemo importing database", func(t *testing.T) {
		f := parseFixture(t, map[string]string{
			"requestmemo/memo.go":      "package requestmemo\nimport _ \"github.com/gorazana/core/database\"\n",
			"requestmemo/memo_test.go": "package requestmemo\nimport _ \"github.com/gorazana/core/database\"\n",
			"database/scoped.go":       "package database\nimport _ \"github.com/gorazana/core/requestmemo\"\n",
		}, true)
		f.layers.Peers["database"] = []string{"requestcontext", "requestmemo"}
		f.checkLayers()
		assertABFRule(t, f, "A-1", true)
		assertABFRule(t, f, "A-5", true)
	})
}

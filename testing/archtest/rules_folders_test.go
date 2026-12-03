package archtest

import (
	"fmt"
	"strings"
	"testing"
)

func TestFolderRulesRejectInvalidLocations(t *testing.T) {
	cases := []struct{ rule, bad, good string }{
		{"F-1", "embed.go", "core.go"},
		{"F-3", "database/helpers/text.go", "database/codec/text.go"},
		{"F-4", "docs/proof/main.go", "testing/fixtures/proof/main.go"},
		{"F-6", "workspace/value.go", "kernel/value.go"},
		{"F-7", "docs/evidence/proof.md", "docs/guide/assets/proof.md"},
		{"F-8", "ui/examples/example.go", "testing/fixtures/uiexample/example.go"},
	}
	for _, tc := range cases {
		t.Run(tc.rule, func(t *testing.T) {
			for _, example := range []struct {
				name, path string
				want       bool
			}{{"bad", tc.bad, true}, {"good", tc.good, false}} {
				t.Run(example.name, func(t *testing.T) {
					a := parseFixture(t, map[string]string{example.path: "package sample\n"}, true)
					a.checkFolders()
					assertABFRule(t, a, tc.rule, example.want)
				})
			}
		})
	}
}

func TestFolderRuleFileAndPackageSize(t *testing.T) {
	for _, count := range []int{15, 16} {
		files := make(map[string]string)
		for i := 0; i < count; i++ {
			files[fmt.Sprintf("module/source%d.go", i)] = "package module\n"
		}
		a := parseFixture(t, files, true)
		a.checkFolders()
		assertABFRule(t, a, "F-2", count > 15)
	}
	for _, lines := range []int{600, 601} {
		a := parseFixture(t, map[string]string{"module/source.go": "package module\n" + strings.Repeat("// line\n", lines-1)}, true)
		a.checkFolders()
		assertABFRule(t, a, "F-2", lines > 600)
	}
}

func TestFolderRulePackageDocumentation(t *testing.T) {
	for _, tc := range []struct {
		name, doc string
		want      bool
	}{
		{"missing", "", true},
		{"wrong_name", "// Package other does work.\n// Layer: L2\npackage module\n", true},
		{"missing_layer", "// Package module does work.\npackage module\n", true},
		{"wrong_layer", "// Package module does work.\n// Layer: L3\npackage module\n", true},
		{"good", "// Package module does work.\n// Layer: L2\npackage module\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"module/value.go": "package module\n"}
			if tc.doc != "" {
				files["module/doc.go"] = tc.doc
			}
			a := parseFixture(t, files, true)
			a.checkFolders()
			assertABFRule(t, a, "F-5", tc.want)
		})
	}
}

func TestFolderRuleRootPackageFiles(t *testing.T) {
	for _, tc := range []struct {
		name, extra string
	}{
		{"core_and_documentation", ""},
		{"extra_source", "extra.go"},
		{"platform_source", "core_linux.go"},
		{"test_source", "core_test.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{
				"core.go": "package core\n",
				"doc.go":  "// Package core supplies shared foundations.\n// Layer: L0\npackage core\n",
			}
			if tc.extra != "" {
				files[tc.extra] = "package core\n"
			}
			a := parseFixture(t, files, true)
			a.layers.Packages[""] = 0
			a.checkFolders()
			var paths []string
			for _, finding := range a.findings {
				if finding.Rule == "F-1" {
					paths = append(paths, finding.Path)
				}
			}
			if tc.extra == "" {
				if len(paths) != 0 {
					t.Fatalf("core.go and doc.go must be allowed at the root: %v", paths)
				}
			} else if len(paths) != 1 || paths[0] != tc.extra {
				t.Fatalf("expected only %s to violate F-1, got %v", tc.extra, paths)
			}
		})
	}
}

func TestFolderRuleRootPackageDocumentation(t *testing.T) {
	for _, tc := range []struct {
		name, core, doc string
		want            bool
	}{
		{"missing_doc", "package core\n", "", true},
		{"comment_in_core_file", "// Package core supplies shared foundations.\n// Layer: L0\npackage core\n", "", true},
		{"missing_comment", "package core\n", "package core\n", true},
		{"wrong_name", "package core\n", "// Package other supplies shared foundations.\n// Layer: L0\npackage core\n", true},
		{"missing_layer", "package core\n", "// Package core supplies shared foundations.\npackage core\n", true},
		{"wrong_layer", "package core\n", "// Package core supplies shared foundations.\n// Layer: L2\npackage core\n", true},
		{"good", "package core\n", "// Package core supplies shared foundations.\n// Layer: L0\npackage core\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := map[string]string{"core.go": tc.core}
			if tc.doc != "" {
				files["doc.go"] = tc.doc
			}
			a := parseFixture(t, files, true)
			a.layers.Packages[""] = 0
			a.checkFolders()
			assertABFRule(t, a, "F-5", tc.want)
		})
	}
}

func TestFolderRuleAllowsPackageOwnedTestdata(t *testing.T) {
	a := parseFixture(t, map[string]string{"module/testdata/invalid.go": "package invalid\n"}, true)
	a.checkFolders()
	assertABFRule(t, a, "F-8", false)
	b := parseFixture(t, map[string]string{"testdata/invalid.go": "package invalid\n"}, true)
	b.checkFolders()
	assertABFRule(t, b, "F-8", true)
}

func TestFolderRuleRecognizesNestedModulesAndBinaryArtifacts(t *testing.T) {
	a := parseFixture(t, map[string]string{"docs/proof/go.mod": "module example.com/proof\n", "docs/contracts-staging/feature/types.go.txt": "package feature\n"}, true)
	a.checkFolders()
	assertABFRule(t, a, "F-4", true)
	for _, path := range []string{"artifacts/program.exe", "docs/screenshots/page.png", "docs/release-v0.6-evidence.md"} {
		a := parseFixture(t, map[string]string{path: "artifact"}, true)
		a.checkFolders()
		assertABFRule(t, a, "F-7", true)
	}
}

func TestFolderRuleDetectsBinaryContentWithoutExtension(t *testing.T) {
	a := parseFixture(t, map[string]string{"artifacts/program": "\x7fELF\x00binary"}, true)
	a.checkFolders()
	assertABFRule(t, a, "F-7", true)
	b := parseFixture(t, map[string]string{"docs/guide/assets/program": "\x7fELF\x00binary"}, true)
	b.checkFolders()
	assertABFRule(t, b, "F-7", false)
}

func TestFolderSizeBaselineIdentitySurvivesReduction(t *testing.T) {
	var details []string
	for _, lines := range []int{900, 800} {
		a := parseFixture(t, map[string]string{"module/large.go": "package module\n" + strings.Repeat("// line\n", lines-1)}, true)
		a.checkFolders()
		for _, finding := range a.findings {
			if finding.Rule == "F-2" {
				details = append(details, finding.Detail)
			}
		}
	}
	if len(details) != 2 || details[0] != details[1] {
		t.Fatalf("reducing an existing size violation changes baseline identity: %v", details)
	}
}

func TestFolderArtifactRuleUsesGitIndex(t *testing.T) {
	for _, tc := range []struct {
		name    string
		tracked bool
	}{
		{"untracked_verification_output", false},
		{"indexed_verification_output", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{"go-tests.jsonl": "{\"Action\":\"pass\"}\n"}, true)
			a.trackedFiles = map[string]bool{}
			if tc.tracked {
				a.trackedFiles["go-tests.jsonl"] = true
			}
			a.checkFolders()
			assertABFRule(t, a, "F-7", tc.tracked)
		})
	}
}

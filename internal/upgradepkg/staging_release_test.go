package upgradepkg

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func stagingReleaseV080(t *testing.T) RuleSet {
	t.Helper()
	sets, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range sets {
		if set.Release == "v0.8.0" {
			return set
		}
	}
	t.Fatal("missing v0.8.0 release table")
	return RuleSet{}
}

func stagingChangesV080(t *testing.T) map[string]string {
	t.Helper()
	raw, err := os.ReadFile("../../testing/fixtures/upgradepkg/staging-v0.8.0-changes.tsv")
	if err != nil {
		t.Fatal(err)
	}
	owners := make(map[string]string)
	packages, symbols := 0, 0
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		change, owner, found := strings.Cut(line, "\t")
		if !found || owner == "" || owners[change] != "" {
			t.Fatalf("invalid or duplicate staging fixture row: %q", line)
		}
		owners[change] = owner
		if strings.HasPrefix(change, "package ") {
			packages++
		} else {
			symbols++
		}
	}
	if packages != 14 || symbols != 86 {
		t.Fatalf("staging API fixture has %d package and %d symbol removals; want 14 and 86", packages, symbols)
	}
	return owners
}

func TestV080StagingCatalogAndGuides(t *testing.T) {
	set, expected := stagingReleaseV080(t), stagingChangesV080(t)
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil {
		t.Fatal(err)
	}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	_, releaseNotes, found := strings.Cut(string(changelog), "\n## v0.8.0")
	if !found || releaseNotes == "" || releaseNotes[0] != '\n' && releaseNotes[0] != ' ' {
		t.Fatal("staging removals lack their v0.8.0 changelog section")
	}
	releaseNotes, _, _ = strings.Cut(releaseNotes, "\n## ")
	_, breaking, found := strings.Cut(releaseNotes, "### Breaking\n")
	if !found {
		t.Fatal("staging removals lack a Breaking heading")
	}
	breaking, _, _ = strings.Cut(breaking, "\n### ")
	seen, owners := make(map[string]bool), make(map[string]bool)
	for _, rule := range set.Rules {
		owner, covered := expected[rule.Change]
		if !covered {
			if strings.HasPrefix(rule.ID, "v0.8.0-step5-stage-") {
				t.Fatalf("staging rule has no actual API change: %#v", rule)
			}
			continue
		}
		if seen[rule.Change] || !strings.HasPrefix(rule.ID, "v0.8.0-step5-stage-") || rule.Kind != "remove" || rule.Step != 5 {
			t.Fatalf("repeated or invalid staging removal: %#v", rule)
		}
		seen[rule.Change], owners[owner] = true, true
		if !strings.Contains(breaking, "- `"+rule.Change+"`.") {
			t.Fatalf("staging removal has no exact release-bound Breaking entry: %s", rule.Change)
		}
		wantPackage, wantSymbol := "github.com/gorazana/core/contracts", strings.TrimSuffix(strings.TrimPrefix(rule.Change, "./contracts."), ": removed")
		if strings.HasPrefix(rule.Change, "package ") {
			wantPackage = strings.TrimSuffix(strings.TrimPrefix(rule.Change, "package "), ": removed")
			wantSymbol = "*"
		}
		if rule.Package != wantPackage || rule.Symbol != wantSymbol {
			t.Fatalf("rule does not identify the removed API: %#v", rule)
		}
		if rule.Guide != "docs/guide/upgrade-v0.8.0.md#"+owner || !strings.Contains(string(guide), "<a id=\""+owner+"\"></a>") {
			t.Fatalf("rule %s lacks its actual owner's guide anchor: %s", rule.ID, rule.Guide)
		}
		destination := "docs/contracts-staging/" + owner + "/"
		if !strings.Contains(rule.Replacement, destination) || !strings.Contains(string(guide), "../contracts-staging/"+owner+"/README.md") {
			t.Fatalf("rule %s does not lead to the preserved source at %s", rule.ID, destination)
		}
		if _, err := os.ReadFile(filepath.Join("../..", destination, "README.md")); err != nil {
			t.Fatalf("staging destination for %s is absent: %v", rule.ID, err)
		}
	}
	if len(seen) != len(expected) || len(owners) != 13 {
		t.Fatalf("catalog covers %d/%d actual removals and %d/13 destinations", len(seen), len(expected), len(owners))
	}
}

func TestV080StagingHRGuidancePreservesSplitOwnership(t *testing.T) {
	set := stagingReleaseV080(t)
	for _, packagePath := range []string{"github.com/gorazana/core/contracts/hr", "github.com/gorazana/core/contracts/hr/hrtest"} {
		t.Run(packagePath, func(t *testing.T) {
			var selected *Rule
			for i := range set.Rules {
				if set.Rules[i].Package == packagePath {
					selected = &set.Rules[i]
				}
			}
			if selected == nil {
				t.Fatal("removed HR import lacks migration guidance")
			}
			for _, owner := range []string{"people", "payroll"} {
				if !strings.Contains(selected.Replacement, "docs/contracts-staging/"+owner+"/") {
					t.Fatalf("HR migration loses the %s owner: %s", owner, selected.Replacement)
				}
			}
			guidePath, anchor, found := strings.Cut(selected.Guide, "#")
			if !found {
				t.Fatal("HR migration guide has no section")
			}
			guide, err := os.ReadFile(filepath.Join("../..", guidePath))
			if err != nil {
				t.Fatal(err)
			}
			_, section, found := strings.Cut(string(guide), "<a id=\""+anchor+"\"></a>")
			if !found {
				t.Fatal("HR migration guide section is absent")
			}
			section, _, _ = strings.Cut(section, "<a id=\"")
			for _, owner := range []string{"people", "payroll"} {
				if !strings.Contains(section, "../contracts-staging/"+owner+"/README.md") {
					t.Fatalf("HR guide section does not link the %s source mapping", owner)
				}
			}
		})
	}
}

func TestV080StagingManualSymbolDiagnostics(t *testing.T) {
	set, expected := stagingReleaseV080(t), stagingChangesV080(t)
	for _, rule := range set.Rules {
		if expected[rule.Change] == "" || rule.Symbol == "*" {
			continue
		}
		t.Run(rule.Symbol, func(t *testing.T) {
			raw := []byte("package p\nimport old \"" + rule.Package + "\"\nvar _ = old." + rule.Symbol + "\n")
			before := bytes.Clone(raw)
			edits, reports, err := Plan([]Source{{File: "consumer.go", Data: raw}}, set)
			// A v0.8 import can also report published signature changes at
			// the import path. Verify the complete advisory set and the one
			// blocking removal at the actual removed-symbol reference.
			advisories := make(map[string]bool)
			for _, candidate := range set.Rules {
				if candidate.Package == rule.Package && candidate.Kind == "manual" {
					advisories[candidate.ID] = true
				}
			}
			if err != nil || len(edits) != 0 || len(reports) != 1+len(advisories) || !bytes.Equal(raw, before) {
				t.Fatalf("manual symbol plan: edits=%#v reports=%#v err=%v", edits, reports, err)
			}
			var d Diagnostic
			for _, report := range reports {
				if !report.Advisory {
					d = report
					continue
				}
				if !advisories[report.RuleID] || report.File != "consumer.go" || report.Line != 2 || report.Column != 12 {
					t.Fatalf("unexpected import diagnostic: %+v", report)
				}
				delete(advisories, report.RuleID)
			}
			if len(advisories) != 0 {
				t.Fatalf("missing import advisories: %v", advisories)
			}
			if d.File != "consumer.go" || d.Line != 3 || d.Column != 9 || d.Release != set.Release || d.RuleID != rule.ID || d.Guide != rule.Guide || !strings.Contains(d.Message, rule.Replacement) {
				t.Fatalf("manual symbol diagnostic lacks exact location and owner guidance: %#v", d)
			}
		})
	}
}

func TestV080StagingPackageImportDiagnostics(t *testing.T) {
	set, expected := stagingReleaseV080(t), stagingChangesV080(t)
	for _, rule := range set.Rules {
		if expected[rule.Change] == "" || rule.Symbol != "*" {
			continue
		}
		for _, form := range []struct{ name, qualifier string }{
			{"ordinary_unused", ""},
			{"aliased_unused", "old "},
			{"blank", "_ "},
			{"dot_unused", ". "},
		} {
			t.Run(rule.ID+"/"+form.name, func(t *testing.T) {
				line := "import " + form.qualifier + "\"" + rule.Package + "\""
				raw := []byte("package p\n" + line + "\n")
				before := bytes.Clone(raw)
				edits, reports, err := Plan([]Source{{File: "consumer.go", Data: raw}}, set)
				if err != nil || len(edits) != 0 || len(reports) != 1 || !bytes.Equal(raw, before) {
					t.Fatalf("removed import must be reported without rewriting it: edits=%#v reports=%#v err=%v", edits, reports, err)
				}
				d := reports[0]
				if d.File != "consumer.go" || d.Line != 2 || d.Column != strings.IndexByte(line, '"')+1 || d.Release != set.Release || d.RuleID != rule.ID || d.Guide != rule.Guide || !strings.Contains(d.Message, rule.Replacement) {
					t.Fatalf("package diagnostic lacks exact import-path location and owner guidance: %#v", d)
				}
			})
		}
	}
}

func TestV080StagingPackageRulesDoNotMatchLookalikes(t *testing.T) {
	set, expected := stagingReleaseV080(t), stagingChangesV080(t)
	for _, rule := range set.Rules {
		if expected[rule.Change] == "" || rule.Symbol != "*" {
			continue
		}
		for _, importPath := range []string{rule.Package + "extra", rule.Package + "/extra"} {
			t.Run(importPath, func(t *testing.T) {
				raw := []byte("package p\nimport _ \"" + importPath + "\"\n")
				before := bytes.Clone(raw)
				edits, reports, err := Plan([]Source{{File: "consumer.go", Data: raw}}, set)
				if err != nil || len(edits) != 0 || len(reports) != 0 || !bytes.Equal(raw, before) {
					t.Fatalf("unlisted lookalike import matched: edits=%#v reports=%#v err=%v", edits, reports, err)
				}
			})
		}
	}
}

func TestV080StagingPreservesPublishedV070RuleBytes(t *testing.T) {
	raw, err := os.ReadFile("rules/v0.7.0.json")
	if err != nil {
		t.Fatal(err)
	}
	const released = "93360f208e5c6a20ba2f15183bdf0686e9ba1054a8a20095342b3c1ed1fa9b80"
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != released {
		t.Fatalf("released v0.7.0 rules changed: sha256=%s", got)
	}
}

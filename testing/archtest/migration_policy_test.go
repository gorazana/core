package archtest

import (
	"os"
	"path/filepath"
	"testing"
)

// These fixtures exercise the real Git history, type comparison, rule table and
// changelog together: changing a policy label must never exempt an API break.
func migrationPolicyFixture(t *testing.T) (*audit, map[string]any) {
	t.Helper()
	t.Setenv("GITHUB_REF", "")
	a := parseFixture(t, map[string]string{"go.mod": "module github.com/gorazana/core\n\ngo 1.26.11\n", "core.go": "package core\nconst Kept = 1\n"}, true)
	a.layers.Packages[""] = 0
	writeSurfaceFixture(t, a, "migration", "")
	gitFixture(t, a.root, "init", "-q")
	base := policyReviewCommit(t, a.root, "accepted pre-migration API")
	gitFixture(t, a.root, "tag", "v0.6.3")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Replacement() {}\n")
	policy := map[string]any{"phase": "migration", "release": "v0.7.0", "budgets": map[string]int{"L0": 0}, "upgrade_rules": "internal/upgradepkg/rules/v0.7.0.json"}
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	writeMigrationEvidence(t, a, "v0.7.0", "remove-kept", "Kept", "Kept: removed")
	policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n## v0.7.0\n### Breaking\n- Kept: removed\n")
	return a, policy
}

func writeMigrationEvidence(t *testing.T, a *audit, release, id, symbol, change string) {
	t.Helper()
	policyReviewWrite(t, a.root, "internal/upgradepkg/rules/"+release+".json", map[string]any{
		"release": release,
		"rules":   []map[string]any{{"id": id, "kind": "remove", "package": "github.com/gorazana/core", "symbol": symbol, "change": change, "replacement": "Replacement", "guide": "docs/guide/upgrade.md", "step": 4}},
	})
}

func assertNoSurfaceFindings(t *testing.T, a *audit) {
	t.Helper()
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	for _, finding := range a.findings {
		if len(finding.Rule) > 0 && finding.Rule[0] == 'G' {
			t.Fatalf("unexpected surface finding: %+v", finding)
		}
	}
}

func TestMigrationAllowsSuccessiveBreakingMinorsWithEvidence(t *testing.T) {
	a, policy := migrationPolicyFixture(t)
	assertNoSurfaceFindings(t, a)
	base := policyReviewCommit(t, a.root, "release first breaking minor")
	gitFixture(t, a.root, "tag", "v0.7.0")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Final() {}\n")
	policy["release"], policy["upgrade_rules"] = "v0.8.0", "internal/upgradepkg/rules/v0.8.0.json"
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	writeMigrationEvidence(t, a, "v0.8.0", "remove-replacement", "Replacement", "Replacement: removed")
	policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n## v0.8.0\n### Breaking\n- Replacement: removed\n## v0.7.0\n### Breaking\n- Kept: removed\n")
	assertNoSurfaceFindings(t, a)
}

func TestMigrationRequiresNextFullMinorRelease(t *testing.T) {
	for _, release := range []string{"", "v0.7", "v0.07.0", "v0.7.1", "v0.6.0", "v0.8.0", "v1.0.0"} {
		t.Run(release, func(t *testing.T) {
			a, policy := migrationPolicyFixture(t)
			policy["release"] = release
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-2")
		})
	}
}

func TestMigrationCannotAuthorizeBreakWithUnboundEvidence(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*testing.T, *audit, map[string]any)
	}{
		{"wrong_release_table", func(t *testing.T, a *audit, p map[string]any) {
			writeMigrationEvidence(t, a, "v0.8.0", "other-release", "Kept", "Kept: removed")
			p["upgrade_rules"] = "internal/upgradepkg/rules/v0.8.0.json"
		}},
		{"wrong_envelope_release", func(t *testing.T, a *audit, _ map[string]any) {
			writeMigrationEvidence(t, a, "v0.8.0", "other-release", "Kept", "Kept: removed")
			raw, err := os.ReadFile(filepath.Join(a.root, "internal/upgradepkg/rules/v0.8.0.json"))
			if err != nil {
				t.Fatal(err)
			}
			policyReviewWrite(t, a.root, "internal/upgradepkg/rules/v0.7.0.json", string(raw))
		}},
		{"missing_table", func(t *testing.T, a *audit, _ map[string]any) {
			if err := os.Remove(filepath.Join(a.root, "internal/upgradepkg/rules/v0.7.0.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"unrelated_change", func(t *testing.T, a *audit, _ map[string]any) {
			writeMigrationEvidence(t, a, "v0.7.0", "unrelated", "Kept", "Other: removed")
		}},
		{"no_breaking_line", func(t *testing.T, a *audit, _ map[string]any) {
			policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n## Added\n- Kept: removed\n")
		}},
		{"no_prior_release", func(t *testing.T, a *audit, _ map[string]any) {
			gitFixture(t, a.root, "tag", "-d", "v0.6.3")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, policy := migrationPolicyFixture(t)
			tc.edit(t, a, policy)
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-2")
		})
	}
}

func TestMigrationPublishedTagMustMatchDeclaredRelease(t *testing.T) {
	for _, tag := range []string{"v0.6.4", "v0.7.0", "v0.8.0", "v1.0.0"} {
		t.Run(tag, func(t *testing.T) {
			a, _ := migrationPolicyFixture(t)
			t.Setenv("GITHUB_REF", "refs/tags/"+tag)
			if tag == "v0.7.0" {
				assertNoSurfaceFindings(t, a)
				return
			}
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-2")
		})
	}
}

func TestMigrationWholePackageRemovalEvidence(t *testing.T) {
	const pkg = "github.com/gorazana/core/retired"
	const change = "package " + pkg + ": removed"
	const table = "internal/upgradepkg/rules/v0.8.0.json"
	old := parseFixture(t, map[string]string{
		"go.mod":         "module github.com/gorazana/core\n\ngo 1.26.11\n",
		"core.go":        "package core\nconst Kept = 1\n",
		"retired/api.go": "package retired\nconst Old = 1\n",
	}, true)
	writeSurfaceFixture(t, old, "migration", "")
	gitFixture(t, old.root, "init", "-q")
	base := policyReviewCommit(t, old.root, "published package")
	gitFixture(t, old.root, "tag", "v0.7.0")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	t.Setenv("GITHUB_REF", "")
	a := policyReviewReplace(t, old, old.modulePath, "package core\nconst Kept = 1\n")
	for _, path := range []string{"retired/api.go", "testing/archtest/api/retired.txt"} {
		if err := os.Remove(filepath.Join(a.root, path)); err != nil {
			t.Fatal(err)
		}
	}
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", surfacePolicy{Phase: "migration", Release: "v0.8.0", UpgradeRules: table})
	for _, tc := range []struct {
		name, kind, pkg, symbol, change, breaking string
		valid                                     bool
	}{
		{"exact", "remove", pkg, "*", change, change, true},
		{"wrong package", "remove", pkg + "/other", "*", change, change, false},
		{"wrong symbol", "remove", pkg, "Old", change, change, false},
		{"wrong kind", "call-rewrite", pkg, "*", change, change, false},
		{"wrong change", "remove", pkg, "*", "./retired.Old: removed", change, false},
		{"missing rule", "", "", "", "", change, false},
		{"missing breaking entry", "remove", pkg, "*", change, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set := upgradeRuleSet{Release: "v0.8.0"}
			if tc.kind != "" {
				set.Rules = []upgradeRecord{{ID: "stage-retired", Kind: tc.kind, Package: tc.pkg, Symbol: tc.symbol, Change: tc.change, Replacement: "Consult the owner.", Guide: "guide.md", Step: 5}}
			}
			policyReviewWrite(t, a.root, table, set)
			policyReviewWrite(t, a.root, "CHANGELOG.md", "## v0.8.0\n### Breaking\n- "+tc.breaking+"\n")
			a.findings = nil
			if tc.valid {
				assertNoSurfaceFindings(t, a)
				return
			}
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-2")
		})
	}
}

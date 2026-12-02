package archtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPublishedUpgradeHistorySurvivesNonbreakingChanges(t *testing.T) {
	for _, edit := range []string{"delete", "rewrite", "reformat"} {
		t.Run(edit, func(t *testing.T) {
			a, _ := migrationPolicyFixture(t)
			assertNoSurfaceFindings(t, a)
			base := policyReviewCommit(t, a.root, "published v0.7.0 migration")
			gitFixture(t, a.root, "tag", "v0.7.0")
			t.Setenv("GORAZANA_ARCHTEST_BASE", base)
			filename := filepath.Join(a.root, "internal/upgradepkg/rules/v0.7.0.json")
			switch edit {
			case "delete":
				if err := os.Remove(filename); err != nil {
					t.Fatal(err)
				}
			case "rewrite":
				writeMigrationEvidence(t, a, "v0.7.0", "changed-rule-id", "Other", "Other: removed")
			case "reformat":
				raw, err := os.ReadFile(filename)
				if err != nil {
					t.Fatal(err)
				}
				var table any
				if err := json.Unmarshal(raw, &table); err != nil {
					t.Fatal(err)
				}
				raw, err = json.MarshalIndent(table, "", "  ")
				if err != nil {
					t.Fatal(err)
				}
				policyReviewWrite(t, a.root, "internal/upgradepkg/rules/v0.7.0.json", string(raw))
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

func TestReleasedUpgradeIDCannotBeForgottenByLaterDeletion(t *testing.T) {
	a, policy := migrationPolicyFixture(t)
	assertNoSurfaceFindings(t, a)
	oldTable, err := os.ReadFile(filepath.Join(a.root, "internal/upgradepkg/rules/v0.7.0.json"))
	if err != nil {
		t.Fatal(err)
	}
	policyReviewCommit(t, a.root, "release v0.7.0")
	gitFixture(t, a.root, "tag", "v0.7.0")
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Another() {}\n")
	policy["release"], policy["upgrade_rules"] = "v0.8.0", "internal/upgradepkg/rules/v0.8.0.json"
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	writeMigrationEvidence(t, a, "v0.8.0", "remove-replacement", "Replacement", "Replacement: removed")
	policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n## v0.8.0\n### Breaking\n- Replacement: removed\n## v0.7.0\n### Breaking\n- Kept: removed\n")
	if err := os.Remove(filepath.Join(a.root, "internal/upgradepkg/rules/v0.7.0.json")); err != nil {
		t.Fatal(err)
	}
	// Seed an already-published history defect. The candidate restores the lost
	// table, so only the reused ID (not missing-file detection) can reject it.
	base := policyReviewCommit(t, a.root, "older release accidentally lost prior table")
	gitFixture(t, a.root, "tag", "v0.8.0")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nfunc Final() {}\n")
	policy["release"], policy["upgrade_rules"] = "v0.9.0", "internal/upgradepkg/rules/v0.9.0.json"
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	policyReviewWrite(t, a.root, "internal/upgradepkg/rules/v0.7.0.json", string(oldTable))
	writeMigrationEvidence(t, a, "v0.9.0", "remove-kept", "Another", "Another: removed")
	policyReviewWrite(t, a.root, "CHANGELOG.md", "# Changes\n## v0.9.0\n### Breaking\n- Another: removed\n## v0.8.0\n### Breaking\n- Replacement: removed\n## v0.7.0\n### Breaking\n- Kept: removed\n")
	policyReviewCommit(t, a.root, "candidate v0.9.0 restores table but reuses released ID")
	gitFixture(t, a.root, "tag", "v0.9.0")
	t.Setenv("GITHUB_REF", "refs/tags/v0.9.0")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	for _, finding := range a.findings {
		if finding.Rule == "G-2" && finding.Path == "testing/archtest/api" {
			return
		}
	}
	t.Fatalf("published ID reuse escaped release-bound evidence validation: %+v", a.findings)
}

func TestUnpublishedUpgradeTableRemainsEditable(t *testing.T) {
	a, _ := migrationPolicyFixture(t)
	base := policyReviewCommit(t, a.root, "first PR of unpublished v0.7.0 cohort")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	writeMigrationEvidence(t, a, "v0.7.0", "corrected-unpublished-id", "Kept", "Kept: removed")
	assertNoSurfaceFindings(t, a)
}

package archtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func policyReviewWrite(t *testing.T, root, name string, value any) {
	t.Helper()
	var raw []byte
	if text, ok := value.(string); ok {
		raw = []byte(text)
	} else {
		var err error
		raw, err = json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
	}
	filename := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filename, raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func policyReviewCommit(t *testing.T, root, message string) string {
	t.Helper()
	gitFixture(t, root, "add", ".")
	gitFixture(t, root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "commit", "-qm", message)
	return gitFixture(t, root, "rev-parse", "HEAD")
}

func policyReviewFixture(t *testing.T) (*audit, map[string]any, string) {
	t.Helper()
	a := parseFixture(t, map[string]string{"go.mod": "module github.com/gorazana/core\n\ngo 1.26.11\n", "core.go": "package core\nconst Kept = 1\n"}, true)
	a.layers.Packages[""] = 0
	if err := writeSnapshots(a.root, "testing/archtest/api", snapshotTypes(a)); err != nil {
		t.Fatal(err)
	}
	if err := writeSnapshots(a.root, "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		t.Fatal(err)
	}
	policy := map[string]any{"phase": "phase-f", "budgets": map[string]int{"L0": 100}, "upgrade_rules": "internal/upgradepkg/rules.json"}
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	gitFixture(t, a.root, "init", "-q")
	freezeSHA := policyReviewCommit(t, a.root, "Phase F release")
	gitFixture(t, a.root, "tag", "v0.7.0")
	policy["phase"], policy["freeze_ref"], policy["freeze_sha"] = "frozen", "v0.7.0", freezeSHA
	policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
	base := policyReviewCommit(t, a.root, "freeze accepted surface")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	return a, policy, base
}

func TestPolicyCannotDowngradeOrRewriteFrozenState(t *testing.T) {
	for _, tc := range []struct {
		name, rule string
		mutate     func(map[string]any)
	}{
		{"migration_downgrade", "G-3", func(p map[string]any) { p["phase"] = "migration" }},
		{"freeze_ref_retarget", "G-3", func(p map[string]any) { p["freeze_ref"] = "v0.8.0" }},
		{"budget_inflation", "G-5", func(p map[string]any) { p["budgets"] = map[string]int{"L0": 10000} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, policy, _ := policyReviewFixture(t)
			gitFixture(t, a.root, "tag", "v0.8.0", policy["freeze_sha"].(string))
			tc.mutate(policy)
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, tc.rule)
		})
	}
}

func TestPolicyFreezeTagRequiresFullVersionAndRecordedCommit(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"abbreviated_version", func(p map[string]any) { p["freeze_ref"] = "v0.7" }},
		{"branch_reference", func(p map[string]any) { p["freeze_ref"] = "HEAD" }},
		{"missing_recorded_sha", func(p map[string]any) { delete(p, "freeze_sha") }},
		{"mismatched_recorded_sha", func(p map[string]any) { p["freeze_sha"] = "0000000000000000000000000000000000000000" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, policy, _ := policyReviewFixture(t)
			tc.mutate(policy)
			policyReviewWrite(t, a.root, "testing/archtest/api/policy.json", policy)
			if err := a.checkSurface(); err != nil {
				t.Fatal(err)
			}
			assertSurfaceFinding(t, a, "G-3")
		})
	}
}

func TestPolicyFreezeTagUsesMinorReleaseWhileLaterTagsAllowPatches(t *testing.T) {
	a, policy, base := policyReviewFixture(t)
	sha := policy["freeze_sha"].(string)
	gitFixture(t, a.root, "tag", "v0.7.1", sha)
	if err := validateFreezePin(a.root, base, surfacePolicy{Phase: "frozen", FreezeRef: "v0.7.1", FreezeSHA: sha}); err == nil {
		t.Fatal("Phase F freeze incorrectly accepted a patch release")
	}
	latest, err := latestReleaseTag(a.root, base)
	if err != nil || latest != "v0.7.1" {
		t.Fatalf("later patch release lost: latest=%q, error=%v", latest, err)
	}
}

func policyReviewReplace(t *testing.T, old *audit, modulePath, code string) *audit {
	t.Helper()
	a := parseFixture(t, map[string]string{"core.go": code}, modulePath == "github.com/gorazana/core")
	a.core, a.root = true, old.root
	a.layers.Packages[""] = 0
	policyReviewWrite(t, a.root, "go.mod", "module "+a.modulePath+"\n\ngo 1.26.11\n")
	policyReviewWrite(t, a.root, "core.go", code)
	if err := writeSnapshots(a.root, "testing/archtest/api", snapshotTypes(a)); err != nil {
		t.Fatal(err)
	}
	if err := writeSnapshots(a.root, "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestPolicyFrozenDiffUsesLatestRelease(t *testing.T) {
	a, _, _ := policyReviewFixture(t)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\nfunc Later() {}\n")
	base := policyReviewCommit(t, a.root, "add later supported API")
	gitFixture(t, a.root, "tag", "v0.8.0")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	a = policyReviewReplace(t, a, a.modulePath, "package core\nconst Kept = 1\n")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-3")
}

func TestPolicyModuleRenameDoesNotCountAsMajorChange(t *testing.T) {
	a, _, _ := policyReviewFixture(t)
	a = policyReviewReplace(t, a, "example.test/sample", "package core\nfunc Replacement() {}\n")
	if err := a.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-3")
}

func TestPolicyUpgradeExemptionRequiresNewRecordAndBreakingLine(t *testing.T) {
	change := "core: Kept: removed"
	valid := func(id string) map[string]any {
		return map[string]any{"id": id, "kind": "remove", "package": "github.com/gorazana/core", "symbol": "Kept", "change": change, "replacement": "Replacement", "guide": "docs/guide/upgrade.md", "step": 24}
	}
	for _, tc := range []struct {
		name           string
		oldRule        bool
		oldLog, newLog string
		mutate         func(map[string]any)
		want           bool
	}{
		{"valid", false, "# Changes\n", "# Changes\n## Breaking\n- " + change + "\n", nil, true},
		{"reused_old_rule", true, "# Changes\n## Breaking\n- " + change + "\n", "# Changes\n## Breaking\n- " + change + "\n## Added\n- unrelated\n", nil, false},
		{"renamed_old_rule", true, "# Changes\n", "## Breaking\n- " + change + "\n", func(r map[string]any) { r["id"] = "renamed-rule" }, false},
		{"missing_id", false, "# Changes\n", "## Breaking\n- " + change + "\n", func(r map[string]any) { delete(r, "id") }, false},
		{"missing_step", false, "# Changes\n", "## Breaking\n- " + change + "\n", func(r map[string]any) { delete(r, "step") }, false},
		{"outside_breaking", false, "# Changes\n", "# Changes\n## Added\n- Breaking: " + change + "\n", nil, false},
		{"fenced_heading", false, "# Changes\n", "# Changes\n```\n## Breaking\n- " + change + "\n```\n", nil, false},
		{"unchanged_breaking_line", false, "## Breaking\n- " + change + "\n", "## Breaking\n- " + change + "\n## Added\n- unrelated\n", nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := parseFixture(t, map[string]string{}, true)
			var oldRules []map[string]any
			if tc.oldRule {
				oldRules = append(oldRules, valid("change-1"))
			}
			policyReviewWrite(t, a.root, "internal/upgradepkg/rules/v0.6.0.json", map[string]any{"release": "v0.6.0", "rules": oldRules})
			policyReviewWrite(t, a.root, "CHANGELOG.md", tc.oldLog)
			gitFixture(t, a.root, "init", "-q")
			base := policyReviewCommit(t, a.root, "previous upgrade evidence")
			gitFixture(t, a.root, "tag", "v0.6.0", base)
			t.Setenv("GORAZANA_ARCHTEST_BASE", base)
			rule := valid("change-1")
			if tc.mutate != nil {
				tc.mutate(rule)
			}
			rules := []map[string]any{rule}
			if tc.oldRule {
				unrelated := valid("unrelated")
				unrelated["change"] = "another change"
				rules = append(rules, unrelated)
			}
			policy := surfacePolicy{Release: "v0.7.0", UpgradeRules: "internal/upgradepkg/rules/v0.7.0.json"}
			policyReviewWrite(t, a.root, policy.UpgradeRules, map[string]any{"release": policy.Release, "rules": rules})
			policyReviewWrite(t, a.root, "CHANGELOG.md", tc.newLog)
			if got := a.hasUpgradeRecord(policy, change); got != tc.want {
				t.Fatalf("upgrade exemption = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestPolicyBudgetCountsReachableExportedMembers(t *testing.T) {
	a := parseFixture(t, map[string]string{"kernel/value/value.go": `package value
type Record struct { Field string; hidden bool }
func (Record) Method() {}
type Port interface { Read() string }
type concealed struct { Visible int; hidden int }
func (concealed) Check() {}
func Value() concealed { return concealed{} }
`}, true)
	if got := apiCounts(a)["L0"]; got != 8 {
		t.Fatalf("exported roots and reachable members = %d; want 8", got)
	}
}

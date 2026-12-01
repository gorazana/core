package archtest

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceRulesCannotHideBreaksByRegeneratingSnapshots(t *testing.T) {
	old := parseFixture(t, map[string]string{"go.mod": "module github.com/gorazana/core\n\ngo 1.26.11\n", "core.go": "// Package core is a fixture.\npackage core\nconst Kept=1\n"}, true)
	writeSurfaceFixture(t, old, "additive", "")
	gitFixture(t, old.root, "init", "-q")
	gitFixture(t, old.root, "add", ".")
	gitFixture(t, old.root, "-c", "user.name=Architecture Test", "-c", "user.email=archtest@example.test", "commit", "-qm", "accepted API")
	base := gitFixture(t, old.root, "rev-parse", "HEAD")
	gitFixture(t, old.root, "tag", "v0.7.0")
	t.Setenv("GORAZANA_ARCHTEST_BASE", base)
	current := parseFixture(t, map[string]string{"core.go": "package core\nfunc Added(){}\n"}, true)
	current.root = old.root
	if err := os.WriteFile(filepath.Join(current.root, "core.go"), current.files[0].text, 0644); err != nil {
		t.Fatal(err)
	}
	writeSurfaceFixture(t, current, "additive", "")
	if err := current.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, current, "G-2")
	current.findings = nil
	writeSurfaceFixture(t, current, "frozen", "v0.7.0")
	if err := current.checkSurface(); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, current, "G-3")
	assertSurfaceFinding(t, current, "G-5")
}

func TestAPISnapshotDriftAndProtocolDriftAreSeparate(t *testing.T) {
	a := parseFixture(t, map[string]string{"core.go": "package core\nconst Value=1"}, true)
	if err := a.compareSnapshotFiles("G-1", "testing/archtest/api", snapshotTypes(a)); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-1")
	a.findings = nil
	if err := a.compareSnapshotFiles("G-4", "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		t.Fatal(err)
	}
	assertSurfaceFinding(t, a, "G-4")
}

func writeSurfaceFixture(t *testing.T, a *audit, phase, freeze string) {
	t.Helper()
	if err := writeSnapshots(a.root, "testing/archtest/api", snapshotTypes(a)); err != nil {
		t.Fatal(err)
	}
	if err := writeSnapshots(a.root, "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		t.Fatal(err)
	}
	policy := surfacePolicy{Phase: phase, FreezeRef: freeze, Budgets: map[string]int{"L-1": 0}, UpgradeRules: "internal/upgradepkg/rules.json"}
	raw, err := json.Marshal(policy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(a.root, "testing/archtest/api/policy.json"), raw, 0644); err != nil {
		t.Fatal(err)
	}
}

func gitFixture(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	raw, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, raw, err)
	}
	return strings.TrimSpace(string(raw))
}

func assertSurfaceFinding(t *testing.T, a *audit, rule string) {
	t.Helper()
	for _, item := range a.findings {
		if item.Rule == rule {
			return
		}
	}
	t.Fatalf("expected %s finding, got %v", rule, a.findings)
}

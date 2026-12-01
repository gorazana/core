package archtest

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

var updateArchitecture = flag.Bool("update-architecture", false, "regenerate reviewed architecture baselines and API snapshots")

func TestCore(t *testing.T) {
	if !*updateArchitecture {
		Core(t)
		return
	}
	a, err := loadAudit(Options{Key: "core"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = writeSnapshots(a.root, "testing/archtest/api", snapshotTypes(a)); err != nil {
		t.Fatal(err)
	}
	if err = writeSnapshots(a.root, "testing/archtest/surfaces", surfaceInventory(a)); err != nil {
		t.Fatal(err)
	}
	policyPath := filepath.Join(a.root, "testing/archtest/api/policy.json")
	policyRaw, err := os.ReadFile(policyPath)
	policy := surfacePolicy{Phase: "additive", UpgradeRules: "internal/upgradepkg/rules.json"}
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err == nil {
		if err = json.Unmarshal(policyRaw, &policy); err != nil {
			t.Fatal(err)
		}
	}
	if policy.Phase == "additive" {
		counts := apiCounts(a)
		for layer, count := range counts {
			counts[layer] = (count*110 + 99) / 100
		}
		policy.Budgets = counts
		raw, err := json.MarshalIndent(policy, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(policyPath, append(raw, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	a.allFiles, err = inventory(a.root)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.inspect(); err != nil {
		t.Fatal(err)
	}
	for _, item := range a.activeFindings() {
		if len(item.Rule) > 0 && item.Rule[0] == 'G' {
			t.Fatalf("API changes cannot be accepted by baseline regeneration: %+v", item)
		}
	}
	if err = writeBaselines(filepath.Join(a.root, "testing/archtest/baseline"), a.activeFindings()); err != nil {
		t.Fatal(err)
	}
	t.Logf("regenerated %d baseline records; review every change before committing", len(a.activeFindings()))
}

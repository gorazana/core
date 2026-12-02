package upgradepkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV070RulesCoverEveryApprovedStep4Removal(t *testing.T) {
	sets, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var release RuleSet
	for _, set := range sets {
		if set.Release == "v0.7.0" {
			release = set
		}
	}
	want := map[string]bool{
		"./contracts.ErrUnavailable: removed":  true,
		"./contracts.LocaleFrom: removed":      true,
		"./contracts.TenantScope: removed":     true,
		"./contracts.TenantScopeFrom: removed": true,
		"./contracts.WithLocale: removed":      true,
		"./contracts.WithTenantScope: removed": true,
		"./http.CorrelationID: removed":        true,
		"./http.LogCorrelation: removed":       true,
		"./http.LogField: removed":             true,
		"./http.LogTenant: removed":            true,
		"./uihttp.ErrBadRequest: removed":      true,
		"./uihttp.ErrForbidden: removed":       true,
		"./uihttp.ErrUnavailable: removed":     true,
	}
	if len(release.Rules) != len(want) {
		t.Fatalf("v0.7.0 has %d rules; need all 13 approved removals", len(release.Rules))
	}
	for _, rule := range release.Rules {
		if !want[rule.Change] || rule.Step != 4 {
			t.Fatalf("unexpected or repeated API change: %#v", rule)
		}
		delete(want, rule.Change)
		guide, anchor, found := strings.Cut(rule.Guide, "#")
		raw, err := os.ReadFile(filepath.Join("../..", guide))
		if err != nil || !found || anchor == "" || !strings.Contains(string(raw), "<a id=\""+anchor+"\"></a>") {
			t.Fatalf("rule %s has no usable guide: %s (%v)", rule.ID, rule.Guide, err)
		}
		expression := "old." + rule.Symbol
		if rule.Symbol == "CorrelationID" && rule.Package == "github.com/gorazana/core/http" {
			expression += "(ctx)"
		}
		source := []byte("package p\nimport old \"" + rule.Package + "\"\nvar _ = " + expression + "\n")
		edits, reports, err := Plan([]Source{{File: "p.go", Data: source}}, RuleSet{Release: release.Release, Rules: []Rule{rule}})
		if err != nil {
			t.Fatalf("rule %s: %v", rule.ID, err)
		}
		if rule.Change == "./http.CorrelationID: removed" {
			if len(edits) != 1 || len(reports) != 0 || !strings.Contains(string(edits[0].After), `"github.com/gorazana/core/kernel/scope"`) {
				t.Fatalf("approved correlation rewrite not applied: %#v %#v", edits, reports)
			}
		} else if len(edits) != 0 || len(reports) != 1 || reports[0].Line != 3 || reports[0].Guide != rule.Guide {
			t.Fatalf("rule %s needs a located manual report: %#v %#v", rule.ID, edits, reports)
		}
	}
}

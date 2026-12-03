package upgradepkg

import (
	"os"
	"strings"
	"testing"
)

func TestIntegrationRuleValidationIsExact(t *testing.T) {
	valid := integrationTestRule()
	if err := valid.validate(); err != nil {
		t.Fatalf("approved ADR-21 rewrite is not executable: %v", err)
	}
	for name, alter := range map[string]func(*Rule){
		"package":      func(r *Rule) { r.Package += "extra" },
		"symbol":       func(r *Rule) { r.Symbol = "Unrelated" },
		"member":       func(r *Rule) { r.Symbol += ".EnabledWithBindings" },
		"wildcard":     func(r *Rule) { r.Symbol = "*" },
		"change":       func(r *Rule) { r.Change = "./module.Other: removed" },
		"replacement":  func(r *Rule) { r.Replacement = "Unrelated" },
		"step":         func(r *Rule) { r.Step = 14 },
		"unknown kind": func(r *Rule) { r.Kind = "rename-everything" },
	} {
		t.Run(name, func(t *testing.T) {
			rule := valid
			alter(&rule)
			if err := rule.validate(); err == nil {
				t.Fatalf("accepted unsupported transformation: %#v", rule)
			}
		})
	}
}

func TestIntegrationReleaseRulesAndBlockingRemovals(t *testing.T) {
	set := stagingReleaseV080(t)
	want := map[string]string{
		"OptionalProvider":            "interface-rename",
		"EnabledProviders":            "remove",
		"ValidateProviders":           "remove",
		"ValidateRuntimeRequirements": "remove",
	}
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil {
		t.Fatal(err)
	}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range set.Rules {
		kind, found := want[rule.Symbol]
		if !found || rule.Package != "github.com/gorazana/core/module" {
			continue
		}
		delete(want, rule.Symbol)
		if rule.Kind != kind || rule.Step != 5 || rule.Guide != integrationTestRule().Guide || !strings.Contains(string(guide), "<a id=\"integrations\"></a>") || !strings.Contains(string(changelog), rule.Change) {
			t.Fatalf("incomplete release-bound integration guidance: %#v", rule)
		}
		if kind != "remove" {
			if rule != integrationTestRule() {
				t.Fatalf("unexpected rename semantics: %#v", rule)
			}
			continue
		}
		for _, qualifier := range []string{"m.", ""} {
			imported := `m "github.com/gorazana/core/module"`
			if qualifier == "" {
				imported = `. "github.com/gorazana/core/module"`
			}
			raw := []byte("package p\nimport " + imported + "\nvar removed = " + qualifier + rule.Symbol + "\n")
			edits, reports, err := Plan([]Source{{"removed.go", raw}}, RuleSet{Release: set.Release, Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || len(reports) != 1 || reports[0].Advisory || reports[0].Line != 3 || !strings.Contains(reports[0].Message, "Registry.Providers") {
				t.Fatalf("removed helper must require manual migration: %#v %#v %v", edits, reports, err)
			}
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing ADR-21 rules: %#v", want)
	}
}

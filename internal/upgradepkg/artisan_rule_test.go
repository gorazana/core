package upgradepkg

import (
	"os"
	"strings"
	"testing"
)

func artisanRule(t *testing.T) Rule {
	t.Helper()
	sets, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range sets {
		for _, rule := range set.Rules {
			if rule.Kind == artisanRuleKind {
				if set.Release != "v0.9.0" || rule.ID != "v0.9.0-step14-console-artisan" {
					t.Fatalf("Artisan rule in %s: %+v", set.Release, rule)
				}
				return rule
			}
		}
	}
	t.Fatal("v0.9.0 has no Artisan rewrite rule")
	return Rule{}
}

// The v0.9.0 table rewrites the commands an application hands Goravel to
// console.Artisan(registry) and leaves introspection reads alone (ADR-23
// R59.10).
func TestArtisanRuleRewritesWithCommandsFixture(t *testing.T) {
	before, err := os.ReadFile("testdata/artisan/before.go.txt")
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile("testdata/artisan/after.go.txt")
	if err != nil {
		t.Fatal(err)
	}
	set := RuleSet{Release: "v0.9.0", Rules: []Rule{artisanRule(t)}}
	edits, reports, err := Plan([]Source{{File: "bootstrap/app.go", Data: before}}, set)
	if err != nil || len(reports) != 0 || len(edits) != 1 {
		t.Fatalf("plan = %#v, %#v, %v", edits, reports, err)
	}
	if string(edits[0].After) != string(after) {
		t.Fatalf("rewritten bootstrap:\n%s\nwant:\n%s", edits[0].After, after)
	}
	// Already migrated: nothing to do.
	edits, reports, err = Plan([]Source{{File: "bootstrap/app.go", Data: after}}, set)
	if err != nil || len(edits) != 0 || len(reports) != 0 {
		t.Fatalf("second plan = %#v, %#v, %v", edits, reports, err)
	}
}

func TestArtisanRuleBindsTheCoreConsoleImportOnly(t *testing.T) {
	set := RuleSet{Release: "v0.9.0", Rules: []Rule{artisanRule(t)}}
	for name, source := range map[string]string{
		"other package":  "package p\nimport console \"example.test/console\"\nfunc f(b interface{ WithCommands(func() []any) }, r any) { b.WithCommands(func() []any { return console.Commands.All(r) }) }\n",
		"not returned":   "package p\nimport \"github.com/gorazana/core/console\"\nfunc f(r any) []any { return console.Commands.All(r) }\n",
		"two statements": "package p\nimport \"github.com/gorazana/core/console\"\nfunc f(b interface{ WithCommands(func() []any) }, r any) { b.WithCommands(func() []any { x := console.Commands.All(r); return x }) }\n",
	} {
		t.Run(name, func(t *testing.T) {
			edits, reports, err := Plan([]Source{{File: "p.go", Data: []byte(source)}}, set)
			if err != nil || len(edits) != 0 || len(reports) != 0 {
				t.Fatalf("plan = %#v, %#v, %v", edits, reports, err)
			}
		})
	}
	aliased := "package p\nimport core \"github.com/gorazana/core/console\"\nfunc f(b interface{ WithCommands(func() []any) }, r any) { b.WithCommands(func() []any { return core.Commands.All(r) }) }\n"
	edits, _, err := Plan([]Source{{File: "p.go", Data: []byte(aliased)}}, set)
	if err != nil || len(edits) != 1 || !strings.Contains(string(edits[0].After), "return core.Artisan(r)") {
		t.Fatalf("aliased import not rewritten: %#v %v", edits, err)
	}
}

func TestArtisanRuleShapeIsFixed(t *testing.T) {
	rule := artisanRule(t)
	rule.Replacement = "console.Commands.All(registry)"
	if rule.validate() == nil {
		t.Fatal("accepted another Artisan replacement")
	}
}

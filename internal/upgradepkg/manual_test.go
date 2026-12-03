package upgradepkg

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

func manualCapabilityRule() Rule {
	return Rule{
		ID: "v0.8.0-step5-capability-api-version", Kind: "manual", Package: "github.com/gorazana/core/module/manifest", Symbol: "Capability.Version",
		Change:      "./module/manifest.Capability.Version: changed from string to APIVersion",
		Replacement: "Construct manifest.APIVersion with the existing Major and Minor values (for example, manifest.APIVersion{Major: 1, Minor: 0}); replace string splitting with direct Version.Major and Version.Minor reads. Form provider requirements with fmt.Sprintf(\"^%d\", provider.Version.Major). Decode textual JSON versions with json.Unmarshal into manifest.APIVersion; no exported parser or String helper exists. The JSON major.minor string and interface-version authorities are unchanged.",
		Guide:       "docs/guide/upgrade-v0.8.0.md#capability-api-version", Step: 5,
	}
}

func TestManualRuleCatalogAcceptsNonremovalChanges(t *testing.T) {
	rule := manualCapabilityRule()
	raw, err := json.Marshal(RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
	if err != nil {
		t.Fatal(err)
	}
	sets, err := Load(fstest.MapFS{"rules/v0.8.0.json": &fstest.MapFile{Data: raw}})
	if err != nil || len(sets) != 1 || !reflect.DeepEqual(sets[0].Rules, []Rule{rule}) {
		t.Fatalf("manual table = %#v, %v", sets, err)
	}
	for _, symbol := range []string{"Capability", "Capability.Version", "Reader.Read"} {
		rule.Symbol = symbol
		if err := rule.validate(); err != nil {
			t.Errorf("valid public symbol %q: %v", symbol, err)
		}
	}
}

func TestManualRuleCatalogRejectsAmbiguousOrRemovedSymbols(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*Rule)
	}{
		{"removed field", func(r *Rule) { r.Change = "./module/manifest.Capability.Version: removed" }},
		{"removed field padded", func(r *Rule) { r.Change = " ./module/manifest.Capability.Version: removed \n" }},
		{"removed package", func(r *Rule) { r.Change = "package " + r.Package + ": removed" }},
		{"package wildcard", func(r *Rule) { r.Symbol = "*" }},
		{"member wildcard", func(r *Rule) { r.Symbol = "Capability.*" }},
		{"package pattern", func(r *Rule) { r.Package += "/..." }},
		{"invalid import", func(r *Rule) { r.Package = "../module/manifest" }},
		{"import whitespace", func(r *Rule) { r.Package += " bad" }},
		{"lowercase owner", func(r *Rule) { r.Symbol = "capability.Version" }},
		{"lowercase field", func(r *Rule) { r.Symbol = "Capability.version" }},
		{"keyword", func(r *Rule) { r.Symbol = "type" }},
		{"blank", func(r *Rule) { r.Symbol = "_" }},
		{"leading dot", func(r *Rule) { r.Symbol = ".Capability" }},
		{"trailing dot", func(r *Rule) { r.Symbol = "Capability." }},
		{"empty component", func(r *Rule) { r.Symbol = "Capability..Version" }},
		{"nested selector", func(r *Rule) { r.Symbol = "Capability.Version.Major" }},
		{"call expression", func(r *Rule) { r.Symbol = "Capability.Version()" }},
		{"pointer expression", func(r *Rule) { r.Symbol = "(*Capability).Version" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			rule := manualCapabilityRule()
			test.edit(&rule)
			if err := rule.validate(); err == nil {
				t.Fatal("invalid manual rule accepted")
			}
		})
	}
}

func TestManualRuleReportsExactImportsWithoutEditing(t *testing.T) {
	rule := manualCapabilityRule()
	for _, test := range []struct{ name, spec, uses string }{
		{"default", strconv.Quote(rule.Package), "var _ = manifest.Capability{}\nvar _ = manifest.Capability{}\n"},
		{"alias", "m " + strconv.Quote(rule.Package), "var _ = m.Capability{}\n"},
		{"blank", "_ " + strconv.Quote(rule.Package), ""},
		{"dot", ". " + strconv.Quote(rule.Package), "var _ = Capability{}\n"},
		{"unused", strconv.Quote(rule.Package), ""},
		{"raw import", "`" + rule.Package + "`", ""},
		{"escaped import", `"github.com/gorazana/core/module/\x6danifest"`, ""},
		{"already adapted", strconv.Quote(rule.Package), "var _ = manifest.Capability{Version: manifest.APIVersion{Major: 1, Minor: 0}}\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			raw := []byte("package p\nimport " + test.spec + "\n" + test.uses)
			before := bytes.Clone(raw)
			edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || len(reports) != 1 || !bytes.Equal(raw, before) {
				t.Fatalf("manual plan: edits=%#v reports=%#v error=%v", edits, reports, err)
			}
			report := reports[0]
			quote := strings.IndexAny(test.spec, "\"`")
			if !report.Advisory || report.File != "p.go" || report.Line != 2 || report.Column != 8+quote || report.RuleID != rule.ID || report.Release != "v0.8.0" || report.Guide != rule.Guide || !strings.Contains(report.Message, rule.Change) || !strings.Contains(report.Message, rule.Replacement) {
				t.Fatalf("incomplete import advisory: %#v", report)
			}
		})
	}
}

func TestManualRuleIgnoresImportLookalikesAndText(t *testing.T) {
	rule := manualCapabilityRule()
	for _, importPath := range []string{rule.Package + "x", rule.Package + "/internal", strings.Replace(rule.Package, "/module/", "/Module/", 1), "example.test/core/module/manifest"} {
		t.Run(importPath, func(t *testing.T) {
			raw := []byte("package p\nimport " + strconv.Quote(importPath) + "\n// import " + strconv.Quote(rule.Package) + "\nconst text = " + strconv.Quote(rule.Package) + "\nvar _ = manifest.Capability{}\n")
			edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{rule}})
			if err != nil || len(edits) != 0 || len(reports) != 0 {
				t.Fatalf("lookalike selected: %#v %#v %v", edits, reports, err)
			}
		})
	}
}

func TestManualRulePreservesEveryChangeAndStableOrdering(t *testing.T) {
	first, second := manualCapabilityRule(), manualCapabilityRule()
	first.ID, second.ID = "a-version-type", "z-version-contract"
	second.Change, second.Replacement = "./module/manifest.Capability.Version: changed validation contract", "Check the documented validation contract."
	raw := []byte("package p\nimport _ " + strconv.Quote(first.Package) + "\n")
	sources := []Source{{File: "z/p.go", Data: raw}, {File: "a/p.go", Data: raw}}
	set := RuleSet{Release: "v0.8.0", Rules: []Rule{second, first}}
	edits, reports, err := Plan(sources, set)
	if err != nil || len(edits) != 0 || len(reports) != 4 {
		t.Fatalf("same-symbol records lost: %#v %#v %v", edits, reports, err)
	}
	for i, report := range reports {
		wantFile := []string{"a/p.go", "a/p.go", "z/p.go", "z/p.go"}[i]
		wantRule := []Rule{first, second}[i%2]
		if !report.Advisory || report.File != wantFile || report.RuleID != wantRule.ID || !strings.Contains(report.Message, wantRule.Change) {
			t.Errorf("report %d = %#v", i, report)
		}
	}
	_, again, err := Plan(sources, set)
	if err != nil || !reflect.DeepEqual(reports, again) {
		t.Fatalf("unstable diagnostics: %#v %#v %v", reports, again, err)
	}
}

func TestManualRuleLocationFollowsAutomaticRewrite(t *testing.T) {
	rule := manualCapabilityRule()
	raw := []byte("package p\nimport (h \"github.com/gorazana/core/http\"; m " + strconv.Quote(rule.Package) + ")\nvar _ = m.Capability{}\nfunc f(ctx any) string { return h.CorrelationID(ctx) }\n")
	before := bytes.Clone(raw)
	set := RuleSet{Release: "v0.8.0", Rules: []Rule{correlationRule(), rule}}
	edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, set)
	if err != nil || len(edits) != 1 || len(reports) != 1 || !bytes.Equal(raw, before) {
		t.Fatalf("combined plan: %#v %#v %v", edits, reports, err)
	}
	after := string(edits[0].After)
	if !strings.Contains(after, "scope.From(ctx).Correlation") {
		t.Fatalf("automatic rewrite disappeared:\n%s", after)
	}
	prefix := after[:strings.Index(after, strconv.Quote(rule.Package))]
	wantLine, wantColumn := strings.Count(prefix, "\n")+1, len(prefix)-strings.LastIndex(prefix, "\n")
	if !reports[0].Advisory || reports[0].Line != wantLine || reports[0].Column != wantColumn || reports[0].Line == 2 {
		t.Fatalf("stale advisory location: %#v\n%s", reports[0], after)
	}
	_, again, err := Plan([]Source{{File: "p.go", Data: edits[0].After}}, set)
	if err != nil || !reflect.DeepEqual(reports, again) {
		t.Fatalf("retry changed advisory: %#v %#v %v", reports, again, err)
	}
}

func TestSameSymbolBlockingRulesAreNotOverwritten(t *testing.T) {
	first := Rule{ID: "a-removal", Kind: "remove", Package: "example.test/old", Symbol: "Old", Change: "./old.Old: removed", Replacement: "Choose the replacement.", Guide: "docs/guide/upgrade.md#old", Step: 5}
	second := first
	second.ID, second.Replacement = "z-removal", "Preserve initialization."
	raw := []byte("package p\nimport old \"example.test/old\"\nvar _ = old.Old\n")
	edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{second, first}})
	if err != nil || len(edits) != 0 || len(reports) != 2 || reports[0].RuleID != first.ID || reports[1].RuleID != second.ID {
		t.Fatalf("blocking records lost: %#v %#v %v", edits, reports, err)
	}
	if reports[0].Advisory || reports[1].Advisory {
		t.Fatal("removed symbols were downgraded to advisories")
	}
}

func TestRepeatedCallRulesDoNotDuplicateRewrites(t *testing.T) {
	first, second := correlationRule(), correlationRule()
	second.ID = "second-correlation-record"
	raw := []byte("package p\nimport h \"github.com/gorazana/core/http\"\nfunc f(ctx any) string { return h.CorrelationID(ctx) }\n")
	edits, reports, err := Plan([]Source{{File: "p.go", Data: raw}}, RuleSet{Release: "v0.8.0", Rules: []Rule{second, first}})
	if err != nil || len(edits) != 1 || len(reports) != 0 || strings.Count(string(edits[0].After), ".Correlation") != 1 {
		t.Fatalf("repeated rule duplicated a source edit: %#v %#v %v", edits, reports, err)
	}
}

func TestReleaseEvidenceCoversPublishedSetupPortAndExcludesCohortOnlyCapabilityField(t *testing.T) {
	set := stagingReleaseV080(t)
	stale := manualCapabilityRule()
	const change = "./console/moduletools/setup.Host.CheckModules: changed from func(ModulePlan) []string to func(ModulePlan) ([]string, []string)"
	var count int
	for _, rule := range set.Rules {
		if rule.Change == stale.Change || rule.ID == stale.ID {
			t.Fatalf("cohort-only capability field was published as an upgrade rule: %+v", rule)
		}
		if rule.Change == change {
			count++
			if rule.Kind != "manual" || rule.Package != "github.com/gorazana/core/console/moduletools/setup" || rule.Symbol != "Host.CheckModules" || !strings.Contains(rule.Replacement, "advice") || rule.Guide != "docs/guide/upgrade-v0.8.0.md#schema-2-selection" {
				t.Fatalf("invalid published setup-port migration: %+v", rule)
			}
		}
	}
	if count != 1 {
		t.Fatalf("found %d published setup-port rules", count)
	}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	section := strings.SplitN(strings.SplitN(string(changelog), "## v0.7.2", 2)[0], "### Breaking", 2)
	if len(section) != 2 || !strings.Contains(section[1], change) || strings.Contains(section[1], stale.Change) {
		t.Fatal("release evidence must cover the published API and omit the cohort-only field")
	}
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil || !bytes.Contains(guide, []byte(`<a id="capability-api-version"></a>`)) || !bytes.Contains(guide, []byte("manifest.APIVersion{Major: 1, Minor: 0}")) || !bytes.Contains(guide, []byte("json.Unmarshal")) || !bytes.Contains(guide, []byte("## Schema-2 selection")) {
		t.Fatalf("release and early-adopter guides are incomplete: %v", err)
	}
}

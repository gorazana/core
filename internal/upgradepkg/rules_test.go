package upgradepkg

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func correlationRule() Rule {
	return Rule{ID: "scope-correlation", Kind: "call-rewrite", Package: "github.com/gorazana/core/http", Symbol: "CorrelationID", Change: "./http.CorrelationID: removed", Replacement: "scope.From(ctx).Correlation", Guide: "docs/guide/upgrade-v0.7.0.md#correlation", Step: 4}
}

func TestReleaseSelectionOrdersStagesAndRechecksCurrentMinor(t *testing.T) {
	sets := []RuleSet{{Release: "v0.9.0"}, {Release: "v0.7.0"}, {Release: "v0.8.0"}}
	for _, tc := range []struct{ current, target, want string }{
		{"v0.6.3", "v0.9.2", "v0.7.0,v0.8.0,v0.9.0"},
		{"v0.7.0", "v0.7.0", "v0.7.0"},
		{"v0.7.2", "v0.8.0", "v0.7.0,v0.8.0"},
		{"v0.6.3-0.20261202081911-c8146c6dbc63", "v0.7.0", "v0.7.0"},
	} {
		t.Run(tc.current+"/"+tc.target, func(t *testing.T) {
			got, err := Select(sets, tc.current, tc.target)
			var releases []string
			for _, set := range got {
				releases = append(releases, set.Release)
			}
			if err != nil || strings.Join(releases, ",") != tc.want {
				t.Fatalf("stages = %v, %v; want %s", releases, err, tc.want)
			}
		})
	}
	for _, target := range []string{"v0.7", "v1.0.0", "v0.10.0", "v0.6.2", "v0.7.0-rc.1"} {
		if _, err := Select(sets, "v0.6.3", target); err == nil {
			t.Errorf("accepted unsupported target %s", target)
		}
	}
	if _, err := Select(nil, "v0.10.0", "v0.10.0"); err == nil {
		t.Fatal("unsupported current==target skipped missing catalog coverage")
	}
}

func TestCatalogRejectsUnusableOrMisidentifiedRules(t *testing.T) {
	for _, tc := range []struct {
		name     string
		change   func(*RuleSet)
		filename string
	}{
		{"wrong release", func(s *RuleSet) { s.Release = "v0.8.0" }, "v0.7.0.json"},
		{"patch release", func(s *RuleSet) { s.Release = "v0.7.1" }, "v0.7.1.json"},
		{"missing exact change", func(s *RuleSet) { s.Rules[0].Change = "" }, "v0.7.0.json"},
		{"missing guide", func(s *RuleSet) { s.Rules[0].Guide = "" }, "v0.7.0.json"},
		{"duplicate ID", func(s *RuleSet) { s.Rules = append(s.Rules, s.Rules[0]) }, "v0.7.0.json"},
		{"unknown kind", func(s *RuleSet) { s.Rules[0].Kind = "guess-context" }, "v0.7.0.json"},
		{"unknown call", func(s *RuleSet) { s.Rules[0].Symbol = "TenantScopeFrom" }, "v0.7.0.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			set := RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}}
			tc.change(&set)
			raw, err := json.Marshal(set)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(fstest.MapFS{"rules/" + tc.filename: &fstest.MapFile{Data: raw}}); err == nil {
				t.Fatal("invalid table accepted")
			}
		})
	}
}

func TestCatalogLoadsCanonicalEnvelope(t *testing.T) {
	raw, err := json.Marshal(RuleSet{Release: "v0.7.0", Rules: []Rule{correlationRule()}})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Load(fstest.MapFS{"rules/v0.7.0.json": &fstest.MapFile{Data: raw}})
	if err != nil || len(got) != 1 || got[0].Rules[0].Change != "./http.CorrelationID: removed" {
		t.Fatalf("catalog = %#v, %v", got, err)
	}
}

func TestPackageRemovalRuleValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Rule)
	}{
		{"symbol glob", func(r *Rule) { r.Symbol = "Old*" }},
		{"package glob", func(r *Rule) { r.Package += "/*"; r.Change = "package " + r.Package + ": removed" }},
		{"go package pattern", func(r *Rule) { r.Package += "/..."; r.Change = "package " + r.Package + ": removed" }},
		{"wrong path", func(r *Rule) { r.Change = "package example.org/other: removed" }},
		{"symbol evidence for package", func(r *Rule) { r.Change = "./retired.Old: removed" }},
		{"package evidence for symbol", func(r *Rule) { r.Symbol = "Old" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := packageRemovalRule()
			tc.edit(&r)
			if err := r.validate(); err == nil {
				t.Fatal("invalid rule accepted")
			}
		})
	}
	if err := packageRemovalRule().validate(); err != nil {
		t.Fatal(err)
	}
}

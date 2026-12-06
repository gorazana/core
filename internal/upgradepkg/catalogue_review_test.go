package upgradepkg

import (
	"bytes"
	"strings"
	"testing"
)

func TestCatalogueReviewRemovedOptionFields(t *testing.T) {
	sets, err := Embedded()
	if err != nil {
		t.Fatal(err)
	}
	var published RuleSet
	for _, set := range sets {
		if set.Release == "v0.8.0" {
			published = set
		}
	}
	for _, field := range []string{"CoreBindings", "EnvironmentKeys", "StarterVersion"} {
		var rule Rule
		for _, candidate := range published.Rules {
			if candidate.Package == "github.com/gorazana/core/console/moduletools/catalogue" && candidate.Symbol == "ManifestCheckOptions."+field {
				rule = candidate
			}
		}
		if rule.ID == "" || rule.Kind != "remove" {
			t.Fatalf("missing published removal for %s: %#v", field, rule)
		}
		for _, usage := range []string{"literal", "selector"} {
			t.Run(field+"/"+usage, func(t *testing.T) {
				value := "nil"
				if field == "StarterVersion" {
					value = `"0.7.0"`
				}
				body := "var _ = c.ManifestCheckOptions{" + field + ": " + value + "}\n"
				if usage == "selector" {
					body = "func use(options c.ManifestCheckOptions) { _ = options." + field + " }\n"
				}
				raw := []byte("package sample\nimport c \"github.com/gorazana/core/console/moduletools/catalogue\"\n" + body)
				raw = bytes.ReplaceAll(raw, []byte(`\"`), []byte(`"`))
				before := bytes.Clone(raw)
				edits, reports, err := Plan([]Source{{File: "sample.go", Data: raw}}, published)
				if err != nil || len(edits) != 0 || !bytes.Equal(raw, before) {
					t.Fatalf("plan changed input or failed: %v %#v", err, edits)
				}
				for _, report := range reports {
					if report.RuleID == rule.ID && !report.Advisory && report.Line > 0 && report.Column > 0 && strings.Contains(report.Message, rule.Replacement) {
						return
					}
				}
				ids := []string{}
				for _, report := range reports {
					ids = append(ids, report.RuleID)
				}
				t.Fatalf("published removed field %s emitted no located blocking guidance; emitted IDs=%v", rule.Symbol, ids)
			})
		}
	}
}

package upgradepkg

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestV080SettingsDeclarationRemovalsStayManual(t *testing.T) {
	symbols := []string{
		"AutoAccountSettings", "LabelSetting", "SettingBool", "SettingColour",
		"SettingDefinition", "SettingDuration", "SettingEnum", "SettingFile",
		"SettingInt", "SettingLocale", "SettingOption", "SettingSecret",
		"SettingString", "SettingTimeZone",
	}
	wanted := make(map[string]bool, len(symbols))
	for _, symbol := range symbols {
		wanted[symbol] = true
	}
	set := RuleSet{Release: "v0.8.0"}
	changelog, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range stagingReleaseV080(t).Rules {
		if rule.Package != "github.com/gorazana/core/contracts" || !wanted[rule.Symbol] {
			continue
		}
		if rule.Kind != "remove" || rule.Step != 5 || rule.Change != "./contracts."+rule.Symbol+": removed" ||
			rule.Guide != "docs/guide/upgrade-v0.8.0.md#setting-declarations" ||
			!strings.Contains(rule.Replacement, "docs/contracts-staging/settings/") ||
			!strings.Contains(string(changelog), "- `"+rule.Change+"`.") {
			t.Fatalf("incomplete settings migration: %+v", rule)
		}
		set.Rules = append(set.Rules, rule)
	}
	if len(set.Rules) != len(symbols) {
		t.Fatalf("settings removal rules = %d, want %d", len(set.Rules), len(symbols))
	}
	guide, err := os.ReadFile("../../docs/guide/upgrade-v0.8.0.md")
	if err != nil || !bytes.Contains(guide, []byte(`<a id="setting-declarations"></a>`)) {
		t.Fatalf("settings migration guide: %v", err)
	}

	for _, test := range []struct {
		name, importPath, alias, prefix string
		removed                         bool
	}{
		{"alias", "github.com/gorazana/core/contracts", "old", "old.", true},
		{"dot", "github.com/gorazana/core/contracts", ".", "", true},
		{"other owner", "example.org/contracts", "old", "old.", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var source strings.Builder
			fmt.Fprintf(&source, "package p\nimport %s %q\n", test.alias, test.importPath)
			for _, symbol := range symbols {
				fmt.Fprintf(&source, "var _ = %s%s\n", test.prefix, symbol)
			}
			fmt.Fprintf(&source, "var _ = %sSettingValue{}\nvar _ %sSettingsReader\nvar _ = %sSettingTenant\n", test.prefix, test.prefix, test.prefix)
			source.WriteString("const example = \"contracts.SettingDefinition\"\n// contracts.AutoAccountSettings\n")
			raw := []byte(source.String())
			before := bytes.Clone(raw)
			edits, reports, err := Plan([]Source{{File: "settings.go", Data: raw}}, set)
			count := 0
			if test.removed {
				count = len(symbols)
			}
			if err != nil || len(edits) != 0 || len(reports) != count || !bytes.Equal(raw, before) {
				t.Fatalf("settings plan: edits=%+v reports=%+v err=%v", edits, reports, err)
			}
			for i, report := range reports {
				if report.Advisory || report.File != "settings.go" || report.Line != i+3 || report.Column <= 0 ||
					report.Release != set.Release || report.RuleID != "v0.8.0-step5-api-contracts-"+strings.ToLower(symbols[i]) ||
					report.Guide != "docs/guide/upgrade-v0.8.0.md#setting-declarations" {
					t.Fatalf("settings diagnostic %d: %+v", i, report)
				}
			}
		})
	}
}

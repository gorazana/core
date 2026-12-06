package archtest

import (
	"strings"
	"testing"
)

func TestPackageFinalPointItemNames(t *testing.T) {
	for _, tt := range []struct{ path, item, field string }{
		{"contracts/security", "Permission", "Name"},
		{"contracts/settings", "Definition", "Key"},
		{"contracts/entitlement", "Feature", "Key"},
		{"contracts/audit", "Type", "Name"},
		{"contracts/notify", "Type", "Name"},
		{"contracts/search", "Provider", "Name"},
		{"events", "Definition", "Name"},
		{"events", "Listener", "Name"},
		{"jobs", "Definition", "Name"},
		{"jobs", "Task", "Name"},
		{"ui", "HelpItem", "Key"},
		{"ui", "RouteKey", "Route"},
	} {
		for _, name := range []string{"sample.record", "foreign.record", "sample."} {
			t.Run(tt.path+"/"+tt.item+"/"+name, func(t *testing.T) {
				declaration := `package providers; import item "github.com/gorazana/core/` + tt.path + `"; var Declared=item.` + tt.item + `{` + tt.field + `:"` + name + `"}`
				a := packageRulesFixture(t, map[string]string{"providers/item.go": declaration})
				a.checkPackage()
				if got := packageHasRule(a, "P-3"); got != (name != "sample.record") {
					t.Fatalf("item ownership findings=%+v", a.findings)
				}
			})
		}
	}
}

func TestPackageFinalPointTypeIdentity(t *testing.T) {
	for _, tt := range []struct{ name, declaration string }{
		{"foreign type", `package providers;import "example.org/contracts/security";var P=security.Permission{Name:"foreign.record"}`},
		{"retired permission", `package providers;import "github.com/gorazana/core/contracts";var P=contracts.PermissionDefinition{Name:"foreign.record"}`},
		{"retired job", `package providers;import "github.com/gorazana/core/contracts";var P=contracts.JobDefinition{Type:"foreign.record"}`},
		{"retired setting", `package providers;import "github.com/gorazana/core/contracts";var P=contracts.SettingDefinition{Key:"foreign.record"}`},
		{"retired task", `package providers;import "github.com/gorazana/core/contracts";var P=contracts.ScheduledTask{Key:"foreign.record"}`},
		{"retired listener", `package providers;import "github.com/gorazana/core/contracts";var P=contracts.EventSubscriber{Key:"foreign.record",Types:[]string{"foreign.unknown"}}`},
		{"retired route", `package providers;import "github.com/gorazana/core/module";var P=module.UIRoute{Name:"foreign.record"}`},
		{"shared semantic route key", `package providers;import "github.com/gorazana/core/ui";var P=ui.RouteKey{Key:"auth.login",Route:"sample.login"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			a := packageRulesFixture(t, map[string]string{"providers/item.go": tt.declaration})
			a.checkPackage()
			for _, rule := range []string{"P-3", "P-6", "P-9"} {
				if packageHasRule(a, rule) {
					t.Fatalf("unrelated or replaced type treated as final point item: %+v", a.findings)
				}
			}
		})
	}
	// Retired symbols above are scanner controls only. The real loader still
	// rejects references to APIs that no longer exist, before any rule runs.
}

func TestPackageFinalPointElidedAliasUsesDeclaredType(t *testing.T) {
	for _, alias := range []bool{false, true} {
		definition := `type HelpItem struct{Key,Title string}`
		if alias {
			definition += `;type Help=HelpItem`
		}
		name := "HelpItem"
		if alias {
			name = "Help"
		}
		a := parseFixture(t, map[string]string{
			"module.json":        packageSchema2(""),
			"ui/items.go":        "package ui;" + definition,
			"providers/items.go": `package providers;import view "github.com/gorazana/core/ui";var Help=[]view.` + name + `{{Key:"sample.help"},{Key:"foreign.help"}}`,
		}, true)
		a.core = false
		a.modulePath = "example.com/sample"
		a.checkPackage()
		var ownership []finding
		for _, f := range a.findings {
			if f.Rule == "P-3" {
				ownership = append(ownership, f)
			}
		}
		if len(ownership) != 1 || !strings.Contains(ownership[0].Detail, "foreign.help") {
			t.Fatalf("alias=%v: elided final item ownership=%+v", alias, ownership)
		}
	}
}

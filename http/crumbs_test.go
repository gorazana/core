package http

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gorazana/core/contracts"
	"github.com/gorazana/core/workspace/usecases"
)

// UX-W1-04: breadcrumbs come from the registry and never repeat a label.
func TestCrumbsFromRegistryNeverRepeatALabel(t *testing.T) {
	text := func(key string) string {
		return map[string]string{"core.home": "Home", "core.platform": "Platform"}[key]
	}
	settings := contracts.WorkspaceApp{Key: "settings", Name: "Settings", Href: "/settings"}
	shell := &WorkspaceShell{Realm: RealmTenant, CanViewHome: true, Current: &usecases.Current{App: settings, Sections: []usecases.Section{
		{WorkspaceSection: contracts.WorkspaceSection{Key: "settings", Label: "Settings", Href: "/settings"}, Current: true},
	}}}
	trail := DistinctCrumbs(shell.crumbs(text))
	if len(trail) != 1 || trail[0] != (Crumb{Label: "Settings", Href: "/settings"}) {
		t.Fatalf("trail = %#v", trail)
	}
	// A controller adding a crumb equal to the section keeps one crumb, ending
	// on the controller's own link.
	frame := &Frame{Crumbs: []Crumb{{Label: "Platform settings", Href: "/admin/settings"}}}
	frame.AddCrumb("Platform settings", "/admin/settings/integrations")
	frame.AddCrumb("Integrations", "")
	got := DistinctCrumbs(frame.Crumbs)
	if len(got) != 2 || got[0].Href != "/admin/settings/integrations" || got[1].Label != "Integrations" {
		t.Fatalf("distinct = %#v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].Label == got[i-1].Label {
			t.Fatalf("repeated crumb %q", got[i].Label)
		}
	}
	// Sections of the same app: App › Section.
	shell.Current.App = contracts.WorkspaceApp{Key: "jobs", Name: "Background jobs", Href: "/jobs"}
	shell.Current.Sections = []usecases.Section{{WorkspaceSection: contracts.WorkspaceSection{Key: "schedules", Label: "Schedules", Href: "/jobs/schedules"}, Current: true}}
	if trail := DistinctCrumbs(shell.crumbs(text)); len(trail) != 2 || trail[1].Label != "Schedules" {
		t.Fatalf("section trail = %#v", trail)
	}
}

func TestWorkspaceCrumbsStartAtAppInBothRealms(t *testing.T) {
	for _, realm := range []string{RealmTenant, RealmPlatform} {
		for _, canViewHome := range []bool{false, true} {
			for _, labels := range []struct{ locale, app, section string }{
				{"en", "Directory", "Organisation chart"},
				{"fr", "Annuaire", "Organigramme"},
			} {
				t.Run(realm+"/"+labels.locale+"/home="+strconv.FormatBool(canViewHome), func(t *testing.T) {
					shell := &WorkspaceShell{
						Realm: realm, CanViewHome: canViewHome,
						Tenant: &contracts.WorkspaceTenant{Name: strings.Repeat("Long tenant name ", 20)},
						Current: &usecases.Current{
							App: contracts.WorkspaceApp{Key: "directory", Name: labels.app},
							Sections: []usecases.Section{
								{WorkspaceSection: contracts.WorkspaceSection{Label: "People", Href: "/directory/people"}},
								{WorkspaceSection: contracts.WorkspaceSection{Label: labels.section, Href: "/directory/organisation"}, Current: true},
							},
						},
					}
					want := []Crumb{{Label: labels.app, Href: "/workspaces/directory"}, {Label: labels.section, Href: "/directory/organisation"}}
					if got := DistinctCrumbs(shell.crumbs(func(key string) string { return "translated:" + key })); !reflect.DeepEqual(got, want) {
						t.Fatalf("workspace trail = %#v, want %#v", got, want)
					}
				})
			}
		}
	}
}

func TestWorkspaceCrumbsKeepExplicitAppAndNestedLinks(t *testing.T) {
	for _, realm := range []string{RealmTenant, RealmPlatform} {
		t.Run(realm, func(t *testing.T) {
			shell := &WorkspaceShell{Realm: realm, Current: &usecases.Current{
				App:      contracts.WorkspaceApp{Key: "jobs", Name: "Background jobs", Href: "/jobs"},
				Sections: []usecases.Section{{WorkspaceSection: contracts.WorkspaceSection{Label: "Schedules", Href: "/jobs/schedules"}, Current: true}},
			}}
			frame := &Frame{Crumbs: shell.crumbs(func(key string) string { return key })}
			frame.AddCrumb("Schedule", "/jobs/schedules/synthetic")
			frame.AddCrumb("Edit schedule", "")
			want := []Crumb{
				{Label: "Background jobs", Href: "/jobs"},
				{Label: "Schedules", Href: "/jobs/schedules"},
				{Label: "Schedule", Href: "/jobs/schedules/synthetic"},
				{Label: "Edit schedule"},
			}
			if got := DistinctCrumbs(frame.Crumbs); !reflect.DeepEqual(got, want) {
				t.Fatalf("nested trail = %#v, want %#v", got, want)
			}
		})
	}
}

func TestWorkspaceCrumbsUseCorePageAsRoot(t *testing.T) {
	for _, realm := range []string{RealmTenant, RealmPlatform} {
		for active, key := range pageLabels {
			t.Run(realm+"/"+active, func(t *testing.T) {
				shell := &WorkspaceShell{Realm: realm, Active: active, Tenant: &contracts.WorkspaceTenant{Name: "Long tenant name"}}
				want := []Crumb{{Label: "translated:" + key}}
				if got := shell.crumbs(func(key string) string { return "translated:" + key }); !reflect.DeepEqual(got, want) {
					t.Fatalf("core page trail = %#v, want %#v", got, want)
				}
			})
		}
	}
}

func TestWorkspaceCrumbsKeepHomeAndAccountFallback(t *testing.T) {
	for _, realm := range []string{RealmTenant, RealmPlatform} {
		for _, canViewHome := range []bool{false, true} {
			shell := &WorkspaceShell{Realm: realm, Active: "home", CanViewHome: canViewHome, Tenant: &contracts.WorkspaceTenant{Name: "Long tenant name"}}
			href := "/account"
			if canViewHome {
				href = "/dashboard"
			}
			want := []Crumb{{Label: "Home", Href: href, Glyph: "home"}}
			if got := shell.crumbs(func(string) string { return "Home" }); !reflect.DeepEqual(got, want) {
				t.Fatalf("home trail (realm=%s, home allowed=%v) = %#v, want %#v", realm, canViewHome, got, want)
			}
		}
	}
}

func TestWorkspaceCrumbsDeduplicateMatchingAppAndSectionLabels(t *testing.T) {
	shell := &WorkspaceShell{
		Realm: RealmTenant, CanViewHome: true,
		Tenant: &contracts.WorkspaceTenant{Name: "Directory"},
		Current: &usecases.Current{
			App:      contracts.WorkspaceApp{Name: "Directory", Href: "/directory"},
			Sections: []usecases.Section{{WorkspaceSection: contracts.WorkspaceSection{Label: "Directory", Href: "/directory/people"}, Current: true}},
		},
	}
	trail := DistinctCrumbs(shell.crumbs(func(string) string { return "Home" }))
	if len(trail) != 1 || trail[0] != (Crumb{Label: "Directory", Href: "/directory/people"}) {
		t.Fatalf("duplicate app and section labels must keep the current destination: %#v", trail)
	}
}

func TestLogicalParentSurvivesDisplayDeduplication(t *testing.T) {
	trail := []Crumb{{Label: "Directory", Href: "/directory"}, {Label: "Directory", Href: "/directory/people"}}
	if got := DistinctCrumbs(trail); len(got) != 1 {
		t.Fatal(got)
	}
	if got := logicalParent(trail, "/directory/people?view=list"); got == nil || got.Href != "/directory" {
		t.Fatalf("lost logical parent: %#v", got)
	}
	for _, invalid := range []string{"https://example.test", "//example.test", "/%2fexample.test", "/%5cexample.test"} {
		if got := logicalParent([]Crumb{{Label: "Invalid", Href: invalid}}, "/account"); got != nil {
			t.Fatalf("unsafe parent: %#v", got)
		}
	}
}

func TestCoreChildPagesHaveLogicalRoot(t *testing.T) {
	text := func(key string) string { return key }
	for _, tc := range []struct{ active, current, parent string }{
		{"account", "/account/two-factor", "/account"},
		{"help", "/help/article", "/help"},
	} {
		shell := &WorkspaceShell{Active: tc.active}
		trail := shell.pageCrumbs(tc.current, "Inner page", text)
		if got := logicalParent(trail, tc.current); got == nil || got.Href != tc.parent {
			t.Fatalf("missing core parent for %s: %#v", tc.current, got)
		}
		if got := logicalParent(shell.pageCrumbs(tc.parent, "Root", text), tc.parent); got != nil {
			t.Fatalf("root has spurious parent: %#v", got)
		}
	}
}

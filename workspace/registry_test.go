package workspace_test

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts"
	. "github.com/gorazana/core/workspace"
	"github.com/gorazana/core/workspace/workspacetest"
)

func TestReservedAppsAreValidAndUnique(t *testing.T) {
	registry := NewRegistry()
	if len(registry.Apps()) != 0 {
		t.Fatal("the starter reserves no workspaces by default")
	}
	apps := workspacetest.Apps()
	for i := range apps {
		apps[i].Placeholder, apps[i].Ability = false, ""
	}
	if err := registry.Reserve(apps...); err != nil {
		t.Fatal(err)
	}
	if got, want := len(registry.Apps()), len(apps); got != want {
		t.Fatalf("registered %d apps, want %d unique keys", got, want)
	}
	for _, app := range registry.Apps() {
		if !app.Placeholder || app.Ability == "" || len(app.Highlights) == 0 || app.URL() != "/workspaces/"+app.Key {
			t.Fatalf("placeholder %q is incomplete: %#v", app.Key, app)
		}
	}
}

func TestRegistryReplacesPlaceholdersAndSorts(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Reserve(workspacetest.Apps()...); err != nil {
		t.Fatal(err)
	}
	live := contracts.WorkspaceApp{Key: "directory", Name: "Directory", Icon: "members", Ability: "directory.people.view", Href: "/directory", Order: 10}
	if err := registry.Register(live); err != nil {
		t.Fatal(err)
	}
	app, ok := registry.App("directory")
	if !ok || app.Placeholder || app.URL() != "/directory" {
		t.Fatalf("module app did not replace the placeholder: %#v", app)
	}
	apps := registry.Apps()
	for i := 1; i < len(apps); i++ {
		if apps[i-1].Order > apps[i].Order {
			t.Fatal("apps are not ordered")
		}
	}
	apps[0].Highlights = append(apps[0].Highlights, "mutated")
	if again := registry.Apps(); len(again[0].Highlights) == len(apps[0].Highlights) {
		t.Fatal("Apps exposed registry state")
	}
}

func TestRegistryRejectsUnsafeApps(t *testing.T) {
	base := contracts.WorkspaceApp{Key: "notes", Name: "Notes", Icon: "edit", Ability: "notes.items.view"}
	for name, change := range map[string]func(*contracts.WorkspaceApp){
		"bad key":        func(a *contracts.WorkspaceApp) { a.Key = "Notes!" },
		"no ability":     func(a *contracts.WorkspaceApp) { a.Ability = "" },
		"bad icon":       func(a *contracts.WorkspaceApp) { a.Icon = "../../secret" },
		"external href":  func(a *contracts.WorkspaceApp) { a.Href = "https://example.test" },
		"protocol href":  func(a *contracts.WorkspaceApp) { a.Href = "//example.test" },
		"unknown tone":   func(a *contracts.WorkspaceApp) { a.Tone = "neon" },
		"missing a name": func(a *contracts.WorkspaceApp) { a.Name = "" },
	} {
		t.Run(name, func(t *testing.T) {
			app := base
			change(&app)
			if err := NewRegistry().Register(app); err == nil {
				t.Fatal("unsafe app was accepted")
			}
		})
	}
}

func TestRegistryAcceptsEveryTileTone(t *testing.T) {
	// Each tone has tile-<tone>-bg/-ink design tokens (secondary maps to teal,
	// primary to the palette's soft and brand colours).
	for _, tone := range []string{"", "primary", "secondary", "green", "blue", "purple", "rose", "stone", "amber", "teal"} {
		app := contracts.WorkspaceApp{Key: "notes", Name: "Notes", Icon: "edit", Ability: "notes.items.view", Tone: tone}
		if err := NewRegistry().Register(app); err != nil {
			t.Errorf("tone %q rejected: %v", tone, err)
		}
	}
}

type insights struct{}

func (insights) Metrics(context.Context) ([]contracts.WorkspaceMetric, error) { return nil, nil }
func (insights) Updates(context.Context, int) ([]contracts.WorkspaceUpdate, error) {
	return nil, nil
}

func TestRegistryKeepsGatedInsights(t *testing.T) {
	registry := NewRegistry()
	registry.AddInsights("", insights{})
	registry.AddInsights("access.users.view", nil)
	registry.AddInsights("access.users.view", insights{})
	if sources := registry.Insights(); len(sources) != 1 || sources[0].Ability != "access.users.view" {
		t.Fatalf("insights = %#v", sources)
	}
}

type counter int

func (c counter) Count(context.Context, uint) (int, error) { return int(c), nil }

func TestRegistryKeepsGatedCounters(t *testing.T) {
	registry := NewRegistry()
	registry.AddCounter("", "messages.conversations.use", counter(1))
	registry.AddCounter("messages", "", counter(1))
	registry.AddCounter("messages", "messages.conversations.use", nil)
	registry.AddCounter("messages", "messages.conversations.use", counter(2))
	sources := registry.Counters()
	if len(sources) != 1 || sources[0].App != "messages" || sources[0].Ability != "messages.conversations.use" {
		t.Fatalf("counters = %#v", sources)
	}
	sources[0].App = "mutated"
	if registry.Counters()[0].App != "messages" {
		t.Fatal("Counters exposed registry state")
	}
}

func TestRegistryValidatesSections(t *testing.T) {
	base := contracts.WorkspaceApp{Key: "access", Name: "Access", Icon: "permissions"}
	section := contracts.WorkspaceSection{Key: "users", Label: "Users", Glyph: "people", Href: "/admin/users", Ability: "access.users.view"}
	cases := map[string]func(*contracts.WorkspaceApp){
		"no ability or sections":  func(app *contracts.WorkspaceApp) { app.Sections = nil },
		"section without ability": func(app *contracts.WorkspaceApp) { app.Sections[0].Ability = "" },
		"external section":        func(app *contracts.WorkspaceApp) { app.Sections[0].Href = "//evil.example/x" },
		"duplicate section":       func(app *contracts.WorkspaceApp) { app.Sections = append(app.Sections, app.Sections[0]) },
		"bad glyph":               func(app *contracts.WorkspaceApp) { app.Sections[0].Glyph = "../x" },
	}
	for name, mutate := range cases {
		app := base
		app.Sections = []contracts.WorkspaceSection{section}
		mutate(&app)
		if err := NewRegistry().Register(app); err == nil {
			t.Errorf("%s: registered %#v", name, app)
		}
	}
	app := base
	app.Sections = []contracts.WorkspaceSection{section}
	registry := NewRegistry()
	if err := registry.Register(app); err != nil {
		t.Fatal(err)
	}
	app.Sections[0].Label = "Changed"
	if stored, _ := registry.App("access"); stored.Sections[0].Label != "Users" {
		t.Fatal("registry shares section storage with callers")
	}
}

// UX-W1-04: modules choose a core-declared group; sections are pages or actions.
func TestGroupsAndSectionKinds(t *testing.T) {
	base := contracts.WorkspaceApp{Key: "sample", Name: "Sample", Icon: "dashboard", Ability: "sample.items.view"}
	for _, group := range Groups {
		app := base
		app.Group = group
		if err := NewRegistry().Register(app); err != nil {
			t.Fatalf("group %s: %v", group, err)
		}
	}
	bad := base
	bad.Group = "Administration"
	if err := NewRegistry().Register(bad); err == nil {
		t.Fatal("an undeclared group was accepted")
	}
	if GroupOf(bad) != GroupWork || GroupOf(contracts.WorkspaceApp{Group: GroupData}) != GroupData || GroupLabel(GroupData) != "core.group_data" {
		t.Fatal("group fallback or label")
	}
	within := base
	within.Within = "sample"
	if err := NewRegistry().Register(within); err == nil {
		t.Fatal("an app within itself was accepted")
	}
	kinds := base
	kinds.Sections = []contracts.WorkspaceSection{{Key: "list", Label: "List", Glyph: "people", Href: "/sample", Ability: "sample.items.view", Kind: "menu"}}
	if err := NewRegistry().Register(kinds); err == nil {
		t.Fatal("an unknown section kind was accepted")
	}
	if (contracts.WorkspaceSection{Glyph: "add"}).SectionKind() != contracts.SectionAction || (contracts.WorkspaceSection{Glyph: "people"}).SectionKind() != contracts.SectionPage {
		t.Fatal("section kind defaults")
	}
}

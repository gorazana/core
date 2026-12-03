package settings_test

import (
	"context"
	"testing"

	"github.com/gorazana/core/contracts/settings"
	"github.com/gorazana/core/kernel/extension"
)

type registrar struct {
	point extension.Descriptor
	items []any
}

func (*registrar) Owner() string { return "directory" }
func (r *registrar) Contribute(point extension.Descriptor, items []any) {
	r.point = point
	r.items = append(r.items, items...)
}

func TestLevelsSubmitSharedNamesForRegistryValidation(t *testing.T) {
	t.Parallel()
	r := new(registrar)
	settings.Levels.Add(r,
		settings.Level{Name: "organisation", Rank: 20},
		settings.Level{Name: "organisation", Rank: 25},
	)
	d := r.point
	if d.Err != nil {
		t.Fatal(d.Err)
	}
	if d.Keys != extension.SharedKeys || d.Key == nil {
		t.Fatalf("registry did not receive a shared-key definition: %#v", d)
	}
	if !d.SameDefinition(settings.Levels.Descriptor()) {
		t.Fatal("registration changed the point definition")
	}
	if len(r.items) != 2 {
		t.Fatalf("registry received %d items, want both declarations", len(r.items))
	}
	// A level name need not carry its contributor's prefix. The registry receives
	// both declarations and the same key so it can enforce shared-key uniqueness.
	for _, item := range r.items {
		if got := d.Key(item); got != "organisation" {
			t.Fatalf("shared level name reached the registry as %q", got)
		}
	}
	if d.Key(nil) != "" || d.Key("organisation") != "" || d.Key(settings.Level{}) != "" {
		t.Fatal("an invalid item produced a registration key")
	}
}

type source map[string][]extension.Contribution

func (s source) Contributions(name string) []extension.Contribution { return s[name] }

func TestLevelsPreserveTheCurrentScopeCallback(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	called := 0
	available := true
	level := settings.Level{
		Name: "organisation",
		Rank: 20,
		Current: func(got context.Context) (string, bool) {
			called++
			if got != ctx {
				t.Fatal("current scope callback received a different context")
			}
			if !available {
				return "", false
			}
			return "organisation-7", true
		},
	}
	r := new(registrar)
	settings.Levels.Add(r, level)
	if called != 0 || len(r.items) != 1 {
		t.Fatal("registration must pass the callback to the registry without executing it")
	}
	s := source{
		"settings.levels": {
			{Owner: "core", Item: settings.Level{Name: "installation", Rank: 0}},
			{Owner: "directory", Item: r.items[0]},
		},
	}
	got, found := settings.Levels.Get(s, "organisation")
	if !found || got.Name != "organisation" || got.Rank != 20 || got.Current == nil {
		t.Fatalf("level = %#v, %v", got, found)
	}
	owned := settings.Levels.ByOwner(s, "directory")
	if len(owned) != 1 || owned[0].Name != "organisation" || owned[0].Rank != 20 || owned[0].Current == nil {
		t.Fatalf("owned levels = %#v", owned)
	}
	if called != 0 {
		t.Fatal("reading a level must not invoke its current scope callback")
	}
	if id, ok := got.Current(ctx); id != "organisation-7" || !ok || called != 1 {
		t.Fatalf("current level = %q, %v (calls %d)", id, ok, called)
	}
	available = false
	if id, ok := owned[0].Current(ctx); id != "" || ok || called != 2 {
		t.Fatalf("unavailable level = %q, %v (calls %d)", id, ok, called)
	}
}

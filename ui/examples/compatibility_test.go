package examples

import (
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples/editor"
	"github.com/gorazana/core/ui/examples/phone"
)

func TestSelectedPhoneCollectionsMatchWireNullability(t *testing.T) {
	registry, err := Candidate()
	if err != nil {
		t.Fatal(err)
	}
	document, err := registry.Schema("access.members.edit", "", ui.SchemaV2)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		field  string
		value  any
		reject bool
	}{
		{"optional omission and pointer null", "", nil, false},
		{"direct null with positive minimum", "supported", nil, true},
		{"direct empty with positive minimum", "supported", []string{}, true},
		{"direct populated with positive minimum", "supported", []string{"TG"}, false},
		{"pointer null with positive minimum", "suggested", nil, false},
		{"pointer empty with positive minimum", "suggested", []string{}, true},
		{"pointer populated with positive minimum", "suggested", []string{"TG"}, false},
		{"direct null with zero minimum", "excluded", nil, false},
		{"direct empty with zero minimum", "excluded", []string{}, false},
		{"direct null without minimum", "recent", nil, false},
		{"direct empty without minimum", "recent", []string{}, false},
		{"optional null with positive minimum", "preferred", nil, true},
		{"optional empty with positive minimum", "preferred", []string{}, true},
		{"optional populated with positive minimum", "preferred", []string{"TG"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			regions := map[string]any{"supported": []string{"TG"}, "suggested": nil, "excluded": nil, "recent": nil}
			if tc.field != "" {
				regions[tc.field] = tc.value
			}
			schema := document.Schema()
			fields := schema.Page.Form.Content.Sections[0].Fields
			found := false
			for i := range fields {
				if fields[i].Type != phone.Field.Definition().Ref() {
					continue
				}
				found = true
				options, err := json.Marshal(map[string]any{"region": "TG", "international": true, "regions": regions})
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(options, &fields[i].Options); err != nil {
					t.Fatal(err)
				}
			}
			if !found {
				t.Fatal("selected phone field missing")
			}
			raw, err := json.Marshal(schema)
			if err != nil {
				t.Fatal(err)
			}
			_, err = registry.DecodeSchema(raw)
			if tc.reject && !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("invalid collection accepted: %v", err)
			}
			if !tc.reject && err != nil {
				t.Fatalf("valid collection rejected: %v", err)
			}
		})
	}
}

func TestWorkspaceActionSlotsRequireV2ForDefaultAndExplicitMinimums(t *testing.T) {
	for _, minimum := range []ui.SchemaMajor{0, ui.SchemaV1, ui.SchemaV2} {
		t.Run(fmt.Sprint(minimum), func(t *testing.T) {
			selected := Types()
			metadata := editor.Page.Definition().Metadata()
			for i := range selected {
				if selected[i].Ref() == metadata.Ref {
					selected[i] = ui.DefineType(ui.TypeSpec[editor.EditorOptions]{
						Ref: metadata.Ref, Family: ui.PageFamily, Cardinality: ui.OneObject,
						MinimumSchema: minimum, ActionSlots: metadata.ActionSlots,
					}).Definition()
				}
			}
			manifest, err := ui.BuildManifest("example.ui", "0.1.0", selected)
			if err != nil {
				t.Fatal(err)
			}
			app := Application(manifest)
			app.Types = selected
			registry, err := ui.Compile(app)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := registry.Schema("documents.editor.index", "", ui.SchemaV1); !errors.Is(err, ui.ErrUnrepresentable) {
				t.Fatalf("workspace selected schema v1: %v", err)
			}
			current, err := registry.Schema("documents.editor.index", "", ui.SchemaV2)
			if err != nil {
				t.Fatal(err)
			}
			schema := current.Schema()
			legacy, err := json.Marshal(ui.PrereleaseSchemaV1{SchemaID: schema.Ref.ID, SchemaVersion: ui.SchemaV1,
				Contract: schema.KitContract, Dependencies: schema.Dependencies, Bindings: schema.ModelSlots, Definition: schema.Page})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := registry.DecodeSchema(legacy); !errors.Is(err, ui.ErrUnrepresentable) {
				t.Fatalf("workspace decoded with schema v1: %v", err)
			}
		})
	}
}

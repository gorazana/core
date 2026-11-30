package ui_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples"
)

func exampleRegistry(t *testing.T) *ui.Registry {
	t.Helper()
	registry, err := examples.Candidate()
	if err != nil {
		t.Fatal(err)
	}
	return registry
}
func compileRegistry(t *testing.T, app ui.Application) *ui.Registry {
	t.Helper()
	registry, err := ui.Compile(app)
	if err != nil {
		t.Fatal(err)
	}
	return registry
}
func document(t *testing.T, registry *ui.Registry, page ui.PageID, version ui.SchemaMajor) ui.SchemaDocument {
	t.Helper()
	doc, err := registry.Schema(page, "", version)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}
func mutatedJSON(t *testing.T, encoded []byte, mutate func(map[string]any)) []byte {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(encoded, &value); err != nil {
		t.Fatal(err)
	}
	mutate(value)
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func newManifest(t *testing.T, app *ui.Application) {
	t.Helper()
	manifest, err := ui.BuildManifest(app.KitID, app.BuildID, app.Types)
	if err != nil {
		t.Fatal(err)
	}
	app.ClientManifest = manifest
}

func TestAllApprovedContractExamplesCompile(t *testing.T) {
	registry := exampleRegistry(t)
	if len(registry.Pages()) != 5 {
		t.Fatalf("expected five independent page contracts, got %d", len(registry.Pages()))
	}
	for _, page := range registry.Pages() {
		doc := document(t, registry, page.ID(), ui.SchemaV2)
		decoded, err := registry.DecodeSchema(doc.Bytes())
		if err != nil {
			t.Fatalf("%s: %v", page.ID(), err)
		}
		if decoded.Ref != doc.Ref() || page.ResponseContract() == "" {
			t.Fatalf("%s: incomplete compiled contract", page.ID())
		}
	}
	list, _ := registry.Page("access.members.index")
	if list.Actions()[0].Spec().Destination.Surface != ui.DrawerSurface {
		t.Fatal("list lost independent drawer destination")
	}
	if doc := document(t, registry, list.ID(), ui.SchemaV2); doc.Schema().Page.List.Accessories[0].Region != ui.SummaryRegion {
		t.Fatal("list lost the bounded summary region")
	}
	if _, err := list.Schema("", ui.SchemaV1); !errors.Is(err, ui.ErrUnrepresentable) {
		t.Fatalf("compound list was silently downgraded: %v", err)
	}
	workspace, _ := registry.Page("documents.editor.index")
	if _, err := workspace.NegotiateSchema("", []ui.SchemaMajor{ui.SchemaV1}); !errors.Is(err, ui.ErrUnrepresentable) {
		t.Fatalf("workspace was silently downgraded: %v", err)
	}
	if doc, err := workspace.NegotiateSchema("", []ui.SchemaMajor{99, ui.SchemaV1, ui.SchemaV2}); err != nil || doc.Ref().Version != ui.SchemaV2 {
		t.Fatalf("current negotiation failed: %v", err)
	}
}

func TestCompileFailsAtomicallyOnUnknownOwnershipAndDTOContracts(t *testing.T) {
	tests := map[string]func(*ui.Application){
		"unknown permission": func(app *ui.Application) { app.Permissions = nil },
		"unknown route":      func(app *ui.Application) { app.Routes = nil },
		"route not exposed":  func(app *ui.Application) { app.Routes[0].Exposed = false },
		"foreign route":      func(app *ui.Application) { app.Routes[0].Owner = "other" },
		"unknown renderer":   func(app *ui.Application) { app.Types = nil; newManifest(t, app) },
		"wrong renderer family": func(app *ui.Application) {
			wrong := ui.DefineType(ui.TypeSpec[textOptions]{Ref: ui.TypeRef{ID: "kit.column.text", Version: 1}, Family: ui.FieldFamily, Accepts: []ui.ValueKind{ui.StringValue}})
			app.Types = []ui.TypeDefinition{wrong.Definition()}
			newManifest(t, app)
		},
		"missing DTO property": func(app *ui.Application) {
			app.Modules[0].Resources[0].Models = []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue})}
		},
		"wrong JSON kind": func(app *ui.Application) {
			app.Modules[0].Resources[0].Models = []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.IntegerValue})}
		},
		"wrong nullability": func(app *ui.Application) {
			app.Modules[0].Resources[0].Models = []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue, Nullable: true})}
		},
		"wrong cardinality": func(app *ui.Application) {
			app.Modules[0].Resources[0].Models = []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue, Many: true})}
		},
		"duplicate page": func(app *ui.Application) {
			resource := &app.Modules[0].Resources[0]
			resource.Pages = append(resource.Pages, resource.Pages[0])
		},
		"client manifest drift": func(app *ui.Application) { app.ClientManifest.BuildID = "other-build" },
		"unregistered model key": func(app *ui.Application) {
			app.Modules[0].Resources[0].Key = &ui.Binding{Model: "access.members.record", Property: "id"}
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			app := basicApplication(t)
			mutate(&app)
			registry, err := ui.Compile(app)
			if registry != nil || !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("invalid app was partly accepted: registry=%v err=%v", registry, err)
			}
		})
	}
}

func TestPrereleaseVersionsHaveDifferentWireShapesAndRealAdapters(t *testing.T) {
	registry := compileRegistry(t, basicApplication(t))
	v1 := document(t, registry, "access.members.index", ui.SchemaV1)
	v2 := document(t, registry, "access.members.index", ui.SchemaV2)
	if bytes.Equal(v1.Bytes(), v2.Bytes()) || bytes.Contains(v1.Bytes(), []byte(`"ref":`)) || !bytes.Contains(v1.Bytes(), []byte(`"definition":`)) {
		t.Fatal("V1 must transform the envelope, not just relabel the major")
	}
	var old ui.PrereleaseSchemaV1
	if err := json.Unmarshal(v1.Bytes(), &old); err != nil {
		t.Fatal(err)
	}
	if old.SchemaID != v1.Ref().ID || old.SchemaVersion != ui.SchemaV1 {
		t.Fatal("V1 fixture has wrong identity")
	}
	for _, doc := range []ui.SchemaDocument{v1, v2} {
		schema, err := registry.DecodeSchema(doc.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		normalized, _ := json.Marshal(schema.Page)
		current, _ := json.Marshal(v2.Schema().Page)
		if !bytes.Equal(normalized, current) {
			t.Fatalf("adapter changed page meaning:\n%s\n%s", normalized, current)
		}
	}
	invalidVersion := mutatedJSON(t, v2.Bytes(), func(object map[string]any) { object["ref"].(map[string]any)["version"] = 3 })
	if _, err := registry.DecodeSchema(invalidVersion); !errors.Is(err, ui.ErrUnsupportedVersion) {
		t.Fatalf("unknown major accepted: %v", err)
	}
	if _, err := ui.NegotiateSchemaVersion([]ui.SchemaMajor{0, 99}); !errors.Is(err, ui.ErrUnsupportedVersion) {
		t.Fatal("unimplemented major negotiated")
	}
}

func TestSelectedPluginOptionsRejectMissingUnknownAndInvalidMembers(t *testing.T) {
	registry := exampleRegistry(t)
	doc := document(t, registry, "access.members.edit", ui.SchemaV2)
	phoneOptions := func(object map[string]any) map[string]any {
		return object["page"].(map[string]any)["form"].(map[string]any)["content"].(map[string]any)["sections"].([]any)[0].(map[string]any)["fields"].([]any)[1].(map[string]any)["options"].(map[string]any)
	}
	tests := map[string]func(map[string]any){
		"missing false-valued boolean": func(object map[string]any) { delete(phoneOptions(object), "international") },
		"unknown style":                func(object map[string]any) { phoneOptions(object)["className"] = "text-red-500" },
		"invalid enum or pattern":      func(object map[string]any) { phoneOptions(object)["region"] = "ZZZ" },
		"trailing newline":             func(object map[string]any) { phoneOptions(object)["region"] = "TG\n" },
		"wrong scalar kind":            func(object map[string]any) { phoneOptions(object)["international"] = "true" },
		"null required object":         func(object map[string]any) { object["page"] = nil },
		"case alias": func(object map[string]any) {
			options := phoneOptions(object)
			options["International"] = options["international"]
			delete(options, "international")
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := registry.DecodeSchema(mutatedJSON(t, doc.Bytes(), mutate)); !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("invalid selected option accepted: %v", err)
			}
		})
	}
	if _, err := ui.DecodeSchema(doc.Bytes(), nil); !errors.Is(err, ui.ErrInvalid) {
		t.Fatal("unselected plugin accepted")
	}
}

func TestDecoderRejectsAmbiguousAndUnboundedJSON(t *testing.T) {
	for name, data := range map[string]string{
		"duplicate member":  `{"a":1,"a":2}`,
		"escaped duplicate": `{"a":1,"\u0061":2}`,
		"trailing document": `{} {}`,
		"prototype":         `{"nested":{"__proto__":{}}}`,
		"oversized":         strings.Repeat(" ", 1<<20) + `{}`,
		"nesting":           strings.Repeat("[", 66) + strings.Repeat("]", 66),
	} {
		t.Run(name, func(t *testing.T) {
			if err := ui.CheckJSON([]byte(data)); !errors.Is(err, ui.ErrInvalid) {
				t.Fatalf("unsafe JSON accepted: %v", err)
			}
		})
	}
}

func TestRegistryOwnsItsMetadataAndStableSchemas(t *testing.T) {
	app := basicApplication(t)
	registry := compileRegistry(t, app)
	before := document(t, registry, "access.members.index", ui.SchemaV2)
	app.Modules[0].Resources[0].Key.Property = "not_the_key"
	metadata := registry.Types()[0].Metadata()
	metadata.Accepts[0] = ui.DocumentValue
	page, _ := registry.Page("access.members.index")
	models := page.Models()
	models[0].Properties[0].Kind = ui.DocumentValue
	if !bytes.Equal(before.Bytes(), document(t, registry, page.ID(), ui.SchemaV2).Bytes()) {
		t.Fatal("external mutation changed a frozen schema")
	}
	if page.Models()[0].Properties[0].Kind != ui.StringValue || registry.Types()[0].Metadata().Accepts[0] != ui.StringValue {
		t.Fatal("external mutation changed contract metadata")
	}
	second := compileRegistry(t, basicApplication(t))
	if document(t, second, page.ID(), ui.SchemaV2).Ref() != before.Ref() {
		t.Fatal("identical declarations produced unstable schema IDs")
	}
}

func TestFrozenRegistrySupportsConcurrentReadersAndDetachedCopies(t *testing.T) {
	registry := exampleRegistry(t)
	const readers = 8
	errors := make(chan error, readers)
	var workers sync.WaitGroup
	for range readers {
		workers.Go(func() {
			for range 20 {
				for _, page := range registry.Pages() {
					doc, err := page.Schema("", ui.SchemaV2)
					if err != nil {
						errors <- err
						return
					}
					copy := doc.Schema()
					copy.Page.Title.Key = "caller-mutation"
					if _, err := registry.DecodeSchema(doc.Bytes()); err != nil {
						errors <- err
						return
					}
					if doc.Schema().Page.Title.Key == "caller-mutation" {
						errors <- fmt.Errorf("stored schema changed")
						return
					}
				}
				manifest := registry.Manifest()
				manifest.Types[0].Ref.ID = "caller.mutation"
			}
		})
	}
	workers.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
}

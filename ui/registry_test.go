package ui_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/gorazana/core/ui"
)

type textOptions struct {
	Purpose string `json:"purpose"`
}
type member struct {
	Key  string `json:"member_key"`
	Name string `json:"name"`
}
type memberData struct {
	Rows []member `json:"rows"`
}

func basicApplication(t *testing.T) ui.Application {
	t.Helper()
	column := ui.DefineType(ui.TypeSpec[textOptions]{Ref: ui.TypeRef{ID: "kit.column.text", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.StringValue}})
	types := []ui.TypeDefinition{column.Definition()}
	manifest, err := ui.BuildManifest("fixture.kit", "1.0.0", types)
	if err != nil {
		t.Fatal(err)
	}
	key := ui.Binding{Model: "access.members.record", Property: "member_key"}
	page := ui.Page{ID: "access.members.index", Resource: "access.members", Kind: ui.ListKind, Title: ui.Message{Key: "access.members.title"}, Layout: ui.WorkspaceLayout, RecordKey: &key, List: &ui.ListPage{Rows: "access.members.record", Paging: ui.CursorPaging, PageSize: 50, Columns: []ui.Column{ui.NewColumn(column, ui.ColumnSpec{ID: "name", Label: ui.Message{Key: "access.members.name"}, Value: ui.Binding{Model: "access.members.record", Property: "name"}}, textOptions{Purpose: "plain"})}}}
	resource := ui.Resource{
		ID: "access.members", Owner: "access", Key: &key,
		Models: []ui.Model{ui.DefineReadModel[member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue})},
		Pages:  []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: page, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})},
	}
	return ui.Application{KitID: "fixture.kit", BuildID: "1.0.0", Types: types, ClientManifest: manifest, Permissions: []ui.PermissionID{"access.members.read"}, Routes: []ui.RouteDefinition{{Name: "access.members.index", Owner: "access", Method: "GET", Exposed: true}}, Modules: []ui.Module{{ID: "access", Version: "1.0.0", Resources: []ui.Resource{resource}}}}
}

func TestCompileProducesAnImmutableBoundSchema(t *testing.T) {
	spec := basicApplication(t)
	registry, err := ui.Compile(spec)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := registry.Schema("access.members.index", "", ui.SchemaV2)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Bytes()) == 0 || doc.Ref().ID == "" {
		t.Fatal("compiled schema has no bytes or content identity")
	}
	before := string(doc.Bytes())
	bytes := doc.Bytes()
	bytes[0] = '!'
	if string(doc.Bytes()) != before {
		t.Fatal("caller changed stored schema bytes")
	}
	schema := doc.Schema()
	schema.Page.List.Columns[0].Label.Key = "changed"
	if doc.Schema().Page.List.Columns[0].Label.Key != "access.members.name" {
		t.Fatal("caller changed stored nested schema")
	}
}

func TestCompiledPageVariantsWithoutNamedVariants(t *testing.T) {
	registry := compileRegistry(t, basicApplication(t))
	compiled, err := registry.Page("access.members.index")
	if err != nil {
		t.Fatal(err)
	}
	for name, page := range map[string]*ui.CompiledPage{
		"nil receiver": nil,
		"zero page":    {},
		"default only": compiled,
	} {
		t.Run(name, func(t *testing.T) {
			if got := page.Variants(); got != nil {
				t.Fatalf("Variants() = %v, want nil", got)
			}
		})
	}
}

func TestCompiledPageVariantsAreSortedAndCallerOwned(t *testing.T) {
	app := basicApplication(t)
	base := document(t, compileRegistry(t, app), "access.members.index", ui.SchemaV2).Schema().Page
	app.Permissions = append(app.Permissions, "access.members.variant")
	var variants []ui.VariantSpec
	for _, id := range []ui.VariantID{"zebra", "default", "alpha"} {
		page := base
		page.Title = ui.Message{Key: "access.members." + string(id)}
		variants = append(variants, ui.VariantSpec{ID: id, Page: page, Policy: ui.Policy{Permission: "access.members.variant"}})
	}
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: base, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}, Variants: variants}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	compiled, err := compileRegistry(t, app).Page(base.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []ui.VariantID{"alpha", "default", "zebra"}
	got := compiled.Variants()
	if !slices.Equal(got, want) {
		t.Fatalf("Variants() = %v, want %v", got, want)
	}
	got[0] = "changed"
	if next := compiled.Variants(); !slices.Equal(next, want) {
		t.Fatalf("caller changed named variants: %v", next)
	}
	for _, id := range want {
		if _, err := compiled.Schema(id, ui.SchemaV2); err != nil {
			t.Fatalf("listed variant %q lost its schema: %v", id, err)
		}
		policies, err := compiled.Policies(id)
		if err != nil || len(policies) != 2 || policies[1].Permission != "access.members.variant" {
			t.Fatalf("listed variant %q lost its independent policy: %v, %v", id, policies, err)
		}
	}
	unnamed, err := compiled.Schema("", ui.SchemaV2)
	if err != nil {
		t.Fatal(err)
	}
	namedDefault, err := compiled.Schema("default", ui.SchemaV2)
	if err != nil {
		t.Fatal(err)
	}
	if unnamed.Ref() == namedDefault.Ref() {
		t.Fatal("named default and unnamed default share a schema identity")
	}
}

func TestCompiledPageVariantsIncludesV2OnlyVariant(t *testing.T) {
	app := basicApplication(t)
	base := document(t, compileRegistry(t, app), "access.members.index", ui.SchemaV2).Schema().Page
	column := ui.DefineType(ui.TypeSpec[textOptions]{Ref: ui.TypeRef{ID: "kit.column.modern", Version: 1}, Family: ui.ColumnFamily, Accepts: []ui.ValueKind{ui.StringValue}, MinimumSchema: ui.SchemaV2})
	app.Types = append(app.Types, column.Definition())
	newManifest(t, &app)
	modern := base
	list := *base.List
	modern.List = &list
	modern.List.Columns = []ui.Column{ui.NewColumn(column, ui.ColumnSpec{ID: "name", Label: ui.Message{Key: "access.members.name"}, Value: ui.Binding{Model: "access.members.record", Property: "name"}}, textOptions{Purpose: "modern"})}
	app.Modules[0].Resources[0].Pages = []ui.PageDeclaration{ui.DefinePage[memberData](ui.PageSpec{Page: base, Route: "access.members.index", Policy: ui.Policy{Permission: "access.members.read"}, Variants: []ui.VariantSpec{{ID: "modern", Page: modern, Policy: ui.Policy{Permission: "access.members.read"}}}}, ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects})}
	compiled, err := compileRegistry(t, app).Page(base.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := compiled.Variants(); !slices.Equal(got, []ui.VariantID{"modern"}) {
		t.Fatalf("Variants() omitted the v2-only variant: %v", got)
	}
	if _, err := compiled.Schema("", ui.SchemaV1); err != nil {
		t.Fatalf("default schema is no longer v1 representable: %v", err)
	}
	if _, err := compiled.Schema("modern", ui.SchemaV1); !errors.Is(err, ui.ErrUnrepresentable) {
		t.Fatalf("v2-only variant unexpectedly has a v1 schema: %v", err)
	}
	if _, err := compiled.Schema("modern", ui.SchemaV2); err != nil {
		t.Fatalf("listed v2-only variant has no v2 schema: %v", err)
	}
}

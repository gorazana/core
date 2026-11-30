package ui_test

import (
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

// Package examples is the independent-consumer acceptance application for the
// neutral UI contract. It is not registered in Core's production routes.
package examples

import (
	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples/editor"
	"github.com/gorazana/core/ui/examples/kit"
	"github.com/gorazana/core/ui/examples/phone"
)

//go:generate go run ./cmd/generate -out .

func Types() []ui.TypeDefinition {
	return append(kit.Types(), phone.Field.Definition(), editor.Page.Definition())
}

func message(key string) ui.Message { return ui.Message{Key: key} }
func binding(model ui.ModelID, property ui.PropertyID) *ui.Binding {
	return &ui.Binding{Model: model, Property: property}
}
func permission(name ui.PermissionID) ui.Policy { return ui.Policy{Permission: name} }

// Application consumes a generated client manifest; startup compares it with
// the actual selected kit/plugin catalogue and refuses drift.
func Application(client ui.Manifest) ui.Application {
	key := binding("access.members.record", "member_key")
	models := []ui.Model{
		ui.DefineReadModel[Member]("access.members.record", ui.Property{ID: "member_key", Kind: ui.StringValue}, ui.Property{ID: "name", Kind: ui.StringValue}, ui.Property{ID: "phone", Kind: ui.StringValue}),
		ui.DefineInputModel[Query, Query]("access.members.query", ui.Property{ID: "search", Kind: ui.StringValue}),
		ui.DefineReadModel[Summary]("access.members.summary", ui.Property{ID: "total", Kind: ui.IntegerValue}),
		ui.DefineInputModel[MemberInput, MemberValues]("access.members.input", ui.Property{ID: "name", Kind: ui.StringValue}, ui.Property{ID: "phone", Kind: ui.StringValue}),
	}
	index := ui.Page{ID: "access.members.index", Resource: "access.members", Kind: ui.ListKind, Title: message("access.members.title"), Layout: ui.WorkspaceLayout, RecordKey: key,
		List: &ui.ListPage{Rows: "access.members.record", Query: "access.members.query", Paging: ui.CursorPaging, PageSize: 50, Search: binding("access.members.query", "search"),
			Columns: []ui.Column{
				ui.NewColumn(kit.TextColumn, ui.ColumnSpec{ID: "name", Label: message("access.members.name"), Value: *binding("access.members.record", "name"), Sortable: true}, kit.TextColumnOptions{Truncate: true}),
				ui.NewColumn(kit.TextColumn, ui.ColumnSpec{ID: "phone", Label: message("access.members.phone"), Value: *binding("access.members.record", "phone")}, kit.TextColumnOptions{}),
			},
			Filters:     []ui.Filter{ui.NewFilter(kit.Search, ui.FilterSpec{ID: "search", Label: message("core.search"), Parameter: *binding("access.members.query", "search"), Operators: []ui.Operator{ui.Contains}}, kit.SearchOptions{MinimumLength: 2})},
			DefaultSort: []ui.Sort{{Column: "name", Direction: ui.Ascending}}, ColumnPicker: true,
			Empty:       ui.EmptyState{Title: message("access.members.empty"), Description: message("access.members.empty_help")},
			Accessories: []ui.Accessory{{Region: ui.SummaryRegion, Widgets: []ui.Widget{ui.NewWidget(kit.Stat, ui.WidgetSpec{ID: "total", Label: message("access.members.total"), Data: "access.members.summary"}, kit.StatOptions{Value: *binding("access.members.summary", "total")})}}},
		},
	}
	edit := ui.Page{ID: "access.members.edit", Resource: "access.members", Kind: ui.FormKind, Title: message("access.members.edit"), Layout: ui.WorkspaceLayout, RecordKey: key,
		Form: &ui.FormPage{Mode: ui.EditForm, Input: "access.members.input", GuardUnsaved: true, Content: ui.Content{Sections: []ui.Section{{ID: "main", Title: message("access.members.details"), Fields: []ui.Field{
			ui.NewField(kit.Text, ui.FieldSpec{ID: "name", Label: message("access.members.name"), Value: binding("access.members.record", "name"), Input: binding("access.members.input", "name"), Required: true}, kit.TextOptions{Purpose: "plain", Maximum: 100}),
			ui.NewField(phone.Field, ui.FieldSpec{ID: "phone", Label: message("access.members.phone"), Value: binding("access.members.record", "phone"), Input: binding("access.members.input", "phone")}, phone.PhoneOptions{Region: "TG", International: true}),
		}}}}},
	}
	detail := ui.Page{ID: "access.members.show", Resource: "access.members", Kind: ui.DetailKind, Title: message("access.members.details"), Layout: ui.WorkspaceLayout, RecordKey: key,
		Detail: &ui.DetailPage{Record: "access.members.record", Content: ui.Content{Sections: []ui.Section{{ID: "main", Title: message("access.members.details"), Fields: []ui.Field{
			ui.NewField(kit.Text, ui.FieldSpec{ID: "name", Label: message("access.members.name"), Value: binding("access.members.record", "name")}, kit.TextOptions{Purpose: "plain", Maximum: 100}),
		}}}}},
	}
	members := ui.Resource{ID: "access.members", Owner: "access", Key: key, Models: models, Pages: []ui.PageDeclaration{
		ui.DefinePage[MemberListData](ui.PageSpec{Page: index, Route: "access.members.index", Policy: permission("access.members.read")},
			ui.ModelSlot{Model: "access.members.record", Slot: "rows", Cardinality: ui.ManyObjects}, ui.ModelSlot{Model: "access.members.query", Slot: "query", Cardinality: ui.OneObject}, ui.ModelSlot{Model: "access.members.summary", Slot: "summary", Cardinality: ui.OneObject}),
		ui.DefinePage[MemberFormData](ui.PageSpec{Page: edit, Route: "access.members.edit", Policy: permission("access.members.update")},
			ui.ModelSlot{Model: "access.members.record", Slot: "record", Cardinality: ui.OneObject}, ui.ModelSlot{Model: "access.members.input", Slot: "input", Cardinality: ui.OneObject}),
		ui.DefinePage[MemberDetailData](ui.PageSpec{Page: detail, Route: "access.members.show", Policy: permission("access.members.read")}, ui.ModelSlot{Model: "access.members.record", Slot: "record", Cardinality: ui.OneObject}),
	}, Actions: []ui.Action{
		ui.NewAction(kit.OpenPage, ui.ActionSpec{ID: "access.members.index.edit", Page: "access.members.index", Label: message("core.edit"), Scope: ui.RecordScope, Policy: permission("access.members.update"), Route: "access.members.edit", Parameters: []ui.ParameterSource{{Name: "member", Binding: *key}}, Placement: ui.RowMenu, Destination: &ui.PageTarget{Page: "access.members.edit", Surface: ui.DrawerSurface}}, kit.OpenPageOptions{PreserveParent: true}),
		ui.NewAction(kit.Command, ui.ActionSpec{ID: "access.members.edit.save", Page: "access.members.edit", Label: message("core.save"), Scope: ui.PageScope, Policy: permission("access.members.update"), Route: "access.members.update", Parameters: []ui.ParameterSource{{Name: "member", Binding: *key}}, Input: "access.members.input", Placement: ui.PagePrimary}, kit.CommandOptions{}),
	}}
	login := ui.Resource{ID: "access.authentication", Owner: "access", Models: []ui.Model{ui.DefineInputModel[LoginInput, LoginValues]("access.authentication.credentials", ui.Property{ID: "email", Kind: ui.StringValue}, ui.Property{ID: "password", Kind: ui.StringValue})},
		Pages: []ui.PageDeclaration{ui.DefinePage[LoginData](ui.PageSpec{Route: "access.login", Policy: ui.Policy{PublicPolicy: "access.authentication.view"}, Page: ui.Page{ID: "access.authentication.login", Resource: "access.authentication", Kind: ui.FormKind, Title: message("access.sign_in"), Layout: ui.PublicLayout, Form: &ui.FormPage{Mode: ui.CommandForm, Input: "access.authentication.credentials", Content: ui.Content{Sections: []ui.Section{{ID: "credentials", Title: message("access.sign_in"), Fields: []ui.Field{
			ui.NewField(kit.Text, ui.FieldSpec{ID: "email", Label: message("access.email"), Input: binding("access.authentication.credentials", "email"), Required: true}, kit.TextOptions{Purpose: "email", Maximum: 254}),
			ui.NewField(kit.Secret, ui.FieldSpec{ID: "password", Label: message("access.password"), Input: binding("access.authentication.credentials", "password"), Required: true}, kit.SecretOptions{Purpose: "current_password"}),
		}}}}}}}, ui.ModelSlot{Model: "access.authentication.credentials", Slot: "input", Cardinality: ui.OneObject})},
		Actions: []ui.Action{ui.NewAction(kit.Command, ui.ActionSpec{ID: "access.authentication.login.submit", Page: "access.authentication.login", Label: message("access.sign_in"), Scope: ui.PageScope, Policy: ui.Policy{PublicPolicy: "access.authentication.submit"}, Route: "access.login.submit", Input: "access.authentication.credentials", Placement: ui.PagePrimary}, kit.CommandOptions{})},
	}
	docKey := binding("documents.editor.record", "document_key")
	documents := ui.Resource{ID: "documents.editor", Owner: "documents", Key: docKey, Models: []ui.Model{ui.DefineReadModel[Document]("documents.editor.record", ui.Property{ID: "document_key", Kind: ui.StringValue}, ui.Property{ID: "title", Kind: ui.StringValue}, ui.Property{ID: "body", Kind: ui.StringValue})},
		Pages: []ui.PageDeclaration{ui.DefinePage[EditorData](ui.PageSpec{Route: "documents.editor", Policy: permission("documents.read"), Page: ui.Page{ID: "documents.editor.index", Resource: "documents.editor", Kind: ui.SpecialKind, Title: message("documents.editor"), Layout: ui.WorkspaceLayout, RecordKey: docKey, Special: ptr(ui.NewSpecialPage(editor.Page, ui.SpecialPageSpec{Data: "documents.editor.record"}, editor.EditorOptions{Mode: "article"}))}}, ui.ModelSlot{Model: "documents.editor.record", Slot: "document", Cardinality: ui.OneObject})},
		Actions: []ui.Action{
			ui.NewAction(kit.Command, ui.ActionSpec{ID: "documents.editor.index.save", Page: "documents.editor.index", Label: message("core.save"), Scope: ui.PageScope, Policy: permission("documents.write"), Route: "documents.save", Parameters: []ui.ParameterSource{{Name: "document", Binding: *docKey}}, Placement: ui.PagePrimary, Slot: "document.save"}, kit.CommandOptions{}),
			ui.NewAction(kit.Command, ui.ActionSpec{ID: "documents.editor.index.publish", Page: "documents.editor.index", Label: message("core.publish"), Scope: ui.PageScope, Policy: permission("documents.publish"), Route: "documents.publish", Parameters: []ui.ParameterSource{{Name: "document", Binding: *docKey}}, Placement: ui.PageMenu, Slot: "document.publish"}, kit.CommandOptions{}),
		},
	}
	return ui.Application{KitID: "example.ui", BuildID: "0.1.0", Types: Types(), ClientManifest: client,
		Modules:        []ui.Module{{ID: "access", Version: "0.1.0", Resources: []ui.Resource{members, login}}, {ID: "documents", Version: "0.1.0", Resources: []ui.Resource{documents}}},
		Permissions:    []ui.PermissionID{"access.members.read", "access.members.update", "documents.read", "documents.write", "documents.publish"},
		PublicPolicies: []ui.PublicPolicyDefinition{{ID: "access.authentication.view", Pages: []ui.PageID{"access.authentication.login"}, Routes: []ui.RouteName{"access.login"}}, {ID: "access.authentication.submit", Pages: []ui.PageID{"access.authentication.login"}, Routes: []ui.RouteName{"access.login.submit"}}},
		Routes: []ui.RouteDefinition{
			{Name: "access.members.index", Owner: "access", Method: "GET", Exposed: true},
			{Name: "access.members.edit", Owner: "access", Method: "GET", Parameters: []string{"member"}, Exposed: true},
			{Name: "access.members.show", Owner: "access", Method: "GET", Parameters: []string{"member"}, Exposed: true},
			{Name: "access.members.update", Owner: "access", Method: "PATCH", Parameters: []string{"member"}, Exposed: true},
			{Name: "access.login", Owner: "access", Method: "GET", Exposed: true},
			{Name: "access.login.submit", Owner: "access", Method: "POST", Exposed: true},
			{Name: "documents.editor", Owner: "documents", Method: "GET", Parameters: []string{"document"}, Exposed: true},
			{Name: "documents.save", Owner: "documents", Method: "PATCH", Parameters: []string{"document"}, Exposed: true},
			{Name: "documents.publish", Owner: "documents", Method: "POST", Parameters: []string{"document"}, Exposed: true},
		},
	}
}

func ptr[T any](value T) *T { return &value }

// Candidate is used by the build command. Production composition instead
// reads the emitted manifest and passes it to Application before Compile.
func Candidate() (*ui.Registry, error) {
	manifest, err := ui.BuildManifest("example.ui", "0.1.0", Types())
	if err != nil {
		return nil, err
	}
	return ui.Compile(Application(manifest))
}

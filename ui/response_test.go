package ui_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/gorazana/core/ui"
	"github.com/gorazana/core/ui/examples"
)

func emptyControls() ui.Controls {
	return ui.Controls{Context: ui.ResponseContext{Scope: "server-scope:identity-one:tenant-one", Instance: "members-1", Generation: 1, Request: 1}, Revision: "opaque-revision",
		Page: []ui.ActionControl{}, Records: []ui.RecordControls{}, Bulk: []ui.ActionControl{}, Fields: []ui.FieldAccess{}, Named: []ui.NamedActionControl{}}
}
func marshalResponse(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCompleteResponseChecksDeclaredDTOAndCannotSubstituteAnotherRecord(t *testing.T) {
	registry := exampleRegistry(t)
	page, _ := registry.Page("access.members.index")
	doc := document(t, registry, page.ID(), ui.SchemaV2)
	control := page.Actions()[0].Control(&ui.ResolvedRoute{Name: "access.members.edit", Parameters: []ui.RouteParameter{{Name: "member", Value: "opaque-one"}}}, true, nil)
	controls := emptyControls()
	controls.Records = []ui.RecordControls{{Key: "opaque-one", Actions: []ui.ActionControl{control}}}
	response := ui.Response[examples.MemberListData]{SchemaRef: doc.Ref(), Data: examples.MemberListData{Rows: []examples.Member{{MemberKey: "opaque-one", Name: "First"}, {MemberKey: "opaque-two", Name: "Second"}}, Summary: examples.Summary{Total: 2}}, Controls: controls, FieldErrors: []ui.FieldError{}}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatal(err)
	}
	encoded := marshalResponse(t, response)
	tests := map[string]func(map[string]any){
		"different record endpoint": func(object map[string]any) {
			record := object["controls"].(map[string]any)["records"].([]any)[0].(map[string]any)
			record["actions"].([]any)[0].(map[string]any)["target"].(map[string]any)["parameters"].([]any)[0].(map[string]any)["value"] = "opaque-two"
		},
		"unknown record key": func(object map[string]any) {
			object["controls"].(map[string]any)["records"].([]any)[0].(map[string]any)["key"] = "missing"
		},
		"duplicate record data": func(object map[string]any) {
			object["data"].(map[string]any)["rows"].([]any)[1].(map[string]any)["member_key"] = "opaque-one"
		},
		"unknown action": func(object map[string]any) {
			object["controls"].(map[string]any)["records"].([]any)[0].(map[string]any)["actions"].([]any)[0].(map[string]any)["id"] = "access.members.index.admin"
		},
		"missing data field": func(object map[string]any) {
			delete(object["data"].(map[string]any)["rows"].([]any)[0].(map[string]any), "phone")
		},
		"unknown data field": func(object map[string]any) {
			object["data"].(map[string]any)["rows"].([]any)[0].(map[string]any)["password"] = "must-not-leak"
		},
		"null controls":         func(object map[string]any) { object["controls"].(map[string]any)["page"] = nil },
		"missing control array": func(object map[string]any) { delete(object["controls"].(map[string]any), "bulk") },
		"null field errors":     func(object map[string]any) { object["fieldErrors"] = nil },
		"missing field errors":  func(object map[string]any) { delete(object, "fieldErrors") },
		"old schema ref":        func(object map[string]any) { object["schemaRef"].(map[string]any)["id"] = "old" },
		"disabled endpoint retained": func(object map[string]any) {
			object["controls"].(map[string]any)["records"].([]any)[0].(map[string]any)["actions"].([]any)[0].(map[string]any)["enabled"] = false
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			if err := page.ValidateResponseJSON("", mutatedJSON(t, encoded, mutate)); err == nil {
				t.Fatal("unsafe or incomplete response accepted")
			}
		})
	}
	response.Controls.Records = []ui.RecordControls{}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatalf("omitted denied actions must be valid: %v", err)
	}
	response.Data.Rows = []examples.Member{}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatalf("complete empty data must clear prior state: %v", err)
	}
	if err := ui.ValidateResponse(page, ui.Response[map[string]any]{}); !errors.Is(err, ui.ErrInvalid) {
		t.Fatal("untyped data bypassed the declared DTO")
	}
}

func TestNamedWorkspaceActionsAreBoundToRegisteredSlots(t *testing.T) {
	registry := exampleRegistry(t)
	page, _ := registry.Page("documents.editor.index")
	doc := document(t, registry, page.ID(), ui.SchemaV2)
	controls := emptyControls()
	action := page.Actions()[0]
	controls.Named = []ui.NamedActionControl{{Slot: "document.save", Action: action.Control(&ui.ResolvedRoute{Name: "documents.save", Parameters: []ui.RouteParameter{{Name: "document", Value: "doc-one"}}}, true, nil)}}
	response := ui.Response[examples.EditorData]{SchemaRef: doc.Ref(), Data: examples.EditorData{Document: examples.Document{DocumentKey: "doc-one", Title: "Draft"}}, Controls: controls, FieldErrors: []ui.FieldError{}}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatal(err)
	}
	response.Controls.Named[0].Slot = "document.unregistered"
	if err := ui.ValidateResponse(page, response); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("unknown workspace slot accepted: %v", err)
	}
	response.Controls.Named = []ui.NamedActionControl{}
	response.Controls.Page = []ui.ActionControl{action.Control(nil, false, nil)}
	if err := ui.ValidateResponse(page, response); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("named action escaped into an unregistered region: %v", err)
	}
}

func TestInputErrorsAndReadOnlyFieldControlsStayBoundToThisPage(t *testing.T) {
	registry := exampleRegistry(t)
	page, _ := registry.Page("access.authentication.login")
	doc := document(t, registry, page.ID(), ui.SchemaV2)
	controls := emptyControls()
	controls.Fields = []ui.FieldAccess{{Field: "email", Visible: true, Writable: true, Required: true}, {Field: "password", Visible: true, Writable: true, Required: true}}
	response := ui.Response[examples.LoginData]{SchemaRef: doc.Ref(), Data: examples.LoginData{Input: examples.LoginValues{Email: "member@example.test"}}, Controls: controls, FieldErrors: []ui.FieldError{{Input: ui.Binding{Model: "access.authentication.credentials", Property: "password"}, Code: "invalid_credentials", Message: "Credentials were not accepted."}}}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatal(err)
	}
	response.FieldErrors[0].Input.Property = "undeclared"
	if err := ui.ValidateResponse(page, response); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("unknown input error accepted: %v", err)
	}
	response.FieldErrors = []ui.FieldError{}
	response.Controls.Fields[0].Visible = false
	if err := ui.ValidateResponse(page, response); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("invisible writable field accepted: %v", err)
	}
	detail, _ := registry.Page("access.members.show")
	detailResponse := ui.Response[examples.MemberDetailData]{SchemaRef: document(t, registry, detail.ID(), ui.SchemaV2).Ref(), Data: examples.MemberDetailData{Record: examples.Member{MemberKey: "one"}}, Controls: emptyControls(), FieldErrors: []ui.FieldError{}}
	detailResponse.Controls.Fields = []ui.FieldAccess{{Field: "name", Visible: true, Writable: true}}
	if err := ui.ValidateResponse(detail, detailResponse); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("read-only binding made writable: %v", err)
	}
}

func TestCorrelationRejectsOldIdentityTenantInstanceGenerationAndRequest(t *testing.T) {
	expected := emptyControls().Context
	if err := ui.AcceptResponseContext(expected, expected); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*ui.ResponseContext){
		"old identity or tenant": func(context *ui.ResponseContext) { context.Scope = "server-scope:previous-identity:tenant-two" },
		"previous page instance": func(context *ui.ResponseContext) { context.Instance = "members-previous" },
		"old generation":         func(context *ui.ResponseContext) { context.Generation = 2 },
		"superseded request":     func(context *ui.ResponseContext) { context.Request = 2 },
	} {
		t.Run(name, func(t *testing.T) {
			received := expected
			mutate(&received)
			if !errors.Is(ui.AcceptResponseContext(expected, received), ui.ErrStaleResponse) {
				t.Fatal("stale response accepted")
			}
		})
	}
	for name, mutate := range map[string]func(*ui.ResponseContext){
		"no authority scope": func(context *ui.ResponseContext) { context.Scope = "" },
		"zero generation":    func(context *ui.ResponseContext) { context.Generation = 0 },
		"unsafe integer":     func(context *ui.ResponseContext) { context.Request = ui.MaxCorrelation + 1 },
		"invalid instance":   func(context *ui.ResponseContext) { context.Instance = "members/newline\n" },
	} {
		t.Run(name, func(t *testing.T) {
			received := expected
			mutate(&received)
			if !errors.Is(ui.ValidateResponseContext(received), ui.ErrInvalid) {
				t.Fatal("invalid context accepted")
			}
		})
	}
}

type commandOptions struct{}

func TestBulkActionAdvertisesAndPreservesAFiniteSelectionBound(t *testing.T) {
	app := basicApplication(t)
	command := ui.DefineType(ui.TypeSpec[commandOptions]{Ref: ui.TypeRef{ID: "kit.action.command", Version: 1}, Family: ui.ActionFamily})
	app.Types = append(app.Types, command.Definition())
	newManifest(t, &app)
	app.Permissions = append(app.Permissions, "access.members.delete")
	app.Routes = append(app.Routes, ui.RouteDefinition{Name: "access.members.delete_many", Owner: "access", Method: "POST", Exposed: true})
	spec := ui.ActionSpec{ID: "access.members.index.delete_many", Page: "access.members.index", Label: ui.Message{Key: "core.delete"}, Scope: ui.BulkScope, Policy: ui.Policy{Permission: "access.members.delete"}, Route: "access.members.delete_many", Placement: ui.BulkMenu, MaxIDs: 50}
	app.Modules[0].Resources[0].Actions = []ui.Action{ui.NewAction(command, spec, commandOptions{})}
	registry := compileRegistry(t, app)
	page, _ := registry.Page(spec.Page)
	controls := emptyControls()
	controls.Bulk = []ui.ActionControl{page.Actions()[0].Control(&ui.ResolvedRoute{Name: spec.Route}, true, nil)}
	if controls.Bulk[0].MaxIDs != 50 {
		t.Fatal("selection bound was lost in control projection")
	}
	response := ui.Response[memberData]{SchemaRef: document(t, registry, page.ID(), ui.SchemaV2).Ref(), Data: memberData{Rows: []member{}}, Controls: controls, FieldErrors: []ui.FieldError{}}
	if err := ui.ValidateResponse(page, response); err != nil {
		t.Fatal(err)
	}
	response.Controls.Bulk[0].MaxIDs = 1000
	if err := ui.ValidateResponse(page, response); !errors.Is(err, ui.ErrInvalid) {
		t.Fatalf("request control increased declared bound: %v", err)
	}
	for _, limit := range []uint32{0, 1001} {
		spec.MaxIDs = limit
		app.Modules[0].Resources[0].Actions = []ui.Action{ui.NewAction(command, spec, commandOptions{})}
		if _, err := ui.Compile(app); !errors.Is(err, ui.ErrInvalid) {
			t.Fatalf("unbounded bulk contract %d accepted: %v", limit, err)
		}
	}
}

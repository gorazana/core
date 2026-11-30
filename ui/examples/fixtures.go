package examples

import (
	"encoding/json"
	"fmt"

	"github.com/gorazana/core/ui"
)

type Fixture struct {
	Schema       json.RawMessage `json:"schema"`
	LegacySchema json.RawMessage `json:"legacySchema,omitempty"`
	Response     json.RawMessage `json:"response"`
}

// Fixtures uses the real compiler and response validator before emitting any
// bytes. Each fixture is a complete request snapshot, including empty arrays.
func Fixtures(registry *ui.Registry) (map[ui.PageID]Fixture, error) {
	result := map[ui.PageID]Fixture{}
	for _, page := range registry.Pages() {
		document, err := page.Schema("", ui.CurrentSchema)
		if err != nil {
			return nil, err
		}
		controls := ui.Controls{Context: ui.ResponseContext{Scope: "fixture-session-tenant-actor", Instance: string(page.ID()), Generation: 1, Request: 1}, Revision: "fixture-revision",
			Page: []ui.ActionControl{}, Records: []ui.RecordControls{}, Bulk: []ui.ActionControl{}, Fields: []ui.FieldAccess{}, Named: []ui.NamedActionControl{}}
		var data any
		switch page.ID() {
		case "access.members.index":
			data = MemberListData{Rows: []Member{{MemberKey: "member_01", Name: "Ada", Phone: "+22890000000"}}, Query: Query{}, Summary: Summary{Total: 1}}
		case "access.members.edit":
			data = MemberFormData{Record: Member{MemberKey: "member_01", Name: "Ada", Phone: "+22890000000"}, Input: MemberValues{Name: "Ada", Phone: "+22890000000"}}
			controls.Fields = []ui.FieldAccess{{Field: "name", Visible: true, Writable: true, Required: true}, {Field: "phone", Visible: true, Writable: true}}
		case "access.members.show":
			data = MemberDetailData{Record: Member{MemberKey: "member_01", Name: "Ada", Phone: "+22890000000"}}
			controls.Fields = []ui.FieldAccess{{Field: "name", Visible: true}}
		case "access.authentication.login":
			data = LoginData{Input: LoginValues{Email: "ada@example.test"}}
			controls.Fields = []ui.FieldAccess{{Field: "email", Visible: true, Writable: true, Required: true}, {Field: "password", Visible: true, Writable: true, Required: true}}
		case "documents.editor.index":
			data = EditorData{Document: Document{DocumentKey: "document_01", Title: "Draft", Body: "Plain draft content"}}
		default:
			return nil, fmt.Errorf("missing acceptance fixture for %s", page.ID())
		}
		for _, action := range page.Actions() {
			spec := action.Spec()
			params := []ui.RouteParameter{}
			for _, parameter := range spec.Parameters {
				value := "member_01"
				if parameter.Name == "document" {
					value = "document_01"
				}
				params = append(params, ui.RouteParameter{Name: parameter.Name, Value: value})
			}
			control := action.Control(&ui.ResolvedRoute{Name: spec.Route, Parameters: params}, true, nil)
			if spec.Slot != "" {
				controls.Named = append(controls.Named, ui.NamedActionControl{Slot: spec.Slot, Action: control})
			} else if spec.Scope == ui.RecordScope {
				controls.Records = append(controls.Records, ui.RecordControls{Key: "member_01", Actions: []ui.ActionControl{control}})
			} else {
				controls.Page = append(controls.Page, control)
			}
		}
		encoded, err := json.Marshal(ui.Response[any]{SchemaRef: document.Ref(), Data: data, Controls: controls, FieldErrors: []ui.FieldError{}})
		if err != nil {
			return nil, err
		}
		if err := page.ValidateResponseJSON("", encoded); err != nil {
			return nil, fmt.Errorf("fixture %s: %w", page.ID(), err)
		}
		fixture := Fixture{Schema: document.Bytes(), Response: encoded}
		if legacy, err := page.Schema("", ui.SchemaV1); err == nil {
			fixture.LegacySchema = legacy.Bytes()
		}
		result[page.ID()] = fixture
	}
	return result, nil
}

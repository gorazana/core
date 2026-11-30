package uidraft

import (
	"reflect"
	"sort"
)

func message(key string) Message { return Message{Key: MessageKey(key)} }
func typeRef(id string) TypeRef  { return TypeRef{ID: id, Version: 1} }
func binding(model ModelID, property PropertyID) *Binding {
	return &Binding{Model: model, Property: property}
}
func fixtureSchemaRef(page PageID) SchemaRef {
	return SchemaRef{ID: "fixture-" + string(page), Version: DraftVersion}
}

// MembersExample demonstrates one resource with list, edit form and detail.
// Labels are illustrative translation keys; rows and permission outcomes are
// intentionally absent from these startup declarations.
func MembersExample() (Resource, ValidationContext) {
	const record ModelID = "access.members.record"
	const query ModelID = "access.members.query"
	const input ModelID = "access.members.update"
	const index PageID = "access.members.index"
	const edit PageID = "access.members.edit"
	const show PageID = "access.members.show"
	choices := []Choice{{Value: "active", Label: message("access.members.active")}, {Value: "invited", Label: message("access.members.invited")}}
	text := func(id NodeID, property PropertyID, editing bool) Field {
		f := Field{ID: id, Type: typeRef("kit.field.text"), Label: message("access.members." + string(property)), Value: binding(record, property), Options: FieldOptions{Text: &TextOptions{Purpose: PlainText}}}
		if editing {
			f.Input = binding(input, property)
			f.Required = true
		}
		return f
	}
	resource := Resource{
		ID: "access.members", Owner: "access", Key: binding(record, "member_key"),
		Models: []Model{
			{ID: record, Properties: []Property{{ID: "member_key", Kind: StringValue, Readable: true}, {ID: "name", Kind: StringValue, Readable: true}, {ID: "email", Kind: StringValue, Readable: true}, {ID: "status", Kind: StringValue, Readable: true}}},
			{ID: query, Properties: []Property{{ID: "search", Kind: StringValue, Writable: true}, {ID: "status", Kind: StringValue, Writable: true}}},
			{ID: input, Properties: []Property{{ID: "name", Kind: StringValue, Writable: true}, {ID: "email", Kind: StringValue, Writable: true}}},
		},
		Pages: []Page{
			{ID: index, Resource: "access.members", Kind: ListKind, RecordKey: binding(record, "member_key"), Title: message("access.members.title"), Layout: WorkspaceLayout,
				List: &ListPage{Rows: record, Query: query, Paging: CursorPaging, PageSize: 50, Search: binding(query, "search"), ColumnPicker: true, SavedViews: true,
					Columns: []Column{
						{ID: "name", Type: typeRef("kit.column.text"), Label: message("access.members.name"), Value: *binding(record, "name"), Sortable: true, Options: ColumnOptions{Text: &ColumnTextOptions{}}},
						{ID: "email", Type: typeRef("kit.column.text"), Label: message("access.members.email"), Value: *binding(record, "email"), Sortable: true, Options: ColumnOptions{Text: &ColumnTextOptions{}}},
						{ID: "status", Type: typeRef("kit.column.status"), Label: message("access.members.status"), Value: *binding(record, "status"), Options: ColumnOptions{Status: &ColumnStatusOptions{States: []StatusMeaning{
							{Value: "active", Label: message("access.members.active"), Meaning: SuccessMeaning}, {Value: "invited", Label: message("access.members.invited"), Meaning: NeutralMeaning},
						}}}},
					},
					Filters:     []Filter{{ID: "filter_status", Type: typeRef("kit.filter.choice"), Label: message("access.members.status"), Parameter: *binding(query, "status"), Operators: []Operator{Equal}, Options: FilterOptions{Choice: &ChoiceOptions{Choices: choices}}}},
					DefaultSort: []Sort{{Column: "name", Direction: Ascending}}, Empty: EmptyState{Title: message("access.members.empty"), Description: message("access.members.empty_help")},
				}},
			{ID: edit, Resource: "access.members", Kind: FormKind, RecordKey: binding(record, "member_key"), Title: message("access.members.edit"), Layout: WorkspaceLayout,
				Form: &FormPage{Mode: EditForm, Input: input, GuardUnsaved: true, Content: Content{Sections: []Section{{ID: "identity", Title: message("access.members.identity"), Fields: []Field{text("name", "name", true), text("email", "email", true)}, Widgets: []Widget{}}}}}},
			{ID: show, Resource: "access.members", Kind: DetailKind, RecordKey: binding(record, "member_key"), Title: message("access.members.details"), Layout: WorkspaceLayout,
				Detail: &DetailPage{Record: record, Content: Content{Sections: []Section{{ID: "identity", Title: message("access.members.identity"), Fields: []Field{text("name", "name", false), text("email", "email", false)}, Widgets: []Widget{}}}}, Related: []RelatedList{}}},
		},
		Bindings: []PageModelSlots{
			{Page: index, Slots: []ModelSlot{{Model: record, Slot: "rows", Cardinality: ManyObjects}, {Model: query, Slot: "query", Cardinality: OneObject}}},
			{Page: edit, Slots: []ModelSlot{{Model: record, Slot: "record", Cardinality: OneObject}, {Model: input, Slot: "input", Cardinality: OneObject}}},
			{Page: show, Slots: []ModelSlot{{Model: record, Slot: "record", Cardinality: OneObject}}},
		},
		Policies: []PagePolicy{{Page: index, Policy: Policy{Permission: "access.members.read"}}, {Page: edit, Policy: Policy{Permission: "access.members.update"}}, {Page: show, Policy: Policy{Permission: "access.members.read"}}},
		Actions: []Action{
			{ID: "access.members.index.edit", Page: index, Type: typeRef("kit.action.navigate"), Label: message("access.members.edit"), Scope: RecordScope, Policy: Policy{Permission: "access.members.update"}, Route: "access.members.edit", Options: ActionOptions{Navigate: &NavigateOptions{Destination: edit}}},
			{ID: "access.members.index.export", Page: index, Type: typeRef("kit.action.export"), Label: message("access.members.export"), Scope: PageScope, Policy: Policy{Permission: "access.members.export"}, Route: "access.members.export", Options: ActionOptions{Export: &ExportOptions{Format: CSVExport}}},
			{ID: "access.members.edit.save", Page: edit, Type: typeRef("kit.action.submit"), Label: message("core.save"), Scope: RecordScope, Policy: Policy{Permission: "access.members.update"}, Route: "access.members.update", Options: ActionOptions{Submit: &SubmitOptions{Input: input}}},
			{ID: "access.members.show.edit", Page: show, Type: typeRef("kit.action.navigate"), Label: message("access.members.edit"), Scope: RecordScope, Policy: Policy{Permission: "access.members.update"}, Route: "access.members.edit", Options: ActionOptions{Navigate: &NavigateOptions{Destination: edit}}},
		},
		Bulk: []BulkAction{{MaxIDs: 200, Action: Action{ID: "access.members.index.delete_selected", Page: index, Type: typeRef("kit.action.command"), Label: message("access.members.delete_selected"), Scope: BulkScope, Policy: Policy{Permission: "access.members.delete"}, Route: "access.members.bulk_delete", Options: ActionOptions{Command: &CommandOptions{Confirmation: message("access.members.confirm_delete"), Destructive: true}}}}},
	}
	ctx := ValidationContext{Kit: DraftKit(), Permissions: []PermissionID{"access.members.read", "access.members.update", "access.members.export", "access.members.delete"}, Routes: []RouteDefinition{
		{Name: "access.members.edit", Owner: "access", Method: "GET", Exposed: true}, {Name: "access.members.update", Owner: "access", Method: "PATCH", Exposed: true},
		{Name: "access.members.export", Owner: "access", Method: "GET", Exposed: true}, {Name: "access.members.bulk_delete", Owner: "access", Method: "POST", Exposed: true},
	}}
	return resource, ctx
}

// LoginExample has no record identity and uses an explicit route-bound public
// policy. It demonstrates that public auth does not imply a special page.
func LoginExample() (Resource, ValidationContext) {
	const input ModelID = "access.authentication.credentials"
	const login PageID = "access.authentication.login"
	const public PublicPolicyID = "access.public.login"
	r := Resource{ID: "access.authentication", Owner: "access", Models: []Model{{ID: input, Properties: []Property{{ID: "email", Kind: StringValue, Writable: true}, {ID: "password", Kind: StringValue, Writable: true}}}},
		Pages: []Page{{ID: login, Resource: "access.authentication", Kind: FormKind, Title: message("access.login.title"), Layout: PublicLayout, Form: &FormPage{Mode: CommandForm, Input: input, Content: Content{Sections: []Section{{ID: "credentials", Title: message("access.login.credentials"), Fields: []Field{
			{ID: "email", Type: typeRef("kit.field.text"), Label: message("access.email"), Input: binding(input, "email"), Required: true, Options: FieldOptions{Text: &TextOptions{Purpose: EmailText}}},
			{ID: "password", Type: typeRef("kit.field.secret"), Label: message("access.password"), Input: binding(input, "password"), Required: true, Options: FieldOptions{Secret: &SecretOptions{Purpose: CurrentPassword}}},
		}, Widgets: []Widget{}}}}}}},
		Bindings: []PageModelSlots{{Page: login, Slots: []ModelSlot{{Model: input, Slot: "input", Cardinality: OneObject}}}},
		Policies: []PagePolicy{{Page: login, Policy: Policy{PublicPolicy: public}}},
		Actions:  []Action{{ID: "access.authentication.login.submit", Page: login, Type: typeRef("kit.action.submit"), Label: message("access.login.submit"), Scope: PageScope, Policy: Policy{PublicPolicy: public}, Route: "access.login.store", Options: ActionOptions{Submit: &SubmitOptions{Input: input}}}},
	}
	ctx := ValidationContext{Kit: DraftKit(), PublicPolicies: []PublicPolicyDefinition{{ID: public, Pages: []PageID{login}, Routes: []RouteName{"access.login.store"}}}, Routes: []RouteDefinition{{Name: "access.login.store", Owner: "access", Method: "POST", Exposed: true}}}
	return r, ctx
}

type MemberRow struct {
	Key    string `json:"member_key"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Status string `json:"status"`
}

type MemberListQuery struct {
	Search string `json:"search"`
	Status string `json:"status"`
}

type MemberListData struct {
	Rows       []MemberRow     `json:"rows"`
	Query      MemberListQuery `json:"query"`
	Pagination Pagination      `json:"pagination"`
}

type MemberInput struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type MemberFormData struct {
	Record MemberRow   `json:"record"`
	Input  MemberInput `json:"input"`
}

type MemberDetailData struct {
	Record MemberRow `json:"record"`
}
type LoginInputValues struct {
	Email string `json:"email"`
} // password is never echoed
type LoginData struct {
	Input LoginInputValues `json:"input"`
}

func memberFixture() MemberRow {
	return MemberRow{Key: "member_01", Name: "Ada Example", Email: "ada@example.invalid", Status: "active"}
}

func MemberListResponse() DataResponse[MemberListData] {
	return DataResponse[MemberListData]{
		SchemaRef: fixtureSchemaRef("access.members.index"),
		Data:      MemberListData{Rows: []MemberRow{memberFixture()}, Query: MemberListQuery{}, Pagination: Pagination{Mode: CursorPaging, Limit: 50}},
		Controls: Controls{Revision: "fixture-authz-revision", Page: []ActionControl{}, Bulk: []ActionControl{}, Fields: []FieldAccess{}, Records: []RecordControls{{Key: "member_01", Actions: []ActionControl{
			{ID: "access.members.index.edit", Type: typeRef("kit.action.navigate"), Label: message("access.members.edit"), Placement: RowMenu, Enabled: true, Target: &ResolvedRoute{Name: "access.members.edit", Parameters: []RouteParameter{{Name: "member", Value: "member_01"}}}, Options: ActionOptions{Navigate: &NavigateOptions{Destination: "access.members.edit"}}},
		}}}},
		FieldErrors: []FieldError{},
	}
}

func MemberFormResponse() DataResponse[MemberFormData] {
	row := memberFixture()
	controls := emptyFixtureControls("fixture-authz-revision")
	controls.Fields = []FieldAccess{{Field: "name", Visible: true, Writable: true, Required: true}, {Field: "email", Visible: true, Writable: true, Required: true}}
	save := ActionControl{ID: "access.members.edit.save", Type: typeRef("kit.action.submit"), Label: message("core.save"), Placement: PagePrimary, Enabled: true,
		Target:  &ResolvedRoute{Name: "access.members.update", Parameters: []RouteParameter{{Name: "member", Value: row.Key}}},
		Options: ActionOptions{Submit: &SubmitOptions{Input: "access.members.update"}},
	}
	controls.Records = []RecordControls{{Key: row.Key, Actions: []ActionControl{save}}}
	return DataResponse[MemberFormData]{SchemaRef: fixtureSchemaRef("access.members.edit"), Data: MemberFormData{Record: row, Input: MemberInput{Name: row.Name, Email: row.Email}}, Controls: controls, FieldErrors: []FieldError{}}
}

func MemberDetailResponse() DataResponse[MemberDetailData] {
	row := memberFixture()
	controls := emptyFixtureControls("fixture-authz-revision")
	controls.Fields = []FieldAccess{{Field: "name", Visible: true}, {Field: "email", Visible: true}}
	edit := ActionControl{ID: "access.members.show.edit", Type: typeRef("kit.action.navigate"), Label: message("access.members.edit"), Placement: PagePrimary, Enabled: true,
		Target:  &ResolvedRoute{Name: "access.members.edit", Parameters: []RouteParameter{{Name: "member", Value: row.Key}}},
		Options: ActionOptions{Navigate: &NavigateOptions{Destination: "access.members.edit"}},
	}
	controls.Records = []RecordControls{{Key: row.Key, Actions: []ActionControl{edit}}}
	return DataResponse[MemberDetailData]{SchemaRef: fixtureSchemaRef("access.members.show"), Data: MemberDetailData{Record: row}, Controls: controls, FieldErrors: []FieldError{}}
}

func LoginResponse() DataResponse[LoginData] {
	controls := emptyFixtureControls("fixture-public-policy-revision")
	controls.Fields = []FieldAccess{{Field: "email", Visible: true, Writable: true, Required: true}, {Field: "password", Visible: true, Writable: true, Required: true}}
	controls.Page = []ActionControl{{ID: "access.authentication.login.submit", Type: typeRef("kit.action.submit"), Label: message("access.login.submit"), Placement: PagePrimary, Enabled: true,
		Target:  &ResolvedRoute{Name: "access.login.store", Parameters: []RouteParameter{}},
		Options: ActionOptions{Submit: &SubmitOptions{Input: "access.authentication.credentials"}},
	}}
	return DataResponse[LoginData]{SchemaRef: fixtureSchemaRef("access.authentication.login"), Data: LoginData{Input: LoginInputValues{}}, Controls: controls, FieldErrors: []FieldError{}}
}

func emptyFixtureControls(revision string) Controls {
	return Controls{Revision: revision, Page: []ActionControl{}, Records: []RecordControls{}, Bulk: []ActionControl{}, Fields: []FieldAccess{}}
}

// ExampleSchemas are review fixtures only. Production selects a startup-built
// schema or finite predeclared variant after authorization. Field metadata in
// each variant must be classified non-sensitive for everyone eligible for it.
func ExampleSchemas() []PageSchema {
	r, ctx := MembersExample()
	login, _ := LoginExample()
	pages := append(append([]Page(nil), r.Pages...), login.Pages...)
	schemas := make([]PageSchema, 0, len(pages))
	for _, p := range pages {
		source := r
		if p.Resource == login.ID {
			source = login
		}
		schemas = append(schemas, PageSchema{Ref: fixtureSchemaRef(p.ID), KitContract: ctx.Kit.ContractDigest, Dependencies: requiredTypes(p), ModelSlots: modelSlots(source, p.ID), Page: p})
	}
	return schemas
}

func modelSlots(resource Resource, page PageID) []ModelSlot {
	for _, declared := range resource.Bindings {
		if declared.Page == page {
			return append([]ModelSlot(nil), declared.Slots...)
		}
	}
	return nil
}

// requiredTypes collects node dependencies for fixture output. In production,
// the build/compiler traverses the typed AST and canonicalizes the manifest.
func requiredTypes(page Page) []TypeRef {
	seen := make(map[TypeRef]bool)
	target := reflect.TypeOf(TypeRef{})
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		if value.Kind() == reflect.Pointer {
			if value.IsNil() {
				return
			}
			walk(value.Elem())
			return
		}
		if value.Type() == target {
			seen[value.Interface().(TypeRef)] = true
			return
		}
		switch value.Kind() {
		case reflect.Struct:
			for i := 0; i < value.NumField(); i++ {
				walk(value.Field(i))
			}
		case reflect.Slice:
			for i := 0; i < value.Len(); i++ {
				walk(value.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(page))
	refs := make([]TypeRef, 0, len(seen))
	for ref := range seen {
		refs = append(refs, ref)
	}
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].ID == refs[j].ID {
			return refs[i].Version < refs[j].Version
		}
		return refs[i].ID < refs[j].ID
	})
	return refs
}

// BenchmarkSchema is the actual draft contract consumed by the phase 0
// mechanism proof. IDs are synthetic safe integers from 1..1,000,000. There are
// no record actions or Resource.Key; production opaque key encoding is unchanged.
func BenchmarkSchema() (PageSchema, error) {
	const record ModelID = "bench.records.row"
	const page PageID = "bench.records.list"
	r := Resource{ID: "bench.records", Owner: "bench",
		Models: []Model{
			{ID: record, Properties: []Property{{ID: "id", Kind: IntegerValue, Readable: true}, {ID: "name", Kind: StringValue, Readable: true}, {ID: "status", Kind: StringValue, Readable: true}, {ID: "email", Kind: StringValue, Readable: true}}},
		},
		Pages: []Page{{ID: page, Resource: "bench.records", Kind: ListKind, Layout: WorkspaceLayout, Title: message("records.title"), List: &ListPage{
			Rows: record, Paging: CursorPaging, PageSize: 50, Columns: []Column{
				{ID: "name", Type: typeRef("kit.column.text"), Label: message("records.name"), Value: *binding(record, "name"), Options: ColumnOptions{Text: &ColumnTextOptions{}}},
				{ID: "status", Type: typeRef("kit.column.status"), Label: message("records.status"), Value: *binding(record, "status"), Options: ColumnOptions{Status: &ColumnStatusOptions{States: []StatusMeaning{{Value: "active", Label: message("records.active"), Meaning: SuccessMeaning}, {Value: "paused", Label: message("records.paused"), Meaning: WarningMeaning}}}}},
				{ID: "email", Type: typeRef("kit.column.text"), Label: message("records.email"), Value: *binding(record, "email"), Options: ColumnOptions{Text: &ColumnTextOptions{}}},
			}, Filters: []Filter{}, DefaultSort: []Sort{}, Empty: EmptyState{Title: message("records.empty"), Description: message("records.empty_help")},
		}}},
		Bindings: []PageModelSlots{{Page: page, Slots: []ModelSlot{{Model: record, Slot: "rows", Cardinality: ManyObjects}}}},
		Policies: []PagePolicy{{Page: page, Policy: Policy{Permission: "bench.records.read"}}},
	}
	kit := DraftKit()
	if err := ValidateDraft(r, ValidationContext{Kit: kit, Permissions: []PermissionID{"bench.records.read"}}); err != nil {
		return PageSchema{}, err
	}
	return PageSchema{Ref: SchemaRef{ID: "phase0-bench-records-v1", Version: DraftVersion}, KitContract: kit.ContractDigest, Dependencies: requiredTypes(r.Pages[0]), ModelSlots: modelSlots(r, page), Page: r.Pages[0]}, nil
}

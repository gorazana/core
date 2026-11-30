package uidraft

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestExamplesHaveResolvableContracts(t *testing.T) {
	for name, example := range map[string]func() (Resource, ValidationContext){"members": MembersExample, "login": LoginExample} {
		t.Run(name, func(t *testing.T) {
			r, ctx := example()
			if err := ValidateDraft(r, ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := BenchmarkSchema(); err != nil {
		t.Fatal(err)
	}
}

func TestUnregisteredAndMismatchedFieldTypesFailClosed(t *testing.T) {
	for _, mutate := range []func(*Field){
		func(f *Field) { f.Type = TypeRef{ID: "module.field.unreviewed", Version: 1} },
		func(f *Field) { f.Type.Version = 999 },
		func(f *Field) { f.Options = FieldOptions{Number: &NumberOptions{}} },
		func(f *Field) { f.Options.Number = &NumberOptions{} },
		func(f *Field) { f.Input.Property = "is_admin" },
		func(f *Field) { f.Input.Model = "access.members.record" },
	} {
		r, ctx := MembersExample()
		mutate(&r.Pages[1].Form.Content.Sections[0].Fields[0])
		if err := ValidateDraft(r, ctx); err == nil {
			t.Fatal("unregistered type, invalid sum or unauthorized binding was accepted")
		}
	}
}

func TestEveryActionRequiresARegisteredPolicy(t *testing.T) {
	for _, policy := range []Policy{{}, {Permission: "access.missing"}, {Permission: "access.members.update", PublicPolicy: "access.public.login"}, {PublicPolicy: "access.public.login"}} {
		r, ctx := MembersExample()
		r.Actions[0].Policy = policy
		if err := ValidateDraft(r, ctx); err == nil {
			t.Fatal("missing or inapplicable action policy accepted")
		}
	}
	r, ctx := LoginExample()
	ctx.PublicPolicies[0].Routes = []RouteName{"access.password.reset"}
	if err := ValidateDraft(r, ctx); err == nil {
		t.Fatal("public policy escaped its registered endpoint allowlist")
	}
}

func TestServerDeclarationsCannotBecomeCachedSchemas(t *testing.T) {
	r, _ := MembersExample()
	if _, err := json.Marshal(r); err == nil {
		t.Fatal("Resource unexpectedly became serializable")
	}
	if _, err := json.Marshal(r.Actions[0]); err == nil {
		t.Fatal("server Action unexpectedly became serializable")
	}
	for _, schema := range ExampleSchemas() {
		encoded, err := json.Marshal(schema)
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{`"permission"`, `"publicPolicy"`, `"controls"`, `"target"`, `"className"`, `"style"`, `"html"`} {
			if bytes.Contains(encoded, []byte(forbidden)) {
				t.Fatalf("schema contains %s", forbidden)
			}
		}
		if _, err := DecodePageSchema(bytes.NewReader(encoded)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestArbitraryStyleOptionsAreRejected(t *testing.T) {
	schema, err := BenchmarkSchema()
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, injected := range []string{`"className":"text-red-600",`, `"style":{"color":"red"},`, `"html":"<b>unsafe</b>",`} {
		payload := strings.Replace(string(encoded), `"options":{`, `"options":{`+injected, 1)
		if _, err := DecodePageSchema(strings.NewReader(payload)); err == nil {
			t.Fatal("arbitrary styling or HTML was accepted")
		}
	}
}

func TestDataResponseHasNoSchemaAndReplacesControls(t *testing.T) {
	response := MemberListResponse()
	response.Controls = Controls{Revision: "revoked", Page: []ActionControl{}, Records: []RecordControls{}, Bulk: []ActionControl{}, Fields: []FieldAccess{}}
	encoded, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &top); err != nil {
		t.Fatal(err)
	}
	if _, ok := top["schema"]; ok {
		t.Fatal("partial response retransmitted schema")
	}
	if _, ok := top["controls"]; !ok {
		t.Fatal("controls snapshot omitted on permission revocation")
	}
	if bytes.Contains(top["controls"], []byte("access.members.index.edit")) {
		t.Fatal("old action survived fresh empty control snapshot")
	}
}

func TestPluginParityAndLatestTwoVersions(t *testing.T) {
	server, client := DraftKit(), DraftKit()
	if err := CheckParity(server, client); err != nil {
		t.Fatal(err)
	}
	client.Types[0].OptionsContract += "-drift"
	if err := CheckParity(server, client); err == nil {
		t.Fatal("client/server option-contract drift accepted")
	}
	for _, c := range []struct {
		current, requested SchemaVersion
		want               bool
	}{{1, 1, true}, {1, 0, false}, {3, 3, true}, {3, 2, true}, {3, 1, false}, {3, 4, false}} {
		if got := Supports(c.current, c.requested); got != c.want {
			t.Fatalf("Supports(%d,%d) = %v", c.current, c.requested, got)
		}
	}
}

func TestFixtureSchemaReferencesSlotsAndRecordControlsResolve(t *testing.T) {
	schemas := make(map[SchemaRef]PageSchema)
	for _, schema := range ExampleSchemas() {
		if _, exists := schemas[schema.Ref]; exists {
			t.Fatalf("duplicate schema reference: %+v", schema.Ref)
		}
		schemas[schema.Ref] = schema
	}
	for name, fixture := range map[string]any{"list": MemberListResponse(), "form": MemberFormResponse(), "detail": MemberDetailResponse(), "login": LoginResponse()} {
		t.Run(name, func(t *testing.T) {
			encoded, err := json.Marshal(fixture)
			if err != nil {
				t.Fatal(err)
			}
			var response struct {
				SchemaRef SchemaRef                  `json:"schemaRef"`
				Data      map[string]json.RawMessage `json:"data"`
				Controls  Controls                   `json:"controls"`
			}
			if err := json.Unmarshal(encoded, &response); err != nil {
				t.Fatal(err)
			}
			schema, ok := schemas[response.SchemaRef]
			if !ok {
				t.Fatalf("response has no emitted schema: %+v", response.SchemaRef)
			}
			objects := make(map[ModelID][]map[string]json.RawMessage)
			for _, slot := range schema.ModelSlots {
				raw, exists := response.Data[slot.Slot]
				if !exists {
					t.Fatalf("mapped model %s has no literal data slot %s", slot.Model, slot.Slot)
				}
				switch slot.Cardinality {
				case OneObject:
					var object map[string]json.RawMessage
					if err := json.Unmarshal(raw, &object); err != nil || object == nil {
						t.Fatalf("one slot %s is not an object: %s", slot.Slot, raw)
					}
					objects[slot.Model] = []map[string]json.RawMessage{object}
				case ManyObjects:
					var rows []map[string]json.RawMessage
					if err := json.Unmarshal(raw, &rows); err != nil || rows == nil {
						t.Fatalf("many slot %s is not an array: %s", slot.Slot, raw)
					}
					objects[slot.Model] = rows
				default:
					t.Fatalf("unknown cardinality %q", slot.Cardinality)
				}
			}
			if schema.Page.List != nil {
				for _, column := range schema.Page.List.Columns {
					rows, exists := objects[column.Value.Model]
					if !exists {
						t.Fatalf("column model %s has no slot", column.Value.Model)
					}
					for _, row := range rows {
						if _, exists := row[string(column.Value.Property)]; !exists {
							t.Fatalf("column %s cannot resolve property %s", column.ID, column.Value.Property)
						}
					}
				}
			}
			keyBinding := schema.Page.RecordKey
			if keyBinding == nil {
				if len(response.Controls.Records) != 0 {
					t.Fatal("record controls have no wire record-key binding")
				}
				return
			}
			keys := make(map[string]bool)
			for _, object := range objects[keyBinding.Model] {
				var key string
				if err := json.Unmarshal(object[string(keyBinding.Property)], &key); err != nil || key == "" {
					t.Fatalf("opaque key %s does not resolve to a nonempty string", keyBinding.Property)
				}
				if keys[key] {
					t.Fatalf("duplicate wire record key %q", key)
				}
				keys[key] = true
			}
			for _, control := range response.Controls.Records {
				if !keys[control.Key] {
					t.Fatalf("record controls cannot join key %q through the declared binding", control.Key)
				}
			}
			if keyBinding.Property != "member_key" {
				t.Fatal("fixture should demonstrate a noncanonical key property")
			}
		})
	}
}

func TestMissingAmbiguousOrExecutableSlotMappingsFail(t *testing.T) {
	for _, mutate := range []func(*Resource){
		func(r *Resource) { r.Bindings = r.Bindings[1:] },
		func(r *Resource) { r.Bindings[0].Slots = r.Bindings[0].Slots[1:] },
		func(r *Resource) { r.Bindings[0].Slots[0].Slot = "nested.rows" },
		func(r *Resource) { r.Bindings[0].Slots[0].Slot = "rows[0]" },
		func(r *Resource) { r.Bindings[0].Slots[0].Slot = "constructor" },
		func(r *Resource) { r.Bindings[0].Slots[0].Cardinality = OneObject },
		func(r *Resource) { r.Bindings[0].Slots[1].Slot = "rows" },
		func(r *Resource) { r.Pages[0].RecordKey = nil },
		func(r *Resource) { r.Pages[2].RecordKey = binding("access.members.record", "name") },
		func(r *Resource) { r.Models[0].Properties[0].Kind = IntegerValue },
	} {
		r, ctx := MembersExample()
		mutate(&r)
		if err := ValidateDraft(r, ctx); err == nil {
			t.Fatal("invalid model-slot or record-key mapping accepted")
		}
	}
}

func TestBenchmarkMapsOnlyItsActualRowCollection(t *testing.T) {
	schema, err := BenchmarkSchema()
	if err != nil {
		t.Fatal(err)
	}
	if schema.Page.RecordKey != nil || schema.Page.List.Query != "" {
		t.Fatal("mechanism fixture must not imply record actions or an unused bound query model")
	}
	if len(schema.ModelSlots) != 1 || schema.ModelSlots[0] != (ModelSlot{Model: "bench.records.row", Slot: "rows", Cardinality: ManyObjects}) {
		t.Fatalf("unexpected benchmark slot mapping: %+v", schema.ModelSlots)
	}
	type benchmarkRow struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
		Email  string `json:"email"`
	}
	data := ListData[benchmarkRow]{Rows: []benchmarkRow{{ID: 1, Name: "Example", Status: "active", Email: "example@example.invalid"}}, Pagination: Pagination{Mode: CursorPaging, Limit: 50}}
	encoded, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	var slots map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &slots); err != nil {
		t.Fatal(err)
	}
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(slots[schema.ModelSlots[0].Slot], &rows); err != nil || len(rows) != 1 {
		t.Fatal("benchmark model slot does not resolve to the actual ListData row collection")
	}
	for _, column := range schema.Page.List.Columns {
		if _, exists := rows[0][string(column.Value.Property)]; !exists {
			t.Fatalf("benchmark column %q cannot resolve its row property", column.ID)
		}
	}
}

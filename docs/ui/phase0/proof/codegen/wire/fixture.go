package wire

import (
	"bytes"
	"encoding/json"
	"fmt"

	"example.invalid/gorazana/ui-phase0-codegen/plugin/phone"
	uidraft "example.invalid/gorazana/ui-phase0-contract"
)

func Fixture() (Proof, error) {
	resource, ctx := uidraft.MembersExample()
	if err := uidraft.ValidateDraft(resource, ctx); err != nil {
		return Proof{}, err
	}
	response := uidraft.MemberListResponse()
	concrete := MemberResponse{SchemaRef: response.SchemaRef, Data: response.Data, Controls: response.Controls, FieldErrors: response.FieldErrors}
	canonicalJSON, err := json.Marshal(response)
	if err != nil {
		return Proof{}, err
	}
	concreteJSON, err := json.Marshal(concrete)
	if err != nil {
		return Proof{}, err
	}
	if !bytes.Equal(canonicalJSON, concreteJSON) {
		return Proof{}, fmt.Errorf("concrete response adapter differs from the real generic response JSON")
	}
	var schema uidraft.PageSchema
	for _, candidate := range uidraft.ExampleSchemas() {
		if candidate.Ref == response.SchemaRef {
			schema = candidate
			break
		}
	}
	if schema.Ref.ID == "" {
		return Proof{}, fmt.Errorf("member response schema was not emitted")
	}
	field := PhoneField{
		ID: "phone", Type: uidraft.TypeRef{ID: phone.TypeID, Version: phone.TypeVersion},
		Label: uidraft.Message{Key: "access.members.phone"},
		Input: uidraft.Binding{Model: "access.members.update", Property: "phone"}, Required: true,
		Options: PhoneFieldOptions{Phone: phone.PhoneOptions{DefaultRegion: "CM"}},
	}
	if err := phone.Validate(field.Options.Phone); err != nil {
		return Proof{}, err
	}
	// Check compatibility against the draft's existing illustrative phone arm.
	// This does not claim that an arbitrary external plugin can extend that arm.
	encoded, err := json.Marshal(field)
	if err != nil {
		return Proof{}, err
	}
	var draftField uidraft.Field
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&draftField); err != nil {
		return Proof{}, err
	}
	resource.Models[2].Properties = append(resource.Models[2].Properties, uidraft.Property{ID: "phone", Kind: uidraft.StringValue, Writable: true})
	resource.Pages[1].Form.Content.Sections[0].Fields = append(resource.Pages[1].Form.Content.Sections[0].Fields, draftField)
	if err := uidraft.ValidateDraft(resource, ctx); err != nil {
		return Proof{}, err
	}
	return Proof{Schema: schema, Response: concrete, Phone: field, Text: TextField{
		ID: "name", Type: uidraft.TypeRef{ID: "kit.field.text", Version: 1},
		Label: uidraft.Message{Key: "access.members.name"},
		Input: uidraft.Binding{Model: "access.members.update", Property: "name"}, Required: true,
		Options: TextFieldOptions{Text: uidraft.TextOptions{Purpose: uidraft.PlainText}},
	}}, nil
}

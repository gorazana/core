// Package wire is a throwaway concrete wire adapter. It does not replace or
// modify the ready draft, expose a new Core API, or implement a generator.
package wire

import (
	"example.invalid/gorazana/ui-phase0-codegen/plugin/phone"
	uidraft "example.invalid/gorazana/ui-phase0-contract"
)

//tygo:emit
var _ = `export type PhoneTypeRef = { id: "kit.regional.phone"; version: 1 };
export type TextTypeRef = { id: "kit.field.text"; version: 1 };`

type PhoneFieldOptions struct {
	Phone phone.PhoneOptions `json:"phone"`
}

type PhoneField struct {
	ID       uidraft.NodeID    `json:"id"`
	Type     uidraft.TypeRef   `json:"type" tstype:"PhoneTypeRef"`
	Label    uidraft.Message   `json:"label"`
	Input    uidraft.Binding   `json:"input"`
	Required bool              `json:"required"`
	Options  PhoneFieldOptions `json:"options"`
}

type TextFieldOptions struct {
	Text uidraft.TextOptions `json:"text"`
}

type TextField struct {
	ID       uidraft.NodeID   `json:"id"`
	Type     uidraft.TypeRef  `json:"type" tstype:"TextTypeRef"`
	Label    uidraft.Message  `json:"label"`
	Input    uidraft.Binding  `json:"input"`
	Required bool             `json:"required"`
	Options  TextFieldOptions `json:"options"`
}

// MemberResponse is the small concrete adapter required by the observed tygo
// any-constraint/fallback interaction. Fixture checks its JSON equals the
// actual DataResponse[MemberListData]; this is not a production API proposal.
type MemberResponse struct {
	SchemaRef   uidraft.SchemaRef      `json:"schemaRef"`
	Data        uidraft.MemberListData `json:"data"`
	Controls    uidraft.Controls       `json:"controls"`
	FieldErrors []uidraft.FieldError   `json:"fieldErrors"`
}

type Proof struct {
	Schema   uidraft.PageSchema `json:"schema"`
	Response MemberResponse     `json:"response"`
	Phone    PhoneField         `json:"phone"`
	Text     TextField          `json:"text"`
}

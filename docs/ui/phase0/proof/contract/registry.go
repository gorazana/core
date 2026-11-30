package uidraft

import (
	"fmt"
	"reflect"
)

type TypeFamily string

const (
	FieldFamily  TypeFamily = "field"
	ColumnFamily TypeFamily = "column"
	FilterFamily TypeFamily = "filter"
	ActionFamily TypeFamily = "action"
	WidgetFamily TypeFamily = "widget"
	PageFamily   TypeFamily = "page"
)

// TypeDefinition belongs to the kit's trusted build catalogue. A module cannot
// grant itself a renderer by adding a manifest entry at request time.
type TypeDefinition struct {
	Ref             TypeRef     `json:"ref"`
	Family          TypeFamily  `json:"family"`
	OptionArm       string      `json:"optionArm"`
	OptionsContract string      `json:"optionsContract"`
	Accepts         []ValueKind `json:"accepts"`
}

type KitManifest struct {
	KitID          string           `json:"kitId"`
	BuildID        string           `json:"buildId"`
	ContractDigest string           `json:"contractDigest"`
	SchemaVersions []SchemaVersion  `json:"schemaVersions"`
	Types          []TypeDefinition `json:"types"`
}

// CheckParity is a small design assertion, not an installer. Real release
// generation must emit a canonical sorted manifest and a content digest from
// the same option-schema sources used for Go validators and client decoders.
func CheckParity(server, client KitManifest) error {
	if !reflect.DeepEqual(server, client) {
		return fmt.Errorf("kit server/client contracts differ; do not boot")
	}
	seen := make(map[TypeRef]bool)
	for _, d := range server.Types {
		if d.Ref.ID == "" || d.Ref.Version == 0 || d.OptionsContract == "" || seen[d.Ref] {
			return fmt.Errorf("invalid or duplicate kit type %q v%d", d.Ref.ID, d.Ref.Version)
		}
		seen[d.Ref] = true
	}
	return nil
}

// Supports implements latest-two major-version selection, including the first
// release where there is no version zero. It does not migrate a payload.
func Supports(current, requested SchemaVersion) bool {
	return current > 0 && requested > 0 && (requested == current || current > 1 && requested == current-1)
}

// DraftKit is a deliberately small review fixture, not the complete UI kit.
// Its contract identifiers are placeholders, not release hashes or CSP proof.
func DraftKit() KitManifest {
	def := func(id string, family TypeFamily, arm string, accepts ...ValueKind) TypeDefinition {
		return TypeDefinition{
			Ref: TypeRef{ID: id, Version: 1}, Family: family, OptionArm: arm,
			OptionsContract: "draft:" + string(family) + ":" + arm + ":1", Accepts: accepts,
		}
	}
	return KitManifest{
		KitID: "gorazana.ui", BuildID: "phase0.fixture", ContractDigest: "draft-only-not-a-release-digest",
		SchemaVersions: []SchemaVersion{1},
		Types: []TypeDefinition{
			def("kit.field.text", FieldFamily, "Text", StringValue),
			def("kit.field.secret", FieldFamily, "Secret", StringValue),
			def("kit.field.otp", FieldFamily, "OTP", StringValue),
			def("kit.field.number", FieldFamily, "Number", IntegerValue, DecimalValue),
			def("kit.field.money", FieldFamily, "Money", MoneyValue),
			def("kit.field.date", FieldFamily, "Date", DateValue, DateTimeValue),
			def("kit.field.choice", FieldFamily, "Choice", StringValue, ReferenceValue),
			def("kit.field.file", FieldFamily, "File", FileValue),
			def("kit.field.document", FieldFamily, "Document", DocumentValue),
			def("kit.field.boolean", FieldFamily, "Boolean", BooleanValue),
			def("kit.regional.phone", FieldFamily, "Phone", StringValue),
			def("kit.column.text", ColumnFamily, "Text", StringValue, ReferenceValue),
			def("kit.column.number", ColumnFamily, "Number", IntegerValue, DecimalValue),
			def("kit.column.money", ColumnFamily, "Money", MoneyValue),
			def("kit.column.date", ColumnFamily, "Date", DateValue, DateTimeValue),
			def("kit.column.status", ColumnFamily, "Status", StringValue),
			def("kit.filter.text", FilterFamily, "Text", StringValue),
			def("kit.filter.choice", FilterFamily, "Choice", StringValue, ReferenceValue),
			def("kit.filter.date", FilterFamily, "Date", DateValue, DateTimeValue),
			def("kit.filter.boolean", FilterFamily, "Boolean", BooleanValue),
			def("kit.action.navigate", ActionFamily, "Navigate"),
			def("kit.action.submit", ActionFamily, "Submit"),
			def("kit.action.command", ActionFamily, "Command"),
			def("kit.action.export", ActionFamily, "Export"),
			def("kit.widget.stat", WidgetFamily, "Stat"),
			def("kit.widget.chart", WidgetFamily, "Chart"),
			def("kit.widget.list", WidgetFamily, "List"),
			def("kit.widget.timeline", WidgetFamily, "Timeline"),
			def("kit.widget.comments", WidgetFamily, "Comments"),
			def("kit.page.calendar", PageFamily, "Calendar"),
			def("kit.page.designer", PageFamily, "Designer"),
		},
	}
}

package contracts

import (
	"encoding/json"
	"errors"
)

const DataProtocolVersion = 1

const (
	DataStringKind     = "string"
	DataBooleanKind    = "boolean"
	DataIntegerKind    = "integer"
	DataDecimalKind    = "decimal"
	DataDateKind       = "date"
	DataTimeKind       = "time"
	DataDateTimeKind   = "datetime"
	DataObjectKind     = "object"
	DataCollectionKind = "collection"
	DataMediaKind      = "media"
	DataReferenceKind  = "reference"
)

const (
	DataCapabilityScalar     = "data.scalar.v1"
	DataCapabilityObject     = "data.object.v1"
	DataCapabilityCollection = "data.collection.v1"
	DataCapabilityMedia      = "data.media.v1"
	DataCapabilityReference  = "data.reference.v1"
	DataCapabilityBinding    = "binding.paths.v1"
	DataCapabilityDefaults   = "data.defaults.v1"
)

// DataValue is one JSON literal. An absent record field is an omitted map key.
// A nil optional metadata literal is omitted; nil inside a record map serializes
// as JSON null, just like explicit bytes "null". The schema, not this container, determines its allowed type.
// Integers/decimals use JSON strings to preserve precision. Samples are never
// production values. Marshaling rejects malformed JSON, not schema violations.
type DataValue []byte

func (v DataValue) MarshalJSON() ([]byte, error) {
	if v == nil {
		return []byte("null"), nil
	}
	if !json.Valid(v) {
		return nil, errors.New("invalid JSON data value")
	}
	return append([]byte(nil), v...), nil
}
func (v *DataValue) UnmarshalJSON(data []byte) error {
	var raw json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*v = DataValue(raw)
	return nil
}

// DataString encodes a string-valued literal (also date/time/media wire values).
func DataString(value string) DataValue { encoded, _ := json.Marshal(value); return DataValue(encoded) }

// DataSchema is a root record definition. ID remains stable; Version
// is positive and changes whenever fields, constraints, defaults or semantics
// change. A binding pins the exact version; consumers cannot silently upgrade.
// Field IDs are unique throughout a schema; keys are unique among siblings.
type DataSchema struct {
	ID      string            `json:"id"`
	Version int               `json:"version"`
	Labels  map[string]string `json:"labels"`
	Fields  []DataField       `json:"fields"`
}

// DataField separates stable identity from a readable payload key.
// IDs survive label/key changes and must never be reused for another meaning.
// Labels require an English fallback; locale lookup is exact, then en, then key.
// Required means the provider record must contain the field. Nullable separately
// permits JSON null. Neither is an element's required-when-visible print rule.
// Default is a schema-typed literal applied only for an ABSENT optional field,
// never to null, false, zero or an empty value. A required field cannot have a
// default. Sample is synthetic design-only data, never a production fallback.
// nil DataValue means omitted; DataValue("null") means explicit JSON null.
// Consumers must validate these literals against Type before using them.
type DataField struct {
	ID       string            `json:"id"`
	Key      string            `json:"key"`
	Labels   map[string]string `json:"labels"`
	Type     DataType          `json:"type"`
	Required bool              `json:"required,omitempty"`
	Nullable bool              `json:"nullable,omitempty"`
	Default  DataValue         `json:"default,omitempty"`
	Sample   DataValue         `json:"sample,omitempty"`
}

// DataType is a finite recursive value description. Properties belongs
// only to object; Items only to collection; Reference only to reference.
// Objects contain named fields, collections contain ordered homogeneous items.
// No recursive schema references, expressions, coercions or computation are
// implied. Consumers must impose depth, field-count, item-count and byte limits.
//
// Wire values: string is a JSON string, boolean a JSON boolean. Integer and
// decimal are base-10 JSON STRINGS to preserve precision, with no exponent or
// grouping separators; integer has no fractional part. Date is YYYY-MM-DD;
// time is HH:MM:SS[.fraction] local wall-clock time, not an instant; datetime is
// RFC3339 with an explicit offset. No timezone, rounding or currency is inferred.
// Media is an opaque provider-owned reference string, never a fetchable URL;
// access requires a separately authorized provider operation. Reference is an
// opaque record identifier scoped by Reference, never automatic dereferencing.
//
// Semantic is an optional namespaced annotation, e.g. common.email.v1 on string
// or common.money.v1 on an object with required decimal amount and required
// string currency fields (three-letter uppercase ISO 4217 code). No exchange
// rates, rounding, minor-unit conversion or arithmetic are implied.
// It cannot change the underlying encoding or introduce executable validation.
// A profile that relies on a semantic must require its documented capability;
// otherwise consumers may display the underlying kind without that annotation.
// DataOption describes a closed scalar allowed value with optional localized labels.
// Options are static; tenant-specific options require authorized provider calls.
type DataOption struct {
	Value  DataValue         `json:"value"`
	Labels map[string]string `json:"labels,omitempty"`
}

type DataType struct {
	Options    []DataOption   `json:"options,omitempty"`
	Kind       string         `json:"kind"`
	Semantic   string         `json:"semantic,omitempty"`
	Properties []DataField    `json:"properties,omitempty"`
	Items      *DataType      `json:"items,omitempty"`
	Reference  *DataReference `json:"reference,omitempty"`
}

// DataReference identifies the schema of an opaque referenced record.
// It is metadata, not an authorization grant, join, query or foreign-key lookup.
type DataReference struct {
	SourceID      string `json:"source_id"`
	SchemaID      string `json:"schema_id"`
	SchemaVersion int    `json:"schema_version"`
}

// DataBinding explicitly connects an independently defined target
// schema to one provider schema. Version is the binding protocol version (1).
// Both schema versions are pinned; no same-name fallback or automatic remapping
// is allowed. Consumers may persist this alongside an immutable target schema.
// SourceID never bypasses provider permission or tenant checks.
type DataBinding struct {
	Version             int            `json:"version"`
	TargetSchemaID      string         `json:"target_schema_id"`
	TargetSchemaVersion int            `json:"target_schema_version"`
	SourceID            string         `json:"source_id"`
	SourceSchemaID      string         `json:"source_schema_id"`
	SourceSchemaVersion int            `json:"source_schema_version"`
	Fields              []FieldBinding `json:"fields"`
}

// FieldBinding maps the target field's stable ID to an explicit path
// of SOURCE field IDs (not labels, indexes, dotted strings or expressions).
// At the root the path starts at the provider record. For object/collection
// bindings, Fields maps children relative to that selected object/item; nested
// collection boundaries require explicit child bindings, never implicit joins,
// flattening, aggregation or Cartesian products. Collection order is preserved.
// The target field belongs to the current target schema/object/item scope.
// Paths must be nonempty, resolve within the declared source schema and match
// the target shape/kind. Every target is bound at most once in its scope.
// Literals live in target field defaults, not in paths. Version 1 specifies no
// conversion language; consumers must reject unsupported
// shapes, nullable-to-nonnullable mappings and incomplete required mappings.
type FieldBinding struct {
	FieldID    string         `json:"field_id"`
	SourcePath []string       `json:"source_path"`
	Fields     []FieldBinding `json:"fields,omitempty"`
}

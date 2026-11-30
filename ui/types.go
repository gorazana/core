package ui

import (
	"encoding/json"
	"reflect"
)

type TypeFamily string

const (
	FieldFamily  TypeFamily = "field"
	ColumnFamily TypeFamily = "column"
	FilterFamily TypeFamily = "filter"
	WidgetFamily TypeFamily = "widget"
	ActionFamily TypeFamily = "action"
	PageFamily   TypeFamily = "page"
)

type ActionSlot struct {
	Name    string      `json:"name"`
	Scope   ActionScope `json:"scope"`
	Accepts []TypeRef   `json:"accepts"`
}
type BindingUse struct {
	Binding Binding
	Write   bool
	Accepts []ValueKind
}
type TypeMetadata struct {
	Ref             TypeRef      `json:"ref"`
	Family          TypeFamily   `json:"family"`
	Accepts         []ValueKind  `json:"accepts"`
	Cardinality     Cardinality  `json:"cardinality,omitempty"`
	MinimumSchema   SchemaMajor  `json:"minimumSchema"`
	Secret          bool         `json:"secret"`
	ActionSlots     []ActionSlot `json:"actionSlots"`
	OptionsContract string       `json:"optionsContract"`
}
type TypeSpec[O any] struct {
	Ref           TypeRef
	Family        TypeFamily
	Accepts       []ValueKind
	Cardinality   Cardinality
	MinimumSchema SchemaMajor
	Secret        bool
	ActionSlots   []ActionSlot
	Validate      func(O) error
	Bindings      func(O) []BindingUse
}
type typeDefinition struct {
	metadata    TypeMetadata
	optionsType reflect.Type
	validate    func(any) error
	bindings    func(any) []BindingUse
}
type TypeDefinition struct{ definition *typeDefinition }
type Type[O any] struct{ definition *typeDefinition }

// DefineType declares a trusted kit contract. Compile admits it only if the
// application selected it and its generated client manifest matches.
func DefineType[O any](spec TypeSpec[O]) Type[O] {
	metadata := TypeMetadata{Ref: spec.Ref, Family: spec.Family, Accepts: spec.Accepts, Cardinality: spec.Cardinality, MinimumSchema: spec.MinimumSchema, Secret: spec.Secret, ActionSlots: spec.ActionSlots}
	if metadata.MinimumSchema == 0 {
		metadata.MinimumSchema = SchemaV1
	}
	if metadata.Cardinality == "" && (metadata.Family == FieldFamily || metadata.Family == ColumnFamily || metadata.Family == FilterFamily) {
		metadata.Cardinality = OneObject
	}
	if shape, err := describeShape(reflect.TypeFor[O](), true, map[reflect.Type]bool{}); err == nil {
		metadata.OptionsContract = hashJSON(shape)
	}
	definition := &typeDefinition{metadata: cloneTypeMetadata(metadata), optionsType: reflect.TypeFor[O]()}
	if spec.Validate != nil {
		definition.validate = func(value any) error { return spec.Validate(value.(O)) }
	}
	if spec.Bindings != nil {
		definition.bindings = func(value any) []BindingUse { return spec.Bindings(value.(O)) }
	}
	return Type[O]{definition: definition}
}
func (t Type[O]) Definition() TypeDefinition { return TypeDefinition{t.definition} }
func (d TypeDefinition) Ref() TypeRef {
	if d.definition == nil {
		return TypeRef{}
	}
	return d.definition.metadata.Ref
}
func (d TypeDefinition) Family() TypeFamily {
	if d.definition == nil {
		return ""
	}
	return d.definition.metadata.Family
}
func (d TypeDefinition) OptionsType() reflect.Type {
	if d.definition == nil {
		return nil
	}
	return d.definition.optionsType
}
func (d TypeDefinition) Metadata() TypeMetadata {
	if d.definition == nil {
		return TypeMetadata{}
	}
	return cloneTypeMetadata(d.definition.metadata)
}

type Manifest struct {
	KitID          string         `json:"kitId"`
	BuildID        string         `json:"buildId"`
	ContractDigest string         `json:"contractDigest"`
	SchemaVersions []SchemaMajor  `json:"schemaVersions"`
	Types          []TypeMetadata `json:"types"`
}

// Options has no arbitrary-value constructor. Typed kit constructors create
// it. Decoded bytes remain untrusted until the selected contract validates them.
type Options struct {
	definition *typeDefinition
	value      any
	raw        []byte
}

func (o Options) MarshalJSON() ([]byte, error) {
	if len(o.raw) > 0 {
		return append([]byte(nil), o.raw...), nil
	}
	return json.Marshal(o.value)
}
func (o *Options) UnmarshalJSON(data []byte) error {
	o.definition = nil
	o.value = nil
	o.raw = append([]byte(nil), data...)
	return nil
}
func (o Options) Bytes() []byte { data, _ := o.MarshalJSON(); return data }
func optionsFor[O any](t Type[O], value O) Options {
	return Options{definition: t.definition, value: value}
}
func refFor[O any](t Type[O]) TypeRef { return t.Definition().Ref() }
func NewField[O any](t Type[O], s FieldSpec, o O) Field {
	return Field{ID: s.ID, Type: refFor(t), Label: s.Label, Value: s.Value, Input: s.Input, Required: s.Required, Options: optionsFor(t, o)}
}
func NewColumn[O any](t Type[O], s ColumnSpec, o O) Column {
	return Column{ID: s.ID, Type: refFor(t), Label: s.Label, Value: s.Value, Sortable: s.Sortable, Options: optionsFor(t, o)}
}
func NewFilter[O any](t Type[O], s FilterSpec, o O) Filter {
	return Filter{ID: s.ID, Type: refFor(t), Label: s.Label, Parameter: s.Parameter, Operators: s.Operators, Options: optionsFor(t, o)}
}
func NewWidget[O any](t Type[O], s WidgetSpec, o O) Widget {
	return Widget{ID: s.ID, Type: refFor(t), Label: s.Label, Data: s.Data, Options: optionsFor(t, o)}
}
func NewAction[O any](t Type[O], s ActionSpec, o O) Action {
	return Action{spec: s, ref: refFor(t), options: optionsFor(t, o)}
}
func NewSpecialPage[O any](t Type[O], s SpecialPageSpec, o O) SpecialPage {
	return SpecialPage{Type: refFor(t), Data: s.Data, Options: optionsFor(t, o)}
}

func cloneTypeMetadata(m TypeMetadata) TypeMetadata {
	m.Accepts = append([]ValueKind(nil), m.Accepts...)
	m.ActionSlots = append([]ActionSlot(nil), m.ActionSlots...)
	for i := range m.ActionSlots {
		m.ActionSlots[i].Accepts = append([]TypeRef(nil), m.ActionSlots[i].Accepts...)
	}
	return m
}
func cloneActionSpec(s ActionSpec) ActionSpec {
	s.Parameters = append([]ParameterSource(nil), s.Parameters...)
	if s.Destination != nil {
		d := *s.Destination
		s.Destination = &d
	}
	return s
}

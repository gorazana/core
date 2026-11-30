package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Control projects immutable action metadata into request-local controls. It
// makes no authorization decision; an omitted action grants no capability.
// Disabled controls intentionally carry no endpoint target.
func (a Action) Control(target *ResolvedRoute, enabled bool, reason *Message) ActionControl {
	control := ActionControl{ID: a.spec.ID, Type: a.ref, Label: a.spec.Label,
		Placement: a.spec.Placement, Enabled: enabled, MaxIDs: a.spec.MaxIDs, Options: a.options}
	control.Options.raw = append([]byte(nil), a.options.raw...)
	if a.spec.Destination != nil {
		copy := *a.spec.Destination
		control.Destination = &copy
	}
	if reason != nil {
		copy := *reason
		control.Reason = &copy
	}
	if enabled && target != nil {
		copy := *target
		copy.Parameters = append([]RouteParameter{}, target.Parameters...)
		control.Target = &copy
	}
	return control
}

// ValidateResponseContext checks only the shape of a server-issued context.
// Authority must come from the HTTP adapter's trusted identity/session scope.
func ValidateResponseContext(context ResponseContext) error {
	if err := validateValue(reflect.ValueOf(context)); err != nil {
		return err
	}
	if strings.IndexFunc(context.Scope, unicode.IsControl) >= 0 {
		return invalid("controls.context.scope", "control characters are forbidden")
	}
	return nil
}

// AcceptResponseContext rejects responses from an old identity/tenant, page
// instance, generation, or superseded request. Revisions are opaque and never
// used as an ordering relation. The client must replace a complete snapshot.
func AcceptResponseContext(expected, received ResponseContext) error {
	if err := ValidateResponseContext(expected); err != nil {
		return err
	}
	if err := ValidateResponseContext(received); err != nil {
		return err
	}
	if expected != received {
		return ErrStaleResponse
	}
	return nil
}

// ValidateResponse checks the concrete DTO as well as the complete default
// variant response. It does not authorize data or replace endpoint policies.
func ValidateResponse[D any](page *CompiledPage, response Response[D]) error {
	if page == nil || reflect.TypeFor[D]() != page.dataType {
		return invalid("response.data", "concrete DTO differs from the declared page")
	}
	encoded, err := json.Marshal(response)
	if err != nil {
		return err
	}
	return page.ValidateResponseJSON("", encoded)
}

type responseWire struct {
	SchemaRef   SchemaRef       `json:"schemaRef"`
	Data        json.RawMessage `json:"data"`
	Controls    Controls        `json:"controls"`
	FieldErrors []FieldError    `json:"fieldErrors"`
}

// ValidateResponseJSON validates a complete wire snapshot against a compiled
// variant, including current schema identity, DTO members, declared fields,
// action scopes and each resolved record target. Missing actions are allowed;
// missing envelope/control arrays are rejected rather than merged with stale
// state. This is validation, not authorization of the projected values.
func (p *CompiledPage) ValidateResponseJSON(variant VariantID, encoded []byte) error {
	if p == nil {
		return invalid("response", "nil compiled page")
	}
	var response responseWire
	if err := strictDecode(encoded, &response); err != nil {
		return err
	}
	document, err := p.Schema(variant, response.SchemaRef.Version)
	if err != nil {
		return err
	}
	if response.SchemaRef != document.Ref() {
		return invalid("schemaRef", "does not identify this compiled page variant")
	}
	if err := ValidateResponseContext(response.Controls.Context); err != nil {
		return err
	}
	if !boundedText(response.Controls.Revision, 256) {
		return invalid("controls.revision", "nonempty bounded revision is required")
	}
	controls := response.Controls
	if controls.Page == nil || controls.Records == nil || controls.Bulk == nil || controls.Fields == nil || controls.Named == nil || response.FieldErrors == nil {
		return invalid("response", "complete control and field-error arrays are required")
	}
	data := reflect.New(p.dataType)
	if err := strictDecode(response.Data, data.Interface()); err != nil {
		return fmt.Errorf("response data: %w", err)
	}
	if err := validateValue(data.Elem()); err != nil {
		return err
	}
	v := responseValidator{page: p, presentation: p.pages[variant], data: data.Elem(), fields: p.fields[variant], actions: map[ActionID]Action{}, records: map[string]reflect.Value{}}
	for _, action := range p.actions {
		v.actions[action.spec.ID] = action
	}
	if err := v.indexRecords(); err != nil {
		return err
	}
	if err := v.actionsIn(controls.Page, PageScope, "", ""); err != nil {
		return err
	}
	if err := v.actionsIn(controls.Bulk, BulkScope, "", ""); err != nil {
		return err
	}
	seenRecords := map[string]bool{}
	for _, record := range controls.Records {
		if _, exists := v.records[record.Key]; !exists || seenRecords[record.Key] {
			return invalid("controls.records", "unknown or duplicate opaque record key")
		}
		seenRecords[record.Key] = true
		if record.Actions == nil {
			return invalid("controls.records", "complete action array is required")
		}
		if err := v.actionsIn(record.Actions, RecordScope, record.Key, ""); err != nil {
			return err
		}
	}
	seenNamed := map[string]bool{}
	for _, named := range controls.Named {
		action, exists := v.actions[named.Action.ID]
		if !exists || named.Slot == "" || action.spec.Slot != named.Slot {
			return invalid("controls.named", "unregistered named action slot")
		}
		identity := named.Slot + "\x00" + named.Key
		if seenNamed[identity] {
			return invalid("controls.named", "duplicate named action slot")
		}
		seenNamed[identity] = true
		if action.spec.Scope == PageScope && named.Key != "" {
			return invalid("controls.named", "page slot cannot carry a record key")
		}
		if action.spec.Scope == RecordScope {
			if _, exists := v.records[named.Key]; !exists {
				return invalid("controls.named", "record slot requires a current opaque record key")
			}
		}
		if err := v.actionsIn([]ActionControl{named.Action}, action.spec.Scope, named.Key, named.Slot); err != nil {
			return err
		}
	}
	seenFields := map[NodeID]bool{}
	for _, access := range controls.Fields {
		field, exists := v.fields[access.Field]
		if !exists || seenFields[access.Field] {
			return invalid("controls.fields", "unknown or duplicate field")
		}
		seenFields[access.Field] = true
		if access.Writable && (!access.Visible || field.Input == nil) || access.Required && !access.Writable {
			return invalid("controls.fields", "field access exceeds the declared writable binding")
		}
	}
	seenErrors := map[string]bool{}
	for _, fieldError := range response.FieldErrors {
		model, exists := p.modelIndex[fieldError.Input.Model]
		_, propertyExists := findProperty(model, fieldError.Input.Property)
		input := pageInput(v.presentation)
		if v.presentation.List != nil {
			input = v.presentation.List.Query
		}
		if !exists || model.InputType == nil || !propertyExists || input != fieldError.Input.Model {
			return invalid("fieldErrors", "error does not reference this page's declared input")
		}
		if !boundedText(fieldError.Code, 80) || !boundedText(fieldError.Message, 2048) {
			return invalid("fieldErrors", "bounded code and plain-text message are required")
		}
		identity := string(fieldError.Input.Model) + "." + string(fieldError.Input.Property) + "\x00" + fieldError.Code
		if seenErrors[identity] {
			return invalid("fieldErrors", "duplicate field error")
		}
		seenErrors[identity] = true
	}
	return nil
}

type responseValidator struct {
	page         *CompiledPage
	presentation Page
	data         reflect.Value
	fields       map[NodeID]Field
	actions      map[ActionID]Action
	records      map[string]reflect.Value
}

func boundedText(value string, max int) bool {
	return value != "" && utf8.RuneCountInString(value) <= max && strings.IndexFunc(value, unicode.IsControl) < 0
}
func dereferenceValue(value reflect.Value) reflect.Value {
	for value.IsValid() && value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return reflect.Value{}
		}
		value = value.Elem()
	}
	return value
}
func propertyValue(value reflect.Value, name string) reflect.Value {
	value = dereferenceValue(value)
	if !value.IsValid() || value.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	fields, _ := fieldsOf(value.Type())
	for _, field := range fields {
		if field.Name == name {
			return value.Field(field.Index)
		}
	}
	return reflect.Value{}
}
func (v *responseValidator) modelValue(id ModelID) (reflect.Value, Cardinality) {
	for _, slot := range v.page.slots {
		if slot.Model == id {
			return dereferenceValue(propertyValue(v.data, slot.Slot)), slot.Cardinality
		}
	}
	return reflect.Value{}, ""
}
func (v *responseValidator) indexRecords() error {
	if v.presentation.RecordKey == nil {
		return nil
	}
	key := *v.presentation.RecordKey
	model, cardinality := v.modelValue(key.Model)
	if !model.IsValid() {
		return nil
	}
	add := func(record reflect.Value) error {
		value := dereferenceValue(propertyValue(record, string(key.Property)))
		if !value.IsValid() || value.Kind() != reflect.String || !boundedText(value.String(), 512) {
			return invalid("data", "record key must be an opaque nonempty bounded string")
		}
		if _, exists := v.records[value.String()]; exists {
			return invalid("data", "duplicate opaque record key")
		}
		v.records[value.String()] = record
		return nil
	}
	if cardinality == OneObject {
		return add(model)
	}
	for i := 0; i < model.Len(); i++ {
		if err := add(model.Index(i)); err != nil {
			return err
		}
	}
	return nil
}
func (v *responseValidator) parameterValue(binding Binding, recordKey string) (string, error) {
	model, cardinality := v.modelValue(binding.Model)
	if cardinality == ManyObjects {
		if v.presentation.RecordKey == nil || v.presentation.RecordKey.Model != binding.Model {
			return "", invalid("target", "ambiguous collection binding")
		}
		model = v.records[recordKey]
	}
	value := dereferenceValue(propertyValue(model, string(binding.Property)))
	if !value.IsValid() || value.Kind() != reflect.String || !boundedText(value.String(), 2048) {
		return "", invalid("target", "resolved parameter has no current scalar data value")
	}
	return value.String(), nil
}
func (v *responseValidator) actionsIn(controls []ActionControl, scope ActionScope, recordKey, slot string) error {
	seen := map[ActionID]bool{}
	for _, control := range controls {
		action, exists := v.actions[control.ID]
		if !exists || seen[control.ID] || action.spec.Scope != scope || action.spec.Slot != slot {
			return invalid("controls.actions", "undeclared, duplicate or misplaced action")
		}
		seen[control.ID] = true
		if control.Type != action.ref || control.Label != action.spec.Label || control.Placement != action.spec.Placement || control.MaxIDs != action.spec.MaxIDs || !reflect.DeepEqual(control.Destination, action.spec.Destination) {
			return invalid(string(control.ID), "control metadata differs from the declaration")
		}
		options, err := normalizeOptions(v.page.types[action.ref], control.Options)
		if err != nil {
			return err
		}
		if !bytes.Equal(options.raw, action.options.raw) {
			return invalid(string(control.ID), "control options differ from the declaration")
		}
		if control.Reason != nil && !boundedText(control.Reason.Key, 256) {
			return invalid(string(control.ID), "reason must be a message key")
		}
		if !control.Enabled {
			if control.Target != nil {
				return invalid(string(control.ID), "disabled action must not carry an endpoint")
			}
			continue
		}
		if control.Target == nil || control.Target.Name != action.spec.Route || len(control.Target.Parameters) != len(action.spec.Parameters) {
			return invalid(string(control.ID), "resolved endpoint differs from the declared route")
		}
		parameters := map[string]string{}
		for _, parameter := range control.Target.Parameters {
			if _, duplicate := parameters[parameter.Name]; duplicate {
				return invalid(string(control.ID), "duplicate resolved parameter")
			}
			parameters[parameter.Name] = parameter.Value
		}
		for _, source := range action.spec.Parameters {
			expected, err := v.parameterValue(source.Binding, recordKey)
			if err != nil {
				return err
			}
			actual, exists := parameters[source.Name]
			if !exists || actual != expected {
				return invalid(string(control.ID), "resolved route parameter does not match current bound data")
			}
		}
	}
	return nil
}

package ui

import (
	"encoding/json"
	"fmt"
	"strings"
)

// PrereleaseSchemaV1 is a real, structurally different compatibility format.
// It is a deliberately versioned prerelease fixture, not a claim that Core had
// a previous production UI release. Its encoder cannot represent compound
// list accessories, drawer destinations, or named workspace action slots.
type PrereleaseSchemaV1 struct {
	SchemaID      string      `json:"schemaId"`
	SchemaVersion SchemaMajor `json:"schemaVersion"`
	Contract      string      `json:"contract"`
	Dependencies  []TypeRef   `json:"dependencies"`
	Bindings      []ModelSlot `json:"bindings"`
	Definition    Page        `json:"definition"`
}

func encodeSchema(schema PageSchema) ([]byte, error) {
	switch schema.Ref.Version {
	case SchemaV1:
		if schema.Page.List != nil && len(schema.Page.List.Accessories) != 0 {
			return nil, ErrUnrepresentable
		}
		return json.Marshal(PrereleaseSchemaV1{SchemaID: schema.Ref.ID, SchemaVersion: SchemaV1, Contract: schema.KitContract,
			Dependencies: schema.Dependencies, Bindings: schema.ModelSlots, Definition: schema.Page})
	case SchemaV2:
		return json.Marshal(schema)
	default:
		return nil, ErrUnsupportedVersion
	}
}

// SupportedSchemaVersions returns the two implemented prerelease encodings.
func SupportedSchemaVersions() []SchemaMajor { return []SchemaMajor{SchemaV1, SchemaV2} }

// NegotiateSchemaVersion selects the newest implemented common major.
func NegotiateSchemaVersion(offered []SchemaMajor) (SchemaMajor, error) {
	var selected SchemaMajor
	for _, major := range offered {
		if (major == SchemaV1 || major == SchemaV2) && major > selected {
			selected = major
		}
	}
	if selected == 0 {
		return 0, ErrUnsupportedVersion
	}
	return selected, nil
}

// NegotiateSchema additionally refuses an older format when this page uses
// capabilities that cannot be represented in it. No capability is dropped.
func (p *CompiledPage) NegotiateSchema(variant VariantID, offered []SchemaMajor) (SchemaDocument, error) {
	if _, exists := p.documents[variant]; !exists {
		return SchemaDocument{}, fmt.Errorf("%w: variant %q", ErrNotFound, variant)
	}
	for _, major := range []SchemaMajor{SchemaV2, SchemaV1} {
		for _, offer := range offered {
			if offer == major {
				if document, exists := p.documents[variant][major]; exists {
					return document, nil
				}
			}
		}
	}
	if _, err := NegotiateSchemaVersion(offered); err != nil {
		return SchemaDocument{}, err
	}
	return SchemaDocument{}, ErrUnrepresentable
}

// DecodeSchema strictly decodes either implemented wire format and normalizes
// it into PageSchema. Selected kit/plugin contracts are mandatory; unknown
// renderers, unimplemented majors and capabilities unavailable in that major
// fail closed. DTO bindings are fully checked during Compile, where the Go
// DTOs are available. Consumers must also match KitContract to their manifest.
func DecodeSchema(encoded []byte, selected []TypeDefinition) (PageSchema, error) {
	if err := CheckJSON(encoded); err != nil {
		return PageSchema{}, err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &object); err != nil || object == nil {
		return PageSchema{}, invalid("schema", "expected an object")
	}
	var schema PageSchema
	if _, legacy := object["schemaVersion"]; legacy {
		var major SchemaMajor
		if err := json.Unmarshal(object["schemaVersion"], &major); err == nil && major != SchemaV1 {
			return schema, ErrUnsupportedVersion
		}
		var old PrereleaseSchemaV1
		if err := strictDecode(encoded, &old); err != nil {
			return schema, err
		}
		if old.SchemaVersion != SchemaV1 {
			return schema, ErrUnsupportedVersion
		}
		schema = PageSchema{Ref: SchemaRef{ID: old.SchemaID, Version: SchemaV1}, KitContract: old.Contract,
			Dependencies: old.Dependencies, ModelSlots: old.Bindings, Page: old.Definition}
	} else {
		var ref SchemaRef
		if raw, exists := object["ref"]; exists {
			if err := json.Unmarshal(raw, &ref); err == nil && ref.Version != SchemaV2 {
				return schema, ErrUnsupportedVersion
			}
		}
		if err := strictDecode(encoded, &schema); err != nil {
			return schema, err
		}
		if schema.Ref.Version != SchemaV2 {
			return schema, ErrUnsupportedVersion
		}
	}
	if err := validateDecodedSchema(&schema, selected); err != nil {
		return PageSchema{}, err
	}
	return schema, nil
}

// DecodeSchema also pins the selected kit contract to this compiled registry.
func (r *Registry) DecodeSchema(encoded []byte) (PageSchema, error) {
	if r == nil {
		return PageSchema{}, invalid("registry", "nil registry")
	}
	schema, err := DecodeSchema(encoded, r.types)
	if err != nil {
		return schema, err
	}
	if schema.KitContract != r.manifest.ContractDigest {
		return PageSchema{}, invalid("kitContract", "manifest mismatch")
	}
	return schema, nil
}

type schemaDecoder struct {
	major        SchemaMajor
	types        map[TypeRef]TypeDefinition
	slots        map[ModelID]ModelSlot
	dependencies map[TypeRef]bool
	nodes        map[NodeID]bool
}

func validateDecodedSchema(schema *PageSchema, selected []TypeDefinition) error {
	if !boundedText(schema.Ref.ID, 256) || !boundedText(schema.KitContract, 256) {
		return invalid("schema", "schema and kit contract identities are required")
	}
	if _, err := BuildManifest("decoder.contract", "prerelease", selected); err != nil {
		return err
	}
	d := schemaDecoder{major: schema.Ref.Version, types: map[TypeRef]TypeDefinition{}, slots: map[ModelID]ModelSlot{}, dependencies: map[TypeRef]bool{}, nodes: map[NodeID]bool{}}
	for _, definition := range selected {
		d.types[definition.Ref()] = definition
	}
	for _, ref := range schema.Dependencies {
		definition, exists := d.types[ref]
		if !exists || d.dependencies[ref] {
			return invalid("dependencies", "unknown or duplicate selected type")
		}
		if definition.Metadata().MinimumSchema > d.major || d.major == SchemaV1 && len(definition.Metadata().ActionSlots) != 0 {
			return ErrUnrepresentable
		}
		d.dependencies[ref] = true
	}
	seenSlots := map[string]bool{}
	for _, slot := range schema.ModelSlots {
		if !qualified(string(slot.Model)) || !safeProperty(slot.Slot) || seenSlots[slot.Slot] || slot.Cardinality != OneObject && slot.Cardinality != ManyObjects {
			return invalid("modelSlots", "invalid or duplicate slot")
		}
		if _, exists := d.slots[slot.Model]; exists {
			return invalid("modelSlots", "duplicate model")
		}
		d.slots[slot.Model] = slot
		seenSlots[slot.Slot] = true
	}
	p := &schema.Page
	if !qualified(string(p.ID)) || !qualified(string(p.Resource)) || !strings.HasPrefix(string(p.ID), string(p.Resource)+".") || p.Title.Key == "" || p.Layout != WorkspaceLayout && p.Layout != PublicLayout {
		return invalid("page", "invalid page identity, title or layout")
	}
	if p.RecordKey != nil {
		if err := d.binding(*p.RecordKey); err != nil {
			return err
		}
	}
	bodies := 0
	for _, present := range []bool{p.List != nil, p.Form != nil, p.Detail != nil, p.Settings != nil, p.Dashboard != nil, p.Wizard != nil, p.Special != nil} {
		if present {
			bodies++
		}
	}
	if bodies != 1 {
		return invalid("page", "exactly one matching body is required")
	}
	switch p.Kind {
	case ListKind:
		if p.List == nil {
			break
		}
		list := p.List
		if err := d.slot(list.Rows, ManyObjects); err != nil {
			return err
		}
		if list.Query != "" {
			if err := d.slot(list.Query, OneObject); err != nil {
				return err
			}
		}
		if list.Paging != CursorPaging && list.Paging != PageNumberPaging || list.PageSize < 1 || list.PageSize > 500 || len(list.Columns) == 0 {
			return invalid("list", "columns and bounded paging are required")
		}
		columns := map[NodeID]Column{}
		for i := range list.Columns {
			column := &list.Columns[i]
			if err := d.node(column.ID); err != nil {
				return err
			}
			if err := d.options(column.Type, ColumnFamily, &column.Options); err != nil {
				return err
			}
			if column.Value.Model != list.Rows {
				return invalid("column", "column must bind row data")
			}
			if err := d.binding(column.Value); err != nil {
				return err
			}
			columns[column.ID] = *column
		}
		for i := range list.Filters {
			filter := &list.Filters[i]
			if err := d.node(filter.ID); err != nil {
				return err
			}
			if err := d.options(filter.Type, FilterFamily, &filter.Options); err != nil {
				return err
			}
			if filter.Parameter.Model != list.Query {
				return invalid("filter", "filter must bind query input")
			}
			if err := d.binding(filter.Parameter); err != nil {
				return err
			}
			if len(filter.Operators) == 0 {
				return invalid("filter", "at least one operator is required")
			}
			for _, operator := range filter.Operators {
				if operator != Equal && operator != Contains && operator != Before && operator != After {
					return invalid("filter", "unknown operator")
				}
			}
		}
		if list.Search != nil {
			if list.Search.Model != list.Query {
				return invalid("search", "search must bind query input")
			}
			if err := d.binding(*list.Search); err != nil {
				return err
			}
		}
		seenSort := map[NodeID]bool{}
		for _, sort := range list.DefaultSort {
			column, exists := columns[sort.Column]
			if !exists || !column.Sortable || seenSort[sort.Column] || sort.Direction != Ascending && sort.Direction != Descending {
				return invalid("sort", "invalid sort")
			}
			seenSort[sort.Column] = true
		}
		if d.major == SchemaV1 && len(list.Accessories) != 0 {
			return ErrUnrepresentable
		}
		regions := map[AccessoryRegion]bool{}
		for i := range list.Accessories {
			accessory := &list.Accessories[i]
			if accessory.Region != SummaryRegion && accessory.Region != AfterTableRegion || regions[accessory.Region] || (len(accessory.Widgets) > 0) == (accessory.Section != nil) {
				return invalid("accessory", "invalid region or body")
			}
			regions[accessory.Region] = true
			for j := range accessory.Widgets {
				if err := d.widget(&accessory.Widgets[j]); err != nil {
					return err
				}
			}
			if accessory.Section != nil {
				if err := d.section(accessory.Section, ""); err != nil {
					return err
				}
			}
		}
		return nil
	case FormKind:
		if p.Form == nil {
			break
		}
		if p.Form.Mode != CreateForm && p.Form.Mode != EditForm && p.Form.Mode != CommandForm {
			return invalid("form", "unknown mode")
		}
		if err := d.slot(p.Form.Input, OneObject); err != nil {
			return err
		}
		return d.content(&p.Form.Content, p.Form.Input)
	case DetailKind:
		if p.Detail == nil {
			break
		}
		if err := d.slot(p.Detail.Record, OneObject); err != nil {
			return err
		}
		return d.content(&p.Detail.Content, "")
	case SettingsKind:
		if p.Settings == nil {
			break
		}
		if err := d.slot(p.Settings.Input, OneObject); err != nil {
			return err
		}
		if len(p.Settings.Groups) == 0 {
			return invalid("settings", "groups are required")
		}
		for i := range p.Settings.Groups {
			group := &p.Settings.Groups[i]
			if err := d.node(group.ID); err != nil {
				return err
			}
			if err := d.content(&group.Content, p.Settings.Input); err != nil {
				return err
			}
		}
		return nil
	case DashboardKind:
		if p.Dashboard == nil {
			break
		}
		for i := range p.Dashboard.Widgets {
			if err := d.widget(&p.Dashboard.Widgets[i]); err != nil {
				return err
			}
		}
		return nil
	case WizardKind:
		if p.Wizard == nil {
			break
		}
		if err := d.slot(p.Wizard.Input, OneObject); err != nil {
			return err
		}
		if len(p.Wizard.Steps) == 0 {
			return invalid("wizard", "steps are required")
		}
		for i := range p.Wizard.Steps {
			step := &p.Wizard.Steps[i]
			if err := d.node(step.ID); err != nil {
				return err
			}
			if err := d.content(&step.Content, p.Wizard.Input); err != nil {
				return err
			}
		}
		return nil
	case SpecialKind:
		if p.Special == nil {
			break
		}
		if err := d.options(p.Special.Type, PageFamily, &p.Special.Options); err != nil {
			return err
		}
		return d.slot(p.Special.Data, d.types[p.Special.Type].Metadata().Cardinality)
	}
	return invalid("page", "unknown or mismatched kind")
}
func (d *schemaDecoder) node(id NodeID) error {
	if !simpleName.MatchString(string(id)) || d.nodes[id] {
		return invalid("node", "invalid or duplicate ID")
	}
	d.nodes[id] = true
	return nil
}
func (d *schemaDecoder) slot(id ModelID, cardinality Cardinality) error {
	slot, exists := d.slots[id]
	if !exists || slot.Cardinality != cardinality {
		return invalid("binding", "unknown model or incorrect cardinality")
	}
	return nil
}
func (d *schemaDecoder) binding(binding Binding) error {
	if _, exists := d.slots[binding.Model]; !exists || !safeProperty(string(binding.Property)) {
		return invalid("binding", "unknown model or invalid property")
	}
	return nil
}
func (d *schemaDecoder) options(ref TypeRef, family TypeFamily, options *Options) error {
	definition, exists := d.types[ref]
	if !exists || !d.dependencies[ref] || definition.Family() != family {
		return invalid(ref.ID, "unknown, undeclared or wrong-family type")
	}
	metadata := definition.Metadata()
	if metadata.MinimumSchema > d.major || d.major == SchemaV1 && len(metadata.ActionSlots) > 0 {
		return ErrUnrepresentable
	}
	normalized, err := normalizeOptions(definition, *options)
	if err != nil {
		return err
	}
	*options = normalized
	if definition.definition.bindings != nil {
		for _, use := range definition.definition.bindings(normalized.value) {
			if err := d.binding(use.Binding); err != nil {
				return err
			}
		}
	}
	return nil
}
func (d *schemaDecoder) widget(widget *Widget) error {
	if err := d.node(widget.ID); err != nil {
		return err
	}
	if err := d.options(widget.Type, WidgetFamily, &widget.Options); err != nil {
		return err
	}
	return d.slot(widget.Data, d.types[widget.Type].Metadata().Cardinality)
}
func (d *schemaDecoder) content(content *Content, input ModelID) error {
	if (len(content.Sections) > 0) == (len(content.Tabs) > 0) {
		return invalid("content", "sections or tabs are required")
	}
	for i := range content.Sections {
		if err := d.section(&content.Sections[i], input); err != nil {
			return err
		}
	}
	for i := range content.Tabs {
		tab := &content.Tabs[i]
		if err := d.node(tab.ID); err != nil {
			return err
		}
		if len(tab.Sections) == 0 {
			return invalid("tab", "sections are required")
		}
		for j := range tab.Sections {
			if err := d.section(&tab.Sections[j], input); err != nil {
				return err
			}
		}
	}
	return nil
}
func (d *schemaDecoder) section(section *Section, input ModelID) error {
	if err := d.node(section.ID); err != nil {
		return err
	}
	for i := range section.Fields {
		field := &section.Fields[i]
		if err := d.node(field.ID); err != nil {
			return err
		}
		if err := d.options(field.Type, FieldFamily, &field.Options); err != nil {
			return err
		}
		if field.Value == nil && field.Input == nil {
			return invalid("field", "binding is required")
		}
		if field.Value != nil {
			if d.types[field.Type].Metadata().Secret {
				return invalid("field", "secret value cannot be echoed")
			}
			if err := d.binding(*field.Value); err != nil {
				return err
			}
			if err := d.slot(field.Value.Model, OneObject); err != nil {
				return err
			}
		}
		if field.Input != nil {
			if field.Input.Model != input || input == "" {
				return invalid("field", "field must address declared input")
			}
			if err := d.binding(*field.Input); err != nil {
				return err
			}
		}
	}
	for i := range section.Widgets {
		if err := d.widget(&section.Widgets[i]); err != nil {
			return err
		}
	}
	return nil
}

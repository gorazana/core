package ui

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
)

type Registry struct {
	pages    map[PageID]*CompiledPage
	types    []TypeDefinition
	manifest Manifest
}
type CompiledPage struct {
	id               PageID
	owner            ModuleID
	resource         ResourceID
	route            RouteName
	policy           Policy
	dataType         reflect.Type
	models           []ModelMetadata
	slots            []ModelSlot
	actions          []Action
	variants         map[VariantID]Policy
	documents        map[VariantID]map[SchemaMajor]SchemaDocument
	definition       PageDeclaration
	fields           map[VariantID]map[NodeID]Field
	types            map[TypeRef]TypeDefinition
	modelIndex       map[ModelID]ModelMetadata
	routeIndex       map[RouteName]RouteDefinition
	dependencies     map[VariantID][]TypeRef
	pages            map[VariantID]Page
	minimum          map[VariantID]SchemaMajor
	responseContract string
}
type SchemaDocument struct {
	schema  PageSchema
	encoded []byte
}

func (d SchemaDocument) Ref() SchemaRef { return d.schema.Ref }
func (d SchemaDocument) ETag() string   { return `"` + d.schema.Ref.ID + `"` }
func (d SchemaDocument) Bytes() []byte  { return append([]byte(nil), d.encoded...) }
func (d SchemaDocument) Schema() PageSchema {
	data, _ := json.Marshal(d.schema)
	var copy PageSchema
	_ = json.Unmarshal(data, &copy)
	return copy
}
func (r *Registry) Page(id PageID) (*CompiledPage, error) {
	if r == nil || r.pages[id] == nil {
		return nil, fmt.Errorf("%w: page %q", ErrNotFound, id)
	}
	return r.pages[id], nil
}
func (r *Registry) Pages() []*CompiledPage {
	if r == nil {
		return nil
	}
	ids := make([]PageID, 0, len(r.pages))
	for id := range r.pages {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	result := make([]*CompiledPage, 0, len(ids))
	for _, id := range ids {
		result = append(result, r.pages[id])
	}
	return result
}
func (r *Registry) Types() []TypeDefinition {
	if r == nil {
		return nil
	}
	return append([]TypeDefinition(nil), r.types...)
}
func (r *Registry) Manifest() Manifest {
	if r == nil {
		return Manifest{}
	}
	data, _ := json.Marshal(r.manifest)
	var copy Manifest
	_ = json.Unmarshal(data, &copy)
	return copy
}
func (r *Registry) Schema(page PageID, variant VariantID, major SchemaMajor) (SchemaDocument, error) {
	p, err := r.Page(page)
	if err != nil {
		return SchemaDocument{}, err
	}
	return p.Schema(variant, major)
}
func (p *CompiledPage) ID() PageID             { return p.id }
func (p *CompiledPage) Owner() ModuleID        { return p.owner }
func (p *CompiledPage) Resource() ResourceID   { return p.resource }
func (p *CompiledPage) Route() RouteName       { return p.route }
func (p *CompiledPage) Policy() Policy         { return p.policy }
func (p *CompiledPage) DataType() reflect.Type { return p.dataType }

// ResponseContract identifies the concrete data/input/values DTO shapes and
// model property declarations used to validate this page's responses.
func (p *CompiledPage) ResponseContract() string { return p.responseContract }
func (p *CompiledPage) Models() []ModelMetadata {
	result := append([]ModelMetadata(nil), p.models...)
	for i := range result {
		result[i].Properties = append([]Property(nil), result[i].Properties...)
	}
	return result
}
func (p *CompiledPage) ModelSlots() []ModelSlot { return append([]ModelSlot(nil), p.slots...) }
func (p *CompiledPage) Actions() []Action {
	result := append([]Action(nil), p.actions...)
	for i := range result {
		result[i].spec = cloneActionSpec(result[i].spec)
		result[i].options.raw = append([]byte(nil), result[i].options.raw...)
	}
	return result
}

// Variants returns all compiled named variant IDs in lexical order in a fresh
// slice owned by the caller. The unnamed default ("") is excluded; a named
// variant called "default" is included. A nil page, zero page, or page without
// named variants returns nil.
//
// Listing a variant grants no authorization and does not guarantee support for
// a schema major. Policies and Schema remain authoritative for those decisions.
func (p *CompiledPage) Variants() []VariantID {
	if p == nil {
		return nil
	}
	var ids []VariantID
	for id := range p.variants {
		if id != "" {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func (p *CompiledPage) Policies(variant VariantID) ([]Policy, error) {
	result := []Policy{p.policy}
	if variant == "" {
		return result, nil
	}
	policy, ok := p.variants[variant]
	if !ok {
		return nil, fmt.Errorf("%w: variant %q", ErrNotFound, variant)
	}
	return append(result, policy), nil
}
func (p *CompiledPage) Schema(variant VariantID, major SchemaMajor) (SchemaDocument, error) {
	if major != SchemaV1 && major != SchemaV2 {
		return SchemaDocument{}, ErrUnsupportedVersion
	}
	versions, ok := p.documents[variant]
	if !ok {
		return SchemaDocument{}, fmt.Errorf("%w: variant %q", ErrNotFound, variant)
	}
	d, ok := versions[major]
	if !ok {
		return SchemaDocument{}, ErrUnrepresentable
	}
	return d, nil
}

package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
)

type compiler struct {
	registry    *Registry
	types       map[TypeRef]TypeDefinition
	routes      map[RouteName]RouteDefinition
	permissions map[PermissionID]bool
	public      map[PublicPolicyID]PublicPolicyDefinition
	resources   map[ResourceID]Resource
	releases    map[ModuleID]string
}

// Compile builds an isolated candidate. No registry is returned if any module,
// selected contract, DTO binding, action, or generated manifest is invalid.
func Compile(spec Application) (*Registry, error) {
	manifest, err := BuildManifest(spec.KitID, spec.BuildID, spec.Types)
	if err != nil {
		return nil, err
	}
	serverBytes, _ := json.Marshal(manifest)
	clientBytes, _ := json.Marshal(spec.ClientManifest)
	if !bytes.Equal(serverBytes, clientBytes) {
		return nil, invalid("client manifest", "server/client contract mismatch")
	}
	c := &compiler{registry: &Registry{pages: map[PageID]*CompiledPage{}, manifest: manifest}, types: map[TypeRef]TypeDefinition{}, routes: map[RouteName]RouteDefinition{}, permissions: map[PermissionID]bool{}, public: map[PublicPolicyID]PublicPolicyDefinition{}, resources: map[ResourceID]Resource{}, releases: map[ModuleID]string{}}
	metadata := map[TypeRef]TypeMetadata{}
	for _, m := range manifest.Types {
		metadata[m.Ref] = m
	}
	for _, d := range spec.Types {
		frozen := cloneDefinition(d, metadata[d.Ref()])
		c.types[d.Ref()] = frozen
		c.registry.types = append(c.registry.types, frozen)
	}
	sort.Slice(c.registry.types, func(i, j int) bool { return lessRef(c.registry.types[i].Ref(), c.registry.types[j].Ref()) })
	for _, d := range c.registry.types {
		for _, slot := range d.Metadata().ActionSlots {
			for _, ref := range slot.Accepts {
				accepted, ok := c.types[ref]
				if !ok || accepted.Family() != ActionFamily {
					return nil, invalid(d.Ref().ID, "slot refers to an unselected action type")
				}
			}
		}
	}
	for _, route := range spec.Routes {
		if !qualified(string(route.Name)) || !simpleName.MatchString(string(route.Owner)) || !strings.HasPrefix(string(route.Name), string(route.Owner)+".") {
			return nil, invalid("routes", "invalid owner-qualified route %q", route.Name)
		}
		if _, exists := c.routes[route.Name]; exists {
			return nil, invalid("routes", "duplicate route %q", route.Name)
		}
		switch route.Method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
		default:
			return nil, invalid(string(route.Name), "unsupported route method")
		}
		seen := map[string]bool{}
		for _, parameter := range route.Parameters {
			if !safeProperty(parameter) || seen[parameter] {
				return nil, invalid(string(route.Name), "invalid route parameter")
			}
			seen[parameter] = true
		}
		route.Parameters = append([]string(nil), route.Parameters...)
		c.routes[route.Name] = route
	}
	for _, permission := range spec.Permissions {
		if !qualified(string(permission)) || c.permissions[permission] {
			return nil, invalid("permissions", "invalid or duplicate permission")
		}
		c.permissions[permission] = true
	}
	for _, policy := range spec.PublicPolicies {
		if !qualified(string(policy.ID)) {
			return nil, invalid("public policies", "invalid identity")
		}
		if _, exists := c.public[policy.ID]; exists {
			return nil, invalid("public policies", "duplicate identity")
		}
		policy.Pages = append([]PageID(nil), policy.Pages...)
		policy.Routes = append([]RouteName(nil), policy.Routes...)
		c.public[policy.ID] = policy
	}
	globalModels := map[ModelID]bool{}
	for _, module := range spec.Modules {
		if !simpleName.MatchString(string(module.ID)) || module.Version == "" || c.releases[module.ID] != "" {
			return nil, invalid("modules", "invalid or duplicate module release")
		}
		c.releases[module.ID] = module.Version
		for _, resource := range module.Resources {
			if resource.Owner != module.ID || !qualified(string(resource.ID)) || !strings.HasPrefix(string(resource.ID), string(module.ID)+".") {
				return nil, invalid("resource", "invalid module ownership")
			}
			if _, exists := c.resources[resource.ID]; exists {
				return nil, invalid(string(resource.ID), "duplicate resource")
			}
			c.resources[resource.ID] = resource
			models := map[ModelID]ModelMetadata{}
			for _, model := range resource.Models {
				m, err := validateModel(model.metadata)
				if err != nil {
					return nil, err
				}
				if !strings.HasPrefix(string(m.ID), string(module.ID)+".") || globalModels[m.ID] {
					return nil, invalid(string(m.ID), "duplicate or foreign model")
				}
				globalModels[m.ID] = true
				models[m.ID] = m
			}
			if resource.Key != nil {
				m, ok := models[resource.Key.Model]
				property, found := findProperty(m, resource.Key.Property)
				if !ok || !found || m.ReadType == nil || property.Kind != StringValue || property.Many || property.Nullable {
					return nil, invalid(string(resource.ID), "opaque record key must be a non-null read-only string")
				}
			}
			for _, declaration := range resource.Pages {
				if err := c.compilePage(module, resource, declaration, models); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, module := range spec.Modules {
		for _, resource := range module.Resources {
			for _, action := range resource.Actions {
				if err := c.compileAction(resource, action); err != nil {
					return nil, err
				}
			}
		}
	}
	for _, page := range c.registry.Pages() {
		for variant, presentation := range page.pages {
			if err := c.validateRelationships(page, presentation); err != nil {
				return nil, err
			}
			refs := append([]TypeRef(nil), page.dependencies[variant]...)
			for _, action := range page.actions {
				refs = append(refs, action.ref)
				if action.spec.Destination != nil && action.spec.Destination.Surface == DrawerSurface || action.spec.Slot != "" {
					page.minimum[variant] = SchemaV2
				}
			}
			refs = uniqueRefs(refs)
			page.dependencies[variant] = refs
			page.documents[variant] = map[SchemaMajor]SchemaDocument{}
			for _, major := range []SchemaMajor{SchemaV1, SchemaV2} {
				if major < page.minimum[variant] {
					continue
				}
				representable := true
				for _, ref := range refs {
					if c.types[ref].Metadata().MinimumSchema > major {
						representable = false
					}
				}
				if !representable {
					continue
				}
				schema := PageSchema{Ref: SchemaRef{Version: major}, KitContract: manifest.ContractDigest, Dependencies: append([]TypeRef(nil), refs...), ModelSlots: append([]ModelSlot(nil), page.slots...), Page: presentation}
				schema.Ref.ID = hashJSON(struct {
					Schema           PageSchema
					Module           ModuleID
					Release          string
					Variant          VariantID
					ResponseContract string
				}{schema, page.owner, c.releases[page.owner], variant, page.responseContract})
				encoded, err := encodeSchema(schema)
				if err != nil {
					return nil, err
				}
				page.documents[variant][major] = SchemaDocument{schema: schema, encoded: encoded}
			}
			if _, ok := page.documents[variant][CurrentSchema]; !ok {
				return nil, invalid(string(page.id), "no current schema encoding")
			}
		}
	}
	return c.registry, nil
}

func validateModel(metadata ModelMetadata) (ModelMetadata, error) {
	if !qualified(string(metadata.ID)) {
		return metadata, invalid("model", "invalid identity")
	}
	if (metadata.ReadType == nil) == (metadata.InputType == nil) {
		return metadata, invalid(string(metadata.ID), "exactly one read or input DTO is required")
	}
	primary := metadata.ReadType
	if primary == nil {
		primary = metadata.InputType
	}
	if primary.Kind() != reflect.Struct {
		return metadata, invalid(string(metadata.ID), "DTO must be a concrete nonpointer struct")
	}
	if _, err := describeShape(primary, false, map[reflect.Type]bool{}); err != nil {
		return metadata, err
	}
	fields, err := fieldsOf(primary)
	if err != nil {
		return metadata, err
	}
	indexed := map[string]dtoField{}
	for _, f := range fields {
		indexed[f.Name] = f
	}
	if len(metadata.Properties) != len(fields) {
		return metadata, invalid(string(metadata.ID), "every DTO property must be explicitly declared")
	}
	metadata.Properties = append([]Property(nil), metadata.Properties...)
	seen := map[PropertyID]bool{}
	for i, property := range metadata.Properties {
		field, ok := indexed[string(property.ID)]
		if !ok || seen[property.ID] {
			return metadata, invalid(string(metadata.ID), "unknown or duplicate property %q", property.ID)
		}
		seen[property.ID] = true
		kind, err := kindFor(field.Type, property)
		if err != nil {
			return metadata, fmt.Errorf("%s.%s: %w", metadata.ID, property.ID, err)
		}
		metadata.Properties[i].Kind = kind
	}
	if metadata.InputType != nil {
		if metadata.ValuesType == nil || metadata.ValuesType.Kind() != reflect.Struct {
			return metadata, invalid(string(metadata.ID), "safe input values DTO is required")
		}
		if _, err := describeShape(metadata.ValuesType, false, map[reflect.Type]bool{}); err != nil {
			return metadata, err
		}
		values, err := fieldsOf(metadata.ValuesType)
		if err != nil {
			return metadata, err
		}
		for _, value := range values {
			input, ok := indexed[value.Name]
			if !ok || value.Type != input.Type {
				return metadata, invalid(string(metadata.ID), "echoed values must be an explicitly typed input subset")
			}
		}
	}
	return metadata, nil
}
func kindFor(t reflect.Type, property Property) (ValueKind, error) {
	nullable := t.Kind() == reflect.Pointer
	t = indirect(t)
	many := t.Kind() == reflect.Slice || t.Kind() == reflect.Array
	if many {
		if t.Elem().Kind() == reflect.Pointer || t.Elem().Kind() == reflect.Slice || t.Elem().Kind() == reflect.Array {
			return "", invalid("property", "nested collections and nullable elements require an explicit bounded document DTO")
		}
		t = indirect(t.Elem())
	}
	if nullable != property.Nullable || many != property.Many {
		return "", invalid("property", "declared nullability/cardinality differs from DTO")
	}
	kind := property.Kind
	if kind == "" {
		switch t.Kind() {
		case reflect.String:
			kind = StringValue
		case reflect.Bool:
			kind = BooleanValue
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			kind = IntegerValue
		default:
			return "", invalid("property", "value kind is required")
		}
	}
	valid := false
	switch kind {
	case StringValue, DecimalValue, DateValue, DateTimeValue, ReferenceValue:
		valid = t.Kind() == reflect.String
	case BooleanValue:
		valid = t.Kind() == reflect.Bool
	case IntegerValue:
		valid = t.Kind() >= reflect.Int && t.Kind() <= reflect.Uint64 && t.Kind() != reflect.Uintptr
	case MoneyValue:
		if t.Kind() == reflect.Struct {
			fields, _ := fieldsOf(t)
			valid = len(fields) == 2
			for _, field := range fields {
				valid = valid && (field.Name == "amount" || field.Name == "currency") && field.Type.Kind() == reflect.String
			}
		}
	case DocumentValue, FileValue:
		valid = t.Kind() == reflect.Struct
	}
	if !valid {
		return "", invalid("property", "value kind %q disagrees with JSON type", kind)
	}
	return kind, nil
}
func findProperty(model ModelMetadata, id PropertyID) (Property, bool) {
	for _, property := range model.Properties {
		if property.ID == id {
			return property, true
		}
	}
	return Property{}, false
}

func (c *compiler) policy(policy Policy, page PageID, route RouteName) error {
	if (policy.Permission == "") == (policy.PublicPolicy == "") {
		return invalid(string(page), "exactly one permission or public policy is required")
	}
	if policy.Permission != "" {
		if !c.permissions[policy.Permission] {
			return invalid(string(page), "unregistered permission %q", policy.Permission)
		}
		return nil
	}
	p, ok := c.public[policy.PublicPolicy]
	if !ok {
		return invalid(string(page), "unregistered public policy")
	}
	pageAllowed, routeAllowed := false, false
	for _, id := range p.Pages {
		pageAllowed = pageAllowed || id == page
	}
	for _, name := range p.Routes {
		routeAllowed = routeAllowed || name == route
	}
	if !pageAllowed || !routeAllowed {
		return invalid(string(page), "public policy is not bound to this page and endpoint")
	}
	return nil
}
func (c *compiler) ownedRoute(name RouteName, owner ModuleID) (RouteDefinition, error) {
	r, ok := c.routes[name]
	if !ok || !r.Exposed || r.Owner != owner {
		return RouteDefinition{}, invalid(string(name), "route must exist, be exposed, and belong to this module")
	}
	return r, nil
}

func (c *compiler) compilePage(module Module, resource Resource, d PageDeclaration, models map[ModelID]ModelMetadata) error {
	spec := d.spec
	if !qualified(string(spec.ID)) || !strings.HasPrefix(string(spec.ID), string(resource.ID)+".") || spec.Resource != resource.ID || c.registry.pages[spec.ID] != nil {
		return invalid(string(spec.ID), "invalid, duplicate, or foreign page")
	}
	route, err := c.ownedRoute(spec.Route, module.ID)
	if err != nil {
		return err
	}
	if route.Method != "GET" {
		return invalid(string(spec.ID), "page route must use GET")
	}
	if err := c.policy(spec.Policy, spec.ID, spec.Route); err != nil {
		return err
	}
	if d.dataType == nil || d.dataType.Kind() != reflect.Struct {
		return invalid(string(spec.ID), "page data must be a concrete struct")
	}
	if _, err := describeShape(d.dataType, false, map[reflect.Type]bool{}); err != nil {
		return err
	}
	p := &CompiledPage{id: spec.ID, owner: module.ID, resource: resource.ID, route: spec.Route, policy: spec.Policy, dataType: d.dataType, slots: append([]ModelSlot(nil), d.slots...), variants: map[VariantID]Policy{}, documents: map[VariantID]map[SchemaMajor]SchemaDocument{}, fields: map[VariantID]map[NodeID]Field{}, types: c.types, modelIndex: models, routeIndex: c.routes, dependencies: map[VariantID][]TypeRef{}, pages: map[VariantID]Page{}, minimum: map[VariantID]SchemaMajor{}}
	for _, m := range models {
		p.models = append(p.models, m)
	}
	sort.Slice(p.models, func(i, j int) bool { return p.models[i].ID < p.models[j].ID })
	p.responseContract = responseContract(d.dataType, p.models)
	fields, _ := fieldsOf(d.dataType)
	dataFields := map[string]reflect.Type{}
	for _, field := range fields {
		dataFields[field.Name] = field.Type
	}
	seenModels := map[ModelID]bool{}
	seenSlots := map[string]bool{}
	for _, slot := range p.slots {
		m, ok := models[slot.Model]
		field, exists := dataFields[slot.Slot]
		if !ok || !exists || !safeProperty(slot.Slot) || seenModels[slot.Model] || seenSlots[slot.Slot] {
			return invalid(string(spec.ID), "unknown, duplicate, or invalid model slot")
		}
		seenModels[slot.Model] = true
		seenSlots[slot.Slot] = true
		modelType := m.ReadType
		if modelType == nil {
			modelType = m.ValuesType
		}
		field = indirect(field)
		switch slot.Cardinality {
		case OneObject:
			if field != modelType {
				return invalid(string(spec.ID), "one slot %q does not match its concrete DTO", slot.Slot)
			}
		case ManyObjects:
			if field.Kind() != reflect.Slice || field.Elem() != modelType {
				return invalid(string(spec.ID), "many slot %q does not match its concrete DTO collection", slot.Slot)
			}
		default:
			return invalid(string(spec.ID), "invalid slot cardinality")
		}
	}
	if len(spec.Variants) > 16 {
		return invalid(string(spec.ID), "variant count exceeds declared bounded scope")
	}
	variants := []VariantSpec{{Page: spec.Page}}
	for _, variant := range spec.Variants {
		if !simpleName.MatchString(string(variant.ID)) || variant.ID == "" {
			return invalid(string(spec.ID), "invalid variant identity")
		}
		if _, ok := p.variants[variant.ID]; ok {
			return invalid(string(spec.ID), "duplicate variant")
		}
		if variant.Page.ID != spec.ID || variant.Page.Resource != resource.ID {
			return invalid(string(spec.ID), "variant must retain page/resource identity")
		}
		if err := c.policy(variant.Policy, spec.ID, spec.Route); err != nil {
			return err
		}
		p.variants[variant.ID] = variant.Policy
		variants = append(variants, variant)
	}
	for _, variant := range variants {
		encoded, err := json.Marshal(variant.Page)
		if err != nil {
			return invalid(string(spec.ID), "page cannot be encoded")
		}
		var page Page
		if err := strictDecode(encoded, &page); err != nil {
			return err
		}
		v := pageValidator{compiler: c, page: p, resource: resource, current: variant.ID, nodes: map[NodeID]bool{}, dependencies: map[TypeRef]bool{}, fields: map[NodeID]Field{}, minimum: SchemaV1}
		if err := v.validate(&page); err != nil {
			return fmt.Errorf("page %s variant %q: %w", spec.ID, variant.ID, err)
		}
		p.pages[variant.ID] = page
		p.fields[variant.ID] = v.fields
		p.minimum[variant.ID] = v.minimum
		for ref := range v.dependencies {
			p.dependencies[variant.ID] = append(p.dependencies[variant.ID], ref)
		}
	}
	c.registry.pages[p.id] = p
	return nil
}

type pageValidator struct {
	compiler     *compiler
	page         *CompiledPage
	resource     Resource
	current      VariantID
	nodes        map[NodeID]bool
	dependencies map[TypeRef]bool
	fields       map[NodeID]Field
	minimum      SchemaMajor
}

func (v *pageValidator) node(id NodeID) error {
	if !simpleName.MatchString(string(id)) || v.nodes[id] {
		return invalid(string(v.page.id), "invalid or duplicate node %q", id)
	}
	v.nodes[id] = true
	return nil
}
func (v *pageValidator) slot(model ModelID, cardinality Cardinality) error {
	for _, slot := range v.page.slots {
		if slot.Model == model {
			if slot.Cardinality == cardinality {
				return nil
			}
			break
		}
	}
	return invalid(string(v.page.id), "model %q has no matching %s slot", model, cardinality)
}
func (v *pageValidator) binding(b Binding, write bool, kinds []ValueKind) (Property, error) {
	m, ok := v.page.modelIndex[b.Model]
	property, exists := findProperty(m, b.Property)
	if !ok || !exists {
		return Property{}, invalid(string(v.page.id), "unknown binding %s.%s", b.Model, b.Property)
	}
	if write && m.InputType == nil || !write && m.ReadType == nil {
		return Property{}, invalid(string(v.page.id), "binding has the wrong read/input direction")
	}
	foundSlot := false
	for _, slot := range v.page.slots {
		foundSlot = foundSlot || slot.Model == b.Model
	}
	if !foundSlot {
		return Property{}, invalid(string(v.page.id), "binding has no data slot")
	}
	if len(kinds) > 0 {
		found := false
		for _, kind := range kinds {
			found = found || kind == property.Kind
		}
		if !found {
			return Property{}, invalid(string(v.page.id), "renderer does not accept binding value kind")
		}
	}
	return property, nil
}
func (v *pageValidator) options(ref TypeRef, family TypeFamily, options *Options, data ModelID) (TypeMetadata, error) {
	definition, ok := v.compiler.types[ref]
	if !ok || definition.Family() != family {
		return TypeMetadata{}, invalid(ref.ID, "unselected renderer or wrong family")
	}
	metadata := definition.Metadata()
	v.dependencies[ref] = true
	if metadata.MinimumSchema > v.minimum {
		v.minimum = metadata.MinimumSchema
	}
	if len(metadata.ActionSlots) > 0 {
		v.minimum = SchemaV2
	}
	frozen, err := normalizeOptions(definition, *options)
	if err != nil {
		return metadata, err
	}
	*options = frozen
	if definition.definition.bindings != nil {
		for _, use := range definition.definition.bindings(frozen.value) {
			if data != "" && use.Binding.Model != data {
				return metadata, invalid(ref.ID, "plugin binding must address its declared data model")
			}
			if _, err := v.binding(use.Binding, use.Write, use.Accepts); err != nil {
				return metadata, err
			}
		}
	}
	return metadata, nil
}
func normalizeOptions(definition TypeDefinition, options Options) (Options, error) {
	encoded, err := options.MarshalJSON()
	if err != nil {
		return Options{}, invalid(definition.Ref().ID, "options cannot be encoded")
	}
	if bytes.Equal(encoded, []byte("null")) {
		return Options{}, invalid(definition.Ref().ID, "options must be an object")
	}
	value := reflect.New(definition.OptionsType())
	if err := strictDecode(encoded, value.Interface()); err != nil {
		return Options{}, fmt.Errorf("%s options: %w", definition.Ref().ID, err)
	}
	if err := validateValue(value.Elem()); err != nil {
		return Options{}, fmt.Errorf("%s options: %w", definition.Ref().ID, err)
	}
	if definition.definition.validate != nil {
		if err := definition.definition.validate(value.Elem().Interface()); err != nil {
			return Options{}, fmt.Errorf("%w: %s option validation: %v", ErrInvalid, definition.Ref().ID, err)
		}
	}
	canonical, err := json.Marshal(value.Elem().Interface())
	if err != nil {
		return Options{}, err
	}
	return Options{definition: definition.definition, value: value.Elem().Interface(), raw: canonical}, nil
}

func (v *pageValidator) validate(p *Page) error {
	if p.Title.Key == "" || p.Layout != PublicLayout && p.Layout != WorkspaceLayout {
		return invalid(string(p.ID), "title and known layout are required")
	}
	if p.RecordKey != nil {
		if v.resource.Key == nil || *v.resource.Key != *p.RecordKey {
			return invalid(string(p.ID), "record key differs from resource key")
		}
		if _, err := v.binding(*p.RecordKey, false, []ValueKind{StringValue}); err != nil {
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
		return invalid(string(p.ID), "exactly one matching page body is required")
	}
	switch p.Kind {
	case ListKind:
		if p.List == nil {
			break
		}
		l := p.List
		if err := v.slot(l.Rows, ManyObjects); err != nil {
			return err
		}
		if l.Paging != CursorPaging && l.Paging != PageNumberPaging || l.PageSize == 0 || l.PageSize > 500 {
			return invalid(string(p.ID), "invalid or unbounded paging")
		}
		if p.RecordKey != nil && p.RecordKey.Model != l.Rows {
			return invalid(string(p.ID), "record key must address row model")
		}
		if l.Query != "" {
			if err := v.slot(l.Query, OneObject); err != nil {
				return err
			}
			if v.page.modelIndex[l.Query].InputType == nil {
				return invalid(string(p.ID), "query must be an input model")
			}
		}
		if l.Query == "" && (l.Search != nil || len(l.Filters) > 0) {
			return invalid(string(p.ID), "query controls require an input/query model")
		}
		if len(l.Columns) == 0 {
			return invalid(string(p.ID), "list requires a column")
		}
		columns := map[NodeID]Column{}
		for i := range l.Columns {
			if err := v.column(&l.Columns[i], l.Rows); err != nil {
				return err
			}
			columns[l.Columns[i].ID] = l.Columns[i]
		}
		for i := range l.Filters {
			f := &l.Filters[i]
			if err := v.node(f.ID); err != nil {
				return err
			}
			metadata, err := v.options(f.Type, FilterFamily, &f.Options, "")
			if err != nil {
				return err
			}
			if f.Parameter.Model != l.Query {
				return invalid(string(p.ID), "filter targets a foreign query model")
			}
			property, err := v.binding(f.Parameter, true, metadata.Accepts)
			if err != nil {
				return err
			}
			if property.Many != (metadata.Cardinality == ManyObjects) {
				return invalid(string(p.ID), "filter cardinality differs from its input property")
			}
			if len(f.Operators) == 0 {
				return invalid(string(p.ID), "filter requires an operator allowlist")
			}
			seen := map[Operator]bool{}
			for _, operator := range f.Operators {
				if seen[operator] || !validOperator(operator, property.Kind) {
					return invalid(string(p.ID), "invalid filter operator")
				}
				seen[operator] = true
			}
		}
		if l.Search != nil {
			if l.Search.Model != l.Query {
				return invalid(string(p.ID), "search targets a foreign model")
			}
			if _, err := v.binding(*l.Search, true, []ValueKind{StringValue}); err != nil {
				return err
			}
		}
		seenSort := map[NodeID]bool{}
		for _, order := range l.DefaultSort {
			if !columns[order.Column].Sortable || seenSort[order.Column] || order.Direction != Ascending && order.Direction != Descending {
				return invalid(string(p.ID), "invalid default sort")
			}
			seenSort[order.Column] = true
		}
		regions := map[AccessoryRegion]bool{}
		for i := range l.Accessories {
			a := &l.Accessories[i]
			v.minimum = SchemaV2
			if a.Region != SummaryRegion && a.Region != AfterTableRegion || regions[a.Region] {
				return invalid(string(p.ID), "unknown or duplicate accessory region")
			}
			regions[a.Region] = true
			if (len(a.Widgets) > 0) == (a.Section != nil) {
				return invalid(string(p.ID), "accessory requires exactly widgets or section")
			}
			for j := range a.Widgets {
				if err := v.widget(&a.Widgets[j]); err != nil {
					return err
				}
			}
			if a.Section != nil {
				if err := v.section(a.Section, ""); err != nil {
					return err
				}
			}
		}
		return nil
	case FormKind:
		if p.Form == nil {
			break
		}
		f := p.Form
		if f.Mode != CreateForm && f.Mode != EditForm && f.Mode != CommandForm {
			return invalid(string(p.ID), "unknown form mode")
		}
		if err := v.input(f.Input); err != nil {
			return err
		}
		if p.RecordKey != nil {
			if err := v.slot(p.RecordKey.Model, OneObject); err != nil {
				return err
			}
		}
		return v.content(&f.Content, f.Input)
	case DetailKind:
		if p.Detail == nil {
			break
		}
		d := p.Detail
		if err := v.slot(d.Record, OneObject); err != nil {
			return err
		}
		if v.page.modelIndex[d.Record].ReadType == nil || p.RecordKey != nil && p.RecordKey.Model != d.Record {
			return invalid(string(p.ID), "detail requires its read record model")
		}
		for _, related := range d.Related {
			if err := v.node(related.ID); err != nil {
				return err
			}
		}
		return v.content(&d.Content, "")
	case SettingsKind:
		if p.Settings == nil {
			break
		}
		s := p.Settings
		if err := v.input(s.Input); err != nil {
			return err
		}
		if len(s.Groups) == 0 {
			return invalid(string(p.ID), "settings requires groups")
		}
		for i := range s.Groups {
			g := &s.Groups[i]
			if err := v.node(g.ID); err != nil {
				return err
			}
			if err := v.content(&g.Content, s.Input); err != nil {
				return err
			}
		}
		return nil
	case DashboardKind:
		if p.Dashboard == nil {
			break
		}
		for i := range p.Dashboard.Widgets {
			if err := v.widget(&p.Dashboard.Widgets[i]); err != nil {
				return err
			}
		}
		return nil
	case WizardKind:
		if p.Wizard == nil {
			break
		}
		w := p.Wizard
		if err := v.input(w.Input); err != nil {
			return err
		}
		if len(w.Steps) == 0 {
			return invalid(string(p.ID), "wizard requires steps")
		}
		for i := range w.Steps {
			s := &w.Steps[i]
			if err := v.node(s.ID); err != nil {
				return err
			}
			if err := v.content(&s.Content, w.Input); err != nil {
				return err
			}
		}
		return nil
	case SpecialKind:
		if p.Special == nil {
			break
		}
		s := p.Special
		metadata, err := v.options(s.Type, PageFamily, &s.Options, s.Data)
		if err != nil {
			return err
		}
		return v.slot(s.Data, metadata.Cardinality)
	}
	return invalid(string(p.ID), "unknown page kind or mismatched body")
}
func (v *pageValidator) input(model ModelID) error {
	if err := v.slot(model, OneObject); err != nil {
		return err
	}
	if v.page.modelIndex[model].InputType == nil {
		return invalid(string(v.page.id), "page input must be an input DTO")
	}
	return nil
}
func (v *pageValidator) content(content *Content, input ModelID) error {
	if (len(content.Sections) > 0) == (len(content.Tabs) > 0) {
		return invalid(string(v.page.id), "sections and tabs are exclusive and nonempty")
	}
	for i := range content.Sections {
		if err := v.section(&content.Sections[i], input); err != nil {
			return err
		}
	}
	for i := range content.Tabs {
		tab := &content.Tabs[i]
		if err := v.node(tab.ID); err != nil {
			return err
		}
		if len(tab.Sections) == 0 {
			return invalid(string(v.page.id), "tab requires sections")
		}
		for j := range tab.Sections {
			if err := v.section(&tab.Sections[j], input); err != nil {
				return err
			}
		}
	}
	return nil
}
func (v *pageValidator) section(section *Section, input ModelID) error {
	if err := v.node(section.ID); err != nil {
		return err
	}
	for i := range section.Fields {
		field := &section.Fields[i]
		if err := v.node(field.ID); err != nil {
			return err
		}
		metadata, err := v.options(field.Type, FieldFamily, &field.Options, "")
		if err != nil {
			return err
		}
		if field.Value == nil && field.Input == nil {
			return invalid(string(v.page.id), "field requires a binding")
		}
		if metadata.Secret && field.Value != nil {
			return invalid(string(v.page.id), "secret field cannot read back a value")
		}
		if field.Value != nil {
			if err := v.slot(field.Value.Model, OneObject); err != nil {
				return err
			}
			property, err := v.binding(*field.Value, false, metadata.Accepts)
			if err != nil {
				return err
			}
			if property.Many != (metadata.Cardinality == ManyObjects) {
				return invalid(string(v.page.id), "field cardinality differs from its value property")
			}
		}
		if field.Input != nil {
			if input == "" || field.Input.Model != input {
				return invalid(string(v.page.id), "field targets a foreign input DTO")
			}
			property, err := v.binding(*field.Input, true, metadata.Accepts)
			if err != nil {
				return err
			}
			if property.Many != (metadata.Cardinality == ManyObjects) {
				return invalid(string(v.page.id), "field cardinality differs from its input property")
			}
			if metadata.Secret {
				values, _ := fieldsOf(v.page.modelIndex[input].ValuesType)
				for _, value := range values {
					if value.Name == string(field.Input.Property) {
						return invalid(string(v.page.id), "secret input cannot appear in echoed values DTO")
					}
				}
			}
		}
		v.fields[field.ID] = *field
	}
	for i := range section.Widgets {
		if err := v.widget(&section.Widgets[i]); err != nil {
			return err
		}
	}
	return nil
}
func (v *pageValidator) column(column *Column, model ModelID) error {
	if err := v.node(column.ID); err != nil {
		return err
	}
	metadata, err := v.options(column.Type, ColumnFamily, &column.Options, "")
	if err != nil {
		return err
	}
	if column.Value.Model != model {
		return invalid(string(v.page.id), "column targets a foreign row model")
	}
	property, err := v.binding(column.Value, false, metadata.Accepts)
	if err != nil {
		return err
	}
	if property.Many != (metadata.Cardinality == ManyObjects) {
		return invalid(string(v.page.id), "column cardinality differs from its value property")
	}
	return nil
}
func (v *pageValidator) widget(widget *Widget) error {
	if err := v.node(widget.ID); err != nil {
		return err
	}
	metadata, err := v.options(widget.Type, WidgetFamily, &widget.Options, widget.Data)
	if err != nil {
		return err
	}
	return v.slot(widget.Data, metadata.Cardinality)
}
func validOperator(operator Operator, kind ValueKind) bool {
	switch operator {
	case Equal:
		return true
	case Contains:
		return kind == StringValue
	case Before, After:
		return kind == DateValue || kind == DateTimeValue || kind == IntegerValue || kind == DecimalValue
	}
	return false
}
func uniqueRefs(refs []TypeRef) []TypeRef {
	set := map[TypeRef]bool{}
	for _, ref := range refs {
		set[ref] = true
	}
	result := make([]TypeRef, 0, len(set))
	for ref := range set {
		result = append(result, ref)
	}
	sortRefs(result)
	return result
}

func (c *compiler) compileAction(resource Resource, action Action) error {
	spec := action.Spec()
	page, ok := c.registry.pages[spec.Page]
	if !ok || page.resource != resource.ID || !qualified(string(spec.ID)) || !strings.HasPrefix(string(spec.ID), string(spec.Page)+".") {
		return invalid(string(spec.ID), "action belongs to an unknown or foreign page")
	}
	for _, existing := range page.actions {
		if existing.spec.ID == spec.ID {
			return invalid(string(spec.ID), "duplicate action")
		}
	}
	if spec.Scope != PageScope && spec.Scope != RecordScope && spec.Scope != BulkScope {
		return invalid(string(spec.ID), "unknown action scope")
	}
	if spec.Scope == BulkScope && (spec.MaxIDs == 0 || spec.MaxIDs > 1000) {
		return invalid(string(spec.ID), "bulk selections must have a finite bound")
	}
	if spec.Scope != BulkScope && spec.MaxIDs != 0 {
		return invalid(string(spec.ID), "only bulk actions have selection limits")
	}
	if spec.Scope != PageScope && (resource.Key == nil || page.pages[""].RecordKey == nil) {
		return invalid(string(spec.ID), "record/bulk action requires a wire record key")
	}
	if spec.Scope != PageScope && spec.Policy.PublicPolicy != "" {
		return invalid(string(spec.ID), "public record/bulk actions are forbidden")
	}
	if spec.Placement != PagePrimary && spec.Placement != PageMenu && spec.Placement != RowMenu && spec.Placement != BulkMenu {
		return invalid(string(spec.ID), "action requires a known placement")
	}
	if spec.Label.Key == "" || spec.Scope == RecordScope && spec.Placement != RowMenu || spec.Scope == BulkScope && spec.Placement != BulkMenu || spec.Scope == PageScope && spec.Placement != PagePrimary && spec.Placement != PageMenu {
		return invalid(string(spec.ID), "action label and scope-appropriate placement are required")
	}
	for _, presentation := range page.pages {
		if spec.Scope != PageScope && presentation.RecordKey == nil {
			return invalid(string(spec.ID), "every action variant requires its record key")
		}
		if spec.Input != "" && pageInput(presentation) != spec.Input {
			return invalid(string(spec.ID), "every action variant must retain its input DTO")
		}
	}
	route, err := c.ownedRoute(spec.Route, resource.Owner)
	if err != nil {
		return err
	}
	if err := c.policy(spec.Policy, spec.Page, spec.Route); err != nil {
		return err
	}
	definition, ok := c.types[action.ref]
	if !ok || definition.Family() != ActionFamily {
		return invalid(string(spec.ID), "unknown action renderer")
	}
	options, err := normalizeOptions(definition, action.options)
	if err != nil {
		return err
	}
	if spec.Destination != nil {
		destination, ok := c.registry.pages[spec.Destination.Page]
		if !ok || destination.owner != page.owner || destination.route != spec.Route || route.Method != "GET" || spec.Destination.Surface != PageSurface && spec.Destination.Surface != DrawerSurface {
			return invalid(string(spec.ID), "destination page, route and surface do not agree")
		}
	}
	if spec.Input != "" {
		m, ok := page.modelIndex[spec.Input]
		if !ok || m.InputType == nil || route.Method != "POST" && route.Method != "PUT" && route.Method != "PATCH" {
			return invalid(string(spec.ID), "submit input and write route are required")
		}
		if pageInput(page.pages[""]) != spec.Input {
			return invalid(string(spec.ID), "action input is not this page's input DTO")
		}
	}
	if spec.Input == "" && spec.Destination == nil && route.Method == "HEAD" {
		return invalid(string(spec.ID), "HEAD is not an action endpoint")
	}
	if len(spec.Parameters) != len(route.Parameters) {
		return invalid(string(spec.ID), "route parameter binding count differs")
	}
	seen := map[string]bool{}
	v := pageValidator{compiler: c, page: page, resource: resource}
	for _, parameter := range spec.Parameters {
		if seen[parameter.Name] || !containsString(route.Parameters, parameter.Name) {
			return invalid(string(spec.ID), "unknown or duplicate route parameter")
		}
		seen[parameter.Name] = true
		property, err := v.binding(parameter.Binding, false, []ValueKind{StringValue, ReferenceValue})
		if err != nil {
			return err
		}
		if property.Many || property.Nullable {
			return invalid(string(spec.ID), "route parameter must be a non-null scalar")
		}
		for _, slot := range page.slots {
			if slot.Model == parameter.Binding.Model && slot.Cardinality == ManyObjects && spec.Scope != RecordScope {
				return invalid(string(spec.ID), "page/bulk target cannot choose a value from a row collection")
			}
		}
	}
	if spec.Slot != "" {
		for _, presentation := range page.pages {
			if presentation.Special == nil {
				return invalid(string(spec.ID), "named action requires a workspace page")
			}
			matched := false
			for _, slot := range c.types[presentation.Special.Type].Metadata().ActionSlots {
				if slot.Name == spec.Slot && slot.Scope == spec.Scope {
					for _, ref := range slot.Accepts {
						matched = matched || ref == action.ref
					}
				}
			}
			if !matched {
				return invalid(string(spec.ID), "unknown or incompatible workspace action slot")
			}
		}
	}
	action.spec = cloneActionSpec(spec)
	action.options = options
	page.actions = append(page.actions, action)
	return nil
}
func pageInput(page Page) ModelID {
	if page.Form != nil {
		return page.Form.Input
	}
	if page.Settings != nil {
		return page.Settings.Input
	}
	if page.Wizard != nil {
		return page.Wizard.Input
	}
	return ""
}
func containsString(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
func (c *compiler) validateRelationships(page *CompiledPage, presentation Page) error {
	if presentation.Detail != nil {
		for _, related := range presentation.Detail.Related {
			target, ok := c.registry.pages[related.Page]
			if !ok || target.resource != related.Resource || target.owner != page.owner || target.pages[""].List == nil {
				return invalid(string(page.id), "related list must resolve to an owner-approved list page")
			}
		}
	}
	return nil
}

package uidraft

import (
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"
)

type PublicPolicyDefinition struct {
	ID     PublicPolicyID
	Pages  []PageID
	Routes []RouteName
}

type RouteDefinition struct {
	Name    RouteName
	Owner   string
	Method  string
	Exposed bool
}

type ValidationContext struct {
	Kit            KitManifest
	Permissions    []PermissionID
	PublicPolicies []PublicPolicyDefinition
	Routes         []RouteDefinition
}

var simpleName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

func qualified(name string) bool {
	parts := strings.Split(name, ".")
	if len(parts) < 2 {
		return false
	}
	for _, part := range parts {
		if !simpleName.MatchString(part) {
			return false
		}
	}
	return true
}

// ValidateDraft checks the review-critical structural and authorization
// boundaries. It is intentionally not a production validator: limits, all
// option semantics, dependency graphs and route parameters remain phase 1 work.
func ValidateDraft(r Resource, ctx ValidationContext) error {
	if !simpleName.MatchString(r.Owner) || !qualified(string(r.ID)) || !strings.HasPrefix(string(r.ID), r.Owner+".") {
		return fmt.Errorf("resource id must be qualified by its registered module owner")
	}
	v := draftValidator{resource: r, ctx: ctx, models: make(map[ModelID]map[PropertyID]Property), pages: make(map[PageID]Page), slots: make(map[PageID]map[ModelID]ModelSlot)}
	if err := CheckParity(ctx.Kit, ctx.Kit); err != nil {
		return err
	}
	for _, model := range r.Models {
		if !qualified(string(model.ID)) || v.models[model.ID] != nil {
			return fmt.Errorf("invalid or duplicate model %q", model.ID)
		}
		properties := make(map[PropertyID]Property)
		for _, p := range model.Properties {
			if !simpleName.MatchString(string(p.ID)) || properties[p.ID].ID != "" {
				return fmt.Errorf("invalid or duplicate property %q", p.ID)
			}
			properties[p.ID] = p
		}
		v.models[model.ID] = properties
	}
	if r.Key != nil {
		p, err := v.binding(*r.Key, false, nil)
		if err != nil {
			return err
		}
		if p.Kind != StringValue || p.Many || p.Nullable || p.Writable {
			return fmt.Errorf("record key must be a non-null, read-only string")
		}
	}
	for _, page := range r.Pages {
		if page.Resource != r.ID || !strings.HasPrefix(string(page.ID), string(r.ID)+".") || !qualified(string(page.ID)) || v.pages[page.ID].ID != "" {
			return fmt.Errorf("invalid, duplicate or foreign page %q", page.ID)
		}
		v.pages[page.ID] = page
	}
	for _, declared := range r.Bindings {
		if v.pages[declared.Page].ID == "" || v.slots[declared.Page] != nil {
			return fmt.Errorf("invalid or duplicate page model-slot declaration %q", declared.Page)
		}
		mapped := make(map[ModelID]ModelSlot)
		seenSlot := make(map[string]bool)
		for _, slot := range declared.Slots {
			if err := v.model(slot.Model); err != nil {
				return err
			}
			if !simpleName.MatchString(slot.Slot) || slot.Slot == "constructor" || slot.Slot == "prototype" || seenSlot[slot.Slot] {
				return fmt.Errorf("model slot must be a unique literal data property: %q", slot.Slot)
			}
			if mapped[slot.Model].Model != "" || slot.Cardinality != OneObject && slot.Cardinality != ManyObjects {
				return fmt.Errorf("invalid or duplicate model-slot binding %q", slot.Model)
			}
			mapped[slot.Model] = slot
			seenSlot[slot.Slot] = true
		}
		v.slots[declared.Page] = mapped
	}
	seenPolicy := make(map[PageID]bool)
	for _, p := range r.Policies {
		if v.pages[p.Page].ID == "" || seenPolicy[p.Page] {
			return fmt.Errorf("invalid or duplicate page policy %q", p.Page)
		}
		if err := v.policy(p.Policy, p.Page, ""); err != nil {
			return err
		}
		seenPolicy[p.Page] = true
	}
	for _, page := range r.Pages {
		if !seenPolicy[page.ID] {
			return fmt.Errorf("page %q has no access policy", page.ID)
		}
		if v.slots[page.ID] == nil {
			return fmt.Errorf("page %q has no explicit model-slot declaration", page.ID)
		}
		v.current = page.ID
		v.nodes = make(map[NodeID]bool)
		if err := v.page(page); err != nil {
			return fmt.Errorf("page %s: %w", page.ID, err)
		}
	}
	seenAction := make(map[ActionID]bool)
	for _, a := range r.Actions {
		if a.Scope == BulkScope {
			return fmt.Errorf("bulk action %q must use BulkAction", a.ID)
		}
		if err := v.action(a, seenAction); err != nil {
			return err
		}
	}
	for _, b := range r.Bulk {
		if b.Action.Scope != BulkScope || b.MaxIDs == 0 {
			return fmt.Errorf("bulk action requires explicit bulk scope and bounded selection")
		}
		if err := v.action(b.Action, seenAction); err != nil {
			return err
		}
	}
	return nil
}

type draftValidator struct {
	resource Resource
	ctx      ValidationContext
	models   map[ModelID]map[PropertyID]Property
	pages    map[PageID]Page
	slots    map[PageID]map[ModelID]ModelSlot
	current  PageID
	nodes    map[NodeID]bool
}

func (v *draftValidator) node(id NodeID) error {
	if !simpleName.MatchString(string(id)) || v.nodes[id] {
		return fmt.Errorf("invalid or duplicate page node %q", id)
	}
	v.nodes[id] = true
	return nil
}

func (v *draftValidator) model(id ModelID) error {
	if v.models[id] == nil {
		return fmt.Errorf("unknown model %q", id)
	}
	return nil
}

func (v *draftValidator) binding(b Binding, write bool, accepted []ValueKind) (Property, error) {
	if v.current != "" && v.slots[v.current][b.Model].Model == "" {
		return Property{}, fmt.Errorf("model %q has no data slot on page %q", b.Model, v.current)
	}
	p, ok := v.models[b.Model][b.Property]
	if !ok {
		return Property{}, fmt.Errorf("unknown binding %s.%s", b.Model, b.Property)
	}
	if write && !p.Writable || !write && !p.Readable {
		return Property{}, fmt.Errorf("binding %s.%s is not allowed in this direction", b.Model, b.Property)
	}
	if len(accepted) > 0 {
		found := false
		for _, kind := range accepted {
			if p.Kind == kind {
				found = true
			}
		}
		if !found {
			return Property{}, fmt.Errorf("binding %s.%s has incompatible kind %q", b.Model, b.Property, p.Kind)
		}
	}
	return p, nil
}

func (v *draftValidator) slot(model ModelID, cardinality Cardinality) error {
	if err := v.model(model); err != nil {
		return err
	}
	mapped, ok := v.slots[v.current][model]
	if !ok || mapped.Cardinality != cardinality {
		return fmt.Errorf("model %q requires a %s data slot on page %q", model, cardinality, v.current)
	}
	return nil
}

// Reflection is confined to this spike's validation of explicit Go pointer
// unions; it does not admit arbitrary maps, JSON, style objects or interfaces.
func (v *draftValidator) options(ref TypeRef, family TypeFamily, options any) (TypeDefinition, error) {
	var definition *TypeDefinition
	for _, d := range v.ctx.Kit.Types {
		if d.Ref == ref && d.Family == family {
			copy := d
			definition = &copy
			break
		}
	}
	if definition == nil {
		return TypeDefinition{}, fmt.Errorf("unregistered %s type %q v%d", family, ref.ID, ref.Version)
	}
	value := reflect.ValueOf(options)
	count := 0
	arm := ""
	for i := 0; i < value.NumField(); i++ {
		if !value.Field(i).IsNil() {
			count++
			arm = value.Type().Field(i).Name
		}
	}
	if count != 1 || arm != definition.OptionArm {
		return TypeDefinition{}, fmt.Errorf("%s needs exactly the %s option arm", ref.ID, definition.OptionArm)
	}
	return *definition, nil
}

func (v *draftValidator) page(p Page) error {
	if p.Layout != PublicLayout && p.Layout != WorkspaceLayout {
		return fmt.Errorf("unknown layout")
	}
	if p.RecordKey != nil {
		if v.resource.Key == nil || *p.RecordKey != *v.resource.Key {
			return fmt.Errorf("wire record key must match the resource's declared opaque key")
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
		return fmt.Errorf("exactly one page body is required")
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
		if l.Query != "" {
			if err := v.slot(l.Query, OneObject); err != nil {
				return err
			}
		}
		if l.Query == "" && (l.Search != nil || len(l.Filters) != 0) {
			return fmt.Errorf("list filters/search require a query model and data slot")
		}
		if p.RecordKey != nil && p.RecordKey.Model != l.Rows {
			return fmt.Errorf("list record key must address its row model")
		}
		if l.Paging != CursorPaging && l.Paging != PageNumberPaging {
			return fmt.Errorf("invalid paging mode")
		}
		if l.PageSize == 0 {
			return fmt.Errorf("list requires a non-zero default page size")
		}
		columns := make(map[NodeID]Column)
		for _, c := range l.Columns {
			if err := v.column(c, l.Rows); err != nil {
				return err
			}
			columns[c.ID] = c
		}
		for _, f := range l.Filters {
			if err := v.node(f.ID); err != nil {
				return err
			}
			d, err := v.options(f.Type, FilterFamily, f.Options)
			if err != nil {
				return err
			}
			if f.Parameter.Model != l.Query {
				return fmt.Errorf("filter must bind to its query DTO")
			}
			if _, err := v.binding(f.Parameter, true, d.Accepts); err != nil {
				return err
			}
			if len(f.Operators) == 0 {
				return fmt.Errorf("filter requires an explicit operator allowlist")
			}
		}
		if l.Search != nil {
			if l.Search.Model != l.Query {
				return fmt.Errorf("search must bind to its query DTO")
			}
			if _, err := v.binding(*l.Search, true, []ValueKind{StringValue}); err != nil {
				return err
			}
		}
		for _, s := range l.DefaultSort {
			if !columns[s.Column].Sortable || s.Direction != Ascending && s.Direction != Descending {
				return fmt.Errorf("invalid default sort")
			}
		}
		return nil
	case FormKind:
		if p.Form == nil {
			break
		}
		if err := v.slot(p.Form.Input, OneObject); err != nil {
			return err
		}
		if p.RecordKey != nil {
			if err := v.slot(p.RecordKey.Model, OneObject); err != nil {
				return err
			}
		}
		return v.content(p.Form.Content, p.Form.Input)
	case DetailKind:
		if p.Detail == nil {
			break
		}
		if err := v.slot(p.Detail.Record, OneObject); err != nil {
			return err
		}
		if p.RecordKey != nil && p.RecordKey.Model != p.Detail.Record {
			return fmt.Errorf("detail record key must address its record model")
		}
		return v.content(p.Detail.Content, "")
	case SettingsKind:
		if p.Settings == nil {
			break
		}
		if err := v.slot(p.Settings.Input, OneObject); err != nil {
			return err
		}
		for _, g := range p.Settings.Groups {
			if err := v.node(g.ID); err != nil {
				return err
			}
			if err := v.content(g.Content, p.Settings.Input); err != nil {
				return err
			}
		}
		if p.Settings.History != nil {
			return v.widget(*p.Settings.History)
		}
		return nil
	case DashboardKind:
		if p.Dashboard == nil {
			break
		}
		for _, w := range p.Dashboard.Widgets {
			if err := v.widget(w); err != nil {
				return err
			}
		}
		return nil
	case WizardKind:
		if p.Wizard == nil {
			break
		}
		if err := v.slot(p.Wizard.Input, OneObject); err != nil {
			return err
		}
		if len(p.Wizard.Steps) == 0 {
			return fmt.Errorf("wizard requires steps")
		}
		for _, step := range p.Wizard.Steps {
			if err := v.node(step.ID); err != nil {
				return err
			}
			if err := v.content(step.Content, p.Wizard.Input); err != nil {
				return err
			}
		}
		return nil
	case SpecialKind:
		if p.Special == nil {
			break
		}
		s := p.Special
		if _, err := v.options(s.Type, PageFamily, s.Options); err != nil {
			return err
		}
		if s.Options.Calendar != nil {
			if err := v.slot(s.Data, ManyObjects); err != nil {
				return err
			}
		}
		if s.Options.Designer != nil {
			if err := v.slot(s.Data, OneObject); err != nil {
				return err
			}
		}
		var bindings []Binding
		if o := s.Options.Calendar; o != nil {
			bindings = append(bindings, o.Title, o.Start)
			if o.End != nil {
				bindings = append(bindings, *o.End)
			}
		}
		if o := s.Options.Designer; o != nil {
			bindings = append(bindings, o.Document)
		}
		for _, b := range bindings {
			if b.Model != s.Data {
				return fmt.Errorf("special page must bind to its data DTO")
			}
			if _, err := v.binding(b, false, nil); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("unknown page kind or mismatched body %q", p.Kind)
}

func (v *draftValidator) content(c Content, input ModelID) error {
	if (len(c.Sections) > 0) == (len(c.Tabs) > 0) {
		return fmt.Errorf("content requires sections or tabs, exclusively")
	}
	sections := append([]Section(nil), c.Sections...)
	for _, tab := range c.Tabs {
		if err := v.node(tab.ID); err != nil {
			return err
		}
		sections = append(sections, tab.Sections...)
	}
	for _, s := range sections {
		if err := v.node(s.ID); err != nil {
			return err
		}
		for _, f := range s.Fields {
			if err := v.node(f.ID); err != nil {
				return err
			}
			d, err := v.options(f.Type, FieldFamily, f.Options)
			if err != nil {
				return err
			}
			if f.Options.Secret != nil && f.Value != nil {
				return fmt.Errorf("secret fields cannot bind a read-back value")
			}
			if f.Value == nil && f.Input == nil {
				return fmt.Errorf("field %q needs a binding", f.ID)
			}
			if f.Value != nil {
				if err := v.slot(f.Value.Model, OneObject); err != nil {
					return err
				}
				if _, err := v.binding(*f.Value, false, d.Accepts); err != nil {
					return err
				}
			}
			if f.Input != nil {
				if input == "" || f.Input.Model != input {
					return fmt.Errorf("field %q is not bound to this page's input DTO", f.ID)
				}
				if _, err := v.binding(*f.Input, true, d.Accepts); err != nil {
					return err
				}
			}
		}
		for _, w := range s.Widgets {
			if err := v.widget(w); err != nil {
				return err
			}
		}
	}
	return nil
}

func (v *draftValidator) column(c Column, model ModelID) error {
	if err := v.node(c.ID); err != nil {
		return err
	}
	d, err := v.options(c.Type, ColumnFamily, c.Options)
	if err != nil {
		return err
	}
	if c.Value.Model != model {
		return fmt.Errorf("column must bind to its row DTO")
	}
	_, err = v.binding(c.Value, false, d.Accepts)
	return err
}

func (v *draftValidator) widget(w Widget) error {
	if err := v.node(w.ID); err != nil {
		return err
	}
	if _, err := v.options(w.Type, WidgetFamily, w.Options); err != nil {
		return err
	}
	cardinality := ManyObjects
	if w.Options.Stat != nil || w.Options.Comments != nil {
		cardinality = OneObject
	}
	if err := v.slot(w.Data, cardinality); err != nil {
		return err
	}
	var bindings []Binding
	if o := w.Options.Stat; o != nil {
		bindings = append(bindings, o.Value)
	}
	if o := w.Options.Chart; o != nil {
		bindings = append(bindings, o.Category)
		bindings = append(bindings, o.Series...)
	}
	if o := w.Options.Timeline; o != nil {
		bindings = append(bindings, o.Time, o.Title)
	}
	if o := w.Options.Comments; o != nil {
		bindings = append(bindings, o.Thread)
	}
	if o := w.Options.List; o != nil {
		for _, c := range o.Columns {
			if err := v.column(c, w.Data); err != nil {
				return err
			}
		}
	}
	for _, b := range bindings {
		if b.Model != w.Data {
			return fmt.Errorf("widget must bind to its data DTO")
		}
		if _, err := v.binding(b, false, nil); err != nil {
			return err
		}
	}
	return nil
}

func (v *draftValidator) policy(policy Policy, page PageID, route RouteName) error {
	if (policy.Permission != "") == (policy.PublicPolicy != "") {
		return fmt.Errorf("exactly one permission or explicit public policy is required")
	}
	if policy.Permission != "" {
		for _, registered := range v.ctx.Permissions {
			if registered == policy.Permission {
				return nil
			}
		}
		return fmt.Errorf("unregistered permission %q", policy.Permission)
	}
	for _, public := range v.ctx.PublicPolicies {
		if public.ID != policy.PublicPolicy {
			continue
		}
		if route == "" {
			for _, allowed := range public.Pages {
				if allowed == page {
					return nil
				}
			}
		}
		if route != "" {
			for _, allowed := range public.Routes {
				if allowed == route {
					return nil
				}
			}
		}
	}
	return fmt.Errorf("public policy %q does not allow this page or route", policy.PublicPolicy)
}

func (v *draftValidator) action(a Action, seen map[ActionID]bool) error {
	if !strings.HasPrefix(string(a.ID), string(a.Page)+".") || !qualified(string(a.ID)) || seen[a.ID] || v.pages[a.Page].ID == "" {
		return fmt.Errorf("invalid or duplicate action %q", a.ID)
	}
	seen[a.ID] = true
	if a.Scope != PageScope && a.Scope != RecordScope && a.Scope != BulkScope {
		return fmt.Errorf("action scope is required")
	}
	if a.Scope != PageScope && v.resource.Key == nil {
		return fmt.Errorf("record or bulk action requires a record key")
	}
	if a.Scope != PageScope && v.pages[a.Page].RecordKey == nil {
		return fmt.Errorf("record or bulk action requires a wire record-key binding on its page")
	}
	if a.Scope != PageScope && a.Policy.PublicPolicy != "" {
		return fmt.Errorf("public record and bulk actions are forbidden in this draft")
	}
	if err := v.policy(a.Policy, a.Page, a.Route); err != nil {
		return err
	}
	if _, err := v.options(a.Type, ActionFamily, a.Options); err != nil {
		return err
	}
	var route *RouteDefinition
	for _, candidate := range v.ctx.Routes {
		if candidate.Name == a.Route {
			copy := candidate
			route = &copy
			break
		}
	}
	if route == nil || !route.Exposed || route.Owner != v.resource.Owner {
		return fmt.Errorf("action requires an exposed, owner-registered route")
	}
	if a.Options.Navigate != nil && route.Method != "GET" {
		return fmt.Errorf("navigation must use a GET route")
	}
	if a.Options.Submit != nil {
		if route.Method != "POST" && route.Method != "PUT" && route.Method != "PATCH" {
			return fmt.Errorf("submit requires a write route")
		}
		if err := v.model(a.Options.Submit.Input); err != nil {
			return err
		}
	}
	if a.Options.Command != nil && route.Method != "POST" && route.Method != "PUT" && route.Method != "PATCH" && route.Method != "DELETE" {
		return fmt.Errorf("commands require a write route")
	}
	return nil
}

// DecodePageSchema demonstrates that arbitrary CSS/options cannot be smuggled
// into this closed DTO using unknown keys. Duplicate-key detection, complete
// semantic validation and released-version adapters are intentionally absent.
func DecodePageSchema(r io.Reader) (PageSchema, error) {
	var schema PageSchema
	decoder := json.NewDecoder(io.LimitReader(r, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&schema); err != nil {
		return PageSchema{}, err
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		return PageSchema{}, fmt.Errorf("unexpected trailing JSON")
	}
	return schema, nil
}
